// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
)

func init() { UseTestSessions() }

func TestWriterLocksBeforePublishingSession(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	path, err := SessionFilePath(repoDir, "session-id")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	lockPath := sessionLockPath(path)
	if err := os.WriteFile(lockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	writer := &jsonlWriter{repoDir: repoDir, sessionID: "session-id"}
	if err := writer.open(); err == nil || !strings.Contains(err.Error(), "open session lock") {
		t.Fatalf("expected lock creation to fail first, got %v", err)
	}
	if err := os.Remove(lockPath); err != nil {
		t.Fatal(err)
	}
	if err := writer.open(); err == nil || !strings.Contains(err.Error(), "open session file") {
		t.Fatalf("expected session publication to fail, got %v", err)
	}
	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Fatalf("lock left after failed publication: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "original" {
		t.Fatalf("existing session changed: data=%q err=%v", data, err)
	}
}

func TestEncodeRepoPath(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "empty string",
			input:    "",
			expected: "empty",
		},
		{
			name:     "relative path",
			input:    "relative/path/to/repo",
			expected: "relative-path-to-repo",
		},
		{
			name:     "path with mixed separators",
			input:    "path/to\\mixed",
			expected: "path-to-mixed",
		},
	}

	if runtime.GOOS == "windows" {
		tests = append(tests, []struct {
			name     string
			input    string
			expected string
		}{
			{
				name:     "windows drive path",
				input:    "D:\\Users\\admin\\project",
				expected: "D_Users-admin-project",
			},
			{
				name:     "windows C drive",
				input:    "C:\\code\\myapp",
				expected: "C_code-myapp",
			},
			{
				name:     "windows relative path",
				input:    "relative\\path\\to\\repo",
				expected: "relative-path-to-repo",
			},
			{
				name:     "windows drive only",
				input:    "C:",
				expected: "C_",
			},
			{
				name:     "windows drive with separator only",
				input:    "D:\\",
				expected: "D_",
			},
		}...)
	} else {
		tests = append(tests, []struct {
			name     string
			input    string
			expected string
		}{
			{
				name:     "unix absolute path",
				input:    "/home/user/project",
				expected: "home-user-project",
			},
			{
				name:     "unix nested path",
				input:    "/Users/john/dev/myapp",
				expected: "Users-john-dev-myapp",
			},
			{
				name:     "unix root only",
				input:    "/",
				expected: "empty",
			},
		}...)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := encodeRepoPath(tt.input)
			if result != tt.expected {
				t.Errorf("encodeRepoPath(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func readJSONLRecords(t *testing.T, path string) []map[string]any {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open jsonl: %v", err)
	}
	defer func() { _ = f.Close() }()

	var records []map[string]any
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var rec map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &rec); err != nil {
			t.Fatalf("unmarshal jsonl line: %v", err)
		}
		records = append(records, rec)
	}
	return records
}

// resolveMessageRefs reconstructs the full message slice from an llm_request
// record that uses message_refs instead of inline messages. It builds a blob
// index from all message_blob records in the same file.
func resolveMessageRefs(t *testing.T, records []map[string]any, rec map[string]any) []any {
	t.Helper()
	refs, ok := rec["message_refs"].([]any)
	if !ok {
		if msgs, ok := rec["messages"].([]any); ok {
			return msgs
		}
		t.Fatalf("record has neither message_refs nor messages")
	}
	blobs := make(map[string]any)
	for _, r := range records {
		if r["type"] != "message_blob" {
			continue
		}
		id, _ := r["id"].(string)
		blobs[id] = r["message"]
	}
	msgs := make([]any, 0, len(refs))
	for _, ref := range refs {
		id, _ := ref.(string)
		msg, ok := blobs[id]
		if !ok {
			t.Fatalf("blob %s not found for message_ref", id)
		}
		msgs = append(msgs, msg)
	}
	return msgs
}

