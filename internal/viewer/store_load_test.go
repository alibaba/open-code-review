// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package viewer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/session"
)

type dataErrorReader struct {
	data []byte
	err  error
}

func (r *dataErrorReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, r.err
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	if len(r.data) == 0 {
		return n, r.err
	}
	return n, nil
}

func TestReadJSONLLinesDiscardsPartialDataOnNonEOFError(t *testing.T) {
	errRead := errors.New("read failed")
	r := &dataErrorReader{data: []byte("complete\npartial"), err: errRead}
	var visited []string

	err := readJSONLLines(r, func(line []byte) error {
		visited = append(visited, string(line))
		return nil
	})
	if !errors.Is(err, errRead) {
		t.Fatalf("readJSONLLines error = %v, want %v", err, errRead)
	}
	if len(visited) != 1 || visited[0] != "complete\n" {
		t.Fatalf("visited records = %q, want only the complete line", visited)
	}
}

func TestSessionsRoot(t *testing.T) {
	root, err := SessionsRoot()
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	expected := filepath.Join(home, ".opencodereview", "sessions")
	if root != expected {
		t.Errorf("SessionsRoot() = %q, want %q", root, expected)
	}
}

func TestReadSessionDiscardsResultsOnReadError(t *testing.T) {
	for _, tail := range []string{"", `{"type":"review_item_done"`} {
		r := &dataErrorReader{
			data: []byte(fixtureStart + "\n" + fixtureComment + "\n" + tail),
			err:  io.ErrUnexpectedEOF,
		}
		vs, err := readSession(r, "sess1")
		if vs != nil || !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("tail %q: got session = %v, err = %v, want nil and io.ErrUnexpectedEOF", tail, vs != nil, err)
		}
	}
}

func TestLoadSessionPropagatesReadError(t *testing.T) {
	root := t.TempDir()
	// A directory opens successfully but fails when the session reader tries to read it.
	if err := os.MkdirAll(filepath.Join(root, "repo", "bad.jsonl"), 0700); err != nil {
		t.Fatal(err)
	}
	vs, err := LoadSession(root, "repo", "bad")
	var pathErr *os.PathError
	if vs != nil || !errors.As(err, &pathErr) || pathErr.Op != "read" {
		t.Fatalf("got session = %v, err = %v, want nil and a file read error", vs != nil, err)
	}
}

func TestReadSessionStopsAtConflictingID(t *testing.T) {
	r := &dataErrorReader{
		data: []byte(`{"type":"session_start","sessionId":"other"}` + "\n"),
		err:  errors.New("read past conflicting ID"),
	}
	if vs, err := readSession(r, "sess1"); !errors.Is(err, session.ErrSessionNotFound) || vs != nil {
		t.Fatalf("got session = %v, err = %v, want no session and ErrSessionNotFound", vs != nil, err)
	}
}

func TestLoadSessionRejectsConflictingID(t *testing.T) {
	root := sessionFixture(t, fixtureStart, fixtureComment, `{"type":"session_end","sessionId":"other"}`)
	if vs, err := LoadSession(root, "repo", "sess1"); !errors.Is(err, session.ErrSessionNotFound) || vs != nil {
		t.Errorf("LoadSession returned a session = %v, err = %v, want nil and ErrSessionNotFound", vs != nil, err)
	}
	if err := ExportSession(io.Discard, filepath.Join(root, "repo"), "/home/dev/proj", "sess1"); !errors.Is(err, session.ErrSessionNotFound) {
		t.Errorf("ExportSession error = %v, want ErrSessionNotFound", err)
	}
}

