// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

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

type heldBudgetClient struct {
	fakeBudgetClient
	release <-chan struct{}
}

func (c *heldBudgetClient) CompletionsWithCtx(ctx context.Context, req llm.ChatRequest) (*llm.ChatResponse, error) {
	<-c.release
	return c.fakeBudgetClient.CompletionsWithCtx(ctx, req)
}

func TestBudgetGate_RechecksAfterWaitingForSlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const firstCallTokens = 50_000
		release := make(chan struct{})
		client := &heldBudgetClient{
			fakeBudgetClient: fakeBudgetClient{perCallTokens: firstCallTokens},
			release:          release,
		}
		items := makeScanItems(2)
		a := NewAgent(Args{
			MainToolDefs:     []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
			Template:         budgetTestTemplate(),
			LLMClient:        client,
			CommentCollector: tool.NewCommentCollector(),
			Tools:            tool.NewRegistry(),
			MaxConcurrency:   1,
			MaxTokensBudget:  firstCallTokens + estimateFileTokens(items[1], func(model.ScanItem) bool { return false }) - 1,
			Session:          session.New(t.TempDir(), "main", "test", session.SessionOptions{ReviewMode: session.ReviewModeFullScan}),
			SkipPlan:         true, SkipDedup: true, SkipSummary: true,
		})
		a.args.Tools.Freeze()
		type result struct {
			dispatched int64
			hit        bool
			err        error
		}
		done := make(chan result, 1)
		go func() {
			dispatched, hit, _, err := a.dispatchBatch(t.Context(), 0, items)
			done <- result{dispatched, hit, err}
		}()
		synctest.Wait()
		close(release)
		got := <-done
		if got.err != nil || !got.hit || got.dispatched != 1 || atomic.LoadInt64(&client.calls) != 1 {
			t.Fatalf("after waiting for the slot: dispatched=%d, budgetHit=%v, requests=%d, error=%v",
				got.dispatched, got.hit, atomic.LoadInt64(&client.calls), got.err)
		}
	})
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
