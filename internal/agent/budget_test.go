// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

// fakeBudgetAgentClient returns a task_done tool call on every request and
// reports a fixed token usage, so each file completes in exactly one round
// and consumes a predictable number of tokens. Used to drive the diff-path
// token-budget gate deterministically. Mirrors scan/budget_test.go's
// fakeBudgetClient.
type fakeBudgetAgentClient struct {
	perCallTokens int64
	calls         int64 // atomic
}

func (f *fakeBudgetAgentClient) CompletionsWithCtx(_ context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
	atomic.AddInt64(&f.calls, 1)
	return &llm.ChatResponse{
		Choices: []llm.Choice{{
			Message: llm.ResponseMessage{
				Role: "assistant",
				ToolCalls: []llm.ToolCall{{
					ID:       "1",
					Type:     "function",
					Function: llm.FunctionCall{Name: "task_done", Arguments: "{}"},
				}},
			},
			FinishReason: "tool_calls",
		}},
		Model: "fake",
		Usage: &llm.UsageInfo{
			PromptTokens:     f.perCallTokens,
			CompletionTokens: 0,
			TotalTokens:      f.perCallTokens,
		},
	}, nil
}

// budgetAgentTestTemplate returns a minimal template sufficient to drive
// dispatchSubtasks without plan/dedup/summary phases.
func budgetAgentTestTemplate() template.Template {
	return template.Template{
		MaxTokens:           100000,
		MaxToolRequestTimes: 5,
		MainTask: template.LlmConversation{
			Messages: []template.ChatMessage{
				{Role: "system", Content: "review"},
				{Role: "user", Content: "review {{diffs}}"},
			},
		},
	}
}

// makeBudgetDiffs returns n small, non-deleted diffs that survive every
// selection gate.
func makeBudgetDiffs(n int) []model.Diff {
	diffs := make([]model.Diff, n)
	for i := range diffs {
		name := "f" + string(rune('0'+i)) + ".go"
		diffs[i] = model.Diff{
			NewPath:    name,
			OldPath:    name,
			Diff:       "+package x\n",
			Insertions: 1,
		}
	}
	return diffs
}

// Hold the response until the dispatcher is waiting for the next slot.
type queuedBudgetClient struct{ fakeBudgetAgentClient }

func (f *queuedBudgetClient) CompletionsWithCtx(ctx context.Context, req llm.ChatRequest) (*llm.ChatResponse, error) {
	synctest.Wait()
	return f.fakeBudgetAgentClient.CompletionsWithCtx(ctx, req)
}

func TestDispatchSubtasks_TokenBudgetAfterWaitingForSlot(t *testing.T) {
	diffs := makeBudgetDiffs(2)
	estimate := estimateDiffFileTokens(diffs[1])
	used := 2 * estimate
	for _, tc := range []struct {
		name   string
		budget int64
		stop   bool
	}{
		{"already over budget", used - 1, true},
		{"next group exceeds remaining budget", used + estimate - 1, true},
		{"exact fit", used + estimate, false},
		{"unlimited", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setTestHome(t, t.TempDir())
			client := &queuedBudgetClient{fakeBudgetAgentClient{perCallTokens: used}}
			a := New(Args{
				RepoDir:         t.TempDir(),
				Model:           "fake",
				LLMClient:       client,
				MaxConcurrency:  1,
				MaxTokensBudget: tc.budget,
				Template:        budgetAgentTestTemplate(),
				MainToolDefs:    []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
			})
			a.diffs = diffs
			a.args.Tools.Freeze()
			synctest.Test(t, func(t *testing.T) {
				if _, err := a.dispatchSubtasks(context.Background()); err != nil {
					t.Fatal(err)
				}
			})
			m := finishManifestFlow(t, a)
			calls := atomic.LoadInt64(&client.calls)
			if !tc.stop {
				if calls != 2 || a.BudgetExceeded() || m.TerminalState != session.StateComplete || len(m.Coverage.Completed) != 2 {
					t.Fatalf("calls=%d budgetExceeded=%v coverage=%+v", calls, a.BudgetExceeded(), m.Coverage)
				}
				return
			}
			if calls != 1 || !a.BudgetExceeded() || m.TerminalState != session.StatePartial || m.RunFailure != nil {
				t.Fatalf("calls=%d budgetExceeded=%v state=%s failure=%v", calls, a.BudgetExceeded(), m.TerminalState, m.RunFailure)
			}
			done, failed := m.Coverage.Completed, m.Coverage.Failed
			if len(done) != 1 || done[0].Path != diffs[0].NewPath || len(failed) != 1 || failed[0].Path != diffs[1].NewPath || failed[0].Classification != session.FailureBudget {
				t.Fatalf("coverage=%+v", m.Coverage)
			}
			if w := a.Warnings(); len(w) != 1 || w[0].Type != "token_budget_reached" || w[0].File != diffs[1].NewPath {
				t.Fatalf("warnings=%+v", w)
			}
		})
	}
}

