// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"slices"
	"strings"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/groupsyntax"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
)

const targetWork = 100

type indexGroup struct {
	Label   string
	Indices []int
}

type groupingAnalysis struct {
	files      []model.Diff
	profiles   []fileProfile
	edges      []affinityEdge
	shared     []sharedChange
	limit      int
	promptFits func([]model.Diff) bool
}

func analyzeGrouping(ctx context.Context, files []model.Diff, limit int, facts map[int]groupsyntax.Facts) *groupingAnalysis {
	a := &groupingAnalysis{files: files, limit: limit}
	for id, file := range files {
		if ctx.Err() != nil {
			return nil
		}
		info := profile(file, facts[id])
		if limit > 0 {
			info.tokens = llm.CountTokens(file.Diff)
		}
		a.profiles = append(a.profiles, info)
	}
	postings := namePostings(ctx, files)
	a.edges = affinityGraph(ctx, files, a.profiles, facts, postings)
	a.shared = sharedChanges(postings)
	return a
}

type cluster struct {
	ids    []int
	tokens int
}

type partition []*cluster

func (a *groupingAnalysis) singletons() partition {
	p := make(partition, len(a.files))
	for i, info := range a.profiles {
		p[i] = &cluster{ids: []int{i}, tokens: info.tokens}
	}
	return p
}

func fitsGroup(count, tokens, limit int) bool {
	return count <= maxFilesPerGroup && (limit <= 0 || tokens+promptOverheadTokens <= limit)
}

func (p partition) join(i, j, limit int, fits func([]int) bool) {
	x, y := p[i], p[j]
	if x == y || !fitsGroup(len(x.ids)+len(y.ids), x.tokens+y.tokens, limit) {
		return
	}
	ids := slices.Concat(x.ids, y.ids)
	slices.Sort(ids)
	if fits != nil && !fits(ids) {
		return
	}
	x.ids = ids
	x.tokens += y.tokens
	for _, id := range y.ids {
		p[id] = x
	}
}

// The same local partition is the fallback if a semantic decision fails.
func (a *groupingAnalysis) localGroups(tpl template.Template, churn int64) ([]indexGroup, bool) {
	strategy := tpl.GroupingPlan(len(a.files), churn)
	p := a.singletons()
	for _, edge := range a.edges {
		if edge.score < strongAffinity {
			break
		}
		p.join(edge.left, edge.right, a.limit, nil)
	}
	var groups []indexGroup
	for id, group := range p {
		if group.ids[0] != id {
			continue
		}
		label := "related changes"
		if len(group.ids) == 1 {
			label = a.files[id].NewPath
		}
		groups = append(groups, indexGroup{label, group.ids})
	}
	if strategy == template.GroupingPerFile || a.independent(p, groups) {
		return groups, true
	}
	work, tokens := 0, 0
	for _, info := range a.profiles {
		work += info.work
		tokens += info.tokens
	}
	if len(groups) == 1 {
		return groups, strategy == template.GroupingBundleAll || work <= targetWork
	}
	small := len(a.files) <= 3 && tpl.GroupingMinFiles > 0 && churn < int64(tpl.GroupingBundleLineThreshold)
	fits := fitsGroup(len(a.files), tokens, a.limit)
	// Multiple names moving between the same sets of files corroborate a
	// single change. A common import or a shared directory is not enough.
	move := slices.ContainsFunc(a.shared, func(row sharedChange) bool {
		return row.fanout == len(a.files) && row.moveCount >= 2
	})
	if strategy == template.GroupingBundleAll || ((small || move) && fits && work <= targetWork) {
		ids := make([]int, len(a.files))
		for i := range ids {
			ids[i] = i
		}
		label := smallChangeSetLabel
		if move {
			label = "related changes"
		}
		return []indexGroup{{label, ids}}, true
	}
	// Asking for a partition is pointless if even the cheapest pair cannot fit.
	if a.limit > 0 {
		first, second := a.limit, a.limit
		for _, f := range a.profiles {
			if f.tokens < first {
				first, second = f.tokens, first
			} else if f.tokens < second {
				second = f.tokens
			}
		}
		if !fitsGroup(2, first+second, a.limit) {
			return groups, true
		}
	}
	return groups, false
}