func TestLoadSession_FullParse(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	writeJSONL(t, filepath.Join(repoDir, "sess1.jsonl"),
		`{"type":"session_start","timestamp":"2025-06-10T08:00:00Z","cwd":"/home/dev/proj","gitBranch":"feat","model":"claude-3","reviewMode":"commit","diffFrom":"aaa","diffTo":"bbb","diffCommit":"ccc"}`,
		`{"type":"llm_request","filePath":"main.go","taskType":"main_task","request_no":1,"messages":[{"role":"user","content":"review this"}]}`,
		`{"type":"llm_response","filePath":"main.go","taskType":"main_task","content":"Code looks good","reasoning_content":"checked for auth issues first","duration_ms":1500,"model":"claude-3","usage":{"prompt_tokens":100,"completion_tokens":50,"cache_read_tokens":10,"cache_write_tokens":5},"tool_calls":[{"name":"search","arguments":"query"}]}`,
		`{"type":"tool_call","filePath":"main.go","taskType":"main_task","result":"found 3 results","ok":true,"duration_ms":20}`,
		`{"type":"llm_request","filePath":"util.go","taskType":"plan_task","request_no":1,"messages":[]}`,
		`{"type":"llm_response","filePath":"util.go","taskType":"plan_task","content":"planning","duration_ms":800,"model":"claude-3","usage":{"prompt_tokens":200,"completion_tokens":80,"cache_read_tokens":0,"cache_write_tokens":0}}`,
		`{"type":"session_end","duration_seconds":120.5,"files_reviewed":["main.go","util.go"],"llm_failures":1}`,
	)

	vs, err := LoadSession(root, "repo", "sess1")
	if err != nil {
		t.Fatal(err)
	}

	if vs.Summary.SessionID != "sess1" {
		t.Errorf("SessionID = %q", vs.Summary.SessionID)
	}
	if vs.Summary.CWD != "/home/dev/proj" {
		t.Errorf("CWD = %q", vs.Summary.CWD)
	}
	if vs.Summary.GitBranch != "feat" {
		t.Errorf("GitBranch = %q", vs.Summary.GitBranch)
	}
	if vs.Summary.Model != "claude-3" {
		t.Errorf("Model = %q", vs.Summary.Model)
	}
	if vs.Summary.ReviewMode != "commit" {
		t.Errorf("ReviewMode = %q", vs.Summary.ReviewMode)
	}
	if vs.Summary.DiffFrom != "aaa" {
		t.Errorf("DiffFrom = %q", vs.Summary.DiffFrom)
	}
	if vs.Summary.DiffTo != "bbb" {
		t.Errorf("DiffTo = %q", vs.Summary.DiffTo)
	}
	if vs.Summary.DiffCommit != "ccc" {
		t.Errorf("DiffCommit = %q", vs.Summary.DiffCommit)
	}
	if vs.Summary.DurationSec != 120.5 {
		t.Errorf("DurationSec = %f", vs.Summary.DurationSec)
	}
	if vs.Summary.FileCount != 2 {
		t.Errorf("FileCount = %d", vs.Summary.FileCount)
	}
	if vs.Summary.LLMFailures != 1 {
		t.Errorf("LLMFailures = %d", vs.Summary.LLMFailures)
	}

	if len(vs.Files) != 2 {
		t.Fatalf("Files count = %d, want 2", len(vs.Files))
	}
	if vs.Files[0].FilePath != "main.go" {
		t.Errorf("Files[0] = %q, want main.go", vs.Files[0].FilePath)
	}
	if vs.Files[1].FilePath != "util.go" {
		t.Errorf("Files[1] = %q, want util.go", vs.Files[1].FilePath)
	}

	mainCards := vs.Files[0].Tasks[MainTask]
	if len(mainCards) != 1 {
		t.Fatalf("main.go main_task cards = %d", len(mainCards))
	}
	card := mainCards[0]
	if card.RequestNo != 1 {
		t.Errorf("RequestNo = %d", card.RequestNo)
	}
	if card.ResponseContent != "Code looks good" {
		t.Errorf("ResponseContent = %q", card.ResponseContent)
	}
	if card.ReasoningContent != "checked for auth issues first" {
		t.Errorf("ReasoningContent = %q", card.ReasoningContent)
	}
	if card.DurationMs != 1500 {
		t.Errorf("DurationMs = %d", card.DurationMs)
	}
	if card.Model != "claude-3" {
		t.Errorf("Model = %q", card.Model)
	}
	if card.PromptTokens != 100 {
		t.Errorf("PromptTokens = %d", card.PromptTokens)
	}
	if card.CompletionTokens != 50 {
		t.Errorf("CompletionTokens = %d", card.CompletionTokens)
	}
	if card.CacheReadTokens != 10 {
		t.Errorf("CacheReadTokens = %d", card.CacheReadTokens)
	}
	if card.CacheWriteTokens != 5 {
		t.Errorf("CacheWriteTokens = %d", card.CacheWriteTokens)
	}

	if len(card.ToolCalls) != 1 {
		t.Fatalf("ToolCalls = %d", len(card.ToolCalls))
	}
	tc := card.ToolCalls[0]
	if tc.Name != "search" {
		t.Errorf("ToolCall.Name = %q", tc.Name)
	}
	if !tc.Ok {
		t.Error("ToolCall.Ok = false, want true")
	}
	if tc.Result != "found 3 results" {
		t.Errorf("ToolCall.Result = %q", tc.Result)
	}
	if tc.DurationMs != 20 {
		t.Errorf("ToolCall.DurationMs = %d", tc.DurationMs)
	}

	if vs.TokenUsage.TotalPromptTokens != 300 {
		t.Errorf("TotalPromptTokens = %d, want 300", vs.TokenUsage.TotalPromptTokens)
	}
	if vs.TokenUsage.TotalCompletionTokens != 130 {
		t.Errorf("TotalCompletionTokens = %d, want 130", vs.TokenUsage.TotalCompletionTokens)
	}
	if vs.TokenUsage.TotalCacheReadTokens != 10 {
		t.Errorf("TotalCacheReadTokens = %d", vs.TokenUsage.TotalCacheReadTokens)
	}
	if vs.TokenUsage.TotalCacheWriteTokens != 5 {
		t.Errorf("TotalCacheWriteTokens = %d", vs.TokenUsage.TotalCacheWriteTokens)
	}
	if vs.TokenUsage.RequestCount != 2 {
		t.Errorf("RequestCount = %d, want 2", vs.TokenUsage.RequestCount)
	}

	if len(vs.TokenUsage.FileTokenBreakdown) != 2 {
		t.Fatalf("FileTokenBreakdown count = %d", len(vs.TokenUsage.FileTokenBreakdown))
	}
	// Sorted by total tokens (descending), util.go (200+80=280) > main.go (100+50=150)
	if vs.TokenUsage.FileTokenBreakdown[0].FilePath != "util.go" {
		t.Errorf("top token file = %q, want util.go", vs.TokenUsage.FileTokenBreakdown[0].FilePath)
	}
}

