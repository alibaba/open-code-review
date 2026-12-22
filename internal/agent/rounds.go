// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"errors"
	"fmt"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewtask"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/stdout"
	"github.com/alibaba/open-code-review/internal/telemetry"
	"go.opentelemetry.io/otel/codes"
)

// checkPromptBudget validates that the rendered messages fit within the token
// limit. Returns a *subtaskStop when they do not, nil otherwise.
func (a *Agent) checkPromptBudget(ctx context.Context, tokenCount int, groupKey string, round int) *subtaskStop {
	maxAllowed := a.args.Template.MaxTokens
	tokenLimit := llmloop.PromptTokenLimit(maxAllowed)
	if tokenCount <= tokenLimit {
		return nil
	}
	msg := fmt.Sprintf("prompt tokens (%d) exceed %d%% of max_tokens(%d) [round %d]", tokenCount, 80, maxAllowed, round)
	fmt.Fprintf(stdout.Writer(), "[ocr] WARNING: %s for group %q\n", msg, groupKey)
	a.recordWarning("token_threshold_exceeded", groupKey, msg)
	telemetry.Event(ctx, "token.threshold.exceeded",
		telemetry.AnyToAttr("group.label", groupKey),
		telemetry.AnyToAttr("tokens", tokenCount),
		telemetry.AnyToAttr("max_tokens", maxAllowed),
		telemetry.AnyToAttr("round", round))
	return &subtaskStop{
		class:      session.FailureBudget,
		reason:     "prompt exceeded the configured token budget",
		checkpoint: msg,
	}
}

// groupHasComments reports whether any file in the group has comments.
func (a *Agent) groupHasComments(g FileGroup) bool {
	for _, d := range g.Diffs {
		if a.args.CommentCollector.CountForPath(d.NewPath) > 0 {
			return true
		}
	}
	return false
}

// diffsChurn returns the set's aggregate churn and its largest single-file
// churn. Both feed Template.PlanRequired; the aggregate alone feeds
// Template.GroupingPlan, which runs before any FileGroup exists and so takes
// the diffs directly.
func diffsChurn(diffs []model.Diff) (total, maxFile int64) {
	for _, d := range diffs {
		changed := d.Insertions + d.Deletions
		total += changed
		if changed > maxFile {
			maxFile = changed
		}
	}
	return total, maxFile
}

