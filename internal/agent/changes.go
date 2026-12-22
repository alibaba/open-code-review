// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"slices"
	"strings"
	"sync"

	"github.com/alibaba/open-code-review/internal/model"
)

// Both prompt validation and dispatch need the same change list, with a
// different small set of rows removed. Index the retained (not just newly
// dispatched) files once, after selection has fixed their order.
type changeIndex struct {
	once    sync.Once
	rows    map[string][]int
	offsets []int
	text    string
}

func (a *Agent) changeList() *changeIndex {
	c := &a.changes
	c.once.Do(func() {
		c.rows = make(map[string][]int, len(a.diffs))
		c.offsets = make([]int, len(a.diffs)+1)
		var text strings.Builder
		for i, d := range a.diffs {
			c.rows[d.NewPath] = append(c.rows[d.NewPath], i)
			if d.OldPath != d.NewPath {
				c.rows[d.OldPath] = append(c.rows[d.OldPath], i)
			}
			if !d.IsBinary {
				text.WriteString(formatDiffEntry(d))
				text.WriteByte('\n')
			}
			c.offsets[i+1] = text.Len()
		}
		c.text = text.String()
	})
	return c
}

func (a *Agent) findDiff(path string) *model.Diff {
	rows := a.changeList().rows[path]
	if len(rows) == 0 {
		return nil
	}
	// Unlike final output resolution, the in-flight lookup uses the first match.
	return &a.diffs[rows[0]]
}

func (a *Agent) buildChangeFilesExceptGroup(group []model.Diff) string {
	c := a.changeList()
	var skip []int
	for _, d := range group {
		skip = append(skip, c.rows[d.NewPath]...)
		if d.OldPath != d.NewPath {
			skip = append(skip, c.rows[d.OldPath]...)
		}
	}
	slices.Sort(skip)
	skip = slices.Compact(skip)
	size := len(c.text)
	for _, i := range skip {
		size -= c.offsets[i+1] - c.offsets[i]
	}
	var out strings.Builder
	out.Grow(size)
	start := 0
	for _, i := range skip {
		out.WriteString(c.text[start:c.offsets[i]])
		start = c.offsets[i+1]
	}
	out.WriteString(c.text[start:])
	return strings.TrimSuffix(out.String(), "\n")
}
