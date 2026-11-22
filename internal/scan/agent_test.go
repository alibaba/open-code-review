// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

func newAgentForTest(t *testing.T, tpl template.ScanTemplate) *Agent {
	t.Helper()
	return NewAgent(Args{
		Template:         tpl,
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		Session: session.New(t.TempDir(), "main", "test-model", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
}

func makeTemplateWithFullScan() template.ScanTemplate {
	return template.ScanTemplate{
		MaxTokens:           1000,
		MaxToolRequestTimes: 5,
		MainTask: template.LlmConversation{
			Messages: []template.ChatMessage{
				{Role: "system", Content: "scan system rule={{system_rule}}"},
				{
					Role: "user",
					Content: "path={{current_file_path}}\n" +
						"date={{current_system_date_time}}\n" +
						"siblings=[{{change_files}}]\n" +
						"bg={{requirement_background}}\n" +
						"plan={{plan_guidance}}\n" +
						"<content>\n{{file_content}}\n</content>",
				},
			},
		},
	}
}

func TestRunReleasesSessionAfterSetupFailure(t *testing.T) {
	t.Setenv("OCR_HOME", t.TempDir())
	repoDir := initTestRepo(t)
	writeFile(t, repoDir, "main.go", []byte("package main\n"))
	gitCommit(t, repoDir, "initial file")

	for _, tc := range []struct {
		name string
		args Args
		want string
	}{
		{"missing template", Args{}, "MAIN_TASK is missing"},
		{"missing selector", Args{Template: makeTemplateWithFullScan(), Paths: []string{"missing.go"}}, "enumerate files:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := tc.args
			args.RepoDir = repoDir
			a := NewAgent(args)
			t.Cleanup(func() { session.CloseWithoutFinalize(a.Session()) })
			if _, err := a.Run(t.Context()); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Run error = %v, want %q", err, tc.want)
			}
			summary, err := session.LoadSummary(repoDir, a.SessionID())
			if err != nil {
				t.Fatalf("LoadSummary: %v", err)
			}
			if summary.Running || !summary.Aborted {
				t.Errorf("failed scan: Running = %t, Aborted = %t; want false, true", summary.Running, summary.Aborted)
			}
		})
	}
}

func TestFormatPlanGuidance_FullJSON(t *testing.T) {
	raw := "```json\n" + `{
  "summary": "this file orchestrates X.",
  "checkpoints": [
    {"focus": "race in cache", "lines": "45-78", "why": "writes under read lock"},
    {"focus": "error swallowing", "lines": "120-130", "why": "ignored Err return"}
  ]
}` + "\n```"
	got := formatPlanGuidance(raw)
	for _, want := range []string{
		"**Summary**: this file orchestrates X.",
		"1. `race in cache` (lines 45-78) — writes under read lock",
		"2. `error swallowing` (lines 120-130) — ignored Err return",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q\nfull:\n%s", want, got)
		}
	}
}

func TestFormatPlanGuidance_EmptyAndMalformed(t *testing.T) {
	if got := formatPlanGuidance(""); got != "" {
		t.Errorf("empty input should yield empty guidance, got %q", got)
	}
	// Malformed JSON falls back to the raw text so we don't lose what the
	// model said — better to feed bad text to the reviewer than nothing.
	raw := "the LLM forgot to use JSON: focus on error handling"
	if got := formatPlanGuidance(raw); got != raw {
		t.Errorf("malformed input should pass through raw, got %q", got)
	}
}

func TestFormatPlanGuidance_SummaryOnly(t *testing.T) {
	raw := `{"summary": "small helper file", "checkpoints": []}`
	got := formatPlanGuidance(raw)
	if !strings.Contains(got, "**Summary**: small helper file") {
		t.Errorf("missing summary header, got %q", got)
	}
	if strings.Contains(got, "Focus areas") {
		t.Errorf("should not render focus header when no checkpoints, got %q", got)
	}
}

