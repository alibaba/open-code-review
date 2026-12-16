// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/alibaba/open-code-review/internal/groupsyntax"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
)

const (
	targetWork    = 100
	companionWork = 15
)

type indexGroup struct {
	Label   string
	Indices []int
}

type reviewCluster struct {
	indexGroup
	work, tokens       int
	anchored, flexible bool
}

type reviewPlan struct {
	files    []model.Diff
	profiles []fileProfile
	edges    []affinityEdge
	owners   []*reviewCluster
	limit    int
}

func newReviewPlan(ctx context.Context, files []model.Diff, limit int, facts map[int]groupsyntax.Facts) *reviewPlan {
	plan := &reviewPlan{files: files, limit: limit}
	for id, file := range files {
		if ctx.Err() != nil {
			return nil
		}
		info := profile(file, facts[id])
		if limit > 0 {
			info.tokens = llm.CountTokens(file.Diff)
		}
		plan.profiles = append(plan.profiles, info)
		plan.owners = append(plan.owners, plan.singleton(id))
	}
	plan.edges = affinityGraph(ctx, files, plan.profiles, facts)
	for _, edge := range plan.edges {
		if edge.score < strongAffinity {
			break
		}
		if plan.join(edge.left, edge.right, edge.score, "related changes") && edge.anchored {
			plan.owners[edge.left].anchored = true
		}
	}
	return plan
}

func (plan *reviewPlan) singleton(id int) *reviewCluster {
	info := plan.profiles[id]
	return &reviewCluster{indexGroup: indexGroup{plan.files[id].NewPath, []int{id}}, work: info.work, tokens: info.tokens}
}

func (plan *reviewPlan) fits(first, second *reviewCluster, score int) bool {
	if len(first.Indices)+len(second.Indices) > maxFilesPerGroup {
		return false
	}
	if plan.limit > 0 && first.tokens+second.tokens+promptOverheadTokens > plan.limit {
		return false
	}
	if first.work+second.work <= targetWork+score/2 {
		return true
	}
	return score >= strongAffinity && len(first.Indices) == 1 && len(second.Indices) == 1 && min(first.work, second.work) <= companionWork
}

func (plan *reviewPlan) join(left, right int, score int, label string) bool {
	first, second := plan.owners[left], plan.owners[right]
	if first == second {
		return true
	}
	if !plan.fits(first, second, score) {
		return false
	}
	first.Label = label
	first.Indices = append(first.Indices, second.Indices...)
	slices.Sort(first.Indices)
	first.work += second.work
	first.tokens += second.tokens
	first.anchored = first.anchored || second.anchored
	for _, id := range second.Indices {
		plan.owners[id] = first
	}
	return true
}

func (plan *reviewPlan) independent(left, right int) bool {
	first, second := plan.profiles[left], plan.profiles[right]
	if first.dir == second.dir || first.dir == "." || second.dir == "." {
		return false
	}
	leftRoot, _, _ := strings.Cut(first.dir, "/")
	rightRoot, _, _ := strings.Cut(second.dir, "/")
	return leftRoot != rightRoot && first.docs != second.docs && first.stem != second.stem
}

func (plan *reviewPlan) candidates() []int {
	needed := make(map[*reviewCluster]bool)
	for _, edge := range plan.edges {
		left, right := plan.owners[edge.left], plan.owners[edge.right]
		if left == right {
			continue
		}
		if edge.score == syntaxAffinity && !edge.anchored && !left.anchored && !right.anchored &&
			plan.fits(plan.singleton(edge.left), plan.singleton(edge.right), edge.score) {
			left.flexible, right.flexible = true, true
			needed[left], needed[right] = true, true
		} else if edge.score < strongAffinity && plan.fits(left, right, edge.score) {
			needed[left], needed[right] = true, true
		}
	}
	var unknown []int
	for id, group := range plan.owners {
		if len(group.Indices) == 1 && group.work < targetWork {
			unknown = append(unknown, id)
		}
	}
	if len(unknown) > maxEvidenceFiles {
		return unknown
	}
	for offset, left := range unknown {
		for _, right := range unknown[offset+1:] {
			if !plan.independent(left, right) && plan.fits(plan.owners[left], plan.owners[right], 0) {
				needed[plan.owners[left]], needed[plan.owners[right]] = true, true
			}
		}
	}
	var ids []int
	for id, group := range plan.owners {
		if needed[group] {
			ids = append(ids, id)
		}
	}
	return ids
}

type groupingHints struct {
	fixed, optional string
}