func TestSessionRecordsIncludeLLMSource(t *testing.T) {
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{
		ReviewMode: ReviewModeWorkspace,
		LLMSource:  "Claude Code environment",
	})
	fs := sh.GetOrCreateFileSession("foo.go")
	fs.AppendTaskRecord(MainTask, nil).SetError(fmt.Errorf("boom"), time.Second)
	if err := sh.Finalize(); err != nil {
		t.Fatalf("Finalize: %v", err)
	}

	records := readJSONLRecords(t, sessionJSONLPath(t, repoDir, sh.SessionID))
	found := map[string]bool{}
	for _, record := range records {
		typeName, _ := record["type"].(string)
		if typeName != "session_start" && typeName != "llm_error" {
			continue
		}
		found[typeName] = true
		if got := record["llmSource"]; got != "Claude Code environment" {
			t.Errorf("%s llmSource = %v, want Claude Code environment", typeName, got)
		}
	}
	for _, typeName := range []string{"session_start", "llm_error"} {
		if !found[typeName] {
			t.Errorf("missing %s record", typeName)
		}
	}
}

func sessionJSONLPath(t *testing.T, repoDir, sessionID string) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home dir: %v", err)
	}
	return filepath.Join(home, ".opencodereview", "test-sessions", encodeRepoPath(repoDir), sessionID+".jsonl")
}

func TestSetErrorIncrementsCounter(t *testing.T) {
	sh := &SessionHistory{
		SessionID:    generateUUID(),
		FileSessions: make(map[string]*FileSession),
	}
	fs := sh.GetOrCreateFileSession("test.go")

	rec1 := &TaskRecord{Type: MainTask, RequestNo: 1, fileSession: fs}
	rec1.SetError(fmt.Errorf("timeout"), 1*time.Second)

	if got := sh.LLMFailures(); got != 1 {
		t.Errorf("after 1 error: LLMFailures() = %d, want 1", got)
	}

	rec2 := &TaskRecord{Type: PlanTask, RequestNo: 1, fileSession: fs}
	rec2.SetError(fmt.Errorf("rate limit"), 2*time.Second)

	if got := sh.LLMFailures(); got != 2 {
		t.Errorf("after 2 errors: LLMFailures() = %d, want 2", got)
	}
}

func TestSetErrorWritesJSONL(t *testing.T) {
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	defer sh.Finalize()

	fs := sh.GetOrCreateFileSession("foo.go")
	rec := fs.AppendTaskRecord(MainTask, nil)
	rec.SetError(fmt.Errorf("connection refused"), 500*time.Millisecond)

	if sh.persist != nil {
		sh.persist.mu.Lock()
		err := sh.persist.writer.Flush()
		sh.persist.mu.Unlock()
		if err != nil {
			t.Fatalf("flush: %v", err)
		}
	}

	path := sessionJSONLPath(t, repoDir, sh.SessionID)
	records := readJSONLRecords(t, path)

	var found bool
	for _, r := range records {
		if r["type"] == "llm_error" {
			found = true
			if r["filePath"] != "foo.go" {
				t.Errorf("filePath = %v, want foo.go", r["filePath"])
			}
			if r["taskType"] != string(MainTask) {
				t.Errorf("taskType = %v, want %s", r["taskType"], MainTask)
			}
			if r["error"] != "connection refused" {
				t.Errorf("error = %v, want connection refused", r["error"])
			}
			break
		}
	}
	if !found {
		t.Error("no llm_error record found in JSONL")
	}
}

func TestSessionFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions not enforced on Windows")
	}

	tmpHome := t.TempDir()
	setTestHome(t, tmpHome)

	repoDir := t.TempDir()
	sessionID := generateUUID()

	jw, err := newJSONLWriter(sessionID, repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	if err != nil {
		t.Fatalf("newJSONLWriter: %v", err)
	}
	jw.WriteSessionStart(time.Now())
	defer jw.flushAndClose()

	sessionDir := filepath.Join(tmpHome, ".opencodereview", "test-sessions", encodeRepoPath(repoDir))
	sessionFile := filepath.Join(sessionDir, sessionID+".jsonl")

	dirInfo, err := os.Stat(sessionDir)
	if err != nil {
		t.Fatalf("stat session dir: %v", err)
	}
	if got := dirInfo.Mode().Perm(); got != os.FileMode(0700) {
		t.Errorf("session dir mode = %04o, want 0700", got)
	}

	fileInfo, err := os.Stat(sessionFile)
	if err != nil {
		t.Fatalf("stat session file: %v", err)
	}
	if got := fileInfo.Mode().Perm(); got != os.FileMode(0600) {
		t.Errorf("session file mode = %04o, want 0600", got)
	}
}