func TestLoadSession_TaskDoneStates(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	writeJSONL(t, filepath.Join(repoDir, "terminal-states.jsonl"),
		`{"type":"llm_request","filePath":"main.go","taskType":"main_task","request_no":1,"messages":[]}`,
		`{"type":"llm_response","filePath":"main.go","taskType":"main_task","tool_calls":[{"name":"task_done","arguments":"{}"}]}`,
		`{"type":"llm_request","filePath":"main.go","taskType":"main_task","request_no":2,"messages":[]}`,
		`{"type":"llm_response","filePath":"main.go","taskType":"main_task","tool_calls":[{"name":"task_done","arguments":"{\"state\":\"DONE\"}"}]}`,
		`{"type":"llm_request","filePath":"main.go","taskType":"main_task","request_no":3,"messages":[]}`,
		`{"type":"llm_response","filePath":"main.go","taskType":"main_task","tool_calls":[{"name":"task_done","arguments":"{\"state\":\"FAILED\"}"}]}`,
		`{"type":"llm_request","filePath":"main.go","taskType":"main_task","request_no":4,"messages":[]}`,
		`{"type":"llm_response","filePath":"main.go","taskType":"main_task","tool_calls":[{"name":"task_done","arguments":"{\"state\":\"\"}"}]}`,
		`{"type":"llm_request","filePath":"main.go","taskType":"main_task","request_no":5,"messages":[]}`,
		`{"type":"llm_response","filePath":"main.go","taskType":"main_task","tool_calls":[{"name":"task_done","arguments":"{\"state\":\"\"}"},{"name":"file_read","arguments":"{\"path\":\"main.go\"}"}]}`,
		`{"type":"tool_call","filePath":"main.go","taskType":"main_task","tool_name":"file_read","result":"package main","ok":true,"duration_ms":20}`,
	)

	vs, err := LoadSession(root, "repo", "terminal-states")
	if err != nil {
		t.Fatal(err)
	}
	if len(vs.Files) != 1 {
		t.Fatalf("files = %d, want 1", len(vs.Files))
	}
	cards := vs.Files[0].Tasks[MainTask]
	if len(cards) != 5 {
		t.Fatalf("main_task cards = %d, want 5", len(cards))
	}
	wantOK := []bool{true, true, false, false}
	for i, want := range wantOK {
		if len(cards[i].ToolCalls) != 1 {
			t.Fatalf("card %d tool calls = %d, want 1", i, len(cards[i].ToolCalls))
		}
		if got := cards[i].ToolCalls[0].Ok; got != want {
			t.Errorf("card %d task_done Ok = %v, want %v", i, got, want)
		}
	}
	if len(cards[4].ToolCalls) != 2 {
		t.Fatalf("card 4 tool calls = %d, want 2", len(cards[4].ToolCalls))
	}
	if cards[4].ToolCalls[0].Ok || cards[4].ToolCalls[0].Result != "" {
		t.Errorf("invalid task_done received another tool's result: %+v", cards[4].ToolCalls[0])
	}
	if !cards[4].ToolCalls[1].Ok || cards[4].ToolCalls[1].Result != "package main" {
		t.Errorf("file_read result was not matched by name: %+v", cards[4].ToolCalls[1])
	}
}

func TestLoadSession_MissingFile(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	_, err := LoadSession(root, "repo", "nonexistent")
	if err == nil {
		t.Error("expected error for missing session file")
	}
}

