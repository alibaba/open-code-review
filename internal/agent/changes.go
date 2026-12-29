// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/alibaba/open-code-review/internal/model"
)

func summaryPath(path string) string {
	if strings.ContainsAny(path, "\r\n") {
		return strconv.Quote(path)
	}
	return path
}

// formatDiffEntry keeps the grouping list and the other-changed-files block
// consistent, with one line per file.
func formatDiffEntry(d model.Diff) string {
	status := "MODIFIED"
	path := summaryPath(effectivePath(d))
	switch {
	case d.IsNew:
		status = "ADDED"
	case d.IsDeleted:
		status = "DELETED"
	case d.IsRenamed:
		status = "RENAMED"
		if d.OldPath != "" && d.NewPath != "" {
			path = summaryPath(d.OldPath) + " -> " + path
		}
	}
	entry := fmt.Sprintf("%s   %s (+%d/-%d)", status, path, d.Insertions, d.Deletions)
	if d.OldMode != "" && d.NewMode != "" && d.OldMode != d.NewMode {
		entry += " [mode: " + d.OldMode + " -> " + d.NewMode + "]"
	}
	return entry
}

type changeList struct {
	rows []string
	size int
}

// Both calls run before worker launch. Retained context (including deletions
// and reused files) must have the same row indices as a.diffs.
func (a *Agent) prepareChangeList(multipleGroups bool) {
	if !multipleGroups || a.changes.rows != nil {
		return
	}
	a.changes.rows = make([]string, len(a.diffs))
	for i, d := range a.diffs {
		if !d.IsBinary {
			a.changes.rows[i] = formatDiffEntry(d)
			a.changes.size += len(a.changes.rows[i]) + 1
		}
	}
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
