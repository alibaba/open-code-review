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

type nameOccurrence struct {
	index          int
	side           changeSide
	defines, calls bool
}

type sharedChange struct {
	pattern string
	files   []nameOccurrence
	names   []string
}

var changedName = regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]{3,63}\b`)

func usefulSymbol(name string) bool {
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

// Track the two sides separately: a deleted opener cannot hide added code.
type multilineState string

func (state *multilineState) skip(line string) bool {
	ambiguous := *state != ""
	for _, marker := range multilineMarker.FindAllString(line, -1) {
		ambiguous = true
		switch {
		case *state != "":
			if string(*state) == marker {
				*state = ""
			}
		case marker == "/*":
			*state = "*/"
		case marker != "*/":
			*state = multilineState(marker)
		}
	}
	return ambiguous
}

var (
	multilineMarker   = regexp.MustCompile("`|" + multilineDelimiter.String())
	declarationPrefix = regexp.MustCompile(`^(?:(?:export |default |async |pub )*(?:function|func(?:\s*\([^()]+\))?|def|fn|fun)|(?:public|protected|private)(?:\s+[\w.<>\[\]?]+)*)\s+$`)
)

func changedSymbols(patch string) map[string]nameOccurrence {
	names := make(map[string]nameOccurrence)
	var old, current multilineState
	for _, hunk := range diff.ParseHunks(patch) {
		for _, line := range hunk.Lines {
			if len(line.Content) > 4096 {
				return nil
			}
			skipOld := line.Type != diff.HunkAdded && old.skip(line.Content)
			skipNew := line.Type != diff.HunkDeleted && current.skip(line.Content)
			if line.Type == diff.HunkContext || skipOld || skipNew {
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
				occ, seen := names[name]
				if !seen && len(names) >= maxEvidenceNames {
					continue
				}
				occ.side |= side
				if side == addedSide && strings.HasPrefix(tail, "(") {
					if declarationPrefix.MatchString(code[:span[0]]) {
						occ.defines = true
					} else {
						occ.calls = true
					}
				}
				names[name] = occ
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
		// Filter before building shared rows, so data files cannot suppress a code relationship.
		if ext := strings.ToLower(path.Ext(file.NewPath)); commentPrefix(ext) == "" {
			continue
		}
		for name, occurrence := range changedSymbols(file.Diff) {
			if usefulSymbol(name) && len(postings[name]) <= maxEvidenceFanout {
				occurrence.index = index
				postings[name] = append(postings[name], occurrence)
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
