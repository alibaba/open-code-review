// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewtask"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/stdout"
	"github.com/alibaba/open-code-review/internal/telemetry"
)

// executeSubtask runs the scan pipeline for one file:
//  1. Optional PLAN_TASK: produce a JSON checklist of focus areas.
//  2. MAIN_TASK: review the file with the plan's checkpoints embedded as
//     {{plan_guidance}}.
//
// Plan phase is skipped (and {{plan_guidance}} is filled with a "no plan"
// sentinel) when PLAN_TASK is missing, --no-plan is set, the file is binary
// or empty, the file is below PLAN_MODE_LINE_THRESHOLD, or the plan call
// fails. Plan failure never blocks the main review — it falls back to
// plan-less behavior.
func (a *Agent) executeSubtask(ctx context.Context, it model.ScanItem) (bool, string, error) {
	ctx, span := telemetry.StartSpan(ctx, "scan.subtask."+it.Path)
	defer span.End()
	telemetry.SetAttr(span, "file.path", it.Path)

	if ctx.Err() != nil {
		return false, "", ctx.Err()
	}

	rule := ""
	if a.args.SystemRule != nil {
		rule = a.args.SystemRule.Resolve(it.Path)
	}

	planGuidance := a.maybeRunPlan(ctx, it, rule)

	messages := a.renderMessages(it, rule, planGuidance)

	tokenCount := llmloop.CountMessagesTokens(messages)
	maxAllowed := a.args.Template.MaxTokens
	tokenLimit := llmloop.PromptTokenLimit(maxAllowed)
	if tokenCount > tokenLimit {
		msg := fmt.Sprintf("prompt tokens (%d) exceed %d%% of max_tokens(%d)", tokenCount, 80, maxAllowed)
		fmt.Fprintf(stdout.Writer(), "[ocr] WARNING: %s for %s\n", msg, it.Path)
		a.recordWarning("token_threshold_exceeded", it.Path, msg)
		telemetry.Event(ctx, "token.threshold.exceeded",
			telemetry.AnyToAttr("file.path", it.Path),
			telemetry.AnyToAttr("tokens", tokenCount),
			telemetry.AnyToAttr("max_tokens", maxAllowed))
		return false, msg, nil
	}

	completed, stop, err := a.runner.RunMainTask(ctx, messages, it.Path)
	if err != nil {
		return false, "", err
	}
	if !completed {
		// Mirror the review path: an in-flight token-budget stop must surface
		// on the run-level BudgetExceeded() / token_budget_reached warning,
		// not only on the per-item failure record. Without this, --format json
		// reports budget_exceeded: false after llmloop's StopTokenBudget fired
		// and the stderr "budget_exceeded=..." line lies too.
		if stop == llmloop.StopTokenBudget && a.budgetExceeded.CompareAndSwap(false, true) {
			a.recordWarning("token_budget_reached", it.Path,
				fmt.Sprintf("stopped mid-task: used %d tokens exceeds budget %d", a.runner.TotalTokensUsed(), a.args.MaxTokensBudget))
		}
		// Scan sessions opt out of the run manifest, so this one string is the
		// whole diagnostic: it feeds both RecordReviewItemFailed and the
		// scan_subtask_error warning, and under --format json the [ocr] progress
		// lines that would say which exit fired are discarded. Name the trigger
		// via the shared Reason() instead of a second hardcoded sentence, so
		// scan and review never describe the same stop differently. The prefix
		// stays for the resume records and warnings that already match on it.
		return false, "main_task did not complete before stopping: " + stop.Reason(), nil
	}
	return true, "", nil
}

// maybeRunPlan invokes PLAN_TASK on the file and returns a human-readable
// guidance string suitable for {{plan_guidance}} substitution. Returns "(no
// pre-scan plan; review the entire file as usual)" when planning is
// disabled or fails — that sentinel is intentionally non-empty so the
// surrounding "### Pre-scan Focus Areas" header in MAIN_TASK has content
// instead of dangling.
func (a *Agent) maybeRunPlan(ctx context.Context, it model.ScanItem, rule string) string {
	const noPlan = "(no pre-scan plan; review the entire file as usual)"

	if !a.planEnabledFor(it) {
		return noPlan
	}
	pt := a.args.Template.PlanTask

	messages := reviewtask.RenderMessages(pt.Messages,
		"{{current_system_date_time}}", a.currentDate,
		"{{current_file_path}}", it.Path,
		"{{system_rule}}", rule,
		"{{file_content}}", it.Content,
	)

	resp, err := a.runner.RunPhase(ctx, it.Path, session.PlanTask, messages, nil)
	if err != nil {
		fmt.Fprintf(stdout.Writer(), "[ocr] scan plan failed for %s: %v (falling back to plan-less)\n", it.Path, err)
		return noPlan
	}

	guidance := formatPlanGuidance(resp.Content())
	if guidance == "" {
		return noPlan
	}
	return guidance
}

// formatPlanGuidance parses the PLAN_TASK JSON output into a markdown
// snippet suitable for embedding in MAIN_TASK. On parse failure it returns
// the raw content so the model still gets *something* (better than the
// "no plan" fallback when the LLM did say something useful but in the
// wrong shape).
func formatPlanGuidance(raw string) string {
	stripped := llmloop.StripMarkdownFences(raw)
	stripped = strings.TrimSpace(stripped)
	if stripped == "" {
		return ""
	}

	var plan struct {
		Summary     string `json:"summary"`
		Checkpoints []struct {
			Focus string `json:"focus"`
			Lines string `json:"lines,omitempty"`
			Why   string `json:"why,omitempty"`
		} `json:"checkpoints"`
	}
	if err := json.Unmarshal([]byte(stripped), &plan); err != nil {
		// Fallback: hand the raw text to the main task; it's better than
		// nothing and lets us debug bad outputs from session JSONL.
		return stripped
	}

	var sb strings.Builder
	if plan.Summary != "" {
		sb.WriteString("**Summary**: ")
		sb.WriteString(plan.Summary)
		sb.WriteString("\n\n")
	}
	if len(plan.Checkpoints) == 0 {
		// Summary-only plan still has value as orientation.
		return strings.TrimRight(sb.String(), "\n")
	}
	sb.WriteString("**Focus areas (give these extra attention; not exhaustive):**\n")
	for i, cp := range plan.Checkpoints {
		fmt.Fprintf(&sb, "%d. `%s`", i+1, cp.Focus)
		if cp.Lines != "" {
			fmt.Fprintf(&sb, " (lines %s)", cp.Lines)
		}
		if cp.Why != "" {
			fmt.Fprintf(&sb, " — %s", cp.Why)
		}
		sb.WriteString("\n")
	}
	return strings.TrimRight(sb.String(), "\n")
}

// renderMessages substitutes placeholders in the scan template's MainTask
// for a single scan item. planGuidance is the output of maybeRunPlan and
// gets substituted into {{plan_guidance}}; callers should pass a non-empty
// sentinel when planning is disabled so the surrounding section header in
// the prompt template doesn't dangle.
func (a *Agent) renderMessages(it model.ScanItem, rule, planGuidance string) []llm.Message {
	rawMsgs := a.args.Template.MainTask.Messages
	return reviewtask.RenderMessages(rawMsgs,
		"{{plan_guidance}}", planGuidance,
		"{{current_system_date_time}}", a.currentDate,
		"{{current_file_path}}", it.Path,
		"{{system_rule}}", rule,
		"{{change_files}}", changeFilesScanLiteral,
		"{{file_content}}", it.Content,
		"{{requirement_background}}", a.args.Background,
	)

}