// TestDispatchSubtasks_TokenBudgetStopsDispatch verifies the per-file gate
// stops dispatch once the running token total + next-file look-ahead would
// blow the budget, that a token_budget_reached warning is recorded, and that
// BudgetExceeded()==true with partial results returned.
// Overrun is bounded by at most (concurrency) in-flight files — here 1.
func TestDispatchSubtasks_TokenBudgetStopsDispatch(t *testing.T) {
	setTestHome(t, t.TempDir())
	const perCall = 50_000
	fake := &fakeBudgetAgentClient{perCallTokens: perCall}
	a := New(Args{
		LLMClient:        fake,
		Model:            "fake",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1, // serialize so the gate is deterministic
		MaxTokensBudget:  120_000,
		Template:         budgetAgentTestTemplate(),
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "task_done", Description: "done"}},
		},
	})
	t.Cleanup(func() { _ = a.Session().Finalize() })
	a.diffs = makeBudgetDiffs(10)
	a.currentDate = "2025-06-26 10:00"
	a.args.Tools.Freeze()

	comments, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}

	// Budget 120K, each file ~50K actual. The look-ahead adds a per-file
	// estimate so the gate should stop well before all 10 files run.
	calls := atomic.LoadInt64(&fake.calls)
	if calls == 0 {
		t.Fatal("expected at least one file to be dispatched")
	}
	if calls >= 10 {
		t.Errorf("budget gate did not stop dispatch: all %d files ran (budget should have cut it short)", calls)
	}

	// A token_budget_reached warning must be recorded.
	var found bool
	for _, w := range a.Warnings() {
		if w.Type == "token_budget_reached" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected a token_budget_reached warning")
	}

	// Budget exhaustion must signal out-of-band, not via an error.
	if !a.BudgetExceeded() {
		t.Error("expected BudgetExceeded()==true after token budget trip")
	}

	// Partial comments are returned as a non-nil slice. Even when empty, the
	// result must not be represented as nil-with-error.
	if comments == nil {
		t.Error("expected partial comments slice (non-nil), got nil")
	}

	if err := a.finalizeManifest(); err != nil {
		t.Fatalf("finalize manifest: %v", err)
	}
	t.Cleanup(func() { _ = a.session.Finalize() })
	manifest := a.RunManifest()
	// A budget stop that still covered files is a controlled coverage truncation:
	// coverage alone derives the terminal state, so it reads partial (not failed)
	// and `ocr review` exits 0.
	if manifest == nil || manifest.TerminalState != session.StatePartial {
		t.Fatalf("manifest terminal = %v, want partial", manifest)
	}
	// Crucially it must NOT claim the single run_failure slot: that would force the
	// run to failed regardless of coverage, and would block a genuine run-level
	// cause raised later from being recorded at all.
	if manifest.RunFailure != nil {
		t.Fatalf("run_failure = %+v, want nil for a controlled budget stop", manifest.RunFailure)
	}
	if got, want := len(manifest.Coverage.Completed), int(calls); got != want {
		t.Fatalf("completed coverage = %d, want %d", got, want)
	}
	if got, want := len(manifest.Coverage.Failed), len(a.diffs)-int(calls); got != want {
		t.Fatalf("failed coverage = %d, want %d", got, want)
	}
	for _, item := range manifest.Coverage.Failed {
		if item.Classification != session.FailureBudget {
			t.Fatalf("undispatched item %s classification = %q, want budget", item.Path, item.Classification)
		}
	}
}

// TestDispatchSubtasks_TokenBudgetBeforeFirstFileIsFailed pins the other side of
// the exit-code boundary: when the budget is too small to admit even the first
// file, nothing is covered, every selected item is swept to failed(budget), and
// the manifest reads failed so `ocr review` exits non-zero. One covered file is
// the entire difference between this and the partial/exit-0 case above — the
// boundary is deliberate, so it gets its own guard.
func TestDispatchSubtasks_TokenBudgetBeforeFirstFileIsFailed(t *testing.T) {
	setTestHome(t, t.TempDir())
	fake := &fakeBudgetAgentClient{perCallTokens: 50_000}
	a := New(Args{
		LLMClient:        fake,
		Model:            "fake",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1,
		MaxTokensBudget:  1, // smaller than any single file's look-ahead estimate
		Template:         budgetAgentTestTemplate(),
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "task_done", Description: "done"}},
		},
	})
	t.Cleanup(func() { _ = a.Session().Finalize() })
	a.diffs = makeBudgetDiffs(3)
	a.currentDate = "2025-06-26 10:00"
	a.args.Tools.Freeze()

	comments, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("dispatchSubtasks must not return an error for a controlled stop: %v", err)
	}
	if comments == nil {
		t.Error("expected a non-nil (empty) comments slice, got nil")
	}
	if got := atomic.LoadInt64(&fake.calls); got != 0 {
		t.Fatalf("expected zero LLM calls, got %d", got)
	}
	if !a.BudgetExceeded() {
		t.Error("expected BudgetExceeded()==true")
	}

	if err := a.finalizeManifest(); err != nil {
		t.Fatalf("finalize manifest: %v", err)
	}
	t.Cleanup(func() { _ = a.session.Finalize() })
	manifest := a.RunManifest()
	if manifest == nil || manifest.TerminalState != session.StateFailed {
		t.Fatalf("manifest terminal = %v, want failed", manifest)
	}
	// Still no run_failure: the exit code comes from coverage (all selected items
	// failed), not from a run-level failure classification.
	if manifest.RunFailure != nil {
		t.Fatalf("run_failure = %+v, want nil", manifest.RunFailure)
	}
	if len(manifest.Coverage.Completed) != 0 {
		t.Fatalf("completed coverage = %d, want 0", len(manifest.Coverage.Completed))
	}
	if got, want := len(manifest.Coverage.Failed), len(a.diffs); got != want {
		t.Fatalf("failed coverage = %d, want %d", got, want)
	}
	for _, item := range manifest.Coverage.Failed {
		if item.Classification != session.FailureBudget {
			t.Fatalf("item %s classification = %q, want budget", item.Path, item.Classification)
		}
		if item.Reason == "" {
			t.Fatalf("item %s must carry the truncation reason", item.Path)
		}
	}
}

// TestDispatchSubtasks_UnlimitedBudget verifies MaxTokensBudget=0 runs every
// file (default behavior unchanged — regression guard).
func TestDispatchSubtasks_UnlimitedBudget(t *testing.T) {
	setTestHome(t, t.TempDir())
	fake := &fakeBudgetAgentClient{perCallTokens: 50_000}
	a := New(Args{
		LLMClient:        fake,
		Model:            "fake",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1,
		MaxTokensBudget:  0, // unlimited
		Template:         budgetAgentTestTemplate(),
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "task_done", Description: "done"}},
		},
	})
	t.Cleanup(func() { _ = a.Session().Finalize() })
	a.diffs = makeBudgetDiffs(5)
	a.currentDate = "2025-06-26 10:00"
	a.args.Tools.Freeze()

	if _, err := a.dispatchSubtasks(context.Background()); err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}
	if calls := atomic.LoadInt64(&fake.calls); calls != 5 {
		t.Errorf("unlimited budget should run all 5 files, ran %d", calls)
	}
	if a.BudgetExceeded() {
		t.Error("unlimited budget must not set BudgetExceeded")
	}
}

