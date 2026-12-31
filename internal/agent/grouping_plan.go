// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"slices"
	"strings"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewplan"
)

type indexGroup struct {
	Label   string
	Indices []int
}

type groupingAnalysis struct {
	files             []model.Diff
	profiles          []fileProfile
	edges             []affinityEdge
	postings          map[string][]nameOccurrence
	postingsComplete  bool
	limit             int
	promptFits        func([]model.Diff) bool
	independentGroups bool
}

func analyzeGrouping(ctx context.Context, files []model.Diff, limit int, counts llm.TokenCounts) *groupingAnalysis {
	a := &groupingAnalysis{files: files, limit: limit}
	for _, file := range files {
		if ctx.Err() != nil {
			return nil
		}
		info := profile(file.NewPath)
		if limit > 0 {
			info.tokens = counts.Count(file.Diff)
		}
		a.profiles = append(a.profiles, info)
	}
	a.postings, a.postingsComplete = indexChangedSymbols(ctx, files)
	a.edges = affinityGraph(ctx, files, a.profiles, a.postings)
	return a
}

type cluster struct {
	ids    []int
	tokens int
	churn  int64
}

type partition []*cluster

func (a *groupingAnalysis) singletons() partition {
	p := make(partition, len(a.files))
	for i, info := range a.profiles {
		p[i] = &cluster{ids: []int{i}, tokens: info.tokens, churn: a.files[i].Insertions + a.files[i].Deletions}
	}
	return p
}

func fitsGroup(count, tokens, limit int) bool {
	return count <= maxFilesPerGroup && (limit <= 0 || tokens+reviewplan.PromptOverheadTokens <= limit)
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
	x.churn += y.churn
	for _, id := range y.ids {
		p[id] = x
	}
}

func (a *groupingAnalysis) indexGroups(p partition) []indexGroup {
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
	return groups
}

// Decide whether a model request is necessary before considering lexical contracts.
func (a *groupingAnalysis) localGroups(tpl template.Template, churn int64) ([]indexGroup, bool) {
	n := len(a.files)
	strategy := tpl.GroupingPlan(n, churn)
	p := a.linkedPartition(nil, referenceAffinity, 0)
	groups := a.indexGroups(p)
	independent := a.independent(p, groups)
	a.independentGroups = independent && a.canReuseSeparately(p)
	if strategy == template.GroupingPerFile || independent {
		return groups, true
	}
	if len(groups) == 1 {
		// Direct pairs are unambiguous. Larger sets may span several tasks.
		return groups, strategy == template.GroupingBundleAll || n == 2
	}
	if strategy == template.GroupingBundleAll {
		ids := make([]int, n)
		for i := range ids {
			ids[i] = i
		}
		return []indexGroup{{smallChangeSetLabel, ids}}, true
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
		if first.dir != second.dir || first.pairStem != second.pairStem || (first.test == second.test && first.header == second.header) {
			return false
		}
	}
	return true
}

// Even a single shared symbol can tie two groups together on retry.
func (a *groupingAnalysis) canReuseSeparately(p partition) bool {
	if !a.postingsComplete {
		return false
	}
	for _, occurrences := range a.postings {
		if len(occurrences) > maxEvidenceFanout {
			return false
		}
		for _, other := range occurrences[1:] {
			if p[other.index] != p[occurrences[0].index] {
				return false
			}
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

// Check hard limits against the final owner groups before adding optional context.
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
			g.related = a.relatedContext(ids)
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
