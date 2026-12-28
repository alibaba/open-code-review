// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"cmp"
	"slices"
	"strings"
)

type relationship struct {
	local     affinityKind
	suggested bool
}

type relationships map[filePair]relationship

// A shared dependency is not evidence that its consumers form one task.
// Require direct support for every pair across the proposed boundary.
func (links relationships) supportsMerge(left, right *cluster, standalone int64) bool {
	var direct bool
	for _, i := range left.ids {
		for _, j := range right.ids {
			link := links[pair(i, j)]
			if link.local >= contractAffinity {
				direct = true
			} else if !link.suggested {
				return false
			}
		}
	}
	// If each side already warrants a separate review under the configured
	// churn policy, semantic suggestions alone cannot combine them.
	return direct || standalone <= 0 || left.churn < standalone || right.churn < standalone
}

func (a *groupingAnalysis) linkedPartition(suggestions []indexGroup, minimum affinityKind, standalone int64) partition {
	links := make(relationships)
	for _, group := range suggestions {
		for i, id := range group.Indices {
			for _, other := range group.Indices[i+1:] {
				links[pair(id, other)] = relationship{suggested: true}
			}
		}
	}
	for _, edge := range a.edges {
		link := links[edge.filePair]
		if edge.kind >= minimum || link.suggested {
			link.local = edge.kind
			links[edge.filePair] = link
		}
	}
	// Resolve competing links by evidence, then paths, not model output order.
	ordered := make([]filePair, 0, len(links))
	for key := range links {
		ordered = append(ordered, key)
	}
	names := func(key filePair) (string, string) {
		x, y := a.files[key.left].NewPath, a.files[key.right].NewPath
		return min(x, y), max(x, y)
	}
	slices.SortFunc(ordered, func(x, y filePair) int {
		l, r := links[x], links[y]
		if l.local != r.local {
			return cmp.Compare(r.local, l.local)
		}
		if l.local != companionAffinity && l.suggested != r.suggested {
			if l.suggested {
				return -1
			}
			return 1
		}
		x1, x2 := names(x)
		y1, y2 := names(y)
		return cmp.Or(strings.Compare(x1, y1), strings.Compare(x2, y2), x.left-y.left, x.right-y.right)
	})
	p := a.singletons()
	for _, key := range ordered {
		x, y := p[key.left], p[key.right]
		if x != y && links.supportsMerge(x, y, standalone) {
			p.join(key.left, key.right, a.limit, nil)
		}
	}
	return p
}

func (a *groupingAnalysis) resolve(suggestions []indexGroup, standalone int) []indexGroup {
	p := a.linkedPartition(suggestions, contractAffinity, int64(standalone))
	groups := a.indexGroups(p)
	// Suggestions may overlap. Only an exact match describes an owner group.
	labels := make(map[int]string)
	for _, g := range suggestions {
		first := g.Indices[0]
		if slices.Equal(p[first].ids, g.Indices) {
			labels[first] = g.Label
		}
	}
	for i, g := range groups {
		if label := labels[g.Indices[0]]; label != "" {
			groups[i].Label = label
		}
	}
	return groups
}
