// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"context"
	"fmt"
	"strings"
)

func (provider *Provider) ResolveRangeComparison(ctx context.Context) (InputResolution, error) {
	from := provider.resolveCommit(ctx, provider.from)
	if from == "" {
		return InputResolution{}, fmt.Errorf("resolve commit %q", provider.from)
	}
	head := provider.resolveCommit(ctx, provider.to)
	if head == "" {
		return InputResolution{}, fmt.Errorf("resolve commit %q", provider.to)
	}
	base := provider.computeMergeBase(ctx, from, head)
	if base == "" {
		return InputResolution{}, fmt.Errorf("resolve merge-base between %q and %q", provider.from, provider.to)
	}
	return InputResolution{ResolvedBase: base, ResolvedHead: head, ExactRange: base + ".." + head}, nil
}

func (provider *Provider) ResolveCommitComparison(ctx context.Context) (InputResolution, error) {
	head := provider.resolveCommit(ctx, provider.commit)
	if head == "" {
		return InputResolution{}, fmt.Errorf("cannot resolve commit %q", provider.commit)
	}
	content, err := provider.runGit(ctx, "cat-file", "commit", head)
	if err != nil {
		return InputResolution{}, fmt.Errorf("read commit %s: %w", head, err)
	}
	resolution := InputResolution{ResolvedHead: head, BaseIsEmpty: true}
	for line := range strings.SplitSeq(content, "\n") {
		if line == "" {
			break
		}
		if parent, ok := strings.CutPrefix(line, "parent "); ok {
			if provider.resolveCommit(ctx, parent) != parent {
				return InputResolution{}, fmt.Errorf("comparison parent %s is unavailable", parent)
			}
			parents := provider.commitParents(ctx, head)
			if len(parents) == 0 || parents[0] != parent {
				return InputResolution{}, fmt.Errorf("comparison parent %s is not visible in Git history; deepen the clone before reviewing this commit", parent)
			}
			resolution.ResolvedBase = parent
			resolution.ExactRange = parent + ".." + head
			resolution.BaseIsEmpty = false
			break
		}
	}
	return resolution, nil
}
