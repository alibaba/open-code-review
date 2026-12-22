// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewplan"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/stdout"
	"github.com/alibaba/open-code-review/internal/telemetry"
)

// dispatchSubtasks runs the Plan + Main phases for each file group concurrently.
func (a *Agent) dispatchSubtasks(ctx context.Context) ([]model.LlmComment, error) {
	startTime := time.Now()
	defer func() {
		telemetry.RecordReviewDuration(ctx, time.Since(startTime))
	}()

	groups := a.prepareGroups(ctx)
	var wg sync.WaitGroup

	concurrency := a.args.MaxConcurrency
	if concurrency <= 0 {
		concurrency = 8
	}

	sem := make(chan struct{}, concurrency)
	timeout := time.Duration(a.args.ConcurrentTaskTimeout) * time.Minute * time.Duration(a.args.Template.ReviewRounds())

	var dispatched int64
dispatchLoop:
	for _, group := range groups {
		var groupEst int64
		if a.args.MaxTokensBudget > 0 {
			groupEst = estimateDiffCost(a.tokenCounts, group.Diffs).TotalTokens
			if a.stopForGroupBudget(group, groupEst) {
				break
			}
		}

		select {
		case sem <- struct{}{}: // acquire semaphore
		case <-ctx.Done():
			break dispatchLoop
		}
		if ctx.Err() != nil {
			<-sem // release the slot acquired concurrently with cancellation
			break dispatchLoop
		}
		if a.args.MaxTokensBudget > 0 && a.stopForGroupBudget(group, groupEst) {
			<-sem
			break dispatchLoop
		}
		dispatched += int64(len(group.Diffs))
		wg.Go(func() {
			defer func() { <-sem }()
			a.runGroup(ctx, group, timeout)
		})
	}

	wg.Wait()
	comments := a.runner.CollectPendingComments()
	if err := ctx.Err(); err != nil {
		a.recordContextFailure(err)
		return comments, err
	}
	// A failed retry cannot erase usable results from a parent or an earlier round.
	reused := a.resumeInfo != nil && a.resumeInfo.ReusedFiles > 0
	if dispatched > 0 && atomic.LoadInt64(&a.subtaskFailed) == dispatched && !reused && len(comments) == 0 {
		return nil, fmt.Errorf("all %d file review(s) failed — check your LLM configuration and API key", dispatched)
	}
	return comments, nil
}

func (a *Agent) prepareGroups(ctx context.Context) []FileGroup {
	// Reused files must be part of the sealed denominator before applyResume.
	if err := a.registerCoverage(a.diffs); err != nil {
		// Keep findings even when an internal coverage invariant fails.
		a.recordWarning("manifest_error", "", err.Error())
		if b := a.session.Manifest(); b != nil {
			_ = b.SetRunFailure(session.RunFailureInternal, "coverage registration failed")
		}
	}

	toDispatch := a.applyResume(a.diffs)

	var nonDeleted []model.Diff
	for _, d := range toDispatch {
		if !d.IsDeleted {
			nonDeleted = append(nonDeleted, d)
		}
	}

	groupResult := groupDiffs(ctx, nonDeleted, a.args.LLMClient, a.args.Model,
		a.args.Template, llmloop.PromptTokenLimit(a.args.Template.MaxTokens),
		&groupingSessionOpts{
			tokenCounts: a.tokenCounts,
			session:     a.session,
			provider:    a.args.Provider,
			model:       a.args.Model,
			promptFits:  func(files []model.Diff) bool { return ctx.Err() != nil || a.groupPromptFits(files) },
		})
	a.fileGroups = groupResult.groups
	a.runner.RecordUsage(groupResult.usage)
	return a.fileGroups
}