func TestLoadSessionReadsV1Manifest(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}
	writeJSONL(t, filepath.Join(repoDir, "manifest.jsonl"),
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`,
		`{"type":"session_end","duration_seconds":1,"files_reviewed":["__grouping__","a.go,b.go","a.go"],"run_manifest":{"schema_version":"ocr.run-manifest/v1","run_id":"run-1","operation":"review","terminal_state":"complete","repository":{},"input":{"mode":"workspace"},"execution":{},"coverage":{"selected":[{"item_id":"a","path":"a.go"},{"item_id":"b","path":"b.go"}],"completed":[{"item_id":"a","path":"a.go"}],"reused":[{"item_id":"b","path":"b.go"}],"failed":[],"waived":[]},"elapsed_ms":1000}}`)

	vs, err := LoadSession(root, "repo", "manifest")
	if err != nil {
		t.Fatal(err)
	}
	if vs.Summary.RunManifest == nil || vs.Summary.TerminalState != "complete" || vs.Summary.FileCount != 2 {
		t.Fatalf("summary = %+v", vs.Summary)
	}
	if vs.Summary.CompletedCount != 1 || vs.Summary.ReusedCount != 1 || vs.Summary.FailedCount != 0 || vs.Summary.WaivedCount != 0 {
		t.Fatalf("coverage counts = %+v", vs.Summary)
	}
	if got := vs.Summary.FilesReviewed; len(got) != 2 || got[0] != "a.go" || got[1] != "b.go" {
		t.Fatalf("files reviewed = %v, want [a.go b.go]", got)
	}
}

func TestViewerReadsSessionEndLargerThanScannerLimit(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}
	const itemCount = 35000
	items := make([]session.CoverageItem, 0, itemCount)
	for i := range itemCount {
		id := fmt.Sprintf("%064x", i)
		items = append(items, session.CoverageItem{
			ItemID:      id,
			Path:        fmt.Sprintf("pkg/file-%05d.go", i),
			Fingerprint: id,
		})
	}
	manifest := session.RunManifest{
		SchemaVersion: session.ManifestSchemaVersion,
		RunID:         "large",
		Operation:     session.OperationReview,
		TerminalState: session.StateComplete,
		Input:         session.ManifestInput{Mode: session.InputModeWorkspace},
		Coverage: session.Coverage{
			Selected:  items,
			Completed: items,
			Reused:    []session.CoverageItem{},
			Failed:    []session.CoverageItem{},
			Waived:    []session.CoverageItem{},
		},
		ElapsedMS: 1000,
	}
	sessionEndData, err := json.Marshal(map[string]any{
		"type":             "session_end",
		"duration_seconds": 1,
		"run_manifest":     manifest,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(sessionEndData) <= 10*1024*1024 {
		t.Fatalf("session_end size = %d, want more than former 10 MiB limit", len(sessionEndData))
	}
	path := filepath.Join(repoDir, "large.jsonl")
	writeJSONL(t, path,
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`,
		string(sessionEndData),
	)

	summary, err := peekSession(path)
	if err != nil {
		t.Fatalf("peek large session: %v", err)
	}
	if summary.RunManifest == nil || summary.TerminalState != "complete" || summary.FileCount != itemCount {
		t.Fatalf("peek summary = %+v", summary)
	}

	vs, err := LoadSession(root, "repo", "large")
	if err != nil {
		t.Fatalf("load large session: %v", err)
	}
	if vs.Summary.RunManifest == nil || vs.Summary.TerminalState != "complete" || vs.Summary.FileCount != itemCount {
		t.Fatalf("loaded summary = %+v", vs.Summary)
	}
}

func TestLoadSession_MalformedLines(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	writeJSONL(t, filepath.Join(repoDir, "bad.jsonl"),
		`not json at all`,
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`,
		`{broken json`,
		`{"type":"session_end","duration_seconds":10,"files_reviewed":[],"llm_failures":0}`,
	)

	vs, err := LoadSession(root, "repo", "bad")
	if err != nil {
		t.Fatal(err)
	}
	if vs.Summary.CWD != "/x" {
		t.Errorf("CWD = %q, want /x (should skip malformed lines)", vs.Summary.CWD)
	}
}

func TestLoadSessionOverlappingRequests(t *testing.T) {
	for _, order := range []string{"forward", "reverse"} {
		t.Run(order, func(t *testing.T) {
			t.Setenv("OCR_HOME", t.TempDir())
			repo := t.TempDir()
			sh := session.New(repo, "main", "test", session.SessionOptions{})
			fs := sh.GetOrCreateFileSession("a.go")
			first := fs.AppendTaskRecord(session.ReLocationTask, nil)
			second := fs.AppendTaskRecord(session.ReLocationTask, nil)
			respond := func(rec *session.TaskRecord, content string) {
				rec.SetResponse(&llm.ChatResponse{
					Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &content}}},
					Usage:   &llm.UsageInfo{PromptTokens: int64(rec.RequestNo)},
				}, time.Second)
			}
			if order == "forward" {
				respond(first, "one")
				respond(second, "two")
			} else {
				respond(second, "two")
				respond(first, "one")
			}
			if err := sh.Finalize(); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Dir(sessionFilePath(t, repo, sh.SessionID))
			vs, err := LoadSession(filepath.Dir(dir), filepath.Base(dir), sh.SessionID)
			if err != nil {
				t.Fatal(err)
			}
			cards := vs.Files[0].Tasks[ReLocationTask]
			for i, want := range []string{"one", "two"} {
				if cards[i].ResponseContent != want || cards[i].PromptTokens != i+1 {
					t.Errorf("request %d: got %+v, want %q and %d tokens", i+1, cards[i], want, i+1)
				}
			}
		})
	}
}

func TestReadSessionNumberedErrorsAndEmptyResponses(t *testing.T) {
	log := strings.Join([]string{
		`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":3}`,
		`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":4}`,
		`{"type":"llm_error","filePath":"a.go","taskType":"main_task","request_no":8,"error":"unknown"}`,
		`{"type":"llm_error","filePath":"a.go","taskType":"main_task","request_no":3,"error":"failed","duration_ms":12}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"main_task","request_no":4,"content":"","model":"test","duration_ms":19,"tool_calls":[{"name":"read"}]}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"main_task","request_no":4,"content":"duplicate","tool_calls":[{"name":"read"}]}`,
	}, "\n")
	vs, err := readSession(strings.NewReader(log), "test")
	if err != nil {
		t.Fatal(err)
	}
	cards := vs.Files[0].Tasks[MainTask]
	if first := cards[0]; first.Error != "failed" || first.DurationMs != 12 || len(first.ToolCalls) != 0 {
		t.Errorf("failed request: %+v", first)
	}
	if second := cards[1]; second.Error != "" || second.Model != "test" || second.DurationMs != 19 || second.ResponseContent != "" || len(second.ToolCalls) != 1 {
		t.Errorf("empty response: %+v", second)
	}
}

