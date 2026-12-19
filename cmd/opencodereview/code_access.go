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
	"github.com/alibaba/open-code-review/internal/tool"
)

type reviewCodeTools struct {
	reader     *tool.FileReader
	access     *tool.CodeAccess
	resolution *diff.InputResolution
	snapshot   *diff.WorkspaceSnapshot
}

func (cc *commonContext) captureWorkspace(ctx context.Context, base diff.InputResolution, preview, liveParent bool) (*diff.WorkspaceSnapshot, error) {
	opts := diff.WorkspaceOptions{Preview: preview, LiveParent: liveParent}
	if cc.FileFilter != nil {
		opts.AllowProviderDirectories = cc.FileFilter.AllowProviderDirectories
	}
	return diff.CaptureWorkspaceWithOptions(ctx, cc.RepoDir, base, cc.GitRunner, opts)
}

func (setup *reviewCodeTools) captureWorkspace(ctx context.Context, cc *commonContext, opts reviewOptions) error {
	if opts.concurrentTaskTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(opts.concurrentTaskTimeout)*time.Minute)
		defer cancel()
	}
	snapshot, err := cc.captureWorkspace(ctx, *setup.resolution, false, opts.liveWorkspaceParent)
	if err != nil {
		return err
	}
	current := tool.RevisionReader(cc.RepoDir, snapshot.Head, snapshot.Runner)
	current.Omitted = snapshot.Omitted
	previous := tool.RevisionReader(cc.RepoDir, snapshot.Base.ResolvedBase, snapshot.Runner)
	access, err := tool.NewComparisonCodeAccess(current, previous)
	if err != nil {
		return errors.Join(err, snapshot.Close())
	}
	cc.Resolver = cc.Resolver.WithWorkspaceSnapshot(snapshot.Head, snapshot.Runner)
	setup.snapshot = snapshot
	setup.reader, setup.access = &current, access
	return nil
}

func prepareReviewCodeTools(ctx context.Context, cc *commonContext, opts reviewOptions, resolution *diff.InputResolution) (*reviewCodeTools, error) {
	mode := tool.ParseReviewMode(opts.from, opts.to, opts.commit)
	if resolution == nil {
		var err error
		resolution, err = agent.ResolveComparisonInput(ctx, agent.Args{
			RepoDir: cc.RepoDir, From: opts.from, To: opts.to, Commit: opts.commit, GitRunner: cc.GitRunner,
		})
		if err != nil {
			return nil, err
		}
	}
	if resolution == nil || (resolution.ResolvedBase == "" && !resolution.BaseIsEmpty) || (resolution.ResolvedBase != "" && resolution.BaseIsEmpty) {
		return nil, fmt.Errorf("code access requires a resolved base or an empty tree")
	}
	setup := &reviewCodeTools{resolution: resolution}
	if mode == tool.ModeWorkspace {
		if err := setup.captureWorkspace(ctx, cc, opts); err != nil {
			return nil, fmt.Errorf("capture workspace: %w", err)
		}
		return setup, nil
	}
	if resolution.ResolvedHead == "" {
		return nil, fmt.Errorf("comparison code access requires resolved comparison endpoints")
	}
	reader := &tool.FileReader{RepoDir: cc.RepoDir, Mode: mode, Ref: fileReadRef(mode, opts, resolution), Runner: cc.GitRunner}
	setup.reader = reader
	previous := *reader
	previous.Mode = tool.ModeCommit
	previous.Ref = resolution.ResolvedBase
	if resolution.BaseIsEmpty {
		previous.Mode = tool.ModeEmpty
	}
	var err error
	setup.access, err = tool.NewComparisonCodeAccess(*reader, previous)
	if err != nil {
		return nil, err
	}
	return setup, nil
}
