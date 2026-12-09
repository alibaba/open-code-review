// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/stdout"
	"github.com/alibaba/open-code-review/internal/tool"
	"github.com/alibaba/open-code-review/internal/verifytask"
)

func (a *Agent) Verification() *session.VerificationReport { return a.verification }

func (a *Agent) recordVerification(report *session.VerificationReport, comments []model.LlmComment) {
	a.verification = report
	a.session.RecordVerification(report, comments)
}

func (a *Agent) skipVerification(comments []model.LlmComment, reason string) {
	if a.args.SkipFilter {
		reason = "disabled"
	}
	a.recordVerification(&session.VerificationReport{
		Status: "skipped", Reason: reason, Elapsed: "0s", Input: len(comments), Kept: len(comments),
	}, comments)
}

func (a *Agent) verifyComments(ctx context.Context, candidates []model.LlmComment, changes diff.DiffSet) []model.LlmComment {
	started := time.Now()
	stats := session.VerificationReport{Input: len(candidates)}
	publish := func(comments []model.LlmComment, err error) []model.LlmComment {
		stats.Elapsed = time.Since(started).Round(time.Second).String()
		stats.Kept = len(comments)
		stats.Status = "complete"
		if err != nil {
			stats.Status, stats.Reason = "partial", err.Error()
			a.recordWarning("verification_incomplete", "", fmt.Sprintf("Verification incomplete; applied %d/%d decisions: %s", len(stats.Decisions), stats.Input, stats.Reason))
		}
		a.recordVerification(&stats, comments)
		fmt.Fprintf(stdout.Writer(), "[ocr] Verification %s: kept %d/%d comments\n", stats.Status, stats.Kept, stats.Input)
		return comments
	}
	verifyCtx := ctx
	if minutes := a.args.ConcurrentTaskTimeout; minutes > 0 {
		var cancel context.CancelFunc
		verifyCtx, cancel = context.WithTimeout(ctx, time.Duration(minutes)*time.Minute)
		defer cancel()
	}
	remaining := a.args.MaxTokensBudget
	if remaining > 0 {
		remaining -= a.runner.TotalTokensUsed()
		if remaining <= 0 {
			return publish(candidates, fmt.Errorf("review token budget exhausted before verification"))
		}
	}
	refs := a.inputResolution
	if a.args.SealedInput != nil {
		refs = *a.args.SealedInput
	}
	mode := tool.ParseReviewMode(a.args.From, a.args.To, a.args.Commit)
	checkWorkspace := func(ctx context.Context) error {
		if mode != tool.ModeWorkspace {
			return nil
		}
		current, err := diff.NewWorkspaceProviderWithBase(a.args.RepoDir, refs, a.args.GitRunner).GetDiff(ctx)
		if err != nil {
			return fmt.Errorf("could not recheck the reviewed working tree")
		}
		if !slices.Equal(current, changes.Included) {
			return fmt.Errorf("working tree no longer matches the reviewed changes")
		}
		return nil
	}
	if err := checkWorkspace(verifyCtx); err != nil {
		return publish(candidates, err)
	}
	inventory, err := changes.ChangeInventory(verifyCtx, a.args.RepoDir, refs, a.args.GitRunner, a.args.FileFilter)
	if err != nil {
		return publish(candidates, fmt.Errorf("could not prepare the verification change inventory"))
	}
	input := verifytask.Input{RepoDir: a.args.RepoDir, Comments: candidates, Background: a.args.Background,
		Comparison: verifytask.Comparison{Mode: mode, Resolution: refs, Diffs: changes.Included, Inventory: inventory},
	}
	fmt.Fprintf(stdout.Writer(), "[ocr] Verifying %d review comment(s) together\n", stats.Input)
	runner, err := verifytask.NewRunner(verifytask.Deps{
		LLMClient: a.args.LLMClient, Model: a.args.Model, GitRunner: a.args.GitRunner,
		ToolRecorder: a.runner,
		Session:      a.session, NewRequestMeta: a.newRequestMeta, MaxContextTokens: a.args.Template.MaxTokens, MaxTokensBudget: remaining,
	}, input)
	if err != nil {
		return publish(candidates, err)
	}
	decisions, runErr := runner.Run(verifyCtx)
	usage := runner.Usage()
	a.runner.RecordUsage(usage)
	stats.Tokens = usage.TotalTokens
	if len(decisions) == 0 {
		return publish(candidates, runErr)
	}
	if err := checkWorkspace(ctx); err != nil {
		return publish(candidates, err)
	}
	if err := ctx.Err(); err != nil {
		return publish(candidates, err)
	}
	kept := make([]model.LlmComment, 0, len(candidates))
	stats.Decisions = make([]session.VerificationDecision, 0, len(decisions))
	for index, comment := range candidates {
		decision, ok := decisions[index]
		if !ok {
			kept = append(kept, comment)
			continue
		}
		stats.Decisions = append(stats.Decisions, session.VerificationDecision{
			ID: decision.ID, Fact: decision.Fact, Action: decision.Action, Reason: decision.Reason, DuplicateOf: decision.DuplicateOf,
			Comment: session.VerificationComment{Path: comment.Path, Content: comment.Content, StartLine: comment.StartLine, EndLine: comment.EndLine},
		})
		switch decision.Action {
		case "reject":
			stats.Rejected++
		case "duplicate":
			stats.Duplicates++
		default:
			kept = append(kept, comment)
		}
	}
	return publish(kept, runErr)
}
