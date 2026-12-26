// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"context"
	"slices"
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

func TestBudgetGate_ResumeKeepsLaterCheckpoints(t *testing.T) {
	const small = "package p\n"
	want := []model.LlmComment{{Path: "b.go", Content: "first"}, {Path: "d.go", Content: "second"}}
	resume := &session.ResumeState{SessionID: "previous-scan", Items: make(map[string]session.ResumeItem)}
	byPath := groupCommentsByPath(want)
	for _, path := range []string{"b.go", "d.go", "f.go"} {
		fp := scanItemFingerprint(model.ScanItem{Path: path, Content: small})
		resume.Items[fp] = session.ResumeItem{FilePath: path, Fingerprint: fp, Comments: byPath[path]}
	}

	// The large file stops dispatch in batch one. In batch two, e.go would
	// fit but must stay pending, while the clean f.go still needs a checkpoint.
	for _, tc := range []struct {
		blocked   string
		wantCalls int
	}{
		{"a.go", 0}, // Restored findings alone must not start dedup or summary.
		{"c.go", 1}, // The finding before the stop already warrants a summary.
	} {
		t.Run(tc.blocked, func(t *testing.T) {
			repo := initTestRepo(t)
			writeFile(t, repo, tc.blocked, []byte(small+strings.Repeat("var _ = 1\n", 100)))
			for _, path := range []string{"b.go", "d.go", "e.go", "f.go"} {
				writeFile(t, repo, path, []byte(small))
			}
			gitCommit(t, repo, "init")

			tpl, err := template.LoadScanDefault()
			if err != nil {
				t.Fatal(err)
			}
			tpl.BatchStrategy = string(BatchByLanguage)
			tpl.BatchSize = 3
			tpl.DedupMinComments = 2
			tpl.ProjectSummaryTask.Messages = []template.ChatMessage{{Role: "user", Content: "{{all_comments}}"}}
			client := &fakeScanClient{}
			a := NewAgent(Args{
				RepoDir:         repo,
				Template:        *tpl,
				LLMClient:       client,
				MaxConcurrency:  1,
				Resume:          resume,
				MaxTokensBudget: estimateFileTokens(model.ScanItem{Content: small}, func(model.ScanItem) bool { return false }),
				Session:         session.New(repo, "main", "test", session.SessionOptions{ReviewMode: session.ReviewModeFullScan}),
			})
			comments, err := a.Run(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(comments, want) {
				t.Errorf("comments = %+v, want %+v", comments, want)
			}
			if client.calls != tc.wantCalls {
				t.Errorf("LLM calls = %d, want %d", client.calls, tc.wantCalls)
			}
			if tc.wantCalls == 1 {
				client.assertUserMessage(t, buildSummaryCommentsList(want))
			}
			if w := a.Warnings(); !a.BudgetExceeded() || len(w) != 1 || w[0].Type != "token_budget_reached" || w[0].File != tc.blocked {
				t.Errorf("budget exceeded = %v, warnings = %+v, want one budget stop at %s", a.BudgetExceeded(), w, tc.blocked)
			}

			next, err := session.LoadResumeState(repo, a.SessionID())
			if err != nil {
				t.Fatal(err)
			}
			if info := a.ResumeInfo(); info == nil || info.ReusedFiles != 3 || len(next.Items) != 3 {
				t.Errorf("resume = %+v, saved items = %+v, want three reused checkpoints", info, next.Items)
			}
			for fp, saved := range resume.Items {
				if got, ok := next.Item(fp); !ok || !slices.Equal(got.Comments, saved.Comments) {
					t.Errorf("checkpoint for %s = %+v, want %+v", saved.FilePath, got, saved)
				}
			}
		})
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
			budget := estimateFileTokens(item, func(model.ScanItem) bool { return testCase.includePlan })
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
			dispatched, skipped, checkpoints, err := agent.dispatchBatch(t.Context(), 0, []model.ScanItem{item})
			if err != nil {
				t.Fatalf("dispatchBatch: %v", err)
			}
			if dispatched != testCase.wantDispatched || int64(len(checkpoints)) != testCase.wantDispatched {
				t.Errorf("dispatched=%d, checkpoints=%d, want both %d", dispatched, len(checkpoints), testCase.wantDispatched)
			}
			if budgetHit := len(skipped) > 0; budgetHit != testCase.wantBudgetHit || agent.BudgetExceeded() != testCase.wantBudgetHit {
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
