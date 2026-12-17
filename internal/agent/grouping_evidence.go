// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"fmt"
	"path"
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

type changeSide uint8

const (
	addedSide changeSide = 1 << iota
	removedSide
)

type nameChange struct {
	side changeSide
	code bool
}

type nameOccurrence struct {
	index int
	nameChange
}

type sharedChange struct {
	pattern   string
	files     []nameOccurrence
	names     []string
	fanout    int
	count     int
	moveCount int
}

var (
	changedName = regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]{3,63}\b`)
	importLine  = regexp.MustCompile(`^(?:import|from|use|using|require)\b`)
)

// A partial import list can be indistinguishable from a list of names.
// Only count affirmative code evidence when deciding a move locally.
func migrationLine(code string) bool {
	return !importLine.MatchString(code) && strings.ContainsAny(code, "(=;:{")
}

func ambiguousMoveHunk(hunk diff.Hunk) bool {
	for _, line := range hunk.Lines {
		text := strings.TrimSpace(line.Content)
		if len(text) > 4096 || multilineDelimiter.MatchString(text) || strings.Count(text, "`")%2 != 0 {
			return true
		}
		if importLine.MatchString(text) && (strings.Count(text, "{") > strings.Count(text, "}") || strings.Count(text, "(") > strings.Count(text, ")") || strings.HasSuffix(text, "\\")) {
			return true
		}
	}
	return false
}

func changedNames(patch string) map[string]nameChange {
	names := make(map[string]nameChange)
	for _, hunk := range diff.ParseHunks(patch) {
		allowMove := !ambiguousMoveHunk(hunk)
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
			moveCode := allowMove && migrationLine(code)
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
				change, known := names[name]
				if !known && len(names) >= maxEvidenceNames {
					continue
				}
				change.side |= side
				change.code = change.code || moveCode
				names[name] = change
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
		source := commentPrefix(strings.ToLower(path.Ext(file.NewPath))) != ""
		for name, change := range changedNames(file.Diff) {
			if len(postings[name]) <= maxEvidenceFanout {
				change.code = change.code && source
				postings[name] = append(postings[name], nameOccurrence{index, change})
			}
		}
	}
	return postings
}

func sharedChanges(postings map[string][]nameOccurrence) []sharedChange {
	patterns := make(map[string]sharedChange)
	for name, files := range postings {
		if len(files) < 2 || len(files) > maxEvidenceFanout {
			continue
		}
		var added, removed bool
		canMove := true
		for _, file := range files {
			added = added || file.side == addedSide
			removed = removed || file.side == removedSide
			canMove = canMove && file.code && file.side != (addedSide|removedSide)
		}
		if !added && !removed {
			continue
		}
		key := changePattern(files)
		row := patterns[key]
		row.pattern = key
		row.files = files
		row.names = append(row.names, name)
		row.fanout = len(files)
		// Imports and mixed-side occurrences can support a hint, not a local decision.
		if added && removed && canMove && usefulSymbol(name) {
			row.moveCount++
		}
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
	rows = rows[:min(len(rows), maxEvidenceRows)]
	for _, row := range rows {
		slices.Sort(row.names)
	}
	return rows
}

func changePattern(files []nameOccurrence) string {
	var pattern strings.Builder
	for _, file := range files {
		fmt.Fprintf(&pattern, " %c%d", " +-~"[file.side], file.index)
	}
	return pattern.String()
}
