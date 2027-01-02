// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

// fakeBudgetClient returns a task_done tool call on every request and
// reports a fixed token usage, so each file completes in exactly one round
// and consumes a predictable number of tokens. Used to drive the budget
// gate deterministically.
type fakeBudgetClient struct {
	perCallTokens int64
	calls         int64 // atomic
}

func (f *fakeBudgetClient) CompletionsWithCtx(_ context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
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
		Usage: &llm.UsageInfo{
			PromptTokens:     f.perCallTokens,
			CompletionTokens: 0,
			TotalTokens:      f.perCallTokens,
		},
	}, nil
}

func budgetTestTemplate() template.ScanTemplate {
	return template.ScanTemplate{
		MaxTokens:           100000,
		MaxToolRequestTimes: 5,
		MainTask: template.LlmConversation{
			Messages: []template.ChatMessage{
				{Role: "system", Content: "scan"},
				{Role: "user", Content: "review {{file_content}}"},
			},
		},
	}
}

func makeScanItems(n int) []model.ScanItem {
	items := make([]model.ScanItem, n)
	for i := range items {
		items[i] = model.ScanItem{
			Path:      "f" + string(rune('0'+i)) + ".go",
			Content:   "package x\n",
			LineCount: 1,
		}
	}
	return items
}

// TestBudgetGate_StopsBeforeExceeding verifies the per-file gate stops
// dispatch once the running token total + next-file look-ahead would blow
// the budget — overrun is bounded by at most (concurrency) in-flight files,
// not a whole batch.
func TestBudgetGate_StopsBeforeExceeding(t *testing.T) {
	const perCall = 50_000
	fake := &fakeBudgetClient{perCallTokens: perCall}

	a := NewAgent(Args{
		MainToolDefs:     []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
		Template:         budgetTestTemplate(),
		LLMClient:        fake,
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1, // serialize so the gate is deterministic
		MaxTokensBudget:  120_000,
		Session:          session.New(t.TempDir(), "main", "test", session.SessionOptions{ReviewMode: session.ReviewModeFullScan}),
		SkipPlan:         true,
		SkipDedup:        true,
		SkipSummary:      true,
	})
	a.items = makeScanItems(10)
	a.args.Tools.Freeze()

	if _, err := a.dispatchSubtasks(context.Background()); err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}

	// Budget 120K, each file ~50K actual. estimateFileTokens for a 1-line
	// file is dominated by promptOverhead×rounds, so the look-ahead will be
	// large; the gate should stop well before all 10 files run.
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
}