// TestPreview_DoesNotMutateAgentItems guards against re-introducing a
// side-effect that pre-populated a.items, which made subsequent Run calls
// on the same Agent silently observe stale state.
func TestPreview_DoesNotMutateAgentItems(t *testing.T) {
	repo := initTestRepo(t)
	writeFile(t, repo, "a.go", []byte("package a\n"))
	writeFile(t, repo, "b.go", []byte("package b\n"))
	gitCommit(t, repo, "init")

	a := NewAgent(Args{
		RepoDir:   repo,
		GitRunner: nil,
		Template:  makeTemplateWithFullScan(),
	})
	if got := a.items; got != nil {
		t.Fatalf("pre-Preview items should be nil, got %v", got)
	}
	if _, err := a.preview(t.Context()); err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if a.items != nil {
		t.Errorf("Preview must not mutate a.items; got %d items", len(a.items))
	}
}

// TestPreview_EmptyResultEntriesIsNonNilSlice prevents `"files":null` in
// JSON output when there is nothing reviewable to enumerate.
func TestPreview_EmptyResultEntriesIsNonNilSlice(t *testing.T) {
	// Empty repo → empty Entries
	repo := initTestRepo(t)
	a := NewAgent(Args{
		RepoDir:  repo,
		Template: makeTemplateWithFullScan(),
	})
	got, err := a.preview(t.Context())
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if got.Entries == nil {
		t.Errorf("Entries must be non-nil even when empty (JSON would emit null)")
	}
	if len(got.Entries) != 0 {
		t.Errorf("expected 0 entries, got %d", len(got.Entries))
	}
}

func TestBuildSummaryCommentsList_TruncatesAndOneLines(t *testing.T) {
	long := strings.Repeat("x", 400)
	cs := []model.LlmComment{
		{Path: "a.go", Content: "line one\nline two\nline three"},
		{Path: "b.go", Content: long},
	}
	got := buildSummaryCommentsList(cs)

	// Newlines in content should be collapsed to spaces.
	if strings.Contains(got, "line one\nline two") {
		t.Errorf("expected content newlines to be flattened, got:\n%s", got)
	}
	if !strings.Contains(got, "- `a.go`: line one line two line three") {
		t.Errorf("expected path-anchored prefix, got:\n%s", got)
	}
	// Long content truncated to ~280 + "..." marker.
	if !strings.Contains(got, "...") {
		t.Errorf("expected truncation marker on long content, got:\n%s", got)
	}
	for line := range strings.SplitSeq(got, "\n") {
		if len(line) > 320 { // 280 content + small path/prefix overhead
			t.Errorf("line not capped: len=%d %q", len(line), line)
		}
	}
}

