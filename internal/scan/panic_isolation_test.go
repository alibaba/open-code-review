// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

// panicScanClient simulates an LLM request that panics (e.g. a nil SDK
// response reaching the response mapping): the llm client boundary recovers,
// finalizes, and re-raises, so the panic surfaces inside the per-file
// goroutine exactly as a real mapping panic would.
type panicScanClient struct {
	calls int64
}

func (c *panicScanClient) CompletionsWithCtx(_ context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
	atomic.AddInt64(&c.calls, 1)
	panic("nil SDK response in CompletionsWithCtx")
}

// TestDispatchBatch_PanicIsolatedPerFile verifies that a panicking review of
// one file is converted into that file's failure and the remaining files in
// the batch still run, instead of the panic terminating the process.
func TestDispatchBatch_PanicIsolatedPerFile(t *testing.T) {
	client := &panicScanClient{}

	tpl := makeTemplateWithFullScan()
	tpl.MaxTokens = 100000

	a := NewAgent(Args{
		Template:         tpl,
		LLMClient:        client,
		Model:            "test",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   2,
		SkipPlan:         true,
		SkipDedup:        true,
		SkipSummary:      true,
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
	a.currentDate = "2026-06-26"
	a.args.Tools.Freeze()

	items := []model.ScanItem{
		{Path: "a.go", Content: "package a", LineCount: 1},
		{Path: "b.go", Content: "package b", LineCount: 1},
		{Path: "c.go", Content: "package c", LineCount: 1},
	}

	t.Cleanup(func() {
		if err := a.Session().Finalize(); err != nil {
			t.Errorf("Finalize: %v", err)
		}
	})

	dispatched, budgetHit, checkpoints, err := a.dispatchBatch(context.Background(), 0, items)
	if err != nil {
		t.Fatalf("dispatchBatch: %v", err)
	}
	if dispatched != int64(len(items)) {
		t.Errorf("dispatched = %d, want %d", dispatched, len(items))
	}
	if budgetHit {
		t.Error("budgetHit = true, want false")
	}
	if len(checkpoints) != 0 {
		t.Errorf("checkpoints = %d, want 0 (every file panicked)", len(checkpoints))
	}
	// Without per-file isolation the first panic would kill the process
	// before the other two files ever ran.
	if calls := atomic.LoadInt64(&client.calls); calls != int64(len(items)) {
		t.Errorf("LLM calls = %d, want %d (a panic in one file must not stop the others)", calls, len(items))
	}
	if failed := atomic.LoadInt64(&a.subtaskFailed); failed != int64(len(items)) {
		t.Errorf("subtaskFailed = %d, want %d", failed, len(items))
	}
}
