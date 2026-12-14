// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"fmt"
	"regexp"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/gitcmd"
)

func RevisionReader(repo, revision string, runner *gitcmd.Runner) FileReader {
	if revision == "" {
		return FileReader{RepoDir: repo, Mode: ModeEmpty, Runner: runner}
	}
	return FileReader{RepoDir: repo, Mode: ModeCommit, Ref: revision, Runner: runner.WithAttributeSource(revision)}
}

type CodeAccess struct {
	newReader FileReader
	oldReader FileReader
}

func NewReadOnlyRegistry(current *FileReader, access *CodeAccess, diffs DiffMap) *Registry {
	registry := NewRegistry()
	reader := NewFileRead(current)
	reader.Access = access
	finder := NewFileFind(current)
	finder.Access = access
	search := NewCodeSearch(current)
	search.Access = access
	registry.Register(reader)
	registry.Register(finder)
	patches := NewFileReadDiff(diffs)
	if current != nil {
		patches.Omitted = current.Omitted
	}
	registry.Register(patches)
	registry.Register(search)
	return registry
}

func NewComparisonCodeAccess(current, previous FileReader) (*CodeAccess, error) {
	if current.Ref == "" || (current.Mode != ModeRange && current.Mode != ModeCommit) {
		return nil, fmt.Errorf("comparison code access requires a pinned new version")
	}
	if previous.Mode != ModeEmpty && (previous.Ref == "" || (previous.Mode != ModeRange && previous.Mode != ModeCommit)) {
		return nil, fmt.Errorf("comparison code access requires a pinned old version or an empty tree")
	}
	return &CodeAccess{newReader: current, oldReader: previous}, nil
}

var pinnedRevision = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

func ValidateComparison(mode ReviewMode, refs diff.InputResolution, snapshot *diff.WorkspaceSnapshot) error {
	if refs.BaseIsEmpty {
		if refs.ResolvedBase != "" || mode == ModeRange {
			return fmt.Errorf("invalid empty base for code access")
		}
	} else if !pinnedRevision.MatchString(refs.ResolvedBase) {
		return fmt.Errorf("code access requires a pinned base commit or an empty tree")
	}
	switch mode {
	case ModeWorkspace:
		if refs.ResolvedHead != "" || refs.ExactRange != "" || snapshot == nil || snapshot.Base != refs || snapshot.Runner == nil || !pinnedRevision.MatchString(snapshot.Head) {
			return fmt.Errorf("workspace code access requires a matching captured snapshot")
		}
	case ModeRange, ModeCommit:
		if snapshot != nil || !pinnedRevision.MatchString(refs.ResolvedHead) {
			return fmt.Errorf("code access requires a pinned target commit")
		}
	default:
		return fmt.Errorf("unknown review mode: %d", mode)
	}
	return nil
}

func NewResolvedCodeAccess(repoDir string, mode ReviewMode, refs diff.InputResolution, runner *gitcmd.Runner, snapshot *diff.WorkspaceSnapshot) (*FileReader, *CodeAccess, error) {
	if err := ValidateComparison(mode, refs, snapshot); err != nil {
		return nil, nil, err
	}
	previous := FileReader{RepoDir: repoDir, Mode: ModeCommit, Ref: refs.ResolvedBase, Runner: runner}
	if refs.BaseIsEmpty {
		previous.Mode = ModeEmpty
	}
	current := FileReader{RepoDir: repoDir, Mode: mode, Ref: refs.ResolvedHead, Runner: runner}
	if mode == ModeWorkspace {
		current = RevisionReader(repoDir, snapshot.Head, snapshot.Runner)
		current.Omitted = snapshot.Omitted
		previous = RevisionReader(repoDir, refs.ResolvedBase, snapshot.Runner)
	}
	access, err := NewComparisonCodeAccess(current, previous)
	return &current, access, err
}

func (access *CodeAccess) execute(ctx context.Context, args map[string]any, current *FileReader, run func(*FileReader) (string, error)) (string, error) {
	rawSide, supplied := args["side"]
	if access == nil {
		if supplied {
			return "", fmt.Errorf("side is not supported for this task")
		}
		return run(current)
	}
	side := "new"
	if supplied {
		var valid bool
		side, valid = rawSide.(string)
		if !valid || (side != "new" && side != "old") {
			return "", fmt.Errorf("side must be new or old")
		}
	}
	if side == "new" {
		return run(&access.newReader)
	}
	prefix := "SIDE: old\nREVISION: " + access.oldReader.Ref + "\n"
	if access.oldReader.Mode == ModeEmpty {
		prefix = "SIDE: old\nSOURCE: empty-tree\n"
	}
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("%s%w", prefix, err)
	}
	content, err := run(&access.oldReader)
	if err != nil {
		return "", fmt.Errorf("%s%w", prefix, err)
	}
	return prefix + content, nil
}