// fakeFirstDoneThenNeverClient completes the first conversation it sees with
// task_done at negligible cost, then never calls task_done again: every later
// response is an empty assistant turn that still reports perCallTokens of
// usage. It drives the in-conversation budget stop against a run that also has
// one healthy, completed group, so the result is a partial run rather than an
// all-failed one.
type fakeFirstDoneThenNeverClient struct {
	perCallTokens int64
	calls         int64 // atomic
}

func (f *fakeFirstDoneThenNeverClient) CompletionsWithCtx(_ context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
	n := atomic.AddInt64(&f.calls, 1)
	if n == 1 {
		return &llm.ChatResponse{
			Choices: []llm.Choice{{
				Message: llm.ResponseMessage{Role: "assistant", ToolCalls: []llm.ToolCall{{
					ID: "1", Type: "function", Function: llm.FunctionCall{Name: "task_done", Arguments: "{}"},
				}}},
				FinishReason: "tool_calls",
			}},
			Model: "fake",
			Usage: &llm.UsageInfo{PromptTokens: 10, TotalTokens: 10},
		}, nil
	}
	content := ""
	return &llm.ChatResponse{
		Choices: []llm.Choice{{Message: llm.ResponseMessage{Role: "assistant", Content: &content}}},
		Model:   "fake",
		Usage:   &llm.UsageInfo{PromptTokens: f.perCallTokens, TotalTokens: f.perCallTokens},
	}, nil
}

// TestDispatchSubtasks_TokenBudgetStopsInFlightGroup pins the gap the dispatch
// look-ahead cannot close: a group admitted while usage is still low can outgrow
// the budget on its own, and only an in-conversation check can stop it. The
// stopped group must read as failed(budget) while the completed one stays
// completed, BudgetExceeded() must be true, the warning must be recorded once,
// and the run must be a controlled partial stop rather than an error.
func TestDispatchSubtasks_TokenBudgetStopsInFlightGroup(t *testing.T) {
	setTestHome(t, t.TempDir())
	diffs := makeBudgetDiffs(2)
	// The gate admits both groups (estimate <= budget). The second group's
	// second round pushes usage past the budget, so its third round is refused.
	budget := estimateDiffFileTokens(diffs[1]) * 4
	perCall := budget/2 + 1
	fake := &fakeFirstDoneThenNeverClient{perCallTokens: perCall}
	a := New(Args{
		LLMClient:        fake,
		Model:            "fake",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1, // serialize so the call sequence is deterministic
		MaxTokensBudget:  budget,
		Template:         budgetAgentTestTemplate(),
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "task_done", Description: "done"}},
		},
	})
	t.Cleanup(func() { _ = a.Session().Finalize() })
	a.diffs = diffs
	a.currentDate = "2025-06-26 10:00"
	a.args.Tools.Freeze()

	comments, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("dispatchSubtasks must not return an error for a controlled stop: %v", err)
	}
	if comments == nil {
		t.Error("expected a non-nil (empty) comments slice, got nil")
	}

	// One call for the completed group, then two admitted rounds and one grace
	// round for the stopped group. Without the in-loop check the template's
	// five rounds would all run.
	if calls := atomic.LoadInt64(&fake.calls); calls != 4 {
		t.Fatalf("LLM calls = %d, want 4 (1 done + 2 rounds + grace)", calls)
	}
	if !a.BudgetExceeded() {
		t.Error("expected BudgetExceeded()==true after an in-flight budget stop")
	}
	var warnings int
	for _, w := range a.Warnings() {
		if w.Type == "token_budget_reached" {
			warnings++
		}
	}
	if warnings != 1 {
		t.Errorf("token_budget_reached warnings = %d, want 1", warnings)
	}

	if err := a.finalizeManifest(); err != nil {
		t.Fatalf("finalize manifest: %v", err)
	}
	manifest := a.RunManifest()
	if manifest == nil || manifest.TerminalState != session.StatePartial {
		t.Fatalf("manifest terminal = %v, want partial", manifest)
	}
	if manifest.RunFailure != nil {
		t.Fatalf("run_failure = %+v, want nil for a controlled budget stop", manifest.RunFailure)
	}
	if got := len(manifest.Coverage.Completed); got != 1 {
		t.Fatalf("completed coverage = %d, want 1", got)
	}
	if got := len(manifest.Coverage.Failed); got != 1 {
		t.Fatalf("failed coverage = %d, want 1", got)
	}
	if got := manifest.Coverage.Failed[0].Classification; got != session.FailureBudget {
		t.Fatalf("stopped group classification = %q, want budget", got)
	}
}

// fakeCommentAndDoneClient answers the first request with a code_comment and a
// task_done in the same turn, reporting perCallTokens of usage. Its round
// therefore completes with a new finding, which is what lets the round loop
// reach round 2 at all, while leaving the run over budget.
type fakeCommentAndDoneClient struct {
	perCallTokens int64
	path          string
	calls         int64 // atomic
}

func (f *fakeCommentAndDoneClient) CompletionsWithCtx(_ context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
	atomic.AddInt64(&f.calls, 1)
	return &llm.ChatResponse{
		Choices: []llm.Choice{{
			Message: llm.ResponseMessage{Role: "assistant", ToolCalls: []llm.ToolCall{
				{ID: "1", Type: "function", Function: llm.FunctionCall{
					Name:      "code_comment",
					Arguments: `{"comments":[{"path":"` + f.path + `","content":"missing a nil check here"}]}`,
				}},
				{ID: "2", Type: "function", Function: llm.FunctionCall{Name: "task_done", Arguments: "{}"}},
			}},
			FinishReason: "tool_calls",
		}},
		Model: "fake",
		Usage: &llm.UsageInfo{PromptTokens: f.perCallTokens, TotalTokens: f.perCallTokens},
	}, nil
}

