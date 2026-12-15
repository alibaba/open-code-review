// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package codescope

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/tool"
)

type Scope struct {
	repo      string
	old, head string
	runner    *gitcmd.Runner
	allowed   map[string]map[string]bool
	omitted   model.SnapshotOmissions
}

type Input struct {
	RepoDir    string
	Mode       tool.ReviewMode
	Resolution diff.InputResolution
	Snapshot   *diff.WorkspaceSnapshot
	GitRunner  *gitcmd.Runner
	Filter     *rules.FileFilter
}

type cacheKey struct{}

type scopeCache struct {
	gate     chan struct{}
	input    Input
	excludes []string
	scope    *Scope
}

func WithCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, cacheKey{}, &scopeCache{gate: make(chan struct{}, 1)})
}

func New(ctx context.Context, input Input) (*Scope, error) {
	if input.RepoDir == "" {
		return nil, fmt.Errorf("code scope requires a repository")
	}
	if err := tool.ValidateComparison(input.Mode, input.Resolution, input.Snapshot); err != nil {
		return nil, err
	}
	cache, _ := ctx.Value(cacheKey{}).(*scopeCache)
	if cache == nil {
		return buildScope(ctx, input)
	}
	select {
	case cache.gate <- struct{}{}:
		defer func() { <-cache.gate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := input
	key.Filter = nil
	var excludes []string
	if input.Filter != nil {
		excludes = input.Filter.Exclude
	}
	if cache.scope != nil && cache.input == key && slices.Equal(cache.excludes, excludes) {
		return cache.scope, nil
	}
	scope, err := buildScope(ctx, input)
	if err == nil {
		cache.input, cache.excludes, cache.scope = key, slices.Clone(excludes), scope
	}
	return scope, err
}

func buildScope(ctx context.Context, input Input) (*Scope, error) {
	repo, refs, filter := input.RepoDir, input.Resolution, input.Filter
	scope := &Scope{repo: repo, old: refs.ResolvedBase, head: refs.ResolvedHead, allowed: map[string]map[string]bool{}}
	if snapshot := input.Snapshot; snapshot != nil {
		scope.head, scope.runner = snapshot.Head, snapshot.Runner
		scope.omitted = maps.Clone(snapshot.Omitted)
		maps.DeleteFunc(scope.omitted, func(name string, _ bool) bool { return !diff.InventoryPathAllowed(name, filter) })
	} else {
		var err error
		scope.runner, err = input.GitRunner.ForAnalysis(ctx, repo)
		if err != nil {
			return nil, err
		}
	}
	if input.Mode == tool.ModeCommit {
		actual, err := diff.NewCommitProvider(repo, scope.head, scope.runner).ResolveCommitComparison(ctx)
		if err != nil {
			return nil, err
		}
		if actual.ResolvedBase != refs.ResolvedBase || actual.BaseIsEmpty != refs.BaseIsEmpty {
			return nil, fmt.Errorf("commit comparison does not match the resolved parent or empty tree")
		}
	}
	for side, revision := range map[string]string{"old": scope.old, "new": scope.head} {
		if revision != "" {
			if _, err := scope.runner.Output(ctx, repo, "cat-file", "-e", revision+"^{commit}"); err != nil {
				return nil, fmt.Errorf("%s revision is not an available commit: %w", side, err)
			}
		}
		paths, err := diff.RevisionInventoryPaths(ctx, repo, revision, scope.runner, filter)
		if err != nil {
			return nil, fmt.Errorf("list %s revision: %w", side, err)
		}
		scope.allowed[side] = paths
	}
	return scope, ctx.Err()
}

func (scope *Scope) GitRunner() *gitcmd.Runner {
	return scope.runner
}

func (scope *Scope) Allows(side, path string) bool {
	return scope.allowed[side][path]
}

func (scope *Scope) Describe(change model.Diff) diff.Change {
	entry := diff.DescribeChange(change, scope.Allows("old", change.OldPath), scope.Allows("new", change.NewPath))
	if scope.omitted[entry.NewPath] {
		entry.ExcludedReason = model.ExcludeSnapshotSize.Description()
	}
	return entry
}

type Tools struct {
	*Scope
	registry *tool.Registry
	Diffs    map[string]model.Diff
}

func (scope *Scope) Tools(changes []model.Diff) (*Tools, error) {
	current := tool.RevisionReader(scope.repo, scope.head, scope.runner)
	previous := tool.RevisionReader(scope.repo, scope.old, scope.runner)
	access, err := tool.NewComparisonCodeAccess(current, previous)
	if err != nil {
		return nil, err
	}
	result := &Tools{Scope: scope, registry: tool.NewRegistry(), Diffs: map[string]model.Diff{}}
	diffMap := map[string]string{}
	for _, changed := range changes {
		entry := scope.Describe(changed)
		if entry.ExcludedReason != "" {
			continue
		}
		key := entry.NewPath
		if _, exists := diffMap[key]; exists {
			return nil, fmt.Errorf("duplicate diff path %q", key)
		}
		diffMap[key] = changed.Diff
		result.Diffs[key] = changed
	}
	result.registry.Register(&tool.FileReadProvider{Access: access})
	result.registry.Register(&tool.CodeSearchProvider{Access: access})
	patches := tool.NewFileReadDiff(tool.NewDiffMap(diffMap))
	patches.Omitted = scope.omitted
	result.registry.Register(patches)
	result.registry.Freeze()
	return result, nil
}

func (code *Tools) Supports(name string) bool {
	_, known := code.registry.Get(name)
	return known || name == "file_find"
}

type Result struct {
	Content                             string
	Truncated, HasExcerpts, Unavailable bool
}

func (code *Tools) Execute(ctx context.Context, name string, args map[string]any) (Result, error) {
	side := "new"
	if raw, supplied := args["side"]; supplied && name != "file_read_diff" {
		side, _ = raw.(string)
		if side != "old" && side != "new" {
			return Result{}, fmt.Errorf("side must be new or old")
		}
	}
	if name == "file_read" {
		path, _ := args["file_path"].(string)
		if !code.Allows(side, path) {
			if side == "new" {
				if err := code.omitted.ReadError(path); err != nil {
					return Result{Unavailable: true}, err
				}
			}
			return Result{Unavailable: true}, fmt.Errorf("file is unavailable in the authorized %s scope", side)
		}
	}
	if name == "file_find" {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		paths := slices.Sorted(maps.Keys(code.allowed[side]))
		query, _ := args["query_name"].(string)
		sensitive, _ := args["case_sensitive"].(bool)
		matches, err := tool.MatchFileNames(ctx, paths, query, sensitive, 101, func(path string) bool { return code.Allows(side, path) })
		if err != nil {
			return Result{}, err
		}
		content := "No authorized files returned."
		if len(matches) > 0 {
			content = strings.Join(matches[:min(100, len(matches))], "\n")
		}
		return Result{Content: code.sidePrefix(side) + content, Truncated: len(matches) > 100}, nil
	}
	provider, ok := code.registry.Get(name)
	if !ok {
		return Result{}, fmt.Errorf("tool is unavailable")
	}
	if name == "code_search" {
		content, excerpts, err := code.search(ctx, provider, args, side)
		return Result{Content: content, HasExcerpts: excerpts}, err
	}
	content, err := provider.Execute(ctx, args)
	return Result{Content: content}, err
}
