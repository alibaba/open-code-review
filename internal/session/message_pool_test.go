// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/llm"
)

// readExpandedJSONLRecords is a test-only reader that reconstructs each
// llm_request's inline messages array from message_refs and omits message_blob
// records, leaving grouping/legacy inline records unchanged.
func readExpandedJSONLRecords(t *testing.T, path string) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read session file: %v", err)
	}

	blobs := make(map[int]any)
	var out []map[string]any
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("unmarshal record: %v\nline: %s", err, line)
		}
		switch rec["type"] {
		case "message_blob":
			idFloat, ok := rec["id"].(float64)
			if !ok {
				t.Fatalf("message_blob missing numeric id: %v", rec)
			}
			blobs[int(idFloat)] = rec["message"]
		case "llm_request":
			if rawRefs, hasRefs := rec["message_refs"]; hasRefs {
				refList, ok := rawRefs.([]any)
				if !ok {
					t.Fatalf("message_refs is not an array: %v", rawRefs)
				}
				msgs := make([]any, len(refList))
				for i, rv := range refList {
					idFloat, ok := rv.(float64)
					if !ok {
						t.Fatalf("message_refs element is not numeric: %v", rv)
					}
					msg, found := blobs[int(idFloat)]
					if !found {
						t.Fatalf("message_refs references unknown blob id %d", int(idFloat))
					}
					msgs[i] = msg
				}
				delete(rec, "message_refs")
				rec["messages"] = msgs
			}
			out = append(out, rec)
		default:
			out = append(out, rec)
		}
	}
	return out
}

func TestMessagePool_RoundTripAndDeduplication(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	fsA := sh.GetOrCreateFileSession("a.go")
	fsB := sh.GetOrCreateFileSession("b.go")

	sys := llm.NewTextMessage("system", strings.Repeat("system-prompt ", 20))
	m1 := llm.NewTextMessage("user", "diff a")
	m2 := llm.NewTextMessage("assistant", "inspecting")
	m3 := llm.NewTextMessage("tool", "tool result")
	compressed := llm.NewTextMessage("user", "compressed summary")

	wantSequences := [][]llm.Message{
		{sys, m1},
		{sys, m1, m2, m3},
		{sys, m1, m2, m3},         // identical retry
		{sys, compressed, m2, m3}, // context compression left-shift
		{sys, m1, m2, m3},         // cross-file reuse
	}
	// Append-only progression on file A.
	fsA.AppendTaskRecord(MainTask, wantSequences[0])
	fsA.AppendTaskRecord(MainTask, wantSequences[1])
	// Identical retry must still emit its own llm_request event and round-trip.
	fsA.AppendTaskRecord(MainTask, wantSequences[2])
	// Compression-style rewrite shifts trailing unchanged messages left.
	fsA.AppendTaskRecord(MainTask, wantSequences[3])
	// Cross-file reuse of identical system prompt and messages.
	fsB.AppendTaskRecord(MainTask, wantSequences[4])
	if err := sh.Finalize(); err != nil {
		t.Fatalf("finalize: %v", err)
	}

	rawRecords := readJSONLRecords(t, sessionJSONLPath(t, repoDir, sh.SessionID))
	blobCount := 0
	reqCount := 0
	for _, r := range rawRecords {
		switch r["type"] {
		case "message_blob":
			blobCount++
		case "llm_request":
			reqCount++
			if _, hasInline := r["messages"]; hasInline {
				t.Errorf("non-grouping llm_request should not contain inline messages: %+v", r)
			}
			if _, hasRefs := r["message_refs"]; !hasRefs {
				t.Errorf("non-grouping llm_request missing message_refs: %+v", r)
			}
		}
	}
	if reqCount != len(wantSequences) {
		t.Fatalf("raw llm_request count = %d, want %d", reqCount, len(wantSequences))
	}
	// Only 5 unique messages: sys, m1, m2, m3, compressed.
	if blobCount != 5 {
		t.Fatalf("message_blob count = %d, want 5", blobCount)
	}

	expanded := readExpandedJSONLRecords(t, sessionJSONLPath(t, repoDir, sh.SessionID))
	gotIdx := 0
	for _, r := range expanded {
		if r["type"] == "message_blob" {
			t.Fatalf("reconstructed records must omit message_blob records")
		}
		if r["type"] != "llm_request" {
			continue
		}
		if _, hasRefs := r["message_refs"]; hasRefs {
			t.Fatalf("reconstructed llm_request must not retain message_refs")
		}
		msgs, ok := r["messages"].([]any)
		if !ok || len(msgs) != len(wantSequences[gotIdx]) {
			t.Fatalf("req %d messages len = %v, want %d", gotIdx, r["messages"], len(wantSequences[gotIdx]))
		}
		for i, m := range wantSequences[gotIdx] {
			gotMsg, ok := msgs[i].(map[string]any)
			if !ok {
				t.Fatalf("req %d msg %d is not an object: %v", gotIdx, i, msgs[i])
			}
			if gotMsg["role"] != m.Role || gotMsg["content"] != m.Content {
				t.Fatalf("req %d msg %d mismatch: got role=%v content=%v, want role=%s content=%v",
					gotIdx, i, gotMsg["role"], gotMsg["content"], m.Role, m.Content)
			}
		}
		gotIdx++
	}
	if gotIdx != len(wantSequences) {
		t.Fatalf("reconstructed llm_request count = %d, want %d", gotIdx, len(wantSequences))
	}
}