func TestBuildSummaryCommentsList_TruncatesOnRuneBoundary(t *testing.T) {
	// U+7A7A is three bytes in UTF-8, so 280 bytes ends one byte into the
	// 94th rune.
	const wide = "\u7a7a"
	cs := []model.LlmComment{{Path: "a.go", Content: strings.Repeat(wide, 200)}}
	got := buildSummaryCommentsList(cs)

	if !utf8.ValidString(got) {
		t.Fatalf("summary list is not valid UTF-8: %q", got)
	}
	want := "- `a.go`: " + strings.Repeat(wide, 93) + "...\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMaybeRunPlan_SkipPathsDoNotCallLLM(t *testing.T) {
	tpl := makeTemplateWithFullScan()
	// no PlanTask attached → must return sentinel without crashing
	a := newAgentForTest(t, tpl)
	guidance := a.maybeRunPlan(t.Context(), model.ScanItem{Path: "x.go", Content: "package x"}, "rule")
	if !strings.Contains(guidance, "no pre-scan plan") {
		t.Errorf("expected fallback sentinel, got %q", guidance)
	}

	// PlanTask attached but SkipPlan set
	tpl.PlanTask = &template.LlmConversation{
		Messages: []template.ChatMessage{{Role: "user", Content: "plan {{file_content}}"}},
	}
	a2 := NewAgent(Args{
		Template:         tpl,
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		Session: session.New(t.TempDir(), "main", "test-model", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
		SkipPlan: true,
	})
	guidance2 := a2.maybeRunPlan(t.Context(), model.ScanItem{Path: "x.go", Content: "package x"}, "rule")
	if !strings.Contains(guidance2, "no pre-scan plan") {
		t.Errorf("SkipPlan should suppress plan, got %q", guidance2)
	}
}

func TestPlanEnabledFor(t *testing.T) {
	tpl := makeTemplateWithFullScan()
	tpl.PlanTask = &template.LlmConversation{
		Messages: []template.ChatMessage{{Role: "user", Content: "plan {{file_content}}"}},
	}
	tpl.PlanModeLineThreshold = 200
	a := newAgentForTest(t, tpl)

	cases := []struct {
		name     string
		item     model.ScanItem
		expected bool
	}{
		{name: "below threshold", item: model.ScanItem{Content: "content", LineCount: 199}},
		{name: "boundary", item: model.ScanItem{Content: "content", LineCount: 200}, expected: true},
		{name: "above threshold", item: model.ScanItem{Content: "content", LineCount: 201}, expected: true},
		{name: "empty", item: model.ScanItem{LineCount: 200}},
		{name: "binary", item: model.ScanItem{Content: "content", LineCount: 200, IsBinary: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := a.planEnabledFor(tc.item); got != tc.expected {
				t.Errorf("planEnabledFor(%+v) = %v, want %v", tc.item, got, tc.expected)
			}
		})
	}

	a.args.SkipPlan = true
	if a.planEnabledFor(model.ScanItem{Content: "content", LineCount: 200}) {
		t.Error("SkipPlan should suppress planning for every file")
	}

	a.args.SkipPlan = false
	a.args.Template.PlanModeLineThreshold = 0
	if !a.planEnabledFor(model.ScanItem{Content: "content", LineCount: 1}) {
		t.Error("non-positive threshold should allow planning for eligible files")
	}
}

func TestRenderMessages(t *testing.T) {
	tpl := makeTemplateWithFullScan()
	a := newAgentForTest(t, tpl)
	a.currentDate = "2026-06-09 10:00"
	a.args.Background = "ticket-123"

	it := model.ScanItem{
		Path:    "internal/foo/bar.go",
		Content: "package foo\n\nconst text = \"{{requirement_background}}\"\n",
	}
	msgs := a.renderMessages(it, "rule-text", "(no pre-scan plan; review the entire file as usual)")

	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(msgs))
	}

	sysText := msgs[0].ExtractText()
	if !strings.Contains(sysText, "rule=rule-text") {
		t.Errorf("system missing system_rule: %q", sysText)
	}

	userText := msgs[1].ExtractText()
	checks := map[string]string{
		"path":     "path=internal/foo/bar.go",
		"date":     "date=2026-06-09 10:00",
		"siblings": "siblings=[" + changeFilesScanLiteral + "]",
		"bg":       "bg=ticket-123",
		"content":  "<content>\n" + it.Content + "\n</content>",
	}
	for label, want := range checks {
		if !strings.Contains(userText, want) {
			t.Errorf("%s missing %q\nfull: %q", label, want, userText)
		}
	}
	for _, leak := range []string{"{{diff}}", "{{file_content}}", "{{change_files}}", "{{plan_guidance}}"} {
		if strings.Contains(userText, leak) {
			t.Errorf("placeholder %s leaked into prompt", leak)
		}
	}
}

func TestSelectScanItems_Large(t *testing.T) {
	tpl := makeTemplateWithFullScan()
	tpl.MaxTokens = 40 // threshold = 32
	a := newAgentForTest(t, tpl)

	short := strings.Repeat("a ", 5)
	huge := strings.Repeat("token ", 200)
	in := []model.ScanItem{
		{Path: "a.go", Content: short},
		{Path: "huge.go", Content: huge},
		{Path: "b.go", Content: short},
	}
	out := selectScanItemsForTest(t, a, in)
	if len(out) != 2 {
		t.Fatalf("expected 2 kept, got %d", len(out))
	}
	for _, it := range out {
		if it.Path == "huge.go" {
			t.Errorf("huge.go should have been filtered")
		}
	}
}