// stopForGroupBudget checks the same estimate against live usage before and
// after waiting for a slot. A running group may already have warned about the
// budget, but undispatched files still need a pending failure cause.
func (a *Agent) stopForGroupBudget(group FileGroup, groupEst int64) bool {
	used := a.runner.TotalTokensUsed()
	projected := used + groupEst
	if projected <= a.args.MaxTokensBudget {
		return false
	}
	if a.budgetExceeded.CompareAndSwap(false, true) {
		firstPath := group.Diffs[0].NewPath
		fmt.Fprintf(stdout.Writer(), "[ocr] token budget reached (used %s + group est %s = projected %s > budget %s) — skipping group %q and remaining\n",
			reviewplan.HumanTokens(used), reviewplan.HumanTokens(groupEst), reviewplan.HumanTokens(projected), reviewplan.HumanTokens(a.args.MaxTokensBudget), group.Label)
		a.recordWarning("token_budget_reached", firstPath,
			fmt.Sprintf("stopped dispatch: used %d tokens + group estimate %d = projected %d exceeds budget %d", used, groupEst, projected, a.args.MaxTokensBudget))
	}
	// Keep the terminal state coverage-derived and leave run_failure available
	// for a concurrent cancellation.
	if b := a.session.Manifest(); b != nil {
		if err := b.SetPendingFailureCause(session.FailureBudget, "aggregate token budget reached before dispatch completed"); err != nil {
			a.recordWarning("manifest_error", "", err.Error())
		}
	}
	return true
}

func (a *Agent) runGroup(ctx context.Context, group FileGroup, timeout time.Duration) {
	defer func() {
		if r := recover(); r != nil {
			err := fmt.Errorf("panic: %v", r)
			a.failGroup(group, session.FailurePanic, "subtask panicked during review", err.Error())
			fmt.Fprintf(stdout.Writer(), "[ocr] Subtask panic for group %q: %v\n%s\n", group.Label, r, debug.Stack())
			telemetry.ErrorEvent(ctx, "subtask.panic", err, telemetry.AnyToAttr("group.label", group.Label))
			a.recordWarning("subtask_error", group.Label, err.Error())
		}
	}()
	groupCtx := ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		groupCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	completed, stop, err := a.executeGroupSubtask(groupCtx, group)
	if err != nil {
		class, reason := classifyItemError(err)
		a.failGroup(group, class, reason, err.Error())
		a.reportGroupError(groupCtx, group, err)
		return
	}
	if !completed && stop == nil {
		return
	}
	a.settleGroup(groupCtx, group, stop)
}

func (a *Agent) failGroup(group FileGroup, class session.FailureClass, reason, checkpoint string) {
	atomic.AddInt64(&a.subtaskFailed, int64(len(group.Diffs)))
	for _, d := range group.Diffs {
		fingerprint := reviewItemFingerprint(a.reviewMode(), d)
		a.markFailed(d, class, reason)
		a.session.RecordReviewItemFailed(d.NewPath, d.OldPath, d.NewPath, fingerprint, checkpoint)
	}
}

// A soft stop can leave findings for some files. Settle coverage and the
// matching checkpoint together, counting only files actually marked failed.
func (a *Agent) settleGroup(ctx context.Context, group FileGroup, stop *subtaskStop) {
	var failed int64
	for _, d := range group.Diffs {
		fingerprint := reviewItemFingerprint(a.reviewMode(), d)
		comments := a.args.CommentCollector.CommentsForPath(d.NewPath)
		if stop == nil || len(comments) > 0 {
			a.markCompleted(d)
			a.session.RecordReviewItemDone(d.NewPath, d.OldPath, d.NewPath, fingerprint, comments)
			continue
		}
		a.markFailed(d, stop.class, stop.reason)
		if stop.checkpoint != "" {
			a.session.RecordReviewItemFailed(d.NewPath, d.OldPath, d.NewPath, fingerprint, stop.checkpoint)
		}
		failed++
	}
	if stop != nil && stop.reportAsError && failed > 0 {
		atomic.AddInt64(&a.subtaskFailed, failed)
		a.reportGroupError(ctx, group, errors.New(stop.checkpoint))
	}
}