func TestReadSessionMalformedErrorDoesNotClaimRequest(t *testing.T) {
	for _, field := range []string{"", `,"error":null`, `,"error":42`, `,"error":""`, `,"error":" "`} {
		log := strings.Join([]string{
			`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":1}`,
			`{"type":"llm_error","filePath":"a.go","taskType":"main_task","error":"original"}`,
			`{"type":"llm_error","filePath":"a.go","taskType":"main_task","request_no":1` + field + "}",
			`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":2}`,
			`{"type":"llm_error","filePath":"a.go","taskType":"main_task","request_no":2` + field + "}",
			`{"type":"llm_response","filePath":"a.go","taskType":"main_task","request_no":2,"content":"valid"}`,
		}, "\n")
		vs, err := readSession(strings.NewReader(log), "test")
		if err != nil {
			t.Fatal(err)
		}
		cards := vs.Files[0].Tasks[MainTask]
		if cards[0].Error != "original" || cards[1].ResponseContent != "valid" {
			t.Errorf("field %q: error=%q, response=%q", field, cards[0].Error, cards[1].ResponseContent)
		}
	}
}

func TestReadSessionNumberedResultTakesPriority(t *testing.T) {
	for _, tc := range []struct{ result, content, err string }{
		{`{"type":"llm_error","filePath":"a.go","taskType":"main_task","request_no":2,"error":"failed"}`, "", "failed"},
		{`{"type":"llm_response","filePath":"a.go","taskType":"main_task","request_no":2,"content":"second"}`, "second", ""},
	} {
		log := strings.Join([]string{
			`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":1}`,
			`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":2}`,
			`{"type":"llm_response","filePath":"a.go","taskType":"main_task","content":"first","usage":{"prompt_tokens":11},"tool_calls":[{"name":"read"}]}`,
			`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":3}`,
			tc.result,
		}, "\n")
		vs, err := readSession(strings.NewReader(log), "test")
		if err != nil {
			t.Fatal(err)
		}
		cards := vs.Files[0].Tasks[MainTask]
		if first := cards[0]; first.ResponseContent != "first" || first.PromptTokens != 11 || len(first.ToolCalls) != 1 {
			t.Errorf("legacy response: %+v", first)
		}
		second := cards[1]
		if second.Error != tc.err || second.ResponseContent != tc.content || second.PromptTokens != 0 || len(second.ToolCalls) != 0 {
			t.Errorf("numbered result: %+v", second)
		}
		if cards[2].ResponseContent != "" || vs.TokenUsage.TotalPromptTokens != 11 {
			t.Errorf("unexpected third response or usage: %+v, %+v", cards[2], vs.TokenUsage)
		}
	}
}

func TestReadSessionOverlappingLegacyResponses(t *testing.T) {
	log := strings.Join([]string{
		`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":1}`,
		`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":2}`,
		`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":3}`,
		`{"type":"llm_error","filePath":"a.go","taskType":"main_task","request_no":3,"error":"failed"}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"main_task","content":"","model":"test"}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"main_task","content":"late"}`,
	}, "\n")
	vs, err := readSession(strings.NewReader(log), "test")
	if err != nil {
		t.Fatal(err)
	}
	cards := vs.Files[0].Tasks[MainTask]
	if cards[0].ResponseContent != "late" || cards[1].Model != "test" || cards[2].Error != "failed" {
		t.Errorf("unexpected legacy matches: %+v, %+v, %+v", cards[0], cards[1], cards[2])
	}
}

func TestReadSessionLegacyResponseFallback(t *testing.T) {
	log := strings.Join([]string{
		`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":1}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"main_task","request_no":0,"content":"invalid"}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"main_task","content":"legacy"}`,
		`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":2}`,
		`{"type":"llm_error","filePath":"a.go","taskType":"main_task","request_no":0,"error":"invalid"}`,
		`{"type":"llm_error","filePath":"a.go","taskType":"main_task","request_no":2,"error":"failed"}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"main_task","content":"late"}`,
		`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":3}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"main_task","request_no":99,"content":"unmatched"}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"main_task","request_no":3,"content":"torn`,
	}, "\n")
	vs, err := readSession(strings.NewReader(log), "test")
	if err != nil {
		t.Fatal(err)
	}
	cards := vs.Files[0].Tasks[MainTask]
	if cards[0].ResponseContent != "legacy" {
		t.Errorf("legacy response: %+v", cards[0])
	}
	if cards[1].Error != "failed" || cards[1].ResponseContent != "" {
		t.Errorf("completed error: %+v", cards[1])
	}
	if !vs.Summary.Aborted || cards[2].ResponseContent != "" || cards[2].Error != "" {
		t.Errorf("interrupted request: %+v, aborted=%v", cards[2], vs.Summary.Aborted)
	}
}

