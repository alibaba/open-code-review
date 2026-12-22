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

func readExpandedJSONLRecords(t *testing.T, path string) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read session file: %v", err)
	}
	var expanded bytes.Buffer
	if err := ExpandRequestMessages(bytes.NewReader(raw), &expanded); err != nil {
		t.Fatalf("expand session jsonl: %v", err)
	}
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(expanded.String()), "\n") {
		if line == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("unmarshal expanded record: %v\nline: %s", err, line)
		}
		out = append(out, rec)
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

	// Append-only progression on file A.
	fsA.AppendTaskRecord(MainTask, []llm.Message{sys, m1})
	fsA.AppendTaskRecord(MainTask, []llm.Message{sys, m1, m2, m3})
	// Identical retry must still emit its own llm_request event.
	fsA.AppendTaskRecord(MainTask, []llm.Message{sys, m1, m2, m3})
	// Compression-style rewrite shifts trailing unchanged messages left.
	fsA.AppendTaskRecord(MainTask, []llm.Message{sys, compressed, m2, m3})
	// Cross-file reuse of identical system prompt and messages.
	fsB.AppendTaskRecord(MainTask, []llm.Message{sys, m1, m2, m3})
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
	if reqCount != 5 {
		t.Fatalf("raw llm_request count = %d, want 5", reqCount)
	}
	// Only 5 unique messages: sys, m1, m2, m3, compressed.
	if blobCount != 5 {
		t.Fatalf("message_blob count = %d, want 5", blobCount)
	}

	expanded := readExpandedJSONLRecords(t, sessionJSONLPath(t, repoDir, sh.SessionID))
	wantLens := []int{2, 4, 4, 4, 4}
	gotIdx := 0
	for _, r := range expanded {
		if r["type"] == "message_blob" {
			t.Fatalf("expanded stream must omit message_blob records")
		}
		if r["type"] != "llm_request" {
			continue
		}
		if _, hasRefs := r["message_refs"]; hasRefs {
			t.Fatalf("expanded llm_request must not retain message_refs")
		}
		msgs, ok := r["messages"].([]any)
		if !ok || len(msgs) != wantLens[gotIdx] {
			t.Fatalf("req %d messages len = %d, want %d", gotIdx, len(msgs), wantLens[gotIdx])
		}
		if gotIdx == 3 {
			msg1 := msgs[1].(map[string]any)
			msg2 := msgs[2].(map[string]any)
			if msg1["content"] != "compressed summary" || msg2["content"] != "inspecting" {
				t.Fatalf("compression rewrite did not round-trip: msg1=%v msg2=%v", msg1, msg2)
			}
		}
		gotIdx++
	}
	if gotIdx != len(wantLens) {
		t.Fatalf("expanded llm_request count = %d, want %d", gotIdx, len(wantLens))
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
		}
	}
	if reqs != 40 {
		t.Fatalf("expanded llm_request count = %d, want 40", reqs)
	}
}