func TestMessagePool_GroupingAndAnalysisTraceStayInline(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()

	// GroupingTask in regular session stays inline for viewer compatibility.
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	fs := sh.GetOrCreateFileSession("")
	fs.AppendTaskRecord(GroupingTask, []llm.Message{
		llm.NewTextMessage("system", "group"),
		llm.NewTextMessage("user", "1. a.go"),
	})
	if err := sh.Finalize(); err != nil {
		t.Fatalf("finalize session: %v", err)
	}
	for _, r := range readJSONLRecords(t, sessionJSONLPath(t, repoDir, sh.SessionID)) {
		if r["type"] == "message_blob" {
			t.Fatalf("GroupingTask must not emit message_blob records")
		}
		if r["type"] == "llm_request" {
			if _, ok := r["messages"].([]any); !ok {
				t.Fatalf("GroupingTask llm_request must keep inline messages: %+v", r)
			}
			if _, hasRefs := r["message_refs"]; hasRefs {
				t.Fatalf("GroupingTask llm_request must not emit message_refs")
			}
		}
	}

	// Behavior analysis trace stays inline.
	tracePath := filepath.Join(t.TempDir(), "trace.jsonl")
	th := NewAnalysisTrace("rep-1", filepath.Dir(tracePath), repoDir, "test-model", SessionOptions{ReviewMode: "behavior"})
	tfs := th.GetOrCreateFileSession("analysis")
	tfs.AppendTaskRecord(MainTask, []llm.Message{
		llm.NewTextMessage("system", "analyze"),
		llm.NewTextMessage("user", "diff"),
	})
	if err := th.Finalize(); err != nil {
		t.Fatalf("finalize trace: %v", err)
	}
	for _, r := range readJSONLRecords(t, tracePath) {
		if r["type"] == "message_blob" {
			t.Fatalf("analysis trace must not emit message_blob records")
		}
		if r["type"] == "llm_request" {
			if _, ok := r["messages"].([]any); !ok {
				t.Fatalf("analysis trace llm_request must keep inline messages: %+v", r)
			}
			if _, hasRefs := r["message_refs"]; hasRefs {
				t.Fatalf("analysis trace llm_request must not emit message_refs")
			}
		}
	}
}

func TestMessagePool_GrowingConversationScalesLinearly(t *testing.T) {
	run := func(turns int) int64 {
		setTestHome(t, t.TempDir())
		repoDir := t.TempDir()
		sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
		fs := sh.GetOrCreateFileSession("big.go")
		msgs := []llm.Message{llm.NewTextMessage("system", strings.Repeat("s", 1024))}
		for i := range turns {
			msgs = append(msgs, llm.NewTextMessage("user", strings.Repeat("m", 1024)+string(rune('a'+(i%26)))+strings.Repeat("x", i%7)))
			fs.AppendTaskRecord(MainTask, msgs)
		}
		if err := sh.Finalize(); err != nil {
			t.Fatalf("finalize: %v", err)
		}
		info, err := os.Stat(sessionJSONLPath(t, repoDir, sh.SessionID))
		if err != nil {
			t.Fatalf("stat: %v", err)
		}
		return info.Size()
	}

	size40 := run(40)
	size80 := run(80)
	// Quadratic growth would be ~4x; pooled growth stays under 2.5x.
	if float64(size80) > float64(size40)*2.5 {
		t.Fatalf("session growth appears super-linear: 40 turns=%d bytes, 80 turns=%d bytes", size40, size80)
	}
}