func TestLoadSession_LLMError(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	writeJSONL(t, filepath.Join(repoDir, "errs.jsonl"),
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`,
		`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":1,"messages":[]}`,
		`{"type":"llm_error","filePath":"a.go","taskType":"main_task","error":"rate limit exceeded","duration_ms":500}`,
		`{"type":"session_end","duration_seconds":5,"files_reviewed":["a.go"],"llm_failures":1}`,
	)

	vs, err := LoadSession(root, "repo", "errs")
	if err != nil {
		t.Fatal(err)
	}

	cards := vs.Files[0].Tasks[MainTask]
	if len(cards) != 1 {
		t.Fatalf("cards count = %d", len(cards))
	}
	if cards[0].Error != "rate limit exceeded" {
		t.Errorf("Error = %q", cards[0].Error)
	}
	if cards[0].DurationMs != 500 {
		t.Errorf("DurationMs = %d", cards[0].DurationMs)
	}
}

func TestLoadSession_ToolCallWithOkFalse(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	writeJSONL(t, filepath.Join(repoDir, "tc.jsonl"),
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`,
		`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":1,"messages":[]}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"main_task","content":"result","duration_ms":100,"model":"m","usage":{"prompt_tokens":10,"completion_tokens":5},"tool_calls":[{"name":"search","arguments":"query"}]}`,
		`{"type":"tool_call","filePath":"a.go","taskType":"main_task","result":"error: not found","ok":false,"duration_ms":50}`,
		`{"type":"session_end","duration_seconds":1,"files_reviewed":["a.go"]}`,
	)

	vs, err := LoadSession(root, "repo", "tc")
	if err != nil {
		t.Fatal(err)
	}

	cards := vs.Files[0].Tasks[MainTask]
	if len(cards) != 1 {
		t.Fatalf("cards = %d", len(cards))
	}
	if len(cards[0].ToolCalls) != 1 {
		t.Fatalf("tool calls = %d", len(cards[0].ToolCalls))
	}
	tc := cards[0].ToolCalls[0]
	if tc.Ok {
		t.Error("expected Ok=false")
	}
	if tc.Result != "error: not found" {
		t.Errorf("Result = %q", tc.Result)
	}
	if tc.DurationMs != 50 {
		t.Errorf("DurationMs = %d", tc.DurationMs)
	}
}

func TestLoadSession_MultipleRequests(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	writeJSONL(t, filepath.Join(repoDir, "multi.jsonl"),
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`,
		`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":1,"messages":[]}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"main_task","content":"first pass","duration_ms":100,"model":"m","usage":{"prompt_tokens":50,"completion_tokens":20}}`,
		`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":2,"messages":[]}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"main_task","content":"second pass","duration_ms":200,"model":"m","usage":{"prompt_tokens":60,"completion_tokens":30}}`,
		`{"type":"session_end","duration_seconds":10,"files_reviewed":["a.go"]}`,
	)

	vs, err := LoadSession(root, "repo", "multi")
	if err != nil {
		t.Fatal(err)
	}

	cards := vs.Files[0].Tasks[MainTask]
	if len(cards) != 2 {
		t.Fatalf("cards = %d, want 2", len(cards))
	}
	if cards[0].ResponseContent != "first pass" {
		t.Errorf("cards[0] content = %q", cards[0].ResponseContent)
	}
	if cards[1].ResponseContent != "second pass" {
		t.Errorf("cards[1] content = %q", cards[1].ResponseContent)
	}
	if vs.TokenUsage.RequestCount != 2 {
		t.Errorf("RequestCount = %d", vs.TokenUsage.RequestCount)
	}
}

func TestLoadSession_EmptyFile(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}
	writeJSONL(t, filepath.Join(repoDir, "empty.jsonl"))

	vs, err := LoadSession(root, "repo", "empty")
	if err != nil {
		t.Fatal(err)
	}
	if len(vs.Files) != 0 {
		t.Errorf("Files = %d, want 0", len(vs.Files))
	}
}