// TestDispatchSubtasks_TokenBudgetSkipsNextRoundAfterCompletedRound covers the
// round gate rather than the in-conversation check: a group whose round 1 ends
// in task_done already over budget must not start round 2, must not get a grace
// round (it has nothing unreported), and must stay completed, while the run
// still reports that the budget was exceeded.
func TestDispatchSubtasks_TokenBudgetSkipsNextRoundAfterCompletedRound(t *testing.T) {
	setTestHome(t, t.TempDir())
	diffs := makeBudgetDiffs(1)
	budget := estimateDiffFileTokens(diffs[0]) * 4
	fake := &fakeCommentAndDoneClient{perCallTokens: budget + 1, path: diffs[0].NewPath}
	collector := tool.NewCommentCollector()
	reg := tool.NewRegistry()
	reg.Register(&tool.CodeCommentProvider{Collector: collector})
	tpl := budgetAgentTestTemplate()
	tpl.MaxReviewRounds = 2
	a := New(Args{
		LLMClient:        fake,
		Model:            "fake",
		CommentCollector: collector,
		Tools:            reg,
		MaxConcurrency:   1,
		MaxTokensBudget:  budget,
		SkipFilter:       true, // the filter is an LLM call of its own
		Template:         tpl,
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "task_done", Description: "done"}},
			{Type: "function", Function: llm.FunctionDef{Name: "code_comment", Description: "comment"}},
		},
	})
	t.Cleanup(func() { _ = a.Session().Finalize() })
	a.diffs = diffs
	a.currentDate = "2025-06-26 10:00"
	a.args.Tools.Freeze()

	comments, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}
	if calls := atomic.LoadInt64(&fake.calls); calls != 1 {
		t.Fatalf("LLM calls = %d, want 1: round 2 and any grace round must be skipped", calls)
	}
	if len(comments) != 1 {
		t.Errorf("comments = %d, want the round 1 finding", len(comments))
	}
	if !a.BudgetExceeded() {
		t.Error("expected BudgetExceeded()==true when the round gate skips a round")
	}

	if err := a.finalizeManifest(); err != nil {
		t.Fatalf("finalize manifest: %v", err)
	}
	manifest := a.RunManifest()
	if manifest == nil || len(manifest.Coverage.Completed) != 1 || len(manifest.Coverage.Failed) != 0 {
		t.Fatalf("coverage = %+v, want the group completed", manifest)
	}
}

func TestDispatchRenderedGroupBudget(t *testing.T) {
	for _, tc := range []struct {
		name       string
		main, plan string
		wantGroups int
	}{
		{"merged rules", "{{system_rule}} {{diffs}}", "", 2},
		{"plan input", "{{diffs}}", "{{system_rule}} {{diffs}}", 2},
		{"fits", "{{diffs}}", "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := makeBudgetDiffs(2)
			for i := range files {
				files[i].Diff = strings.Repeat(" line", 1000)
			}
			spy := &promptSpy{}
			a := newManifestFlowAgentWithClient(t, files, nil, spy)
			a.args.Template.GroupingMinFiles = 4
			a.args.Template.GroupingBundleLineThreshold = 200
			a.args.Template.MaxTokens = 6000
			a.args.Template.MainTask.Messages[0].Content = tc.main
			if tc.plan != "" {
				a.args.Template.PlanTask = &template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: tc.plan}}}
			}
			a.args.SystemRule = &rules.SystemRule{PathRules: []rules.PathRule{
				{Pattern: "f0.go", Rule: strings.Repeat(" alpha", 1600)},
				{Pattern: "f1.go", Rule: strings.Repeat(" beta", 1600)},
			}}
			if _, err := a.dispatchSubtasks(t.Context()); err != nil {
				t.Fatal(err)
			}
			m := finishManifestFlow(t, a)
			if len(m.Coverage.Completed) != 2 || len(a.FileGroups()) != tc.wantGroups {
				t.Fatalf("coverage=%+v groups=%+v", m.Coverage, a.FileGroups())
			}
			for _, prompt := range spy.prompts {
				if llm.CountTokens(prompt) > 4800 {
					t.Fatal("sent an oversized prompt")
				}
			}
		})
	}
}

func TestDispatchOversizedPlanGuidance(t *testing.T) {
	plan := strings.Repeat(" guidance", 5000)
	client := &fakeAgentClient{responses: []*llm.ChatResponse{{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &plan}}}}, agentTaskDoneResponse()}}
	a := newManifestFlowAgentWithClient(t, makeBudgetDiffs(2), nil, client)
	a.args.Template.MaxTokens = 5000
	a.args.Template.GroupingMinFiles = 4
	a.args.Template.GroupingBundleLineThreshold = 200
	a.args.Template.MainTask.Messages[0].Content = "{{diffs}} {{plan_guidance}}"
	a.args.Template.PlanTask = &template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "Plan {{diffs}}"}}}
	if _, err := a.dispatchSubtasks(t.Context()); err != nil {
		t.Fatal(err)
	}
	if warnings := a.Warnings(); len(warnings) != 1 || warnings[0].Type != "plan_omitted" {
		t.Fatalf("unexpected warnings: %+v", warnings)
	}
	if m := finishManifestFlow(t, a); len(m.Coverage.Completed) != 2 || len(a.FileGroups()) != 1 || client.calls != 2 {
		t.Fatalf("calls=%d groups=%+v coverage=%+v", client.calls, a.FileGroups(), m.Coverage)
	}
}

