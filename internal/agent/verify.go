// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"fmt"
	"time"

	"github.com/alibaba/open-code-review/internal/codescope"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/stdout"
	"github.com/alibaba/open-code-review/internal/tool"
	"github.com/alibaba/open-code-review/internal/verifytask"
)

const (
	sparseReviewMaxCandidates   = 5
	sparseReviewMinChangedLines = 100
)

func (a *Agent) Verification() *session.VerificationReport { return a.verification }

func (a *Agent) finishVerification(ctx context.Context, comments []model.LlmComment, comparison diff.DiffSet, reviewErr error) ([]model.LlmComment, error) {
	switch {
	case reviewErr != nil || ctx.Err() != nil:
		a.skipVerification(comments, "review_incomplete")
	case a.args.SkipFilter || len(comments) == 0:
		a.skipVerification(comments, "no_candidates")
	case a.shouldSkipSparseVerification(comments):
		a.skipVerification(comments, "sparse_findings")
	default:
		comments = a.verifyComments(ctx, comments, comparison)
	}
	if ctxErr := ctx.Err(); reviewErr == nil && ctxErr != nil {
		a.recordContextFailure(ctxErr)
		reviewErr = ctxErr
	}
	return comments, reviewErr
}

func (a *Agent) shouldSkipSparseVerification(candidates []model.LlmComment) bool {
	if len(candidates) == 1 {
		return true
	}
	if len(candidates) > sparseReviewMaxCandidates {
		return false
	}
	var changedLines int64
	for _, file := range a.diffs {
		if !file.IsDeleted {
			changedLines += file.Insertions + file.Deletions
		}
	}
	if changedLines < sparseReviewMinChangedLines {
		return false
	}

	paths := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		paths[candidate.Path] = true
	}
	matchedGroup := false
	for _, group := range a.fileGroups {
		for _, file := range group.Diffs {
			if !paths[file.NewPath] {
				continue
			}
			if matchedGroup {
				return false
			}
			matchedGroup = true
			break
		}
	}
	return true
}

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
	comparison, err := verifytask.PrepareComparison(verifyCtx, codescope.Input{
		RepoDir: a.args.RepoDir, Mode: mode, Resolution: refs,
		Snapshot: a.args.WorkspaceSnapshot, GitRunner: a.args.GitRunner, Filter: a.args.FileFilter,
	}, changes)
	if err != nil {
		return publish(candidates, fmt.Errorf("could not prepare the verification change inventory"))
	}
	input := verifytask.Input{Comments: candidates, Background: a.args.Background,
		Comparison: comparison,
	}
	fmt.Fprintf(stdout.Writer(), "[ocr] Verifying %d review comment(s) together\n", stats.Input)
	runner, err := verifytask.NewRunner(verifytask.Deps{
		LLMClient: a.args.LLMClient, Model: a.args.Model,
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
			ID: decision.ID, Fact: decision.Fact, Action: decision.Action, DuplicateOf: decision.DuplicateOf,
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
