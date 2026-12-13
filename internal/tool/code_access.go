// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"fmt"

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

func NewComparisonCodeAccess(current, previous FileReader) (*CodeAccess, error) {
	if current.Ref == "" || (current.Mode != ModeRange && current.Mode != ModeCommit) {
		return nil, fmt.Errorf("comparison code access requires a pinned new version")
	}
	if previous.Mode != ModeEmpty && (previous.Ref == "" || (previous.Mode != ModeRange && previous.Mode != ModeCommit)) {
		return nil, fmt.Errorf("comparison code access requires a pinned old version or an empty tree")
	}
	return &CodeAccess{newReader: current, oldReader: previous}, nil
}

func NewWorkspaceCodeAccess(current, previous FileReader) (*CodeAccess, error) {
	if current.Mode != ModeWorkspace || current.Ref != "" {
		return nil, fmt.Errorf("workspace code access requires a live working tree")
	}
	if (previous.Mode != ModeCommit || previous.Ref == "") && (previous.Mode != ModeEmpty || previous.Ref != "") {
		return nil, fmt.Errorf("workspace code access requires a pinned base or an empty tree")
	}
	return &CodeAccess{newReader: current, oldReader: previous}, nil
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
