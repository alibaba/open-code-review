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
	files   []nameOccurrence
	names   []string
}

var changedName = regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]{3,63}\b`)
var symbolName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

func usefulSymbol(name string) bool {
	if len(name) < 4 || !symbolName.MatchString(name) {
		return false
	}
	switch strings.ToLower(name) {
	case "func", "function", "class", "interface", "struct", "return", "switch", "case", "else", "catch", "while",
		"type", "const", "import", "export", "public", "private", "static", "self", "this", "null", "none", "true", "false",
		"string", "object", "list", "array", "optional", "error", "context", "diff", "template", "request", "response",
		"result", "value", "name", "data", "args", "init", "main", "test", "apply", "groups", "candidates", "content",
		"builder", "writestring", "containsfunc", "contains", "mustcompile", "sort":
		return false
	}
	return true
}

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
				if len(names) < maxEvidenceNames || names[name] != 0 {
					names[name] |= side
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
			if usefulSymbol(name) && len(postings[name]) <= maxEvidenceFanout {
				postings[name] = append(postings[name], nameOccurrence{index, side})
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
		if !slices.ContainsFunc(files, func(f nameOccurrence) bool { return f.side != addedSide|removedSide }) {
			continue
		}
		key := changePattern(files)
		row := patterns[key]
		row.pattern = key
		row.files = files
		row.names = append(row.names, name)
		patterns[key] = row
	}
	rows := make([]sharedChange, 0, len(patterns))
	for _, row := range patterns {
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(left, right sharedChange) int {
		if len(left.names) != len(right.names) {
			return len(right.names) - len(left.names)
		}
		if len(left.files) != len(right.files) {
			return len(left.files) - len(right.files)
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
