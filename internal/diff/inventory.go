// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"github.com/alibaba/open-code-review/internal/config/allowlist"
	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/model"
)

type Change struct {
	OldPath        string `json:"old_path"`
	NewPath        string `json:"new_path"`
	Deleted        bool   `json:"deleted"`
	Added          bool   `json:"added"`
	Renamed        bool   `json:"renamed"`
	ExcludedReason string `json:"excluded_reason,omitempty"`
}

func DescribeChange(changed model.Diff, oldAllowed, newAllowed bool) Change {
	entry := Change{OldPath: changed.OldPath, NewPath: changed.NewPath, Added: changed.IsNew, Deleted: changed.IsDeleted, Renamed: changed.IsRenamed}
	if entry.Added {
		entry.OldPath = entry.NewPath
	} else if entry.Deleted {
		entry.NewPath = entry.OldPath
	}
	switch {
	case !entry.Added && !oldAllowed || !entry.Deleted && !newAllowed:
		entry.ExcludedReason = "path is outside the authorized code scope"
	case changed.IsBinary:
		entry.ExcludedReason = "binary diff is unavailable to this task version"
	}
	return entry
}

func safeInventoryPath(filePath string) bool {
	lower := strings.ToLower(filePath)
	if allowedext.IsSecretPath(filePath) || path.Base(lower) == ".git-credentials" || strings.HasSuffix("/"+lower, "/.docker/config.json") {
		return false
	}
	if !fs.ValidPath(filePath) || !filepath.IsLocal(filePath) || filePath == "." || strings.ContainsAny(filePath, "\\:\x00\r\n\t") {
		return false
	}
	for component := range strings.SplitSeq(lower, "/") {
		if component == ".." || component == ".git" || component == ".ssh" || component == ".aws" || component == ".gnupg" {
			return false
		}
	}
	base := path.Base(lower)
	return base != ".env" && !strings.HasPrefix(base, ".env.") && base != ".netrc" && base != ".npmrc" &&
		base != ".pypirc" && base != "credentials" && !strings.HasPrefix(base, "id_rsa") && !strings.HasPrefix(base, "id_ed25519") &&
		!strings.HasSuffix(base, ".pem") && !strings.HasSuffix(base, ".key") && !strings.HasSuffix(base, ".p12") && !strings.HasSuffix(base, ".pfx")
}

func InventoryPathAllowed(name string, filter *rules.FileFilter) bool {
	return safeInventoryPath(name) && ProviderDirPrefix(name) == "" && (filter == nil || !filter.IsUserExcluded(name))
}

func RevisionInventoryPaths(ctx context.Context, repo, revision string, runner *gitcmd.Runner, filter *rules.FileFilter, paths ...string) (map[string]bool, error) {
	allowed := map[string]bool{}
	if revision == "" {
		return allowed, nil
	}
	if runner == nil {
		runner = gitcmd.New(1)
	}
	args := []string{"--literal-pathspecs", "ls-tree", "-r", "-z", "--full-tree", "--end-of-options", revision}
	data, err := runner.Output(ctx, repo, append(args, paths...)...)
	if err != nil {
		return nil, err
	}
	for entry := range strings.SplitSeq(string(data), "\x00") {
		if entry == "" {
			continue
		}
		metadata, name, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(metadata)
		if !ok || len(fields) != 3 {
			return nil, fmt.Errorf("invalid tree entry")
		}
		if fields[1] == "blob" && fields[0] != "120000" && InventoryPathAllowed(name, filter) {
			allowed[strings.Clone(name)] = true
		}
	}
	return allowed, nil
}

func (set DiffSet) ChangeInventory(snapshot *WorkspaceSnapshot, describe func(model.Diff) Change) []Change {
	changes := make([]Change, 0, len(set.Included))
	set.ForEachInOrder(func(changed model.Diff, reason model.ExcludeReason) {
		name := changed.NewPath
		if changed.IsDeleted {
			name = changed.OldPath
		}
		if reason == model.ExcludeGitignore || reason == model.ExcludeProviderDirectory && set.gitignore.Matches(name) {
			return
		}
		changes = append(changes, describe(changed))
	})
	if snapshot != nil {
		for _, changed := range snapshot.excludedUntracked {
			changes = append(changes, DescribeChange(changed, false, false))
		}
	}
	return changes
}