func TestMessagePool_ConcurrentWrites(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	sys := llm.NewTextMessage("system", "shared system prompt")

	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			fs := sh.GetOrCreateFileSession(filepath.Join("pkg", string(rune('a'+id))+".go"))
			msgs := []llm.Message{sys}
			for r := range 5 {
				msgs = append(msgs, llm.NewTextMessage("user", strings.Repeat(string(rune('A'+id)), r+1)))
				rec := fs.AppendTaskRecord(MainTask, msgs)
				rec.SetError(os.ErrDeadlineExceeded, time.Millisecond)
			}
		}(g)
	}
	wg.Wait()
	if err := sh.Finalize(); err != nil {
		t.Fatalf("finalize: %v", err)
	}

	expanded := readExpandedJSONLRecords(t, sessionJSONLPath(t, repoDir, sh.SessionID))
	reqs := 0
	for _, r := range expanded {
		if r["type"] == "llm_request" {
			reqs++
			msgs, ok := r["messages"].([]any)
			if !ok || len(msgs) < 2 {
				t.Fatalf("concurrent llm_request failed to reconstruct messages: %+v", r)
			}
		}
	}
	if reqs != 40 {
		t.Fatalf("reconstructed llm_request count = %d, want 40", reqs)
	}
}

type failAfterNWriter struct {
	buf      bytes.Buffer
	writes   int
	failFrom int
}

func (w *failAfterNWriter) Write(p []byte) (int, error) {
	w.writes++
	if w.writes >= w.failFrom {
		return 0, errors.New("injected write error")
	}
	return w.buf.Write(p)
}

func TestMessagePool_BlobWriteFailureDoesNotAdvanceOrEmitDanglingRefs(t *testing.T) {
	sink := &failAfterNWriter{failFrom: 2}
	jw := &jsonlWriter{
		sessionID: "sess-fail",
		writer:    bufio.NewWriterSize(sink, 1), // flush immediately per write
		lastUUID:  "prev-uuid",
		msgPool:   newMessagePool(),
	}
	msgs := copyMessagesForJSON([]llm.Message{
		llm.NewTextMessage("system", "prompt"),
		llm.NewTextMessage("user", "question"),
	})

	uuid := jw.WriteLLMRequest("a.go", MainTask, 1, msgs)
	if uuid != "" {
		t.Fatalf("expected empty uuid when blob write fails, got %q", uuid)
	}
	if jw.lastUUID != "prev-uuid" {
		t.Fatalf("lastUUID advanced on blob write failure: got %q, want %q", jw.lastUUID, "prev-uuid")
	}
	if jw.msgPool.nextID != 1 {
		t.Fatalf("nextID = %d, want 1 after first blob succeeded and second failed", jw.msgPool.nextID)
	}
	if len(jw.msgPool.ids) != 1 {
		t.Fatalf("pool ids len = %d, want 1 after second blob write failed", len(jw.msgPool.ids))
	}
	if strings.Contains(sink.buf.String(), "message_refs") {
		t.Fatalf("must not emit dangling message_refs on write failure: %s", sink.buf.String())
	}
}