// exactNTokens uses a four-byte fragment that is one cl100k_base token, so it
// also stays exact under CountTokens' four-bytes-per-token fallback.
func exactNTokens(t *testing.T, n int) string {
	t.Helper()
	s := strings.Repeat("test", n)
	if got := llm.CountTokens(s); got != n {
		t.Fatalf("fixture drift: llm.CountTokens(<%d-token string>) = %d, want %d", n, got, n)
	}
	return s
}

// TestSelectScanItems_LargeBoundary pins the 80% threshold exactly: with
// MaxTokens=100 the limit is 80, so an 80-token item is kept and an 81-token
// one is dropped. TestSelectScanItems_Large above uses margins wide enough to pass
// at any threshold, so it does not pin the value.
func TestSelectScanItems_LargeBoundary(t *testing.T) {
	tpl := makeTemplateWithFullScan()
	tpl.MaxTokens = 100 // threshold = 80
	a := newAgentForTest(t, tpl)

	in := []model.ScanItem{
		{Path: "at-limit.go", Content: exactNTokens(t, 80)},
		{Path: "over-limit.go", Content: exactNTokens(t, 81)},
	}
	out := selectScanItemsForTest(t, a, in)
	if len(out) != 1 {
		t.Fatalf("expected 1 kept, got %d", len(out))
	}
	if out[0].Path != "at-limit.go" {
		t.Errorf("kept wrong file: got %s, want at-limit.go", out[0].Path)
	}
}

func TestSelectScanItems_NoLimit(t *testing.T) {
	tpl := makeTemplateWithFullScan()
	tpl.MaxTokens = 0
	a := newAgentForTest(t, tpl)
	in := []model.ScanItem{
		{Path: "a.go", Content: "anything"},
		{Path: "b.go", Content: strings.Repeat("x ", 1000)},
	}
	out := selectScanItemsForTest(t, a, in)
	if len(out) != 2 {
		t.Errorf("with MaxTokens=0 nothing should be filtered, got %d", len(out))
	}
}

func selectScanItemsForTest(t *testing.T, a *Agent, items []model.ScanItem) []model.ScanItem {
	t.Helper()
	return selectedScanItems(a.selectScanItems(items))
}

func TestNewAgent_SetsSessionMode(t *testing.T) {
	a := NewAgent(Args{Template: makeTemplateWithFullScan()})
	if a.session.ReviewMode != session.ReviewModeFullScan {
		t.Errorf("ReviewMode = %q, want %q", a.session.ReviewMode, session.ReviewModeFullScan)
	}
}

func TestNewAgentWithContext_CancelledContextSkipsBranchLookup(t *testing.T) {
	runner := gitcmd.New(1)
	held := make(chan struct{})
	release := make(chan struct{})
	streamDone := make(chan error, 1)
	go func() {
		streamDone <- runner.Stream(context.Background(), t.TempDir(), func(stdout io.Reader) error {
			close(held)
			<-release
			_, err := io.Copy(io.Discard, stdout)
			return err
		}, "--version")
	}()
	var releaseOnce sync.Once
	releaseSlot := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(func() {
		releaseSlot()
		if err := <-streamDone; err != nil {
			t.Errorf("Stream: %v", err)
		}
	})
	select {
	case <-held:
	case <-time.After(10 * time.Second):
		t.Fatal("Git slot was not acquired")
	}

	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &doneProbeContext{Context: base, polled: make(chan struct{})}
	done := make(chan *Agent, 1)
	go func() {
		done <- NewAgentWithContext(ctx, Args{
			Template:  makeTemplateWithFullScan(),
			GitRunner: runner,
			RepoDir:   t.TempDir(),
		})
	}()
	select {
	case <-ctx.polled:
	case <-time.After(10 * time.Second):
		releaseSlot()
		<-done
		t.Fatal("branch lookup did not start")
	}
	cancel()

	select {
	case a := <-done:
		defer a.Session().CloseUnfinished()
		if a.session.GitBranch != "" {
			t.Errorf("GitBranch = %q, want empty", a.session.GitBranch)
		}
	case <-time.After(2 * time.Second):
		releaseSlot()
		<-done
		t.Fatal("NewAgentWithContext did not return after the caller cancelled its context")
	}
}