func TestFinalizeSurfacesWriterCreationErrorWithoutStdout(t *testing.T) {
	tmpHome := t.TempDir()
	setTestHome(t, tmpHome)

	// A regular file at this path makes creation of the sessions directory fail
	// deterministically on every platform.
	if err := os.WriteFile(filepath.Join(tmpHome, ".opencodereview"), []byte("blocked"), 0o600); err != nil {
		t.Fatalf("create blocking file: %v", err)
	}

	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("create stdout pipe: %v", err)
	}
	os.Stdout = w
	sh := New(t.TempDir(), "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	os.Stdout = oldStdout
	if err := w.Close(); err != nil {
		t.Fatalf("close stdout writer: %v", err)
	}
	stdout, readErr := io.ReadAll(r)
	if closeErr := r.Close(); readErr == nil {
		readErr = closeErr
	}
	if readErr != nil {
		t.Fatalf("read captured stdout: %v", readErr)
	}
	if len(stdout) != 0 {
		t.Fatalf("session creation failure wrote to stdout: %q", stdout)
	}
	if sh.HasPersistence() {
		t.Fatal("session must not report persistence when writer creation failed")
	}

	err1 := sh.Finalize()
	err2 := sh.Finalize()
	for i, finalizeErr := range []error{err1, err2} {
		if finalizeErr == nil || !strings.Contains(finalizeErr.Error(), "create session writer") {
			t.Fatalf("Finalize call %d error = %v, want cached writer creation error", i+1, finalizeErr)
		}
	}
}

// TestFinalizeSurfacesWriteError verifies that when the session_end write fails,
// Finalize returns that error instead of swallowing it,
// so callers can surface a delivery failure rather than claim a clean run. We
// force the failure by closing the underlying file out from under the buffered
// writer; the Flush inside WriteSessionEnd then errors on the closed fd.
func TestFinalizeSurfacesWriteError(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	if sh.persist == nil || sh.persist.file == nil {
		t.Fatal("expected an open persist writer")
	}
	if err := sh.persist.file.Close(); err != nil {
		t.Fatalf("pre-close session file: %v", err)
	}

	if err := sh.Finalize(); err == nil {
		t.Fatal("Finalize returned nil despite a write failure; persistence error was swallowed")
	}
}

// TestFinalizeReplaysWriteErrorOnEveryCall verifies that every call observes the
// cached write error instead of a later call falsely reporting success.
func TestFinalizeReplaysWriteErrorOnEveryCall(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	if sh.persist == nil || sh.persist.file == nil {
		t.Fatal("expected an open persist writer")
	}
	if err := sh.persist.file.Close(); err != nil {
		t.Fatalf("pre-close session file: %v", err)
	}

	err1 := sh.Finalize()
	err2 := sh.Finalize()
	if err1 == nil || err2 == nil {
		t.Fatalf("every Finalize call must replay the write failure; got err1=%v err2=%v", err1, err2)
	}
}

// TestFinalizeWritesSessionEndExactlyOnce verifies that repeated Finalize calls
// do not append a second session_end record.
func TestFinalizeWritesSessionEndExactlyOnce(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	if err := sh.Finalize(); err != nil {
		t.Fatalf("first finalize: %v", err)
	}
	if err := sh.Finalize(); err != nil {
		t.Fatalf("second finalize: %v", err)
	}

	records := readJSONLRecords(t, sessionJSONLPath(t, repoDir, sh.SessionID))
	n := 0
	for _, r := range records {
		if r["type"] == "session_end" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("session_end record count = %d, want exactly 1", n)
	}
}

func TestSessionEndIncludesFailures(t *testing.T) {
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})

	fs := sh.GetOrCreateFileSession("bar.go")
	for i := range 3 {
		rec := &TaskRecord{Type: MainTask, RequestNo: i + 1, fileSession: fs}
		rec.SetError(fmt.Errorf("error %d", i), time.Second)
	}

	sh.Finalize()

	path := sessionJSONLPath(t, repoDir, sh.SessionID)
	records := readJSONLRecords(t, path)

	var endRec map[string]any
	for _, r := range records {
		if r["type"] == "session_end" {
			endRec = r
			break
		}
	}
	if endRec == nil {
		t.Fatal("no session_end record found")
	}

	failures, ok := endRec["llm_failures"].(float64)
	if !ok {
		t.Fatalf("llm_failures field missing or wrong type: %v", endRec["llm_failures"])
	}
	if int64(failures) != 3 {
		t.Errorf("llm_failures = %v, want 3", failures)
	}
}

