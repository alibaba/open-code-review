// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"errors"
	"fmt"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

// newDiffProvider resolves the configured input to a diff provider.
func (a *Agent) newDiffProvider() *diff.Provider {
	// A sealed input substitutes the commit SHAs a pre-flight resolve already froze
	// for the refs the user typed. Both loads then read the same immutable objects,
	// which is what makes this run's input provably the admitted one: a ref moving
	// after admission can no longer change what gets reviewed. Neither mode's
	// semantics shift under the substitution — range keeps its merge-base, because
	// the sealed base already is that merge-base and merge-base(base, head) is base
	// whenever base is an ancestor of head; commit mode keeps its first-parent
	// comparison, which is derived from the commit rather than from its spelling.
	// Workspace mode has no user-authored new revision.
	from, to, commit := a.args.From, a.args.To, a.args.Commit
	if s := a.args.SealedInput; s != nil && s.ResolvedHead != "" {
		switch {
		case commit != "":
			commit = s.ResolvedHead
		case s.ResolvedBase != "":
			from, to = s.ResolvedBase, s.ResolvedHead
		}
	}

	switch {
	case commit != "":
		return diff.NewCommitProvider(a.args.RepoDir, commit, a.args.GitRunner)
	case from != "" && to != "":
		return diff.NewProvider(a.args.RepoDir, from, to, a.args.GitRunner)
	default:
		if a.args.SealedInput != nil {
			return diff.NewWorkspaceProviderWithBase(a.args.RepoDir, *a.args.SealedInput, a.args.GitRunner)
		}
		return diff.NewWorkspaceProvider(a.args.RepoDir, a.args.GitRunner)
	}
}

// loadDiffs populates the diff-related fields used by normal review runs.
func (a *Agent) loadDiffs(ctx context.Context) error {
	provider := a.newDiffProvider()

	if snapshot := a.args.WorkspaceSnapshot; snapshot != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
		a.diffs = snapshot.Diffs()
		a.inputResolution = snapshot.Base
	} else if a.manifestMode() == session.InputModeWorkspace {
		return errors.New("workspace review requires a captured snapshot")
	} else {
		parsed, err := provider.GetDiff(ctx)
		if err != nil {
			return fmt.Errorf("get diffs: %w", err)
		}
		a.diffs = parsed
		a.inputResolution = provider.ResolveInput(ctx)
	}

	// Freeze this run's real commit endpoints and repository identity while the
	// git-backed provider and a live context are in hand; finalizeManifest reads
	// these (never re-resolving) so the manifest records the input as it was at
	// dispatch time, even on a later skipped or failed path.
	a.repoRemoteIdentity = provider.RemoteIdentity(ctx)

	for i := range a.diffs {
		d := &a.diffs[i]
		a.totalInsertions += d.Insertions
		a.totalDeletions += d.Deletions
	}

	return ctx.Err()
}

// injectDiffMap builds a read-only DiffMap from parsed diffs and sets it
// on the FileReadDiffProvider. Must be called after loadDiffs and before
// any concurrent access to the registry.
func (a *Agent) injectDiffMap() {
	var omitted model.SnapshotOmissions
	if snapshot := a.args.WorkspaceSnapshot; snapshot != nil {
		omitted = snapshot.Omitted
	}
	m := make(map[string]string, len(a.diffs))
	for i := range a.diffs {
		d := &a.diffs[i]
		if omitted[d.NewPath] {
			continue
		}
		m[effectivePath(*d)] = d.Diff
	}
	dm := tool.NewDiffMap(m)
	if p, ok := a.args.Tools.Get(tool.FileReadDiff.Name()); ok {
		if frd, ok := p.(*tool.FileReadDiffProvider); ok {
			frd.SetDiffMap(dm)
			frd.Omitted = omitted
		}
	}
}

// allDiffs exposes the reviewed diff set for cross-file comment re-filing.
// It is read-only and safe to call from the per-group subtask goroutines: every
// mutation of a.diffs (the selection Run applies) completes before dispatch
// begins, so the slice is stable for the rest of the run.
func (a *Agent) allDiffs() []model.Diff {
	return a.diffs
}
