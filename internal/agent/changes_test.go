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
	direct := Agent{diffs: files}
	cached := Agent{diffs: files}
	cached.prepareChangeList(true)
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
		want := strings.Join(rows, "\n")
		for _, a := range []*Agent{&direct, &cached} {
			if got := a.buildChangeFilesExceptGroup(group); got != want {
				t.Fatalf("mask %d, cached=%t: got %q, want %q", mask, a == &cached, got, want)
			}
		}
	}
}

// The first file in the pair resolves its rules during validation and again
// during dispatch. Capture both snapshots without adding a production hook.
type changeListProbe struct {
	agent *Agent
	seen  [][]string
}

func (p *changeListProbe) Resolve(path string) string {
	if path == p.agent.diffs[0].NewPath {
		p.seen = append(p.seen, p.agent.changes.rows)
	}
	return ""
}

func TestChangeRowsAcrossGroupingAndDispatch(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		files                int
		wantEarly, wantFinal bool
	}{
		{"single group", 2, false, false},
		{"at limit", maxFilesPerGroup, false, true},
		{"over limit", maxFilesPerGroup + 1, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := makeBudgetDiffs(tc.files)
			files[1].OldPath, files[1].NewPath = "f0_test.go", "f0_test.go"
			deleted := model.Diff{IsDeleted: true, OldPath: "removed.go", NewPath: "/dev/null"}
			a := newManifestFlowAgent(t, append(files, deleted), nil)
			probe := &changeListProbe{agent: a}
			a.args.SystemRule = probe
			if _, err := a.dispatchSubtasks(t.Context()); err != nil {
				t.Fatal(err)
			}
			if len(probe.seen) != 2 {
				t.Fatalf("expected validation and dispatch, got %d snapshots", len(probe.seen))
			}
			early, final := probe.seen[0], probe.seen[1]
			if (early != nil) != tc.wantEarly || (final != nil) != tc.wantFinal {
				t.Fatalf("cached during validation=%t, dispatch=%t", early != nil, final != nil)
			}
			if final != nil && (len(final) != len(a.diffs) || final[len(files)] != formatDiffEntry(deleted)) {
				t.Fatal("missing retained deletion")
			}
			if early != nil && &early[0] != &final[0] {
				t.Fatal("change rows rebuilt after validation")
			}
			if a.changes.rows != nil {
				t.Fatal("change rows retained after dispatch")
			}
		})
	}
}
