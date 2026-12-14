// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package verifytask

import (
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/tool"
)

func prepareCodeTools(repo string, comparison Comparison, git *gitcmd.Runner) (*tool.Registry, error) {
	target, access, err := tool.NewResolvedCodeAccess(repo, comparison.Mode, comparison.Resolution, git, comparison.Snapshot)
	if err != nil {
		return nil, err
	}
	paths := make(map[string]string, len(comparison.Diffs))
	for _, change := range comparison.Diffs {
		if target.Omitted[change.NewPath] {
			continue
		}
		path := change.NewPath
		if change.IsDeleted {
			path = change.OldPath
		}
		paths[path] = change.Diff
	}
	registry := tool.NewReadOnlyRegistry(target, access, tool.NewDiffMap(paths))
	registry.Freeze()
	return registry, nil
}