func TestMessagePool_MarshalFailureLeavesPoolUntouched(t *testing.T) {
	var buf bytes.Buffer
	jw := &jsonlWriter{
		sessionID: "sess-marshal-fail",
		writer:    bufio.NewWriter(&buf),
		lastUUID:  "prev-uuid",
		msgPool:   newMessagePool(),
	}
	badMsgs := []requestMessage{
		{Role: "user", Content: "ok"},
		{Role: "user", Content: make(chan int)}, // json.Marshal fails on chan
	}

	if uuid := jw.WriteLLMRequest("a.go", MainTask, 1, badMsgs); uuid != "" {
		t.Fatalf("expected empty uuid when message cannot be marshaled, got %q", uuid)
	}
	if jw.lastUUID != "prev-uuid" {
		t.Fatalf("lastUUID advanced on marshal failure: got %q, want %q", jw.lastUUID, "prev-uuid")
	}
	if buf.Len() != 0 {
		t.Fatalf("expected 0 bytes written when message cannot be marshaled, got %d bytes:\n%s", buf.Len(), buf.String())
	}
	if jw.msgPool.nextID != 0 || len(jw.msgPool.ids) != 0 {
		t.Fatalf("pool state advanced on marshal failure: nextID=%d ids=%d", jw.msgPool.nextID, len(jw.msgPool.ids))
	}

	// Subsequent valid request on the same writer must allocate from id 0 and
	// preserve a continuous parentUuid chain from prev-uuid.
	goodMsgs := copyMessagesForJSON([]llm.Message{llm.NewTextMessage("user", "recovered")})
	gotUUID := jw.WriteLLMRequest("a.go", MainTask, 2, goodMsgs)
	if gotUUID == "" {
		t.Fatal("expected non-empty uuid for valid request after marshal failure")
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 JSONL lines (message_blob + llm_request), got %d:\n%s", len(lines), buf.String())
	}
	var blobRec, reqRec map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &blobRec); err != nil {
		t.Fatalf("unmarshal blob record: %v\nline: %s", err, lines[0])
	}
	if err := json.Unmarshal([]byte(lines[1]), &reqRec); err != nil {
		t.Fatalf("unmarshal request record: %v\nline: %s", err, lines[1])
	}
	if blobRec["type"] != "message_blob" || blobRec["id"] != float64(0) {
		t.Fatalf("unexpected blob record: %+v", blobRec)
	}
	blobMsg, ok := blobRec["message"].(map[string]any)
	if !ok || blobMsg["role"] != "user" || blobMsg["content"] != "recovered" {
		t.Fatalf("unexpected blob message payload: %+v", blobRec["message"])
	}
	if reqRec["type"] != "llm_request" || reqRec["uuid"] != gotUUID || reqRec["parentUuid"] != "prev-uuid" {
		t.Fatalf("unexpected llm_request envelope: %+v", reqRec)
	}
	refs, ok := reqRec["message_refs"].([]any)
	if !ok || len(refs) != 1 || refs[0] != float64(0) {
		t.Fatalf("unexpected message_refs: %+v", reqRec["message_refs"])
	}
	if _, hasInline := reqRec["messages"]; hasInline {
		t.Fatalf("pooled llm_request must not contain inline messages: %+v", reqRec)
	}
}

func TestMessagePool_FlushFailureDoesNotAdvanceUUIDOrSucceedOnRetry(t *testing.T) {
	sink := &failAfterNWriter{failFrom: 2}
	jw := &jsonlWriter{
		sessionID: "sess-flush-fail",
		repoDir:   "/repo",
		gitBranch: "main",
		model:     "test-model",
		writer:    bufio.NewWriter(sink), // default 4 KiB buffer: small blob + request only hit sink on Flush
		msgPool:   newMessagePool(),
	}

	startUUID := jw.WriteSessionStart(time.Now())
	if startUUID == "" || jw.lastUUID != startUUID {
		t.Fatalf("WriteSessionStart failed: uuid=%q lastUUID=%q", startUUID, jw.lastUUID)
	}

	smallMsgs := copyMessagesForJSON([]llm.Message{llm.NewTextMessage("user", "small retryable prompt")})
	if u1 := jw.WriteLLMRequest("a.go", MainTask, 1, smallMsgs); u1 != "" {
		t.Fatalf("expected empty uuid when Flush fails, got %q", u1)
	}
	if jw.lastUUID != startUUID {
		t.Fatalf("lastUUID advanced on Flush failure: got %q, want %q", jw.lastUUID, startUUID)
	}

	// Exact-same retry hits the already-cached message digest (pending is empty),
	// so it must still fail via bufio.Writer's sticky error rather than returning a UUID.
	if u2 := jw.WriteLLMRequest("a.go", MainTask, 2, smallMsgs); u2 != "" {
		t.Fatalf("expected empty uuid on retry after Flush failure, got %q", u2)
	}
	if jw.lastUUID != startUUID {
		t.Fatalf("lastUUID advanced on retry after Flush failure: got %q, want %q", jw.lastUUID, startUUID)
	}
	if sink.writes != 2 {
		t.Fatalf("sink.writes = %d, want 2 (retry must fail on bufio.Writer sticky error)", sink.writes)
	}
	if strings.Contains(sink.buf.String(), "llm_request") || strings.Contains(sink.buf.String(), "message_refs") {
		t.Fatalf("failed Flush/retry must not leak llm_request onto sink:\n%s", sink.buf.String())
	}

	if err := jw.WriteSessionEnd(time.Second, []string{"a.go"}, 0, nil, nil); err == nil {
		t.Fatal("expected WriteSessionEnd to report sticky flush/write error")
	}
}