// doneProbeContext reports when the lookup first waits on the context.
type doneProbeContext struct {
	context.Context
	once   sync.Once
	polled chan struct{}
}

func (c *doneProbeContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.polled) })
	return c.Context.Done()
}

func TestRunner_Warnings_RoundTrip(t *testing.T) {
	a := newAgentForTest(t, makeTemplateWithFullScan())
	a.recordWarning("foo", "x.go", "boom")
	ws := a.Warnings()
	if len(ws) != 1 || ws[0].Type != "foo" || ws[0].File != "x.go" {
		t.Errorf("warnings = %+v", ws)
	}
}

// Ensure llmloop.Runner is the underlying source of token counters so the
// public methods on scan.Agent are not stale (preventing accidental refactor
// regressions).
func TestTokenCountersDelegateToRunner(t *testing.T) {
	a := newAgentForTest(t, makeTemplateWithFullScan())
	if a.TotalInputTokens() != a.runner.TotalInputTokens() ||
		a.TotalOutputTokens() != a.runner.TotalOutputTokens() ||
		a.TotalCacheReadTokens() != a.runner.TotalCacheReadTokens() ||
		a.TotalCacheWriteTokens() != a.runner.TotalCacheWriteTokens() {
		t.Fatal("scan.Agent token getters must mirror runner")
	}
	_ = llmloop.AgentWarning{} // keep llmloop import meaningful
}

type blockingScanCompressionClient struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
	mu      sync.Mutex
	round   int
}

func newBlockingScanCompressionClient() *blockingScanCompressionClient {
	return &blockingScanCompressionClient{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
}

func (c *blockingScanCompressionClient) CompletionsWithCtx(ctx context.Context, req llm.ChatRequest) (*llm.ChatResponse, error) {
	if len(req.Tools) == 0 {
		c.once.Do(func() { close(c.started) })
		<-c.release
		summary := "compressed summary"
		return &llm.ChatResponse{
			Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &summary}}},
			Usage:   &llm.UsageInfo{PromptTokens: 10, CompletionTokens: 5},
		}, nil
	}

	c.mu.Lock()
	c.round++
	r := c.round
	c.mu.Unlock()

	if r <= 2 {
		content := strings.Repeat("word ", 325)
		return &llm.ChatResponse{
			Choices: []llm.Choice{{
				Message: llm.ResponseMessage{
					Content: &content,
					ToolCalls: []llm.ToolCall{{
						ID:   "call_1",
						Type: "function",
						Function: llm.FunctionCall{
							Name:      "code_comment",
							Arguments: `{"comments":[{"path":"main.go","line":1,"content":"finding"}]}`,
						},
					}},
				},
			}},
			Usage: &llm.UsageInfo{PromptTokens: 100, CompletionTokens: 50},
		}, nil
	}

	// Round 3+: wait until the background compression goroutine has reached
	// the mock (closed c.started) before returning task_done. This eliminates
	// the race where the main loop finishes before compression starts,
	// ensuring WaitBackground is the only thing holding Run open.
	<-c.started

	doneContent := ""
	return &llm.ChatResponse{
		Choices: []llm.Choice{{
			Message: llm.ResponseMessage{
				Content: &doneContent,
				ToolCalls: []llm.ToolCall{{
					ID:   "call_done",
					Type: "function",
					Function: llm.FunctionCall{
						Name:      "task_done",
						Arguments: `{"state":"DONE"}`,
					},
				}},
			},
		}},
		Usage: &llm.UsageInfo{PromptTokens: 20, CompletionTokens: 10},
	}, nil
}