func TestRenderedSplitKeepsRelatedPairs(t *testing.T) {
	files := []model.Diff{{NewPath: "a.go"}, {NewPath: "b.go"}, {NewPath: "a_test.go"}, {NewPath: "b_test.go"}}
	analysis := analyzeGrouping(t.Context(), files, 10000)
	analysis.promptFits = func(group []model.Diff) bool { return len(group) <= 2 }
	groups := analysis.validate([]indexGroup{{"all", []int{0, 1, 2, 3}}})
	if len(groups) != 2 || fileGroupKey(groups[0].Diffs) != "a.go,a_test.go" || fileGroupKey(groups[1].Diffs) != "b.go,b_test.go" {
		t.Fatalf("split lost a pair: %v", groups)
	}
}

func TestDispatchRenderedBudgetIncludesBackgroundAndOtherFiles(t *testing.T) {
	files := makeBudgetDiffs(3)
	files[0].Diff = strings.Repeat(" code", 1000)
	files[1].Diff = files[0].Diff
	files[2].NewPath = strings.Repeat("abc/", 350) + "other.go"
	files[2].OldPath = files[2].NewPath
	a := newManifestFlowAgentWithClient(t, files, nil, &promptSpy{})
	a.args.Template.MaxTokens = 6000
	a.args.Template.MainTask.Messages[0].Content = "{{requirement_background}} {{diffs}} {{change_files}}"
	a.args.Background = strings.Repeat(" context", 2300)
	if a.groupPromptFits(files[:2]) || !a.groupPromptFits(files[:1]) {
		t.Fatal("expected only the smaller group to fit")
	}
	a.args.Background = ""
	if !a.groupPromptFits(files[:2]) {
		t.Fatal("expected the group to fit without background")
	}
}

type fakeProviderBudgetError struct{ msg string }

func (e fakeProviderBudgetError) Error() string          { return e.msg }
func (e fakeProviderBudgetError) IsBudgetExceeded() bool { return true }

type fakeProviderBudgetClient struct {
	calls atomic.Int64
	err   error
}

func (f *fakeProviderBudgetClient) CompletionsWithCtx(_ context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
	f.calls.Add(1)
	return nil, f.err
}

func assertSafeProviderBudgetWarning(t *testing.T, warnings []AgentWarning, rawSecret string) {
	t.Helper()
	var count int
	for _, w := range warnings {
		if w.Type != "provider_budget_exceeded" {
			continue
		}
		count++
		if w.Message != providerBudgetExceededReason {
			t.Errorf("provider_budget_exceeded warning message = %q, want %q", w.Message, providerBudgetExceededReason)
		}
		if rawSecret != "" && strings.Contains(w.Message, rawSecret) {
			t.Errorf("provider_budget_exceeded warning leaked raw provider error: %q", w.Message)
		}
	}
	if count != 1 {
		t.Errorf("provider_budget_exceeded warnings = %d, want 1", count)
	}
}

func TestDispatchSubtasks_GroupingBudgetExceededAbortsWithoutPerFileFallback(t *testing.T) {
	setTestHome(t, t.TempDir())
	fake := &fakeProviderBudgetClient{err: fakeProviderBudgetError{msg: "429 budget_exceeded: secret=DO_NOT_EXPOSE max budget 10.0 reached"}}
	tpl := budgetAgentTestTemplate()
	tpl.GroupingMinFiles = 2
	tpl.GroupingBundleLineThreshold = 0
	tpl.GroupingTask = &template.LlmConversation{
		Messages: []template.ChatMessage{
			{Role: "user", Content: "group {{file_list}}"},
		},
	}

	a := New(Args{
		LLMClient:        fake,
		Model:            "fake",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   4,
		Template:         tpl,
	})
	t.Cleanup(func() { _ = a.Session().Finalize() })
	a.diffs = makeBudgetDiffs(5)
	a.currentDate = "2026-01-01 09:00"
	a.args.Tools.Freeze()

	comments, err := a.dispatchSubtasks(context.Background())
	if err == nil {
		t.Fatal("expected budget error from dispatchSubtasks, got nil")
	}
	if !llm.IsBudgetExceededError(err) {
		t.Fatalf("expected error to wrap budget exceeded, got: %v", err)
	}
	if len(comments) != 0 {
		t.Fatalf("comments = %d, want 0", len(comments))
	}
	if got := fake.calls.Load(); got != 1 {
		t.Fatalf("LLM calls = %d, want 1 (grouping must not fall back to 5 per-file calls)", got)
	}
	if a.BudgetExceeded() {
		t.Error("expected BudgetExceeded()==false on provider quota error (reserved for aggregate token budget)")
	}
	assertSafeProviderBudgetWarning(t, a.Warnings(), "DO_NOT_EXPOSE")

	if err := a.finalizeManifest(); err != nil {
		t.Fatalf("finalize manifest: %v", err)
	}
	manifest := a.RunManifest()
	if manifest == nil || manifest.TerminalState != session.StateFailed {
		t.Fatalf("manifest terminal = %+v, want failed", manifest)
	}
	if got, want := len(manifest.Coverage.Failed), len(a.diffs); got != want {
		t.Fatalf("failed coverage = %d, want %d", got, want)
	}
	for _, item := range manifest.Coverage.Failed {
		if item.Classification != session.FailureProvider {
			t.Fatalf("item %s classification = %q, want provider", item.Path, item.Classification)
		}
		if item.Reason != providerBudgetExceededReason {
			t.Fatalf("item %s reason = %q, want %q", item.Path, item.Reason, providerBudgetExceededReason)
		}
	}
}