func TestReviewItemResumeRoundTrip(t *testing.T) {
	repoDir := t.TempDir()
	sh := New(repoDir, "feature", "new-model", SessionOptions{
		ReviewMode:  ReviewModeRange,
		DiffFrom:    "main",
		DiffTo:      "feature",
		ResumedFrom: "old-session",
	})
	comments := []model.LlmComment{{
		Path:         "a.go",
		Content:      "fix this",
		ExistingCode: "old()",
	}}
	sh.RecordReviewItemDone("a.go", "a.go", "a.go", "fp-a", comments)
	sh.RecordReviewItemFailed("b.go", "b.go", "b.go", "fp-b", "rate limit")
	sh.Finalize()

	state, err := LoadResumeState(repoDir, sh.SessionID)
	if err != nil {
		t.Fatalf("LoadResumeState: %v", err)
	}
	if state.SessionID != sh.SessionID {
		t.Errorf("SessionID = %q, want %q", state.SessionID, sh.SessionID)
	}
	if state.ReviewMode != ReviewModeRange || state.DiffFrom != "main" || state.DiffTo != "feature" {
		t.Errorf("metadata mismatch: %+v", state)
	}
	if state.CompletedCount() != 1 {
		t.Fatalf("CompletedCount = %d, want 1", state.CompletedCount())
	}
	item, ok := state.Item("fp-a")
	if !ok {
		t.Fatal("missing fp-a")
	}
	if item.FilePath != "a.go" || len(item.Comments) != 1 || item.Comments[0].Content != "fix this" {
		t.Errorf("item mismatch: %+v", item)
	}
	if _, ok := state.Item("fp-b"); ok {
		t.Error("failed item should not be reusable")
	}
	if err := state.ValidateOptions(SessionOptions{ReviewMode: ReviewModeRange, DiffFrom: "main", DiffTo: "feature"}); err != nil {
		t.Fatalf("ValidateOptions: %v", err)
	}

	records := readJSONLRecords(t, sessionJSONLPath(t, repoDir, sh.SessionID))
	var foundStart bool
	for _, r := range records {
		if r["type"] == "session_start" {
			foundStart = true
			if r["resumedFrom"] != "old-session" {
				t.Errorf("resumedFrom = %v, want old-session", r["resumedFrom"])
			}
		}
	}
	if !foundStart {
		t.Fatal("missing session_start")
	}
}

func TestResumeStateValidateOptionsRejectsMismatchedMode(t *testing.T) {
	state := &ResumeState{
		SessionID:  "s1",
		ReviewMode: ReviewModeRange,
		DiffFrom:   "main",
		DiffTo:     "feature",
	}
	if err := state.ValidateOptions(SessionOptions{ReviewMode: ReviewModeCommit, DiffCommit: "abc123"}); err == nil {
		t.Fatal("expected mode mismatch error")
	}
	// Differing ref text under the same mode is not a rejection reason.
	if err := state.ValidateOptions(SessionOptions{ReviewMode: ReviewModeRange, DiffFrom: "main", DiffTo: "other"}); err != nil {
		t.Errorf("ref text must not decide admission, got: %v", err)
	}
}

func TestResumeStateSessionStartKeepsRepoDirWhenCwdEmpty(t *testing.T) {
	state := &ResumeState{RepoDir: "/repo/from/caller"}

	state.applySessionStart(resumeRecord{
		SessionID:  "s1",
		ReviewMode: ReviewModeCommit,
		DiffCommit: "abc123",
	})

	if state.RepoDir != "/repo/from/caller" {
		t.Fatalf("RepoDir = %q, want caller-provided repo dir", state.RepoDir)
	}
}