func TestMessagePool_RequestsVisibleBeforeFinalize(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	fs := sh.GetOrCreateFileSession("retry.go")

	sysContent := strings.Repeat("S", 8*1024)
	msgs := []llm.Message{llm.NewTextMessage("system", sysContent)}

	const totalRequests = 20
	for i := range totalRequests {
		rec := fs.AppendTaskRecord(MainTask, msgs)
		if i < totalRequests-1 {
			rec.SetError(os.ErrDeadlineExceeded, time.Millisecond)
		}
	}

	// Inspect the JSONL file before Finalize() to verify compact requests and
	// preceding retries are not stranded in bufio.Writer's 4 KiB buffer.
	path := sessionJSONLPath(t, repoDir, sh.SessionID)
	rawBefore := readJSONLRecords(t, path)
	blobsBefore, reqsBefore, errsBefore := 0, 0, 0
	for _, r := range rawBefore {
		switch r["type"] {
		case "message_blob":
			blobsBefore++
		case "llm_request":
			reqsBefore++
		case "llm_error":
			errsBefore++
		}
	}
	if blobsBefore != 1 || reqsBefore != totalRequests || errsBefore != totalRequests-1 {
		t.Fatalf("before Finalize(): blobs=%d reqs=%d errs=%d, want 1/%d/%d",
			blobsBefore, reqsBefore, errsBefore, totalRequests, totalRequests-1)
	}

	expandedBefore := readExpandedJSONLRecords(t, path)
	expandedReqs := 0
	for _, r := range expandedBefore {
		if r["type"] != "llm_request" {
			continue
		}
		expandedReqs++
		gotMsgs, ok := r["messages"].([]any)
		if !ok || len(gotMsgs) != 1 {
			t.Fatalf("req %d messages = %v, want 1 message", expandedReqs, r["messages"])
		}
		if gotMsgs[0].(map[string]any)["content"] != sysContent {
			t.Fatalf("req %d reconstructed system content mismatch", expandedReqs)
		}
	}
	if expandedReqs != totalRequests {
		t.Fatalf("reconstructed llm_request count before Finalize() = %d, want %d", expandedReqs, totalRequests)
	}

	if err := sh.Finalize(); err != nil {
		t.Fatalf("finalize: %v", err)
	}
}

func TestMessagePool_BlobPreservesRequestMessageFieldOrder(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	fs := sh.GetOrCreateFileSession("order.go")
	fs.AppendTaskRecord(MainTask, []llm.Message{
		llm.NewToolCallMessage("hi", []llm.ToolCall{{
			ID:           "call_1",
			Type:         "function",
			Function:     llm.FunctionCall{Name: "file_read", Arguments: "{}"},
			ExtraContent: json.RawMessage(`{"k":"v"}`),
		}}, llm.NativeTurn{}, ""),
	})
	if err := sh.Finalize(); err != nil {
		t.Fatalf("finalize: %v", err)
	}

	raw, err := os.ReadFile(sessionJSONLPath(t, repoDir, sh.SessionID))
	if err != nil {
		t.Fatalf("read session: %v", err)
	}
	want := `{"role":"assistant","content":"hi","tool_calls":[{"id":"call_1","type":"function","function":{"name":"file_read","arguments":"{}"},"extra_content":{"k":"v"}}]}`
	if !bytes.Contains(raw, []byte(want)) {
		t.Fatalf("blob did not preserve exact requestMessage JSON format:\nwant substring: %s\ngot:\n%s", want, raw)
	}
}
