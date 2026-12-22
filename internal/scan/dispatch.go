// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewplan"
	"github.com/alibaba/open-code-review/internal/stdout"
	"github.com/alibaba/open-code-review/internal/telemetry"
)

// Run batches sequentially to keep similar prompts close together for cache
// reuse. Files within each batch can still run concurrently.
func (a *Agent) dispatchSubtasks(ctx context.Context) ([]model.LlmComment, error) {
	startTime := time.Now()
	defer func() {
		telemetry.RecordReviewDuration(ctx, time.Since(startTime))
	}()

	if len(a.items) == 0 {
		return []model.LlmComment{}, nil
	}

	atomic.StoreInt64(&a.subtaskFailed, 0)
	a.indexItems()
	a.initResumeInfo(a.items)

	strategy := a.resolveBatchStrategy()
	batches := groupBatches(a.items, strategy, a.args.Template.BatchSize)
	fmt.Fprintf(stdout.Writer(), "[ocr] scan dispatch: %d batch(es) by %s strategy\n", len(batches), strategy)

	var dispatched, reused int64
	for bi, batch := range batches {
		if err := ctx.Err(); err != nil {
			return a.args.CommentCollector.Comments(), err
		}
		// Snapshot the collector so we can isolate comments added by *this*
		// batch and feed them into the per-batch dedup hook.
		batchStart := a.args.CommentCollector.Snapshot()

		n, budgetHit, checkpoints, err := a.dispatchBatch(ctx, bi, batch)
		dispatched += n
		for _, checkpoint := range checkpoints {
			if checkpoint.reused {
				reused++
			}
		}
		if err != nil {
			// ctx cancelled mid-batch: stop scheduling further batches but
			// still return whatever we've collected so far.
			// Persist completed items so the next resume does not scan them again.
			a.recordBatchCheckpoints(checkpoints, batchStart, nil)
			return a.args.CommentCollector.Comments(), err
		}

		// Drain async comment workers BEFORE dedup so all of this batch's
		// comments are visible. recordBatchCheckpoints has its own Await for
		// checkpoint correctness; this one keeps the dedup input complete.
		// CommentWorkerPool.Await is cumulative across batches - that is fine
		// since batches are sequential here.
		if a.args.CommentWorkerPool != nil {
			a.args.CommentWorkerPool.Await()
		}

		dedupCheckpoints := a.maybeRunDedup(ctx, bi, batchStart)
		a.recordBatchCheckpoints(checkpoints, batchStart, dedupCheckpoints)

		// The per-file budget gate inside dispatchBatch tripped — stop
		// scheduling any remaining batches.
		if budgetHit {
			break
		}
	}

	failed := atomic.LoadInt64(&a.subtaskFailed)
	if failed > 0 && failed == dispatched && reused == 0 {
		return a.args.CommentCollector.Comments(), fmt.Errorf("all %d file scan(s) failed — check your LLM configuration and API key", dispatched)
	}
	return a.args.CommentCollector.Comments(), nil
}

// resolveBatchStrategy reads the strategy from the scan template, defaulting
// to BatchNone for unrecognized / empty values.
func (a *Agent) resolveBatchStrategy() BatchStrategy {
	return parseBatchStrategy(a.args.Template.BatchStrategy)
}

// dispatchBatch fans out the files of a single batch concurrently and
// blocks until they all finish (or ctx is cancelled). Returns the number
// of files dispatched, whether the token budget was hit mid-batch, the
// completed/reused files whose checkpoints need recording, and ctx.Err()
// if cancelled.
//
// Reuse precedes budget admission, which in turn precedes slot acquisition.
func (a *Agent) dispatchBatch(ctx context.Context, batchIdx int, batch []model.ScanItem) (int64, bool, []batchCheckpoint, error) {
	concurrency := a.args.MaxConcurrency
	if concurrency <= 0 {
		concurrency = 8
	}
	sem := make(chan struct{}, concurrency)
	timeout := time.Duration(a.args.ConcurrentTaskTimeout) * time.Minute

	var (
		wg            sync.WaitGroup
		dispatched    int64
		budgetHit     bool
		checkpointsMu sync.Mutex
		checkpoints   []batchCheckpoint
	)

	record := func(checkpoint batchCheckpoint) {
		checkpointsMu.Lock()
		checkpoints = append(checkpoints, checkpoint)
		checkpointsMu.Unlock()
	}
	for _, it := range batch {
		fingerprint := a.scanItemFingerprint(it)
		if item, ok := a.resumeItem(fingerprint); ok {
			for _, cm := range item.Comments {
				a.args.CommentCollector.Add(cm)
			}
			record(batchCheckpoint{item: it, reused: true, originalComments: item.Comments})
			continue
		}
		if !a.admitFile(batchIdx, it) {
			budgetHit = true
			break
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return dispatched, budgetHit, checkpoints, ctx.Err()
		}
		dispatched++
		wg.Go(func() {
			defer func() { <-sem }()
			fileCtx := ctx
			if timeout > 0 {
				var cancel context.CancelFunc
				fileCtx, cancel = context.WithTimeout(ctx, timeout)
				defer cancel()
			}
			if a.runFile(fileCtx, batchIdx, it, fingerprint) {
				record(batchCheckpoint{item: it})
			}
		})
	}
	wg.Wait()
	return dispatched, budgetHit, checkpoints, nil
}

func (a *Agent) admitFile(batchIdx int, it model.ScanItem) bool {
	budget := a.args.MaxTokensBudget
	if budget <= 0 {
		return true
	}
	used := a.runner.TotalTokensUsed()
	projected := used + estimateFile(a.tokenCounts, it, a.planEnabledFor).TotalTokens
	if projected <= budget {
		return true
	}
	fmt.Fprintf(stdout.Writer(), "[ocr] token budget reached (used %s + next-file est ≈ %s > budget %s) — skipping %s and remaining files\n",
		reviewplan.HumanTokens(used), reviewplan.HumanTokens(projected), reviewplan.HumanTokens(budget), it.Path)
	a.recordWarning("token_budget_reached", it.Path, fmt.Sprintf("stopped in batch #%d: used %d tokens + next-file estimate exceeds budget %d", batchIdx, used, budget))
	a.budgetExceeded.Store(true)
	return false
}

func (a *Agent) runFile(ctx context.Context, batchIdx int, it model.ScanItem, fingerprint string) bool {
	completed, reason, err := a.executeSubtask(ctx, it)
	if err == nil && (completed || reason == "") {
		return completed
	}
	if err != nil {
		reason = err.Error()
	}
	atomic.AddInt64(&a.subtaskFailed, 1)
	a.session.RecordReviewItemFailed(it.Path, it.Path, it.Path, fingerprint, reason)
	if err != nil {
		fmt.Fprintf(stdout.Writer(), "[ocr] Scan subtask error for %s (batch #%d): %v\n", it.Path, batchIdx, err)
		telemetry.ErrorEvent(ctx, "scan.subtask.error", err, telemetry.AnyToAttr("file.path", it.Path), telemetry.AnyToAttr("batch.index", batchIdx))
	}
	a.recordWarning("scan_subtask_error", it.Path, reason)
	return false
}