func TestScanPathScopeResumeRoundTrip(t *testing.T) {
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{
		ReviewMode: ReviewModeFullScan,
		ScanPaths:  []string{"./internal/scan/", "cmd/opencodereview"},
	})
	sh.RecordReviewItemDone("internal/scan/agent.go", "internal/scan/agent.go", "internal/scan/agent.go", "fp-scan", nil)
	sh.Finalize()

	state, err := LoadResumeState(repoDir, sh.SessionID)
	if err != nil {
		t.Fatalf("LoadResumeState: %v", err)
	}
	if !state.HasScanPathScope {
		t.Fatal("HasScanPathScope = false, want true")
	}
	if err := state.ValidateScanOptions([]string{"cmd/opencodereview", "internal/scan"}); err != nil {
		t.Fatalf("ValidateScanOptions: %v", err)
	}
	if err := state.ValidateScanOptions(nil); err == nil {
		t.Fatal("expected whole-repo resume scope mismatch")
	}
}

func TestWholeRepoScanPathScopeResumeRoundTrip(t *testing.T) {
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeFullScan})
	sh.RecordReviewItemDone("main.go", "main.go", "main.go", "fp-main", nil)
	sh.Finalize()

	state, err := LoadResumeState(repoDir, sh.SessionID)
	if err != nil {
		t.Fatalf("LoadResumeState: %v", err)
	}
	if !state.HasScanPathScope {
		t.Fatal("HasScanPathScope = false, want true")
	}
	if err := state.ValidateScanOptions(nil); err != nil {
		t.Fatalf("ValidateScanOptions whole repo: %v", err)
	}
	if err := state.ValidateScanOptions([]string{"internal/scan"}); err == nil {
		t.Fatal("expected scoped resume mismatch")
	}
}

func TestMessageBlobDeduplication(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	fs := sh.GetOrCreateFileSession("file.go")

	msgs := []llm.Message{
		llm.NewTextMessage("user", "hello"),
		llm.NewTextMessage("assistant", "hi there"),
	}

	// Append the same message set multiple times — blobs should be written once.
	for i := 0; i < 5; i++ {
		fs.AppendTaskRecord(MainTask, msgs)
	}
	sh.Finalize()

	records := readJSONLRecords(t, sessionJSONLPath(t, repoDir, sh.SessionID))
	blobCount := 0
	requestCount := 0
	for _, r := range records {
		switch r["type"] {
		case "message_blob":
			blobCount++
		case "llm_request":
			requestCount++
		}
	}
	if blobCount != 2 {
		t.Errorf("blobCount = %d, want 2 (deduplicated)", blobCount)
	}
	if requestCount != 5 {
		t.Errorf("requestCount = %d, want 5", requestCount)
	}
}

// TestMessageBlobOnDiskOrder asserts that message_blob records appear in the file
// before the llm_request record that references them, so a tailing reader can
// resolve every message_ref without hitting a missing blob.
func TestMessageBlobOnDiskOrder(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	fs := sh.GetOrCreateFileSession("file.go")

	msgs := []llm.Message{
		llm.NewTextMessage("user", "first message"),
		llm.NewTextMessage("assistant", "second message"),
	}
	fs.AppendTaskRecord(MainTask, msgs)
	sh.Finalize()

	// Read the raw file and check record order: blobs must come before requests.
	path := sessionJSONLPath(t, repoDir, sh.SessionID)
	records := readJSONLRecords(t, path)
	lastBlobIdx := -1
	firstRequestIdx := -1
	for i, r := range records {
		switch r["type"] {
		case "message_blob":
			lastBlobIdx = i
		case "llm_request":
			if firstRequestIdx == -1 {
				firstRequestIdx = i
			}
		}
	}
	if lastBlobIdx > firstRequestIdx {
		t.Errorf("message_blob at index %d appears after llm_request at index %d; blobs must be flushed first", lastBlobIdx, firstRequestIdx)
	}
}

