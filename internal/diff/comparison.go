// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"context"
	"fmt"
	"strings"
)

func (provider *Provider) ResolveCommitComparison(ctx context.Context) (InputResolution, error) {
	head := provider.resolveCommit(ctx, provider.commit)
	if head == "" {
		return InputResolution{}, fmt.Errorf("cannot resolve commit %q", provider.commit)
	}
	content, _, err := provider.runGitSplit(ctx, "cat-file", "commit", head)
	if err != nil {
		return InputResolution{}, fmt.Errorf("read commit %s: %w", head, err)
	}
	var parent string
	for line := range strings.SplitSeq(content, "\n") {
		if line == "" {
			break
		}
		if id, ok := strings.CutPrefix(line, "parent "); ok {
			parent = id
			if parent == "" || provider.resolveCommit(ctx, parent) != parent {
				return InputResolution{}, fmt.Errorf("comparison parent %s is unavailable", parent)
			}
			break
		}
	}
	parents, err := provider.commitParents(ctx, head)
	if err != nil {
		return InputResolution{}, fmt.Errorf("read parents of commit %s: %w", head, err)
	}
	if parent == "" {
		if len(parents) != 0 {
			return InputResolution{}, fmt.Errorf("commit %s has a visible parent but no parent header", head)
		}
		return InputResolution{ResolvedHead: head, BaseIsEmpty: true}, nil
	}
	if len(parents) == 0 || parents[0] != parent {
		return InputResolution{}, fmt.Errorf("comparison parent %s is not visible in Git history; deepen the clone before reviewing this commit", parent)
	}
	return InputResolution{ResolvedHead: head, ResolvedBase: parent, ExactRange: parent + ".." + head}, nil
}
