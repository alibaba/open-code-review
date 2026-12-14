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

func (setup *reviewCodeTools) captureWorkspace(ctx context.Context, cc *commonContext, opts reviewOptions) error {
	if opts.concurrentTaskTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(opts.concurrentTaskTimeout)*time.Minute)
		defer cancel()
	}
	capture := diff.CaptureWorkspace
	if opts.liveWorkspaceParent {
		capture = diff.CaptureWorkspaceForLiveParent
	}
	snapshot, err := capture(ctx, cc.RepoDir, *setup.resolution, cc.GitRunner)
	if err != nil {
		return err
	}
	current, access, err := tool.NewResolvedCodeAccess(cc.RepoDir, tool.ModeWorkspace, *setup.resolution, cc.GitRunner, snapshot)
	if err != nil {
		return errors.Join(err, snapshot.Close())
	}
	cc.Resolver = cc.Resolver.WithWorkspaceSnapshot(snapshot.Head, snapshot.Runner)
	setup.snapshot = snapshot
	setup.reader, setup.access = current, access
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
	var err error
	setup.reader, setup.access, err = tool.NewResolvedCodeAccess(cc.RepoDir, mode, *resolution, cc.GitRunner, nil)
	if err != nil {
		return nil, err
	}
	return setup, nil
}
