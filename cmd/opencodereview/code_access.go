// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"context"

	"github.com/alibaba/open-code-review/internal/agent"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/tool"
)

type reviewCodeTools struct {
	reader     *tool.FileReader
	access     *tool.CodeAccess
	resolution *diff.InputResolution
}

func prepareReviewCodeTools(ctx context.Context, repoDir string, opts reviewOptions, runner *gitcmd.Runner, resolution *diff.InputResolution) (*reviewCodeTools, error) {
	mode := tool.ParseReviewMode(opts.from, opts.to, opts.commit)
	if resolution == nil {
		var err error
		resolution, err = agent.ResolveComparisonInput(ctx, agent.Args{
			RepoDir: repoDir, From: opts.from, To: opts.to, Commit: opts.commit, GitRunner: runner,
		})
		if err != nil {
			return nil, err
		}
	}
	reader, access, err := tool.NewResolvedCodeAccess(repoDir, mode, *resolution, runner)
	if err != nil {
		return nil, err
	}
	return &reviewCodeTools{reader: reader, access: access, resolution: resolution}, nil
}