func TestExpandRequestMessages_LegacyAndErrors(t *testing.T) {
	t.Run("legacy passthrough without trailing newline", func(t *testing.T) {
		input := `{"type":"llm_request","request_no":1,"messages":[{"role":"user","content":"hi"}]}`
		var out bytes.Buffer
		if err := ExpandRequestMessages(strings.NewReader(input), &out); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out.String() != input {
			t.Fatalf("got %q, want %q", out.String(), input)
		}
	})

	t.Run("missing blob id errors", func(t *testing.T) {
		input := `{"type":"llm_request","request_no":1,"message_refs":[99]}` + "\n"
		var out bytes.Buffer
		if err := ExpandRequestMessages(strings.NewReader(input), &out); err == nil {
			t.Fatal("expected error for missing message_blob id")
		}
	})

	t.Run("invalid message_blob errors", func(t *testing.T) {
		input := `{"type":"message_blob","id":0}` + "\n"
		var out bytes.Buffer
		if err := ExpandRequestMessages(strings.NewReader(input), &out); err == nil {
			t.Fatal("expected error for message_blob missing message")
		}
	})

	t.Run("handles lines larger than 64KB", func(t *testing.T) {
		large := strings.Repeat("z", 128*1024)
		input := `{"type":"message_blob","id":0,"message":{"role":"user","content":"` + large + `"}}` + "\n" +
			`{"type":"llm_request","request_no":1,"message_refs":[0]}`
		var out bytes.Buffer
		if err := ExpandRequestMessages(strings.NewReader(input), &out); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(out.String(), large) {
			t.Fatal("expanded output missing large message payload")
		}
	})

	t.Run("string blob id errors", func(t *testing.T) {
		input := `{"type":"message_blob","id":"0","message":{"role":"user","content":"hi"}}` + "\n"
		var out bytes.Buffer
		if err := ExpandRequestMessages(strings.NewReader(input), &out); err == nil {
			t.Fatal("expected error for string message_blob id")
		}
	})

	t.Run("non-object blob message errors with line number", func(t *testing.T) {
		cases := []struct {
			name string
			msg  string
		}{
			{name: "null", msg: "null"},
			{name: "string", msg: `"not-an-object"`},
			{name: "array", msg: `[]`},
			{name: "number", msg: `123`},
			{name: "bool", msg: `true`},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				input := "\n" + `{"type":"message_blob","id":0,"message":` + tc.msg + `}` + "\n"
				var out bytes.Buffer
				err := ExpandRequestMessages(strings.NewReader(input), &out)
				if err == nil {
					t.Fatalf("expected error for %s message_blob message", tc.name)
				}
				if !strings.Contains(err.Error(), "line 2:") {
					t.Fatalf("expected line number in error, got %q", err.Error())
				}
			})
		}
	})

	t.Run("duplicate blob id errors", func(t *testing.T) {
		input := `{"type":"message_blob","id":0,"message":{"role":"user","content":"a"}}` + "\n" +
			`{"type":"message_blob","id":0,"message":{"role":"user","content":"b"}}` + "\n"
		var out bytes.Buffer
		if err := ExpandRequestMessages(strings.NewReader(input), &out); err == nil {
			t.Fatal("expected error for duplicate message_blob id")
		}
	})

	t.Run("string message_refs errors", func(t *testing.T) {
		input := `{"type":"llm_request","request_no":1,"message_refs":["0"]}` + "\n"
		var out bytes.Buffer
		if err := ExpandRequestMessages(strings.NewReader(input), &out); err == nil {
			t.Fatal("expected error for string message_refs element")
		}
	})

	t.Run("null message_refs errors", func(t *testing.T) {
		input := `{"type":"llm_request","request_no":1,"message_refs":null}` + "\n"
		var out bytes.Buffer
		if err := ExpandRequestMessages(strings.NewReader(input), &out); err == nil {
			t.Fatal("expected error for null message_refs")
		}
	})

	t.Run("empty message_refs expands to empty messages array", func(t *testing.T) {
		input := `{"type":"llm_request","request_no":1,"message_refs":[]}` + "\n"
		var out bytes.Buffer
		if err := ExpandRequestMessages(strings.NewReader(input), &out); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(out.String(), `"messages":[]`) || strings.Contains(out.String(), "message_refs") {
			t.Fatalf("unexpected expanded output: %q", out.String())
		}
	})

	t.Run("handles CRLF and blank lines", func(t *testing.T) {
		input := "\r\n" +
			`{"type":"message_blob","id":0,"message":{"role":"user","content":"hi"}}` + "\r\n" +
			"\r\n" +
			`{"type":"llm_request","request_no":1,"message_refs":[0]}` + "\r\n"
		var out bytes.Buffer
		if err := ExpandRequestMessages(strings.NewReader(input), &out); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(out.String(), `"messages":[{"role":"user","content":"hi"}]`) {
			t.Fatalf("unexpected expanded output: %q", out.String())
		}
	})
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
