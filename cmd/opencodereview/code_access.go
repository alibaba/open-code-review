// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/alibaba/open-code-review/internal/agent"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/tool"
)

type reviewCodeTools struct {
	reader     *tool.FileReader
	access     *tool.CodeAccess
	resolution *diff.InputResolution
	snapshot   *diff.WorkspaceSnapshot
}

func (setup *reviewCodeTools) captureWorkspace(ctx context.Context, cc *commonContext, opts reviewOptions) error {
	if opts.concurrentTaskTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(opts.concurrentTaskTimeout)*time.Minute)
		defer cancel()
	}
	snapshot, err := diff.CaptureWorkspace(ctx, cc.RepoDir, *setup.resolution, cc.GitRunner)
	if err != nil {
		return err
	}
	current := tool.RevisionReader(setup.reader.RepoDir, snapshot.Head, snapshot.Runner)
	previous := tool.RevisionReader(setup.reader.RepoDir, snapshot.Base.ResolvedBase, snapshot.Runner)
	access, err := tool.NewComparisonCodeAccess(current, previous)
	if err != nil {
		return errors.Join(err, snapshot.Close())
	}
	resolver, filter, err := cc.Resolver.WithWorkspaceSnapshot(ctx, snapshot.Head, snapshot.Runner)
	if err != nil {
		return errors.Join(err, snapshot.Close())
	}
	redactor, err := redactorForResolver(resolver)
	if err != nil {
		return errors.Join(err, snapshot.Close())
	}
	snapshot.SetRedactor(redactor)
	cc.Resolver, cc.FileFilter = resolver, filter
	cc.Redactor = redactor
	applyCLIExcludes(cc, splitPaths(opts.excludes))
	setup.snapshot = snapshot
	setup.reader, setup.access = &current, access
	return nil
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
	reader := &tool.FileReader{
		RepoDir: repoDir, Mode: mode, Ref: fileReadRef(mode, opts, resolution), Runner: runner,
	}
	setup := &reviewCodeTools{reader: reader, resolution: resolution}
	if resolution == nil || (resolution.ResolvedBase == "" && !resolution.BaseIsEmpty) || (resolution.ResolvedBase != "" && resolution.BaseIsEmpty) {
		return nil, fmt.Errorf("code access requires a resolved base or an empty tree")
	}
	previous := *reader
	previous.Mode = tool.ModeCommit
	previous.Ref = resolution.ResolvedBase
	if resolution.BaseIsEmpty {
		previous.Mode = tool.ModeEmpty
	}
	var err error
	if mode != tool.ModeWorkspace {
		if resolution.ResolvedHead == "" {
			return nil, fmt.Errorf("comparison code access requires resolved comparison endpoints")
		}
		setup.access, err = tool.NewComparisonCodeAccess(*reader, previous)
	} else {
		if resolution.ResolvedHead != "" || resolution.ExactRange != "" {
			return nil, fmt.Errorf("workspace code access cannot have a resolved head or range")
		}
		setup.access, err = tool.NewWorkspaceCodeAccess(*reader, previous)
	}
	if err != nil {
		return nil, err
	}
	return setup, nil
}