func TestLoadSession_ResponseWithoutRequest(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	// llm_response for a file that has no prior request - should not panic
	writeJSONL(t, filepath.Join(repoDir, "orphan.jsonl"),
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`,
		`{"type":"llm_response","filePath":"unknown.go","taskType":"main_task","content":"orphan","duration_ms":100,"model":"m"}`,
		`{"type":"session_end","duration_seconds":1,"files_reviewed":[]}`,
	)

	vs, err := LoadSession(root, "repo", "orphan")
	if err != nil {
		t.Fatal(err)
	}
	// No file groups should be created for orphan responses (no request created the fileIndex entry)
	if len(vs.Files) != 0 {
		t.Errorf("Files = %d, want 0 (orphan response has no request)", len(vs.Files))
	}
}

func TestLoadSession_LLMErrorWithoutRequest(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	writeJSONL(t, filepath.Join(repoDir, "orphanerr.jsonl"),
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`,
		`{"type":"llm_error","filePath":"unknown.go","taskType":"main_task","error":"fail","duration_ms":10}`,
		`{"type":"session_end","duration_seconds":1,"files_reviewed":[]}`,
	)

	vs, err := LoadSession(root, "repo", "orphanerr")
	if err != nil {
		t.Fatal(err)
	}
	if len(vs.Files) != 0 {
		t.Errorf("Files = %d", len(vs.Files))
	}
}

