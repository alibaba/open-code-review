// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"fmt"
	"strings"

	"github.com/alibaba/open-code-review/internal/model"
)

// formatDiffEntry renders one changed file as STATUS   path (+N/-M). It is the
// shared shape for both the grouping file list and the other-changed-files
// block, so every prompt that enumerates files presents them identically.
func formatDiffEntry(d model.Diff) string {
	status := "MODIFIED"
	switch {
	case d.IsNew:
		status = "ADDED"
	case d.IsDeleted:
		status = "DELETED"
	case d.IsRenamed:
		status = "RENAMED"
	}
	return fmt.Sprintf("%s   %s (+%d/-%d)", status, effectivePath(d), d.Insertions, d.Deletions)
}

type changeList struct {
	rows []string
	size int
}

// Render once before launching workers, but only if groups will share the
// rows. A single group commonly excludes the entire list.
func newChangeList(diffs []model.Diff, groups int) changeList {
	if groups < 2 {
		return changeList{}
	}
	list := changeList{rows: make([]string, len(diffs))}
	for i, d := range diffs {
		if !d.IsBinary {
			list.rows[i] = formatDiffEntry(d)
			list.size += len(list.rows[i]) + 1
		}
	}
	return list
}

// Groups are bounded by maxFilesPerGroup. Checking both names directly
// avoids constructing a path set for every prompt, even for singletons.
func inGroup(d *model.Diff, group []model.Diff) bool {
	for i := range group {
		member := &group[i]
		if d.NewPath == member.NewPath || d.NewPath == member.OldPath ||
			d.OldPath == member.NewPath || d.OldPath == member.OldPath {
			return true
		}
	}
	return false
}

func (a *Agent) buildChangeFilesExceptGroup(groupDiffs []model.Diff) string {
	var sb strings.Builder
	for i := range a.diffs {
		d := &a.diffs[i]
		if d.IsBinary || inGroup(d, groupDiffs) {
			continue
		}
		if sb.Len() > 0 {
			sb.WriteByte('\n')
		} else {
			sb.Grow(a.changes.size)
		}
		if a.changes.rows != nil {
			sb.WriteString(a.changes.rows[i])
		} else {
			sb.WriteString(formatDiffEntry(*d))
		}
	}
	return sb.String()
}