func TestScanAgent_WaitBackground_NoLeakOnRun(t *testing.T) {
	repo := initTestRepo(t)
	writeFile(t, repo, "main.go", []byte("package main\n\nfunc main() {}\n"))
	gitCommit(t, repo, "init")

	tpl := makeTemplateWithFullScan()
	tpl.MaxTokens = 1000
	tpl.MemoryCompressionTask = template.LlmConversation{
		Messages: []template.ChatMessage{
			{Role: "system", Content: "compress {{context}}"},
		},
	}

	client := newBlockingScanCompressionClient()
	sess := session.New(repo, "main", "test-model", session.SessionOptions{
		ReviewMode: session.ReviewModeFullScan,
	})

	a := NewAgent(Args{
		RepoDir:          repo,
		Template:         tpl,
		LLMClient:        client,
		Model:            "test-model",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "code_comment"}},
			{Type: "function", Function: llm.FunctionDef{Name: "task_done"}},
		},
		SkipPlan:       true,
		SkipDedup:      true,
		SkipSummary:    true,
		MaxConcurrency: 1,
		Session:        sess,
	})

	type runResult struct {
		comments []model.LlmComment
		err      error
	}
	done := make(chan runResult, 1)

	go func() {
		comments, err := a.Run(context.Background())
		done <- runResult{comments: comments, err: err}
	}()

	// Wait until background compression starts and blocks
	select {
	case <-client.started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for background compression to start")
	}

	// Verify that a.Run has NOT returned yet (held by a.runner.WaitBackground()).
	// Use a timeout rather than default: the main goroutine's entire post-loop
	// cleanup (RunMainTask return → dispatchSubtasks → Finalize) completes in
	// under 1ms on any machine, so 200ms is a generous upper bound. If Run
	// returns within this window, WaitBackground is not holding it.
	select {
	case res := <-done:
		t.Fatalf("a.Run returned prematurely before background compression was released: err=%v", res.err)
	case <-time.After(200 * time.Millisecond):
	}

	// Release compression and wait for Run to finish
	close(client.release)

	select {
	case res := <-done:
		if res.err != nil {
			t.Fatalf("Run: %v", res.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for a.Run to finish")
	}

	// Verify session JSONL file:
	// 1. memory_compression_task llm_request is recorded
	// 2. session_end is the final record
	path, err := session.SessionFilePath(repo, sess.SessionID)
	if err != nil {
		t.Fatalf("SessionFilePath: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", path, err)
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 0 {
		t.Fatal("expected non-empty session JSONL")
	}

	var hasCompressionRequest bool
	for _, l := range lines {
		var rec map[string]any
		if err := json.Unmarshal([]byte(l), &rec); err != nil {
			t.Fatalf("unmarshal line %q: %v", l, err)
		}
		if rec["type"] == "llm_request" && rec["taskType"] == string(session.MemoryCompressionTask) {
			hasCompressionRequest = true
		}
	}

	if !hasCompressionRequest {
		t.Errorf("session JSONL missing memory_compression_task llm_request; contents:\n%s", string(data))
	}

	var lastRec map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &lastRec); err != nil {
		t.Fatalf("unmarshal last line %q: %v", lines[len(lines)-1], err)
	}
	if lastRec["type"] != "session_end" {
		t.Errorf("last session JSONL record type = %q, want session_end", lastRec["type"])
	}
}

func TestPreview_EmptyFileExcluded(t *testing.T) {
	repo := initTestRepo(t)
	writeFile(t, repo, "main.go", []byte("package main\n"))
	writeFile(t, repo, "pkg/__init__.py", nil)
	gitCommit(t, repo, "init")

	got, err := Preview(t.Context(), Args{RepoDir: repo, Template: makeTemplateWithFullScan()})
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	var found bool
	for _, e := range got.Entries {
		if e.Path != "pkg/__init__.py" {
			continue
		}
		found = true
		if e.WillReview || e.ExcludeReason != model.ExcludeEmpty {
			t.Errorf("pkg/__init__.py: WillReview=%v reason=%q, want excluded as %q", e.WillReview, e.ExcludeReason, model.ExcludeEmpty)
		}
	}
	if !found {
		t.Fatalf("pkg/__init__.py missing from preview entries: %+v", got.Entries)
	}
	if got.ReviewableCount != 1 || got.ExcludedCount != 1 {
		t.Errorf("counts: reviewable=%d excluded=%d, want 1 and 1", got.ReviewableCount, got.ExcludedCount)
	}
}

func TestRun_DoesNotDispatchEmptyFiles(t *testing.T) {
	for _, tc := range []struct {
		name      string
		files     map[string][]byte
		wantCalls int64
	}{
		{"mixed", map[string][]byte{"main.go": []byte("package main\n"), "pkg/__init__.py": nil}, 1},
		{"only empty", map[string][]byte{"a/__init__.py": nil, "b/__init__.py": nil}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initTestRepo(t)
			for path, body := range tc.files {
				writeFile(t, repo, path, body)
			}
			gitCommit(t, repo, "init")

			fake := &fakeBudgetClient{perCallTokens: 10}
			a := NewAgent(Args{
				RepoDir:          repo,
				Template:         makeTemplateWithFullScan(),
				LLMClient:        fake,
				MainToolDefs:     []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
				CommentCollector: tool.NewCommentCollector(),
				Tools:            tool.NewRegistry(),
				MaxConcurrency:   1,
				Session:          session.New(t.TempDir(), "main", "test", session.SessionOptions{ReviewMode: session.ReviewModeFullScan}),
				SkipPlan:         true,
				SkipDedup:        true,
				SkipSummary:      true,
			})
			if _, err := a.Run(t.Context()); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if calls := atomic.LoadInt64(&fake.calls); calls != tc.wantCalls {
				t.Errorf("model called %d time(s), want %d", calls, tc.wantCalls)
			}
		})
	}
}