func TestDispatchSubtasks_GroupingBudgetExceededPreservesResumedFindings(t *testing.T) {
	setTestHome(t, t.TempDir())
	diffs := makeBudgetDiffs(3)
	fp := reviewItemFingerprint(session.ReviewModeRange, diffs[0])
	resume := &session.ResumeState{
		SessionID:  "prior-session",
		Model:      "fake",
		ReviewMode: session.ReviewModeRange,
		DiffFrom:   "main",
		DiffTo:     "feature",
		Items: map[string]session.ResumeItem{
			fp: {
				FilePath:    diffs[0].NewPath,
				OldPath:     diffs[0].OldPath,
				NewPath:     diffs[0].NewPath,
				Fingerprint: fp,
				Comments: []model.LlmComment{{
					Path:    diffs[0].NewPath,
					Content: "cached finding from prior run",
				}},
			},
		},
		Manifest: &session.RunManifest{
			Coverage: session.Coverage{
				Completed: []session.CoverageItem{{ItemID: fp, Fingerprint: fp}},
			},
		},
	}

	fake := &fakeProviderBudgetClient{err: fakeProviderBudgetError{msg: "429 budget_exceeded: secret=DO_NOT_EXPOSE max budget 10.0 reached"}}
	tpl := budgetAgentTestTemplate()
	tpl.GroupingMinFiles = 2
	tpl.GroupingBundleLineThreshold = 0
	tpl.GroupingTask = &template.LlmConversation{
		Messages: []template.ChatMessage{
			{Role: "user", Content: "group {{file_list}}"},
		},
	}

	a := New(Args{
		From:             "main",
		To:               "feature",
		ReviewMode:       session.ReviewModeRange,
		LLMClient:        fake,
		Model:            "fake",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   4,
		Resume:           resume,
		Template:         tpl,
	})
	t.Cleanup(func() { _ = a.Session().Finalize() })
	a.diffs = diffs
	a.currentDate = "2026-01-01 09:00"
	a.args.Tools.Freeze()

	comments, err := a.dispatchSubtasks(context.Background())
	if err == nil {
		t.Fatal("expected budget error from dispatchSubtasks, got nil")
	}
	if !llm.IsBudgetExceededError(err) {
		t.Fatalf("expected error to wrap budget exceeded, got: %v", err)
	}
	if len(comments) != 1 || comments[0].Content != "cached finding from prior run" {
		t.Fatalf("comments = %+v, want 1 preserved resumed finding", comments)
	}
	if got := fake.calls.Load(); got != 1 {
		t.Fatalf("LLM calls = %d, want 1", got)
	}
	assertSafeProviderBudgetWarning(t, a.Warnings(), "DO_NOT_EXPOSE")

	if err := a.finalizeManifest(); err != nil {
		t.Fatalf("finalize manifest: %v", err)
	}
	manifest := a.RunManifest()
	if manifest == nil || manifest.TerminalState != session.StatePartial {
		t.Fatalf("manifest terminal = %+v, want partial", manifest)
	}
	if got := len(manifest.Coverage.Reused); got != 1 {
		t.Fatalf("reused coverage = %d, want 1", got)
	}
	if got := len(manifest.Coverage.Failed); got != 2 {
		t.Fatalf("failed coverage = %d, want 2", got)
	}
	for _, item := range manifest.Coverage.Failed {
		if item.Classification != session.FailureProvider {
			t.Fatalf("item %s classification = %q, want provider", item.Path, item.Classification)
		}
		if item.Reason != providerBudgetExceededReason {
			t.Fatalf("item %s reason = %q, want %q", item.Path, item.Reason, providerBudgetExceededReason)
		}
	}
}

func TestDispatchSubtasks_SubtaskBudgetExceededCancelsRemainingGroups(t *testing.T) {
	setTestHome(t, t.TempDir())
	fake := &fakeProviderBudgetClient{err: fakeProviderBudgetError{msg: "429 budget_exceeded: secret=DO_NOT_EXPOSE max budget 10.0 reached"}}
	a := New(Args{
		LLMClient:        fake,
		Model:            "fake",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1,
		Template:         budgetAgentTestTemplate(),
	})
	t.Cleanup(func() { _ = a.Session().Finalize() })
	a.diffs = makeBudgetDiffs(6)
	a.currentDate = "2026-01-01 09:00"
	a.args.Tools.Freeze()

	_, err := a.dispatchSubtasks(context.Background())
	if err == nil {
		t.Fatal("expected budget error from dispatchSubtasks, got nil")
	}
	if !llm.IsBudgetExceededError(err) {
		t.Fatalf("expected error to wrap budget exceeded, got: %v", err)
	}
	if got := fake.calls.Load(); got != 1 {
		t.Fatalf("LLM calls = %d, want 1 (remaining 5 groups must be skipped after budget exhaustion)", got)
	}
	if a.BudgetExceeded() {
		t.Error("expected BudgetExceeded()==false on provider quota error (reserved for aggregate token budget)")
	}
	assertSafeProviderBudgetWarning(t, a.Warnings(), "DO_NOT_EXPOSE")

	if err := a.finalizeManifest(); err != nil {
		t.Fatalf("finalize manifest: %v", err)
	}
	manifest := a.RunManifest()
	if manifest == nil || manifest.TerminalState != session.StateFailed {
		t.Fatalf("manifest terminal = %+v, want failed", manifest)
	}
	if got, want := len(manifest.Coverage.Failed), len(a.diffs); got != want {
		t.Fatalf("failed coverage = %d, want %d", got, want)
	}
	for _, item := range manifest.Coverage.Failed {
		if item.Classification != session.FailureProvider {
			t.Fatalf("item %s classification = %q, want provider", item.Path, item.Classification)
		}
		if item.Reason != providerBudgetExceededReason {
			t.Fatalf("item %s reason = %q, want %q", item.Path, item.Reason, providerBudgetExceededReason)
		}
	}
}

type fakePartialThenProviderBudgetClient struct {
	calls atomic.Int64
	path  string
	err   error
}