func TestMessageBlobRoundTrip(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	fs := sh.GetOrCreateFileSession("file.go")

	toolCalls := []llm.ToolCall{{ID: "call_1", Type: "function", Function: llm.FunctionCall{Name: "code_search", Arguments: `{"q":"test"}`}}}
	msgs := []llm.Message{
		llm.NewTextMessage("user", "find something"),
		llm.NewToolCallMessage("", toolCalls, llm.NativeTurn{}, ""),
		llm.NewTextMessage("tool", "result data"),
	}
	fs.AppendTaskRecord(MainTask, msgs)
	sh.Finalize()

	records := readJSONLRecords(t, sessionJSONLPath(t, repoDir, sh.SessionID))
	var requestRec map[string]any
	for _, r := range records {
		if r["type"] == "llm_request" {
			requestRec = r
			break
		}
	}
	if requestRec == nil {
		t.Fatal("no llm_request record found")
	}

	msgsResolved := resolveMessageRefs(t, records, requestRec)
	if len(msgsResolved) != 3 {
		t.Fatalf("resolved messages = %d, want 3", len(msgsResolved))
	}

	// Verify the tool call message has its tool_calls preserved.
	toolMsg, ok := msgsResolved[1].(map[string]any)
	if !ok {
		t.Fatalf("tool message shape: %v", msgsResolved[1])
	}
	tcs, ok := toolMsg["tool_calls"].([]any)
	if !ok || len(tcs) != 1 {
		t.Fatalf("tool_calls = %v", toolMsg["tool_calls"])
	}
	tc, ok := tcs[0].(map[string]any)
	if !ok {
		t.Fatalf("tool call shape: %v", tcs[0])
	}
	if tc["id"] != "call_1" {
		t.Errorf("tool call id = %v, want call_1", tc["id"])
	}
}

func TestMessageBlobGroupingTaskKeepsInline(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	fs := sh.GetOrCreateFileSession("file.go")

	msgs := []llm.Message{llm.NewTextMessage("user", "group these")}
	fs.AppendTaskRecord(GroupingTask, msgs)
	sh.Finalize()

	records := readJSONLRecords(t, sessionJSONLPath(t, repoDir, sh.SessionID))
	blobCount := 0
	for _, r := range records {
		if r["type"] == "message_blob" {
			blobCount++
		}
	}
	if blobCount != 0 {
		t.Errorf("GroupingTask should not create blobs, got %d", blobCount)
	}

	var found bool
	for _, r := range records {
		if r["type"] == "llm_request" {
			found = true
			if r["messages"] == nil {
				t.Error("GroupingTask llm_request should have inline messages")
			}
			if r["message_refs"] != nil {
				t.Error("GroupingTask llm_request should not have message_refs")
			}
		}
	}
	if !found {
		t.Fatal("no llm_request record found")
	}
}

func TestMessageBlobTraceKeepsInline(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	traceDir := t.TempDir()
	sh := NewAnalysisTrace("report-1", traceDir, repoDir, "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	fs := sh.GetOrCreateFileSession("file.go")

	msgs := []llm.Message{llm.NewTextMessage("user", "trace test")}
	fs.AppendTaskRecord(MainTask, msgs)
	sh.Finalize()

	tracePath := filepath.Join(traceDir, "trace.jsonl")
	records := readJSONLRecords(t, tracePath)
	blobCount := 0
	for _, r := range records {
		if r["type"] == "message_blob" {
			blobCount++
		}
	}
	if blobCount != 0 {
		t.Errorf("trace should not create blobs, got %d", blobCount)
	}

	var found bool
	for _, r := range records {
		if r["type"] == "llm_request" {
			found = true
			if r["messages"] == nil {
				t.Error("trace llm_request should have inline messages")
			}
		}
	}
	if !found {
		t.Fatal("no llm_request record found in trace")
	}
}

func TestMessageBlobDifferentMessagesDifferentIDs(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	fs := sh.GetOrCreateFileSession("file.go")

	fs.AppendTaskRecord(MainTask, []llm.Message{llm.NewTextMessage("user", "message A")})
	fs.AppendTaskRecord(MainTask, []llm.Message{llm.NewTextMessage("user", "message B")})
	sh.Finalize()

	records := readJSONLRecords(t, sessionJSONLPath(t, repoDir, sh.SessionID))
	ids := make(map[string]bool)
	for _, r := range records {
		if r["type"] == "message_blob" {
			id, _ := r["id"].(string)
			ids[id] = true
		}
	}
	if len(ids) != 2 {
		t.Errorf("distinct messages should produce 2 blob IDs, got %d", len(ids))
	}
}