func TestScanSkipsInvalidUTF8(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	const valid = "// \u4f60\u597d \ufffd\r\n"
	writeFile(t, dir, "valid.go", []byte(valid))
	writeFile(t, dir, "legacy.go", []byte("// \xc4\xe3\xba\xc3\n"))
	for _, tc := range []struct {
		name     string
		paths    []string
		selected int
	}{
		{"mixed", nil, 1},
		{"all skipped", []string{"legacy.go"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeScanClient{responses: []*llm.ChatResponse{scanTaskDoneResponse()}}
			args := Args{
				RepoDir: dir, Paths: tc.paths, Template: makeTemplateWithFullScan(),
				LLMClient: client, Model: "test",
				MainToolDefs: []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
				SkipPlan:     true, SkipDedup: true, SkipSummary: true,
			}
			preview, err := Preview(t.Context(), args)
			if err != nil || preview.ReviewableCount != tc.selected || preview.ExcludedCount != 1 {
				t.Fatalf("Preview: %+v, %v", preview, err)
			}
			for _, e := range preview.Entries {
				if e.Path == "legacy.go" && (e.WillReview || e.ExcludeReason != model.ExcludeInvalidUTF8) {
					t.Fatalf("unexpected preview entry: %+v", e)
				}
			}
			a := NewAgent(args)
			_, err = a.Run(t.Context())
			if err != nil || a.FilesReviewed() != int64(tc.selected) || client.calls != tc.selected {
				t.Fatalf("Run: %d reviewed, %d calls, %v", a.FilesReviewed(), client.calls, err)
			}
			w := a.Warnings()
			if len(w) != 1 || w[0].File != "legacy.go" || w[0].Type != "invalid_utf8" {
				t.Fatalf("warnings = %+v", w)
			}
			if tc.selected > 0 && a.Diffs()[0].NewFileContent != valid {
				t.Fatalf("valid content changed: %q", a.Diffs()[0].NewFileContent)
			}
		})
	}
}
