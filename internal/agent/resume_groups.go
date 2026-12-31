// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"encoding/json"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
)

// The CLI has already checked the pinned comparison, selected patches and
// rules. Bind the final partition to those inputs and the remaining effective
// settings without writing prompts, tool definitions or background to the plan.
func (a *Agent) groupPlanDigest(plan *session.ReviewGroupPlan) string {
	data, err := json.Marshal([]any{
		a.runIdentity(), a.runtimeConfigSHA256(), a.args.Provider, llm.AppVersion,
		a.args.Template, a.args.Background, a.args.SkipFilter, a.args.ConcurrentTaskTimeout,
		a.args.PlanToolDefs, a.args.MainToolDefs, a.args.AnalysisEnabled, plan.Groups, plan.Independent, plan.ToolFree,
	})
	if err != nil {
		return ""
	}
	return hashFields("review-groups/v2", string(data))
}

func (a *Agent) reviewGroups(ctx context.Context) ([]FileGroup, *session.ReviewGroupPlan) {
	var files []model.Diff
	for _, d := range a.diffs {
		if dispatchable(d) {
			files = append(files, d)
		}
	}
	groupedResume := len(files) > 1 && a.reviewMode() != session.ReviewModeWorkspace
	if !groupedResume {
		files = a.applyResume(files)
	} else if resume := a.args.Resume; resume != nil {
		if groups := a.restoreGroups(ctx, files, resume.GroupPlan); groups != nil {
			plan := *resume.GroupPlan
			return a.retryGroups(files, groups, plan), &plan
		}
		// A missing or incompatible partition costs a full review. Never ask
		// the grouper to infer the original boundaries from a smaller input.
		a.recordResumeInfo(0, int64(len(files)))
	}

	a.prepareChangeList(len(files) > maxFilesPerGroup)
	result := groupDiffs(ctx, files, a.args.LLMClient, a.args.Model,
		a.args.Template, llmloop.PromptTokenLimit(a.args.Template.MaxTokens),
		&groupingSessionOpts{session: a.session, provider: a.args.Provider, model: a.args.Model,
			tokenCounts: a.tokenCounts,
			promptFits:  func(files []model.Diff) bool { return ctx.Err() != nil || a.groupPromptFits(files) },
		})
	if result.usage != nil {
		a.runner.RecordUsage(result.usage)
	}
	// Cancellation can produce placeholder singletons before the grouper
	// chooses a partition. They must not become the retry plan.
	if !groupedResume || ctx.Err() != nil {
		return result.groups, nil
	}
	return result.groups, &session.ReviewGroupPlan{
		Groups: fileGroupInfo(result.groups), Independent: result.independent && len(files) == len(a.diffs),
	}
}

func (a *Agent) restoreGroups(ctx context.Context, files []model.Diff, plan *session.ReviewGroupPlan) []FileGroup {
	if plan == nil || plan.Digest == "" || plan.Digest != a.groupPlanDigest(plan) {
		return nil
	}
	byPath := make(map[string]int, len(files))
	for i, d := range files {
		byPath[d.NewPath] = i
	}
	if len(byPath) != len(files) {
		return nil
	}
	// Rebuild read-only context from the pinned diffs without storing patches
	// in the session or asking the model to choose new owners.
	var analysis *groupingAnalysis
	if !plan.Independent && len(plan.Groups) > 1 {
		analysis = analyzeGrouping(ctx, files, llmloop.PromptTokenLimit(a.args.Template.MaxTokens), a.tokenCounts)
		if analysis == nil || ctx.Err() != nil {
			return nil
		}
	}
	groups := make([]FileGroup, len(plan.Groups))
	for i, saved := range plan.Groups {
		if len(saved.Files) == 0 || len(saved.Files) > maxFilesPerGroup {
			return nil
		}
		groups[i].Label = saved.Label
		var ids []int
		for _, path := range saved.Files {
			id, ok := byPath[path]
			if !ok {
				return nil
			}
			delete(byPath, path)
			ids = append(ids, id)
			groups[i].Diffs = append(groups[i].Diffs, files[id])
		}
		if analysis != nil {
			groups[i].related = analysis.relatedContext(ids)
		}
	}
	if len(byPath) != 0 {
		return nil
	}
	return groups
}

func (a *Agent) retryGroups(files []model.Diff, groups []FileGroup, plan session.ReviewGroupPlan) []FileGroup {
	var reused int64
	pending := groups
	switch {
	case !plan.ToolFree:
		// Replay no tool-derived results, even if every checkpoint survived.
	case !plan.Independent:
		// A dependency across groups makes the entire selection one unit.
		if a.reuseGroup(files) {
			reused = int64(len(files))
			pending = nil
		}
	default:
		pending = nil
		for _, g := range groups {
			if a.reuseGroup(g.Diffs) {
				reused += int64(len(g.Diffs))
			} else {
				pending = append(pending, g)
			}
		}
	}
	a.recordResumeInfo(reused, int64(len(files))-reused)
	return pending
}

// Check the whole unit before importing findings or settling coverage.
func (a *Agent) reuseGroup(files []model.Diff) bool {
	items := make([]session.ResumeItem, len(files))
	for i, d := range files {
		item, ok := a.args.Resume.ReusableItem(reviewItemFingerprint(a.reviewMode(), d))
		if !ok {
			return false
		}
		items[i] = item
	}
	for i, d := range files {
		a.reuseItem(d, items[i])
	}
	return true
}
