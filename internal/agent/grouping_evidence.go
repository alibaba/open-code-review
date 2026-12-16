// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/model"
)

const (
	maxEvidenceFileBytes = 256 << 10
	maxEvidenceBytes     = 4 << 20
	maxEvidenceFiles     = 256
	maxEvidenceNames     = 512
	maxEvidenceFanout    = 8
	maxEvidenceRows      = 24
)

const evidenceHeader = "\nShared identifier counts (hints, not groups). File N: +N added lines, -N removed lines, ~N both.\n"

type changeSide uint8

const (
	addedSide changeSide = 1 << iota
	removedSide
)

type nameOccurrence struct {
	index int
	side  changeSide
}

type sharedChange struct {
	pattern string
	fanout  int
	count   int
}

var changedName = regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]{3,63}\b`)

func changedNames(patch string) map[string]changeSide {
	names := make(map[string]changeSide)
	for _, hunk := range diff.ParseHunks(patch) {
		for _, line := range hunk.Lines {
			if line.Type == diff.HunkContext || len(line.Content) > 4096 {
				continue
			}
			side := addedSide
			if line.Type == diff.HunkDeleted {
				side = removedSide
			}
			code := strings.TrimSpace(line.Content)
			if strings.HasPrefix(code, "*") || strings.HasPrefix(code, "--") {
				continue
			}
			if end := strings.IndexAny(code, "\"'`#/"); end >= 0 {
				code = code[:end]
			}
			for _, span := range changedName.FindAllStringIndex(code, -1) {
				name := code[span[0]:span[1]]
				switch name {
				case "self", "this", "super", "None", "True", "False", "String", "Object", "Error", "List", "Optional", "while", "switch", "catch", "return", "function":
					continue
				}
				tail := strings.TrimLeft(code[span[1]:], " \t")
				if !strings.ContainsAny(name, "_ABCDEFGHIJKLMNOPQRSTUVWXYZ") && !strings.HasPrefix(tail, "(") {
					continue
				}
				names[name] |= side
				if len(names) >= maxEvidenceNames {
					return names
				}
			}
		}
	}
	return names
}

func namePostings(ctx context.Context, diffs []model.Diff) map[string][]nameOccurrence {
	if len(diffs) > maxEvidenceFiles {
		return nil
	}
	postings := make(map[string][]nameOccurrence)
	remaining := maxEvidenceBytes
	for index, file := range diffs {
		if ctx.Err() != nil {
			return nil
		}
		if file.IsBinary || file.IsDeleted || len(file.Diff) > maxEvidenceFileBytes {
			continue
		}
		remaining -= len(file.Diff)
		if remaining < 0 {
			return nil
		}
		for name, side := range changedNames(file.Diff) {
			if len(postings[name]) <= maxEvidenceFanout {
				postings[name] = append(postings[name], nameOccurrence{index, side})
			}
		}
	}
	return postings
}

func sharedChanges(ctx context.Context, diffs []model.Diff) []sharedChange {
	patterns := make(map[string]sharedChange)
	for _, files := range namePostings(ctx, diffs) {
		if len(files) < 2 || len(files) > maxEvidenceFanout {
			continue
		}
		if !slices.ContainsFunc(files, func(file nameOccurrence) bool {
			return file.side == addedSide || file.side == removedSide
		}) {
			continue
		}
		key := changePattern(files)
		row := patterns[key]
		row.pattern = key
		row.fanout = len(files)
		row.count++
		patterns[key] = row
	}
	rows := make([]sharedChange, 0, len(patterns))
	for _, row := range patterns {
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(left, right sharedChange) int {
		if left.count != right.count {
			return right.count - left.count
		}
		if left.fanout != right.fanout {
			return left.fanout - right.fanout
		}
		return strings.Compare(left.pattern, right.pattern)
	})
	return rows[:min(len(rows), maxEvidenceRows)]
}

func changePattern(files []nameOccurrence) string {
	var pattern strings.Builder
	for _, file := range files {
		fmt.Fprintf(&pattern, " %c%d", " +-~"[file.side], file.index)
	}
	return pattern.String()
}

func groupingEvidence(ctx context.Context, diffs []model.Diff) string {
	rows := sharedChanges(ctx, diffs)
	if len(rows) == 0 {
		return ""
	}
	var hints strings.Builder
	hints.WriteString(evidenceHeader)
	for _, row := range rows {
		fmt.Fprintf(&hints, "%d:%s\n", row.count, row.pattern)
	}
	return hints.String()
}