func (plan *reviewPlan) request(ids []int) ([]model.Diff, groupingHints) {
	files := make([]model.Diff, len(ids))
	local := make(map[int]int, len(ids))
	for index, id := range ids {
		files[index] = plan.files[id]
		local[id] = index
	}
	var fixed, hints strings.Builder
	conflict := false
	for _, id := range ids {
		group := plan.owners[id]
		if group.flexible {
			conflict = true
		} else if len(group.Indices) > 1 && group.Indices[0] == id {
			fixed.WriteString("\nKeep together:")
			for _, member := range group.Indices {
				fmt.Fprintf(&fixed, " %d", local[member])
			}
		}
	}
	if conflict {
		fmt.Fprintf(&hints, "\nPartition overloaded clusters, keeping strong links where possible. Approximate work (target %d per group, file:work):", targetWork)
		for index, id := range ids {
			fmt.Fprintf(&hints, " %d:%d", index, plan.profiles[id].work)
		}
	}
	rows := 0
	for _, edge := range plan.edges {
		left, hasLeft := local[edge.left]
		right, hasRight := local[edge.right]
		if !hasLeft || !hasRight || rows >= maxEvidenceRows {
			continue
		}
		if edge.score == syntaxAffinity && (plan.owners[edge.left].flexible || plan.owners[edge.right].flexible) {
			fmt.Fprintf(&hints, "\nStrong link: %d %d", left, right)
			rows++
		} else if edge.score == 60 {
			fmt.Fprintf(&hints, "\nPossible definition/reference: %d %d", left, right)
			rows++
		}
	}
	return files, groupingHints{fixed.String(), hints.String()}
}

func (plan *reviewPlan) apply(ids []int, proposals []indexGroup) bool {
	assignment := make(map[int]int, len(ids))
	for index, proposal := range proposals {
		for _, local := range proposal.Indices {
			assignment[ids[local]] = index
		}
	}
	for _, id := range ids {
		group := plan.owners[id]
		if !group.flexible && assignment[id] != assignment[group.Indices[0]] {
			return false
		}
	}
	for _, id := range ids {
		if plan.owners[id].flexible {
			plan.owners[id] = plan.singleton(id)
		}
	}
	for _, edge := range plan.edges {
		index, ok := assignment[edge.left]
		other, found := assignment[edge.right]
		if ok && found && index == other {
			plan.join(edge.left, edge.right, edge.score, proposals[index].Label)
		}
	}
	previous := make(map[int]int)
	for _, id := range ids {
		group := plan.owners[id]
		if group.Indices[0] != id {
			continue
		}
		index := assignment[id]
		label := proposals[index].Label
		group.Label = label
		if last, ok := previous[index]; ok && !plan.join(last, id, 0, label) && len(group.Indices) == 1 {
			group.Label = label + " (split: " + plan.files[id].NewPath + ")"
		}
		previous[index] = id
	}
	return true
}

func (plan *reviewPlan) bundleUnknown() {
	var ids []int
	for id, owner := range plan.owners {
		if len(owner.Indices) == 1 {
			ids = append(ids, id)
		}
	}
	for _, edge := range plan.edges {
		if slices.Contains(ids, edge.left) && slices.Contains(ids, edge.right) {
			plan.join(edge.left, edge.right, edge.score, smallChangeSetLabel)
		}
	}
	last := -1
	for _, id := range ids {
		group := plan.owners[id]
		if group.Indices[0] != id {
			continue
		}
		if last >= 0 && !plan.independent(last, id) && !plan.join(last, id, 0, smallChangeSetLabel) {
			for _, member := range []int{last, id} {
				if len(plan.owners[member].Indices) == 1 {
					plan.owners[member].Label = smallChangeSetLabel + " (split: " + plan.files[member].NewPath + ")"
				}
			}
		}
		last = id
	}
}

func (plan *reviewPlan) groups() []FileGroup {
	var groups []FileGroup
	seen := make([]bool, len(plan.files))
	for id, owner := range plan.owners {
		if owner.Indices[0] != id {
			continue
		}
		group := FileGroup{Label: owner.Label}
		for _, member := range owner.Indices {
			if seen[member] || plan.owners[member] != owner {
				return toSingleFileGroups(plan.files)
			}
			seen[member] = true
			group.Diffs = append(group.Diffs, plan.files[member])
		}
		groups = append(groups, group)
	}
	if slices.Contains(seen, false) {
		return toSingleFileGroups(plan.files)
	}
	return groups
}
