// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"strings"

	allowedext "github.com/alibaba/open-code-review/internal/config/allowlist"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
)

// fileDecision is one changed file's pre-dispatch outcome: the diff, the
// reason it was excluded (ExcludeNone when it is selected for review), and the
// raw diff's token count when the size gate actually counted it.
type fileDecision struct {
	Diff       model.Diff
	Reason     ExcludeReason
	DiffTokens int
}

// selected reports whether the file enters the review's selected set — the
// same set registerCoverage seals and preview reports as will_review.
func (d fileDecision) selected() bool { return d.Reason == ExcludeNone }

// retained reports whether the file stays in the agent's working diff set.
// Deletions are retained although they are never dispatched: they carry no new
// content to review but still belong to the change-file list the prompts show.
func (d fileDecision) retained() bool {
	return d.Reason == ExcludeNone || d.Reason == ExcludeDeleted
}

// selectFiles returns one decision per diff in input order. Keep selection
// pure so preview and review agree before dispatch. Budget exhaustion,
// resume reuse and provider failures are execution outcomes.
func (a *Agent) selectFiles(diffs []model.Diff) []fileDecision {
	limit := llmloop.PromptTokenLimit(a.args.Template.MaxTokens)
	decisions := make([]fileDecision, 0, len(diffs))
	for _, d := range diffs {
		dec := fileDecision{Diff: d, Reason: a.whyExcluded(d)}
		switch {
		case dec.Reason != ExcludeNone:
		case d.IsDeleted:
			dec.Reason = ExcludeDeleted
		case limit > 0:
			// Counted only when a limit is configured, so the tokenizer pass is
			// skipped entirely for max_tokens=0.
			dec.DiffTokens = llm.CountTokens(d.Diff)
			if dec.DiffTokens > limit {
				dec.Reason = ExcludeTooLarge
			}
		}
		decisions = append(decisions, dec)
	}
	return decisions
}

// whyExcluded applies the static gates — binary, the built-in secret paths,
// user exclude/include, then the extension allowlist and default-path patterns
// — and returns the specific reason a file is excluded, or ExcludeNone when it
// survives all of them. It answers only what the path and the diff header say;
// the size gate lives in selectFiles because it needs the resolved token limit.
func (a *Agent) whyExcluded(d model.Diff) ExcludeReason {
	if snapshot := a.args.WorkspaceSnapshot; snapshot != nil && snapshot.Omitted[d.NewPath] {
		return model.ExcludeSnapshotSize
	}
	return a.staticExclusion(d)
}

func (a *Agent) staticExclusion(d model.Diff) ExcludeReason {
	if d.IsBinary {
		return ExcludeBinary
	}

	path := effectivePath(d)
	f := a.args.FileFilter

	// Ahead of both user rules: no include glob can admit a credential path,
	// and no user exclude can claim it under a different reason.
	if allowedext.IsSecretPath(d.OldPath) || allowedext.IsSecretPath(d.NewPath) {
		return ExcludeSecret
	}

	if f != nil && f.IsUserExcluded(path) {
		return ExcludeUserRule
	}

	if f != nil && f.HasInclude() && f.IsUserIncluded(path) {
		return ExcludeNone
	}

	ext := a.extFromPath(path)
	if ext != "" && !allowedext.IsAllowedExt(ext) {
		return ExcludeExtension
	}

	// The provider already rejected disallowed roots. Strip only the admitted
	// root so nested exclusions and test-file patterns still apply.
	if f != nil && len(f.AllowProviderDirectories) > 0 {
		if prefix := diff.ProviderDirPrefix(path); prefix != "" {
			path = strings.TrimPrefix(strings.ToLower(path), strings.ToLower(prefix))
		}
	}
	if allowedext.IsExcludedPath(path) {
		return ExcludeDefaultPath
	}

	return ExcludeNone
}

// selectionCounts is the run-level rollup of one selection pass.
type selectionCounts struct {
	Selected    int // files that enter the selected set
	TooLarge    int // files dropped by the per-file diff-size ceiling
	NotCaptured int
}

// summarizeSelection returns the diffs the run keeps working with, plus the
// counts Run reports.
func summarizeSelection(decisions []fileDecision) ([]model.Diff, selectionCounts) {
	var counts selectionCounts
	kept := make([]model.Diff, 0, len(decisions))
	for _, dec := range decisions {
		if dec.retained() {
			kept = append(kept, dec.Diff)
		}
		switch {
		case dec.selected():
			counts.Selected++
		case dec.Reason == ExcludeTooLarge:
			counts.TooLarge++
		case dec.Reason == model.ExcludeSnapshotSize:
			counts.NotCaptured++
		}
	}
	return kept, counts
}