func (f *fakePartialThenProviderBudgetClient) CompletionsWithCtx(_ context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
	if f.calls.Add(1) == 1 {
		return &llm.ChatResponse{
			Choices: []llm.Choice{{
				Message: llm.ResponseMessage{Role: "assistant", ToolCalls: []llm.ToolCall{
					{ID: "1", Type: "function", Function: llm.FunctionCall{
						Name:      "code_comment",
						Arguments: `{"comments":[{"path":"` + f.path + `","content":"finding before quota exhaustion"}]}`,
					}},
					{ID: "2", Type: "function", Function: llm.FunctionCall{Name: "task_done", Arguments: "{}"}},
				}},
				FinishReason: "tool_calls",
			}},
			Model: "fake",
			Usage: &llm.UsageInfo{PromptTokens: 100, TotalTokens: 100},
		}, nil
	}
	return nil, f.err
}

func TestDispatchSubtasks_PartialSuccessThenProviderBudgetExceededClassifiesProvider(t *testing.T) {
	setTestHome(t, t.TempDir())
	diffs := makeBudgetDiffs(4)
	fake := &fakePartialThenProviderBudgetClient{
		path: diffs[0].NewPath,
		err:  fakeProviderBudgetError{msg: "429 insufficient_quota: secret=DO_NOT_EXPOSE quota exhausted"},
	}
	collector := tool.NewCommentCollector()
	reg := tool.NewRegistry()
	reg.Register(&tool.CodeCommentProvider{Collector: collector})

	a := New(Args{
		LLMClient:        fake,
		Model:            "fake",
		CommentCollector: collector,
		Tools:            reg,
		MaxConcurrency:   1,
		SkipFilter:       true,
		Template:         budgetAgentTestTemplate(),
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "task_done", Description: "done"}},
			{Type: "function", Function: llm.FunctionDef{Name: "code_comment", Description: "comment"}},
		},
	})
	t.Cleanup(func() { _ = a.Session().Finalize() })
	a.diffs = diffs
	a.currentDate = "2026-01-01 09:00"
	a.args.Tools.Freeze()

	comments, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}
	if got := fake.calls.Load(); got != 2 {
		t.Fatalf("LLM calls = %d, want 2 (1 completed group + 1 quota failure; remaining 2 skipped)", got)
	}
	if len(comments) != 1 || comments[0].Content != "finding before quota exhaustion" {
		t.Fatalf("comments = %+v, want 1 finding from completed group", comments)
	}
	if a.BudgetExceeded() {
		t.Error("expected BudgetExceeded()==false on provider quota error (reserved for aggregate token budget)")
	}
	assertSafeProviderBudgetWarning(t, a.Warnings(), "DO_NOT_EXPOSE")

	if err := a.finalizeManifest(); err != nil {
		t.Fatalf("finalize manifest: %v", err)
	}
	manifest := a.RunManifest()
	if manifest == nil || manifest.TerminalState != session.StatePartial {
		t.Fatalf("manifest terminal = %+v, want partial", manifest)
	}
	if got := len(manifest.Coverage.Completed); got != 1 {
		t.Fatalf("completed coverage = %d, want 1", got)
	}
	if got := len(manifest.Coverage.Failed); got != 3 {
		t.Fatalf("failed coverage = %d, want 3", got)
	}
	for _, item := range manifest.Coverage.Failed {
		if item.Classification != session.FailureProvider {
			t.Fatalf("item %s classification = %q, want provider (must not use budget and mask non-zero exit)", item.Path, item.Classification)
		}
		if item.Reason != providerBudgetExceededReason {
			t.Fatalf("item %s reason = %q, want %q", item.Path, item.Reason, providerBudgetExceededReason)
		}
	}
}

func TestDispatchSubtasks_PlanBudgetExceededAbortsWithoutMainTask(t *testing.T) {
	setTestHome(t, t.TempDir())
	fake := &fakeProviderBudgetClient{err: fakeProviderBudgetError{msg: "429 budget_exceeded: max budget 10.0 reached"}}
	tpl := budgetAgentTestTemplate()
	tpl.PlanModeLineThreshold = 0
	tpl.PlanModeGroupLineThreshold = 0
	tpl.PlanTask = &template.LlmConversation{
		Messages: []template.ChatMessage{
			{Role: "user", Content: "plan {{diffs}}"},
		},
	}

	a := New(Args{
		LLMClient:        fake,
		Model:            "fake",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1,
		Template:         tpl,
	})
	t.Cleanup(func() { _ = a.Session().Finalize() })
	a.diffs = makeBudgetDiffs(4)
	a.currentDate = "2026-01-01 09:00"
	a.args.Tools.Freeze()

	_, err := a.dispatchSubtasks(context.Background())
	if err == nil || !llm.IsBudgetExceededError(err) {
		t.Fatalf("expected budget exceeded error, got: %v", err)
	}
	if got := fake.calls.Load(); got != 1 {
		t.Fatalf("LLM calls = %d, want 1 (plan budget error must not fall through to main task or other groups)", got)
	}
	if a.BudgetExceeded() {
		t.Error("expected BudgetExceeded()==false on provider quota error (reserved for aggregate token budget)")
	}
}