// executeGroupSubtask performs the Plan Phase + Main Loop for a file group. It
// returns (completed, stop, err): a hard Go error (err) for provider/config/ctx
// failures the caller classifies via classifyItemError, or a structured *stop
// for a non-error early exit (token budget, main-loop stop) carrying the manifest
// class recorded at its trigger point. A completed review returns (true, nil, nil).
func (a *Agent) executeGroupSubtask(ctx context.Context, g FileGroup) (bool, *subtaskStop, error) {
	groupKey := fileGroupKey(g.Diffs)
	ctx = reviewtask.WithReviewTargets(ctx, g.Diffs)
	ctx, span := telemetry.StartSpan(ctx, "subtask.execute.group."+groupKey)
	defer span.End()

	totalChanged, maxFileChanged := diffsChurn(g.Diffs)
	telemetry.SetAttr(span, "group.label", groupKey)
	telemetry.SetAttr(span, "group.file_count", len(g.Diffs))
	telemetry.SetAttr(span, "lines.changed", totalChanged)
	telemetry.SetAttr(span, "lines.changed.max_file", maxFileChanged)

	if ctx.Err() != nil {
		return false, nil, ctx.Err()
	}

	prompt := a.promptFor(g.Diffs)
	prompt.related = g.related
	planResult := a.planForGroup(ctx, g, groupKey, prompt, totalChanged, maxFileChanged)
	if len(a.args.Template.MainTask.Messages) == 0 {
		return false, nil, errMainTaskEmpty
	}

	maxRounds := a.args.Template.ReviewRounds()

	// Per-path baselines for concurrency-safe round-delta computation.
	baseline := make(map[string]int, len(g.Diffs))
	for _, d := range g.Diffs {
		baseline[d.NewPath] = a.args.CommentCollector.CountForPath(d.NewPath)
	}

	var confirmed []model.LlmComment
	for round := 1; round <= maxRounds; round++ {
		if ctx.Err() != nil {
			return false, nil, ctx.Err()
		}

		if round > 1 && a.args.MaxTokensBudget > 0 && (a.budgetExceeded.Load() || a.runner.TotalTokensUsed() > a.args.MaxTokensBudget) {
			fmt.Fprintf(stdout.Writer(), "[ocr] Aggregate budget exceeded, skipping round %d for group %q\n", round, groupKey)
			// A group can finish a round over budget with no other gate noticing,
			// so record it here too or the run would report the budget as intact.
			if a.budgetExceeded.CompareAndSwap(false, true) {
				a.recordWarning("token_budget_reached", g.Diffs[0].NewPath,
					fmt.Sprintf("skipped round %d of group %q: used %d tokens exceeds budget %d", round, groupKey, a.runner.TotalTokensUsed(), a.args.MaxTokensBudget))
			}
			break
		}

		messages, stop := a.roundMessages(ctx, groupKey, prompt, round, planResult, confirmed)
		if stop != nil {
			if round == 1 {
				return false, stop, nil
			}
			break
		}
		mainCompleted, mainStop, err := a.runMainRound(ctx, groupKey, round, messages)
		if err != nil {
			if round == 1 {
				return false, nil, err
			}
			a.recordWarning("review_round_failed", groupKey, fmt.Sprintf("round %d: %v", round, err))
			fmt.Fprintf(stdout.Writer(), "[ocr] Round %d failed for group %q: %v (keeping earlier findings)\n", round, groupKey, err)
			break
		}

		before := len(confirmed)
		confirmed = a.collectRound(ctx, g, groupKey, baseline, confirmed)
		if !mainCompleted {
			if mainStop == llmloop.StopTokenBudget {
				// The runner stopped this conversation on the aggregate budget. Surface
				// it the same way the dispatch gate does, so BudgetExceeded() and the
				// warning list agree with the item's failed(budget) classification.
				if a.budgetExceeded.CompareAndSwap(false, true) {
					a.recordWarning("token_budget_reached", g.Diffs[0].NewPath,
						fmt.Sprintf("stopped group %q mid-review: used %d tokens exceeds budget %d", groupKey, a.runner.TotalTokensUsed(), a.args.MaxTokensBudget))
				}
			}
			class, reason := classifyMainLoopStop(mainStop)
			return false, &subtaskStop{
				class:         class,
				reason:        reason,
				checkpoint:    fmt.Sprintf("main_task did not complete before stopping (round %d/%d)", round, maxRounds),
				reportAsError: !a.groupHasComments(g),
			}, nil
		}

		if len(confirmed) == before {
			fmt.Fprintf(stdout.Writer(), "[ocr] Round %d/%d added no new findings for group %q; stopping early\n", round, maxRounds, groupKey)
			break
		}

		if len(confirmed) >= confirmedCap {
			fmt.Fprintf(stdout.Writer(), "[ocr] Group %q reached %d confirmed findings; skipping further rounds\n", groupKey, len(confirmed))
			break
		}
	}

	// Every later-round fallback retains a completed first pass.
	return true, nil, nil
}

func (a *Agent) planForGroup(ctx context.Context, g FileGroup, groupKey string, prompt groupPrompt, totalChanged, maxFileChanged int64) string {
	pt := a.args.Template.PlanTask
	if pt == nil || len(pt.Messages) == 0 {
		return ""
	}
	if !a.args.Template.PlanRequired(len(g.Diffs), totalChanged, maxFileChanged) {
		fmt.Fprintf(stdout.Writer(), "[ocr] Skipping plan phase for group %q (%d file(s), max %d lines, total %d lines)\n",
			groupKey, len(g.Diffs), maxFileChanged, totalChanged)
		telemetry.Event(ctx, "plan.skipped",
			telemetry.AnyToAttr("group.label", groupKey),
			telemetry.AnyToAttr("group.file_count", len(g.Diffs)),
			telemetry.AnyToAttr("lines.changed", totalChanged),
			telemetry.AnyToAttr("lines.changed.max_file", maxFileChanged),
			telemetry.AnyToAttr("threshold", a.args.Template.PlanModeLineThreshold),
			telemetry.AnyToAttr("threshold.group", a.args.Template.PlanModeGroupLineThreshold))
		return ""
	}
	plan, err := a.executeGroupPlanPhase(ctx, g, prompt)
	if err != nil {
		fmt.Fprintf(stdout.Writer(), "[ocr] Plan phase failed for group %q: %v (continuing without plan)\n", groupKey, err)
		telemetry.Eventf(ctx, "plan.failed", err.Error(), telemetry.AnyToAttr("group.label", groupKey))
		return ""
	}
	return plan
}