func TestLoadSession_ToolCallWithoutRequest(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	writeJSONL(t, filepath.Join(repoDir, "orphantc.jsonl"),
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`,
		`{"type":"tool_call","filePath":"unknown.go","taskType":"main_task","result":"x","ok":true}`,
		`{"type":"session_end","duration_seconds":1,"files_reviewed":[]}`,
	)

	vs, err := LoadSession(root, "repo", "orphantc")
	if err != nil {
		t.Fatal(err)
	}
	if len(vs.Files) != 0 {
		t.Errorf("Files = %d", len(vs.Files))
	}
}

func TestDiscoverRepos_SkipsUnreadableSubdir(t *testing.T) {
	// Chmod(0000) is only the read-only bit on Windows, so ReadDir still succeeds
	// and the repo is discovered rather than skipped.
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions not enforced on Windows")
	}
	if os.Getuid() == 0 {
		t.Skip("permission checks are bypassed for root")
	}
	root := t.TempDir()
	badRepo := filepath.Join(root, "unreadable-repo")
	if err := os.MkdirAll(badRepo, 0755); err != nil {
		t.Fatal(err)
	}
	writeJSONL(t, filepath.Join(badRepo, "s.jsonl"), `{"type":"session_start"}`)
	if err := os.Chmod(badRepo, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(badRepo, 0755) })

	repos, err := DiscoverRepos(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 0 {
		t.Errorf("repos = %d, want 0 (unreadable dir skipped)", len(repos))
	}
}

func TestListSessions_SkipsUnreadableFiles(t *testing.T) {
	// Chmod(0000) is only the read-only bit on Windows, so the "bad" file is still
	// readable and gets counted as a second session.
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions not enforced on Windows")
	}
	if os.Getuid() == 0 {
		t.Skip("permission checks are bypassed for root")
	}
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	writeJSONL(t, filepath.Join(repoDir, "good.jsonl"),
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`)

	badPath := filepath.Join(repoDir, "bad.jsonl")
	if err := os.WriteFile(badPath, []byte(`{"type":"session_start"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(badPath, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(badPath, 0644) })

	sessions, err := ListSessions(root, "repo")
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Errorf("sessions = %d, want 1 (bad file skipped)", len(sessions))
	}
}

func TestLoadSession_MultipleTaskTypes(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	writeJSONL(t, filepath.Join(repoDir, "tasks.jsonl"),
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`,
		`{"type":"llm_request","filePath":"a.go","taskType":"plan_task","request_no":1,"messages":[]}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"plan_task","content":"planning","duration_ms":100,"model":"m","usage":{"prompt_tokens":10,"completion_tokens":5}}`,
		`{"type":"llm_request","filePath":"a.go","taskType":"main_task","request_no":1,"messages":[]}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"main_task","content":"reviewing","duration_ms":200,"model":"m","usage":{"prompt_tokens":20,"completion_tokens":10}}`,
		`{"type":"llm_request","filePath":"a.go","taskType":"memory_compression_task","request_no":1,"messages":[]}`,
		`{"type":"llm_response","filePath":"a.go","taskType":"memory_compression_task","content":"compressed","duration_ms":50,"model":"m","usage":{"prompt_tokens":5,"completion_tokens":3}}`,
		`{"type":"session_end","duration_seconds":5,"files_reviewed":["a.go"]}`,
	)

	vs, err := LoadSession(root, "repo", "tasks")
	if err != nil {
		t.Fatal(err)
	}

	if len(vs.Files) != 1 {
		t.Fatalf("Files = %d", len(vs.Files))
	}
	fg := vs.Files[0]
	if len(fg.Tasks) != 3 {
		t.Errorf("task types = %d, want 3", len(fg.Tasks))
	}
	if len(fg.Tasks[PlanTask]) != 1 {
		t.Errorf("plan_task cards = %d", len(fg.Tasks[PlanTask]))
	}
	if len(fg.Tasks[MainTask]) != 1 {
		t.Errorf("main_task cards = %d", len(fg.Tasks[MainTask]))
	}
	if len(fg.Tasks[MemoryCompressionTask]) != 1 {
		t.Errorf("memory_compression_task cards = %d", len(fg.Tasks[MemoryCompressionTask]))
	}
}

func TestLoadSession_ReviewComments(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	writeJSONL(t, filepath.Join(repoDir, "comments.jsonl"),
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`,
		`{"type":"review_item_done","filePath":"main.go","comments":[{"path":"override.go","content":"use a constant","suggestion_code":"const N = 3","existing_code":"3","start_line":10,"end_line":12,"category":"style","severity":"minor"}]}`,
		`{"type":"review_item_reused","filePath":"util.go","comments":[{"content":"reused finding"}]}`,
		`{"type":"session_end","duration_seconds":5,"files_reviewed":["main.go"]}`,
	)

	vs, err := LoadSession(root, "repo", "comments")
	if err != nil {
		t.Fatal(err)
	}

	if len(vs.Comments) != 2 {
		t.Fatalf("Comments = %d, want 2", len(vs.Comments))
	}
	if vs.Summary.CommentCount != 2 {
		t.Errorf("CommentCount = %d, want 2", vs.Summary.CommentCount)
	}

	c := vs.Comments[0]
	// path override replaces the record-level filePath.
	if c.FilePath != "override.go" {
		t.Errorf("FilePath = %q, want override.go", c.FilePath)
	}
	if c.Content != "use a constant" {
		t.Errorf("Content = %q", c.Content)
	}
	if c.SuggestionCode != "const N = 3" {
		t.Errorf("SuggestionCode = %q", c.SuggestionCode)
	}
	if c.ExistingCode != "3" {
		t.Errorf("ExistingCode = %q", c.ExistingCode)
	}
	if c.StartLine != 10 || c.EndLine != 12 {
		t.Errorf("lines = %d-%d, want 10-12", c.StartLine, c.EndLine)
	}
	if c.Category != "style" {
		t.Errorf("Category = %q", c.Category)
	}
	if c.Severity != "minor" {
		t.Errorf("Severity = %q", c.Severity)
	}

	// A reused comment with no path falls back to the record-level filePath.
	reused := vs.Comments[1]
	if reused.FilePath != "util.go" {
		t.Errorf("reused FilePath = %q, want util.go", reused.FilePath)
	}
	if reused.Content != "reused finding" {
		t.Errorf("reused Content = %q", reused.Content)
	}
}

func TestLoadSession_MarkIDStableAndDistinct(t *testing.T) {
	root := t.TempDir()
	writeMarkIdentityFixture(t, root, "repo", "s1")

	first, err := LoadSession(root, "repo", "s1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := LoadSession(root, "repo", "s1")
	if err != nil {
		t.Fatal(err)
	}

	if len(first.Comments) != 4 || len(second.Comments) != 4 {
		t.Fatalf("comments = %d/%d, want 4/4", len(first.Comments), len(second.Comments))
	}
	for i := range first.Comments {
		if first.Comments[i].MarkID == "" {
			t.Fatalf("comment %d has empty MarkID", i)
		}
		if first.Comments[i].MarkID != second.Comments[i].MarkID {
			t.Errorf("comment %d MarkID unstable: %q vs %q", i, first.Comments[i].MarkID, second.Comments[i].MarkID)
		}
	}

	// uuid-bearing record: identity is uuid#index — duplicates in one record
	// stay distinct by construction.
	if first.Comments[0].MarkID == first.Comments[1].MarkID {
		t.Errorf("duplicate comments in one record share MarkID %q", first.Comments[0].MarkID)
	}
	if first.Comments[0].MarkID != "11111111-2222-3333-4444-555555555555#0" ||
		first.Comments[1].MarkID != "11111111-2222-3333-4444-555555555555#1" {
		t.Errorf("uuid record MarkIDs = %q, %q; want #0 and #1", first.Comments[0].MarkID, first.Comments[1].MarkID)
	}

	// legacy uuid-less record: fallback hash + occurrence counter keeps exact
	// duplicates distinct and stable.
	if first.Comments[2].MarkID == first.Comments[3].MarkID {
		t.Errorf("legacy duplicate comments share MarkID %q", first.Comments[2].MarkID)
	}
	if !strings.Contains(first.Comments[2].MarkID, "#") {
		t.Errorf("legacy MarkID = %q, want hash#occurrence form", first.Comments[2].MarkID)
	}
}

func TestLoadSession_MarkIDUnicodeFields(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}
	writeJSONL(t, filepath.Join(repoDir, "s.jsonl"),
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`,
		`{"type":"review_item_done","filePath":"main.go","comments":[`+
			`{"content":"emoji \u00e9\u4e2d\u6587 finding","path":"main.go","category":"bug","severity":"high"}]}`,
		`{"type":"session_end","duration_seconds":5}`,
	)

	first, err := LoadSession(root, "repo", "s")
	if err != nil {
		t.Fatal(err)
	}
	second, err := LoadSession(root, "repo", "s")
	if err != nil {
		t.Fatal(err)
	}
	if first.Comments[0].MarkID == "" || first.Comments[0].MarkID != second.Comments[0].MarkID {
		t.Fatalf("unicode fallback MarkID = %q / %q, want non-empty and stable",
			first.Comments[0].MarkID, second.Comments[0].MarkID)
	}
}