func TestBudgetGate_SkipsEmptyFileBeforeLookAhead(t *testing.T) {
	repo := initTestRepo(t)
	item := model.ScanItem{Path: "main.go", Content: "package main\n", LineCount: 1}
	// The empty file sorts first and would pass the gate with a zero estimate.
	writeFile(t, repo, "empty.go", nil)
	writeFile(t, repo, item.Path, []byte(item.Content))
	gitCommit(t, repo, "init")

	client := &fakeBudgetClient{perCallTokens: 10}
	noPlan := func(model.ScanItem) bool { return false }
	a := NewAgent(Args{
		RepoDir:         repo,
		Template:        budgetTestTemplate(),
		LLMClient:       client,
		MainToolDefs:    []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
		MaxTokensBudget: estimateFile(nil, item, noPlan).TotalTokens - 1,
		SkipPlan:        true,
		SkipDedup:       true,
		SkipSummary:     true,
	})
	if _, err := a.Run(t.Context()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if calls := atomic.LoadInt64(&client.calls); calls != 0 {
		t.Errorf("model called %d time(s), want 0", calls)
	}
	if !a.BudgetExceeded() {
		t.Error("expected the budget to stop dispatch before main.go")
	}
	warnings := a.Warnings()
	if len(warnings) != 1 || warnings[0].Type != "token_budget_reached" || warnings[0].File != item.Path {
		t.Errorf("warnings = %+v, want token_budget_reached for %s", warnings, item.Path)
	}
}

func TestBudgetGate_PlanThreshold(t *testing.T) {
	for _, testCase := range []struct {
		name           string
		lineCount      int
		includePlan    bool
		wantBudgetHit  bool
		wantDispatched int64
		wantCalls      int64
	}{
		{name: "small file fits main-only budget", lineCount: 199, wantDispatched: 1, wantCalls: 1},
		{name: "boundary file needs plan budget", lineCount: 200, wantBudgetHit: true},
		{name: "boundary file fits plan and main budget", lineCount: 200, includePlan: true, wantDispatched: 1, wantCalls: 2},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			scanTemplate, err := template.LoadScanDefault()
			if err != nil {
				t.Fatalf("LoadScanDefault: %v", err)
			}
			item := model.ScanItem{
				Path:      "fixture.go",
				Content:   "package fixture\n" + strings.Repeat("var _ = 1\n", testCase.lineCount-1),
				LineCount: testCase.lineCount,
			}
			budget := estimateFile(nil, item, func(model.ScanItem) bool { return testCase.includePlan }).TotalTokens
			client := &fakeBudgetClient{}
			agent := NewAgent(Args{
				MainToolDefs:    []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
				Template:        *scanTemplate,
				LLMClient:       client,
				MaxConcurrency:  1,
				MaxTokensBudget: budget,
				Session:         session.New(t.TempDir(), "main", "test", session.SessionOptions{ReviewMode: session.ReviewModeFullScan}),
			})
			t.Cleanup(func() {
				if err := agent.Session().Finalize(); err != nil {
					t.Errorf("Finalize: %v", err)
				}
			})
			agent.args.Tools.Freeze()
			dispatched, budgetHit, checkpoints, err := agent.dispatchBatch(t.Context(), 0, []model.ScanItem{item})
			if err != nil {
				t.Fatalf("dispatchBatch: %v", err)
			}
			if dispatched != testCase.wantDispatched || int64(len(checkpoints)) != testCase.wantDispatched {
				t.Errorf("dispatched=%d, checkpoints=%d, want both %d", dispatched, len(checkpoints), testCase.wantDispatched)
			}
			if budgetHit != testCase.wantBudgetHit || agent.BudgetExceeded() != testCase.wantBudgetHit {
				t.Errorf("budgetHit=%v, BudgetExceeded=%v, want both %v", budgetHit, agent.BudgetExceeded(), testCase.wantBudgetHit)
			}
			if calls := atomic.LoadInt64(&client.calls); calls != testCase.wantCalls {
				t.Errorf("LLM calls = %d, want %d", calls, testCase.wantCalls)
			}
		})
	}
}

// TestBudgetGate_Unlimited verifies MaxTokensBudget=0 runs every file.
func TestBudgetGate_Unlimited(t *testing.T) {
	fake := &fakeBudgetClient{perCallTokens: 50_000}
	a := NewAgent(Args{
		MainToolDefs:     []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
		Template:         budgetTestTemplate(),
		LLMClient:        fake,
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1,
		MaxTokensBudget:  0, // unlimited
		Session:          session.New(t.TempDir(), "main", "test", session.SessionOptions{ReviewMode: session.ReviewModeFullScan}),
		SkipPlan:         true,
		SkipDedup:        true,
		SkipSummary:      true,
	})
	a.items = makeScanItems(5)
	a.args.Tools.Freeze()

	if _, err := a.dispatchSubtasks(context.Background()); err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}
	if calls := atomic.LoadInt64(&fake.calls); calls != 5 {
		t.Errorf("unlimited budget should run all 5 files, ran %d", calls)
	}
}