func (a *Agent) roundMessages(ctx context.Context, key string, prompt groupPrompt, round int, plan string, confirmed []model.LlmComment) ([]llm.Message, *subtaskStop) {
	// Subsequent passes should look beyond the coverage of the first plan.
	if round > 1 {
		plan = ""
	}
	findings := buildConfirmedCommentsBlock(confirmed)
	messages := a.buildMainTaskMessages(prompt, plan, findings)
	tokens := llmloop.CountMessagesTokens(messages)
	// Drop optional guidance rather than truncate the actual diff.
	if prompt.related != "" && tokens > llmloop.PromptTokenLimit(a.args.Template.MaxTokens) {
		prompt.related = ""
		messages = a.buildMainTaskMessages(prompt, plan, findings)
		tokens = llmloop.CountMessagesTokens(messages)
	}
	if plan != "" && tokens > llmloop.PromptTokenLimit(a.args.Template.MaxTokens) {
		messages = a.buildMainTaskMessages(prompt, "", findings)
		tokens = llmloop.CountMessagesTokens(messages)
		a.recordWarning("plan_omitted", key, "plan guidance exceeded the prompt budget; continuing without it")
	}
	return messages, a.checkPromptBudget(ctx, tokens, key, round)
}

func (a *Agent) runMainRound(ctx context.Context, key string, round int, messages []llm.Message) (bool, llmloop.MainLoopStop, error) {
	ctx, span := telemetry.StartSpan(ctx, "main.loop")
	defer span.End()
	telemetry.SetAttr(span, "group.label", key)
	telemetry.SetAttr(span, "round", round)
	completed, stop, err := a.runner.RunMainTask(ctx, messages, key)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
	}
	return completed, stop, err
}

func (a *Agent) collectRound(ctx context.Context, g FileGroup, key string, baseline map[string]int, confirmed []model.LlmComment) []model.LlmComment {
	// Resolve all asynchronous comments for this group before filtering. The
	// cursor advances only past the findings that survived this round.
	if pool := a.args.CommentWorkerPool; pool != nil {
		pool.AwaitKey(key)
	}
	a.executeGroupReviewFilter(ctx, g, baseline)
	for _, d := range g.Diffs {
		all := a.args.CommentCollector.CommentsForPath(d.NewPath)
		if from := baseline[d.NewPath]; len(all) > from {
			confirmed = append(confirmed, all[from:]...)
		}
		baseline[d.NewPath] = len(all)
	}
	return confirmed
}

// executeGroupPlanPhase runs the plan phase for a file group.
func (a *Agent) executeGroupPlanPhase(ctx context.Context, g FileGroup, prompt groupPrompt) (string, error) {
	ctx, span := telemetry.StartSpan(ctx, "plan.execute")
	defer span.End()
	telemetry.SetAttr(span, "group.label", g.Label)

	messages := a.buildGroupPlanMessages(prompt)
	if limit := llmloop.PromptTokenLimit(a.args.Template.MaxTokens); limit > 0 && llmloop.CountMessagesTokens(messages) > limit {
		if prompt.related != "" {
			prompt.related = ""
			messages = a.buildGroupPlanMessages(prompt)
		}
		if llmloop.CountMessagesTokens(messages) > limit {
			return "", errors.New("plan prompt exceeded the configured token budget")
		}
	}

	gk := fileGroupKey(g.Diffs)
	resp, err := a.runner.RunPhase(ctx, gk, session.PlanTask, messages, nil)
	if err != nil {
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return "", fmt.Errorf("plan request: %w", err)
	}
	fmt.Fprintf(stdout.Writer(), "[ocr] Plan completed for group %q\n", gk)
	return resp.Content(), nil
}