// A complete pair is not necessarily a complete review. Require separate roots
// and self-contained test/source or header/source pairs, not just missing edges.
func (a *groupingAnalysis) independent(p partition, groups []indexGroup) bool {
	if len(groups) < 2 || len(p) > maxEvidenceFiles {
		return false
	}
	for _, edge := range a.edges {
		if p[edge.left] != p[edge.right] {
			return false
		}
	}
	if len(p) == 2 {
		left, right := a.profiles[0], a.profiles[1]
		x, _, _ := strings.Cut(left.dir, "/")
		y, _, _ := strings.Cut(right.dir, "/")
		return x != "." && y != "." && x != y && left.docs != right.docs && left.stem != right.stem
	}
	roots := make(map[string]bool)
	for _, g := range groups {
		first := a.profiles[g.Indices[0]]
		root, _, _ := strings.Cut(first.dir, "/")
		if root == "." || roots[root] {
			return false
		}
		roots[root] = true
		if len(g.Indices) != 2 {
			return false
		}
		second := a.profiles[g.Indices[1]]
		if first.work+second.work > targetWork || first.dir != second.dir || first.pairStem != second.pairStem || (first.test == second.test && first.header == second.header) {
			return false
		}
	}
	return true
}

func (a *groupingAnalysis) renderFits(ids []int) bool {
	if a.promptFits == nil {
		return true
	}
	files := make([]model.Diff, len(ids))
	for i, id := range ids {
		files[i] = a.files[id]
	}
	return a.promptFits(files)
}

// A valid model partition is authoritative. Only hard limits can subdivide it;
// never use an edge to reunite files from different proposals.
func (a *groupingAnalysis) validate(groups []indexGroup) []FileGroup {
	seen := make([]bool, len(a.files))
	byFirst := make([]FileGroup, len(a.files))
	var scratch partition
	for _, group := range groups {
		var tokens int
		for _, id := range group.Indices {
			if id < 0 || id >= len(seen) || seen[id] {
				return toSingleFileGroups(a.files)
			}
			seen[id] = true
			tokens += a.profiles[id].tokens
		}
		slices.Sort(group.Indices)
		parts := [][]int{group.Indices}
		if len(group.Indices) > 1 && (!fitsGroup(len(group.Indices), tokens, a.limit) || !a.renderFits(group.Indices)) {
			if scratch == nil {
				scratch = make(partition, len(a.files))
			}
			parts = a.split(group.Indices, scratch)
		}
		for _, ids := range parts {
			if len(ids) == 0 {
				continue
			}
			g := &byFirst[ids[0]]
			g.Label = group.Label
			if len(parts) > 1 {
				g.Label += " (split: " + a.files[ids[0]].NewPath + ")"
			}
			for _, id := range ids {
				g.Diffs = append(g.Diffs, a.files[id])
			}
		}
	}
	if slices.Contains(seen, false) {
		return toSingleFileGroups(a.files)
	}
	return slices.DeleteFunc(byFirst, func(g FileGroup) bool { return len(g.Diffs) == 0 })
}

func (a *groupingAnalysis) split(ids []int, p partition) [][]int {
	for _, id := range ids {
		p[id] = &cluster{ids: []int{id}, tokens: a.profiles[id].tokens}
	}
	for _, edge := range a.edges {
		if p[edge.left] != nil && p[edge.right] != nil {
			p.join(edge.left, edge.right, a.limit, a.renderFits)
		}
	}
	last := -1
	for _, id := range ids {
		if p[id].ids[0] != id {
			continue
		}
		if last >= 0 {
			p.join(last, id, a.limit, a.renderFits)
		}
		last = id
	}
	var parts [][]int
	for _, id := range ids {
		if p[id].ids[0] == id {
			parts = append(parts, p[id].ids)
		}
		p[id] = nil
	}
	return parts
}