func TestDispatchSubtasks_LaterRoundProviderBudgetExceededCancelsRemainingGroups(t *testing.T) {
	setTestHome(t, t.TempDir())
	diffs := makeBudgetDiffs(4)
	fake := &fakePartialThenProviderBudgetClient{
		path: diffs[0].NewPath,
		err:  fakeProviderBudgetError{msg: "429 budget_exceeded: secret=DO_NOT_EXPOSE quota exhausted"},
	}
	collector := tool.NewCommentCollector()
	reg := tool.NewRegistry()
	reg.Register(&tool.CodeCommentProvider{Collector: collector})

	tpl := budgetAgentTestTemplate()
	tpl.MaxReviewRounds = 2
	a := New(Args{
		LLMClient:        fake,
		Model:            "fake",
		CommentCollector: collector,
		Tools:            reg,
		MaxConcurrency:   1,
		SkipFilter:       true,
		Template:         tpl,
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "task_done", Description: "done"}},
			{Type: "function", Function: llm.FunctionDef{Name: "code_comment", Description: "comment"}},
		},
	})
	t.Cleanup(func() { _ = a.Session().Finalize() })
	a.diffs = diffs
	a.currentDate = "2026-01-01 09:00"
	a.args.Tools.Freeze()

	comments, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}
	if got := fake.calls.Load(); got != 2 {
		t.Fatalf("LLM calls = %d, want 2 (round 1 completed + round 2 quota failure; remaining 3 groups must be skipped)", got)
	}
	if len(comments) != 1 || comments[0].Content != "finding before quota exhaustion" {
		t.Fatalf("comments = %+v, want 1 preserved round-1 finding", comments)
	}
	if a.BudgetExceeded() {
		t.Error("expected BudgetExceeded()==false on provider quota error")
	}
	assertSafeProviderBudgetWarning(t, a.Warnings(), "DO_NOT_EXPOSE")
	var roundWarn int
	for _, w := range a.Warnings() {
		if w.Type == "review_round_failed" {
			roundWarn++
			if strings.Contains(w.Message, "DO_NOT_EXPOSE") {
				t.Errorf("review_round_failed warning leaked raw provider error: %q", w.Message)
			}
		}
	}
	if roundWarn != 1 {
		t.Errorf("review_round_failed warnings = %d, want 1", roundWarn)
	}

	if err := a.finalizeManifest(); err != nil {
		t.Fatalf("finalize manifest: %v", err)
	}
	manifest := a.RunManifest()
	if manifest == nil || manifest.TerminalState != session.StatePartial {
		t.Fatalf("manifest terminal = %+v, want partial", manifest)
	}
	if got := len(manifest.Coverage.Completed); got != 1 {
		t.Fatalf("completed coverage = %d, want 1", got)
	}
	if got := len(manifest.Coverage.Failed); got != 3 {
		t.Fatalf("failed coverage = %d, want 3", got)
	}
	for _, item := range manifest.Coverage.Failed {
		if item.Classification != session.FailureProvider {
			t.Fatalf("item %s classification = %q, want provider", item.Path, item.Classification)
		}
		if item.Reason != providerBudgetExceededReason {
			t.Fatalf("item %s reason = %q, want %q", item.Path, item.Reason, providerBudgetExceededReason)
		}
	}
}

type fakeLaterRoundOrdinaryErrorClient struct {
	calls atomic.Int64
	path  string
}

func (f *fakeLaterRoundOrdinaryErrorClient) CompletionsWithCtx(_ context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
	switch f.calls.Add(1) {
	case 1:
		return &llm.ChatResponse{
			Choices: []llm.Choice{{
				Message: llm.ResponseMessage{Role: "assistant", ToolCalls: []llm.ToolCall{
					{ID: "1", Type: "function", Function: llm.FunctionCall{
						Name:      "code_comment",
						Arguments: `{"comments":[{"path":"` + f.path + `","content":"round 1 finding"}]}`,
					}},
					{ID: "2", Type: "function", Function: llm.FunctionCall{Name: "task_done", Arguments: "{}"}},
				}},
				FinishReason: "tool_calls",
			}},
			Model: "fake",
			Usage: &llm.UsageInfo{PromptTokens: 100, TotalTokens: 100},
		}, nil
	case 2:
		return nil, errors.New("transient round-2 error")
	default:
		return &llm.ChatResponse{
			Choices: []llm.Choice{{
				Message: llm.ResponseMessage{Role: "assistant", ToolCalls: []llm.ToolCall{
					{ID: "1", Type: "function", Function: llm.FunctionCall{Name: "task_done", Arguments: "{}"}},
				}},
				FinishReason: "tool_calls",
			}},
			Model: "fake",
			Usage: &llm.UsageInfo{PromptTokens: 100, TotalTokens: 100},
		}, nil
	}
}

func TestDispatchSubtasks_LaterRoundOrdinaryErrorContinuesRemainingGroups(t *testing.T) {
	setTestHome(t, t.TempDir())
	diffs := makeBudgetDiffs(2)
	fake := &fakeLaterRoundOrdinaryErrorClient{path: diffs[0].NewPath}
	collector := tool.NewCommentCollector()
	reg := tool.NewRegistry()
	reg.Register(&tool.CodeCommentProvider{Collector: collector})

	tpl := budgetAgentTestTemplate()
	tpl.MaxReviewRounds = 2
	a := New(Args{
		LLMClient:        fake,
		Model:            "fake",
		CommentCollector: collector,
		Tools:            reg,
		MaxConcurrency:   1,
		SkipFilter:       true,
		Template:         tpl,
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "task_done", Description: "done"}},
			{Type: "function", Function: llm.FunctionDef{Name: "code_comment", Description: "comment"}},
		},
	})
	t.Cleanup(func() { _ = a.Session().Finalize() })
	a.diffs = diffs
	a.currentDate = "2026-01-01 09:00"
	a.args.Tools.Freeze()

	comments, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}
	if got := fake.calls.Load(); got != 3 {
		t.Fatalf("LLM calls = %d, want 3 (group 0 round 1+2, then group 1 round 1)", got)
	}
	if len(comments) != 1 || comments[0].Content != "round 1 finding" {
		t.Fatalf("comments = %+v, want 1 preserved round-1 finding", comments)
	}
	for _, w := range a.Warnings() {
		if w.Type == "provider_budget_exceeded" {
			t.Fatalf("unexpected provider_budget_exceeded warning on ordinary error: %+v", w)
		}
	}

	if err := a.finalizeManifest(); err != nil {
		t.Fatalf("finalize manifest: %v", err)
	}
	manifest := a.RunManifest()
	if manifest == nil || manifest.TerminalState != session.StateComplete {
		t.Fatalf("manifest terminal = %+v, want complete", manifest)
	}
	if got := len(manifest.Coverage.Completed); got != 2 {
		t.Fatalf("completed coverage = %d, want 2", got)
	}
}
