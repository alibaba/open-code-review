// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestChangeListAliases(t *testing.T) {
	files := []model.Diff{
		{OldPath: "same", NewPath: "renamed", IsRenamed: true},
		{OldPath: "renamed", NewPath: "other", IsRenamed: true},
		{OldPath: "gone", NewPath: "/dev/null", IsDeleted: true},
		{OldPath: "gone2", NewPath: "/dev/null", IsDeleted: true},
		{OldPath: "binary", NewPath: "binary", IsBinary: true},
		{OldPath: "", NewPath: "name\nwith newline", IsNew: true},
		{OldPath: "", NewPath: "added", IsNew: true},
	}
	a := Agent{diffs: files}
	if a.findDiff("renamed") != &files[0] || a.findDiff("/dev/null") != &files[2] {
		t.Fatal("lookup must keep first occurrence")
	}
	for mask := 0; mask < 1<<len(files); mask++ {
		var group []model.Diff
		exclude := map[string]bool{}
		for i, d := range files {
			if mask&(1<<i) != 0 {
				group = append(group, d)
				exclude[d.NewPath] = true
				exclude[d.OldPath] = true
			}
		}
		var rows []string
		for _, d := range files {
			if !d.IsBinary && !exclude[d.NewPath] && !exclude[d.OldPath] {
				rows = append(rows, formatDiffEntry(d))
			}
		}
		if got, want := a.buildChangeFilesExceptGroup(group), strings.Join(rows, "\n"); got != want {
			t.Fatalf("mask %d: got %q, want %q", mask, got, want)
		}
	}
}