func TestBudgetGate_PreservesReusedCheckpointsAcrossBatches(t *testing.T) {
	repoDir := t.TempDir()
	items := []model.ScanItem{
		{Path: "a.go", Content: "package p\nvar A = 1\n", LineCount: 2},
		{Path: "b.go", Content: "package p\nfunc B() int { return 2 }\n", LineCount: 2},
		{Path: "c.go", Content: "package p\nvar C = 3\n", LineCount: 2},
		{Path: "d.go", Content: "package p\nvar D = 4\n", LineCount: 2},
		{Path: "e.go", Content: "package p\nfunc E() int { return 5 }\n", LineCount: 2},
	}
	bFinding := model.LlmComment{Path: "b.go", Content: "finding in b"}
	bFindingTwo := model.LlmComment{Path: "b.go", Content: "second finding in b"}
	eFinding := model.LlmComment{Path: "e.go", Content: "finding in e"}
	resumeItems := map[string]session.ResumeItem{
		scanItemFingerprint(items[1]): {
			FilePath:    items[1].Path,
			OldPath:     items[1].Path,
			NewPath:     items[1].Path,
			Fingerprint: scanItemFingerprint(items[1]),
			Comments:    []model.LlmComment{bFinding, bFindingTwo},
		},
		scanItemFingerprint(items[2]): {
			FilePath:    items[2].Path,
			OldPath:     items[2].Path,
			NewPath:     items[2].Path,
			Fingerprint: scanItemFingerprint(items[2]),
		},
		scanItemFingerprint(items[4]): {
			FilePath:    items[4].Path,
			OldPath:     items[4].Path,
			NewPath:     items[4].Path,
			Fingerprint: scanItemFingerprint(items[4]),
			Comments:    []model.LlmComment{eFinding},
		},
	}
	resume := &session.ResumeState{
		SessionID:  "parent-session",
		Model:      "test",
		ReviewMode: session.ReviewModeFullScan,
		Items:      resumeItems,
	}
	tpl := budgetTestTemplate()
	tpl.BatchStrategy = string(BatchByLanguage)
	tpl.BatchSize = 2
	tpl.DedupMinComments = 2
	tpl.DedupTask = &template.LlmConversation{
		Messages: []template.ChatMessage{
			{Role: "user", Content: "dedup {{batch_comments}}"},
		},
	}

	fake := &fakeBudgetClient{perCallTokens: 1000}
	noPlan := func(model.ScanItem) bool { return false }
	sh := session.New(repoDir, "main", "test", session.SessionOptions{
		ReviewMode:  session.ReviewModeFullScan,
		ResumedFrom: resume.SessionID,
	})
	a := NewAgent(Args{
		RepoDir:          repoDir,
		MainToolDefs:     []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
		Template:         tpl,
		LLMClient:        fake,
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1,
		MaxTokensBudget:  estimateFile(nil, items[0], noPlan).TotalTokens - 1,
		Session:          sh,
		Resume:           resume,
		SkipPlan:         true,
		SkipSummary:      true,
	})
	a.items = items
	a.args.Tools.Freeze()

	comments, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}
	if err := sh.Finalize(); err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	if calls := atomic.LoadInt64(&fake.calls); calls != 0 {
		t.Errorf("LLM calls = %d, want 0 after budget stop", calls)
	}
	if !a.BudgetExceeded() {
		t.Error("BudgetExceeded() = false, want true")
	}
	warnings := a.Warnings()
	if len(warnings) != 1 || warnings[0].Type != "token_budget_reached" || warnings[0].File != "a.go" {
		t.Errorf("warnings = %+v, want single token_budget_reached warning for a.go", warnings)
	}
	if len(comments) != 3 {
		t.Fatalf("comments = %+v, want 3 reused comments", comments)
	}
	saved, err := session.LoadResumeState(repoDir, sh.SessionID)
	if err != nil {
		t.Fatalf("LoadResumeState: %v", err)
	}
	for _, wantIdx := range []int{1, 2, 4} {
		it := items[wantIdx]
		if _, ok := saved.Item(scanItemFingerprint(it)); !ok {
			t.Errorf("saved resume state missing reused checkpoint for %s", it.Path)
		}
	}
	if _, ok := saved.Item(scanItemFingerprint(items[0])); ok {
		t.Errorf("saved resume state unexpectedly contains skipped file %s", items[0].Path)
	}
	if _, ok := saved.Item(scanItemFingerprint(items[3])); ok {
		t.Errorf("saved resume state unexpectedly contains skipped file %s", items[3].Path)
	}
}