func (a *Agent) reportGroupError(ctx context.Context, group FileGroup, err error) {
	fmt.Fprintf(stdout.Writer(), "[ocr] Subtask error for group %q: %v\n", group.Label, err)
	telemetry.ErrorEvent(ctx, "subtask.error", err, telemetry.AnyToAttr("group.label", group.Label))
	a.recordWarning("subtask_error", group.Label, err.Error())
}

func (a *Agent) recordContextFailure(err error) {
	if b := a.session.Manifest(); b != nil {
		var setErr error
		if errors.Is(err, context.DeadlineExceeded) {
			// A deadline truncates pending coverage without overriding completed items.
			setErr = b.SetPendingFailureCause(session.FailureTimeout, "review deadline exceeded")
		} else {
			// Explicit cancellation stops the run itself, not just its pending items.
			setErr = b.SetRunFailure(session.RunFailureCancelled, "review was cancelled")
		}
		if setErr != nil {
			a.recordWarning("manifest_error", "", setErr.Error())
		}
	}
}

// errMainTaskEmpty is returned when the review template carries no main_task
// messages. It is a sentinel so callers classify it with errors.Is instead of
// matching error text, which silently breaks the moment the wording changes.
var errMainTaskEmpty = errors.New("main_task.messages is empty in template")

// classifyItemError maps a subtask error to a stable item failure class and a
// safe, generic reason. It never returns the raw error text (which may embed a
// provider payload, credentials or absolute paths); the full error is persisted
// separately in the session checkpoint. Context deadline/cancel are recognized
// via errors.Is, and the
// empty-template precondition is a configuration failure.
func classifyItemError(err error) (session.FailureClass, string) {
	switch {
	case errors.Is(err, llm.ErrRequestTimeout):
		return session.FailureTimeout, "LLM request timed out; configure OCR_LLM_TIMEOUT or provider timeout_sec"
	case errors.Is(err, context.DeadlineExceeded):
		return session.FailureTimeout, "file review exhausted its task deadline (--timeout)"
	case errors.Is(err, context.Canceled):
		return session.FailureCancelled, "file review was cancelled"
	case errors.Is(err, errMainTaskEmpty):
		return session.FailureConfiguration, "review template main_task is empty"
	default:
		return session.FailureProvider, "provider or subtask request failed"
	}
}

// classifyMainLoopStop maps a non-error, non-completed main-loop stop to an item
// failure class and a safe reason. Only the configured limits — the
// max-tool-request rounds and the aggregate token budget — are declared budget
// stops, so only they may use the budget classification; every other stop keeps
// the unknown class, because the FailureClass taxonomy has no category that fits
// an empty-round or compression exit. Stating that as "not a declared limit"
// rather than case-by-case is deliberate: a stop added to the enum later must
// default to the honest catch-all class, never inherit "budget".
//
// The reason text comes from stop.Reason(), shared with the scan path so the
// same stop cannot read differently in the two commands' output. In --format
// json runs the progress lines that would say why an item stopped are discarded,
// so that string is the only stop diagnostic that leaves a CI runner.
func classifyMainLoopStop(stop llmloop.MainLoopStop) (session.FailureClass, string) {
	if stop == llmloop.StopMaxRounds || stop == llmloop.StopTokenBudget {
		return session.FailureBudget, stop.Reason()
	}
	return session.FailureUnknown, stop.Reason()
}

// subtaskStop is the structured, non-error reason a single-file review stopped
// short of task_done. It lets the dispatcher classify manifest coverage from an
// explicit cause recorded at the trigger point, instead of re-parsing free text
// or ctx state. class + reason feed the manifest MarkFailed; checkpoint is the
// detailed human-facing text preserved for the legacy RecordReviewItemFailed
// resume record (unchanged behavior).
type subtaskStop struct {
	class         session.FailureClass
	reason        string
	checkpoint    string
	reportAsError bool
}
