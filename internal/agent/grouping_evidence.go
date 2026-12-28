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
type multilineState struct {
	end, possibleEnd string
	next             int
}

func (state *multilineState) beginHunk(start, count int) {
	if count == 0 {
		start++
	}
	if start != state.next {
		state.possibleEnd, state.end = state.end, ""
	}
	state.next = start + count
}

func (state *multilineState) skip(line, ext string) bool {
	if state.possibleEnd != "" {
		closing := strings.TrimSpace(line) == state.possibleEnd
		state.possibleEnd = ""
		if closing {
			return true
		}
	}
	tokens := evidenceTokens(ext)
	ambiguous := state.end != ""
	for line != "" {
		if state.end != "" {
			before, rest, closed := strings.Cut(line, state.end)
			if !closed {
				return true
			}
			if state.end == "`" && tokens == scriptToken && (len(before)-len(strings.TrimRight(before, `\`)))%2 == 1 {
				line = rest
				continue
			}
			state.end, line = "", rest
			continue
		}
		span := tokens.FindStringIndex(line)
		if span == nil {
			break
		}
		marker := line[span[0]:span[1]]
		line = line[span[1]:]
		if marker == commentPrefix(ext) || (ext == ".php" && marker == "#" && !strings.HasPrefix(line, "[")) {
			return ambiguous
		}
		switch marker {
		case "/*":
			state.end = "*/"
		case "`", `"""`, "'''":
			state.end = marker
		case "*/":
		default:
			continue
		}
		ambiguous = true
	}
	return ambiguous
}

const (
	jsRegexAtom    = `(?:\\.|[^*/\\\[]|\[(?:\\.|[^\]\\])*\])`
	jsRegexLiteral = `(?:=>|[=(,:!\[]|\breturn)\s*/` + jsRegexAtom + `(?:` + jsRegexAtom + `|\*)*/`
)

var (
	commonTokens      = "`|" + multilineDelimiter.String() + `|\\[\\/]|//|#|"(?:[^"\\]|\\.)*"`
	evidenceToken     = regexp.MustCompile(commonTokens + `|'(?:[^'\\]|\\.)*'`)
	rustToken         = regexp.MustCompile(commonTokens + `|'(?:[^'\\]|\\.)'`)
	scriptToken       = regexp.MustCompile(jsRegexLiteral + "|" + evidenceToken.String())
	declarationPrefix = regexp.MustCompile(`^(?:(?:export |default |async |pub )*(?:function|func(?:\s*\([^()]+\))?|def|fn|fun)|(?:public|protected|private)(?:\s+[\w.<>\[\]?]+)*)\s+$`)
)

func evidenceTokens(ext string) *regexp.Regexp {
	switch ext {
	case ".rs":
		return rustToken
	case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts":
		return scriptToken
	default:
		return evidenceToken
	}
}

func changedSymbols(patch, ext string) (map[string]nameOccurrence, bool) {
	names := make(map[string]nameOccurrence)
	complete := true
	var old, current multilineState
	for _, hunk := range diff.ParseHunks(patch) {
		old.beginHunk(hunk.OldStart, hunk.OldCount)
		current.beginHunk(hunk.NewStart, hunk.NewCount)
		for _, line := range hunk.Lines {
			if len(line.Content) > 4096 {
				return nil, false
			}
			skipOld := line.Type != diff.HunkAdded && old.skip(line.Content, ext)
			skipNew := line.Type != diff.HunkDeleted && current.skip(line.Content, ext)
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
					complete = false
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
	return names, complete
}

// Partial evidence can guide grouping, but cannot establish independence.
func indexChangedSymbols(ctx context.Context, diffs []model.Diff) (map[string][]nameOccurrence, bool) {
	if len(diffs) > maxEvidenceFiles {
		return nil, false
	}
	postings := make(map[string][]nameOccurrence)
	indexedFiles := 0
	remaining := maxEvidenceBytes
	for index, file := range diffs {
		if ctx.Err() != nil {
			return nil, false
		}
		if file.IsBinary || file.IsDeleted || len(file.Diff) > maxEvidenceFileBytes {
			continue
		}
		remaining -= len(file.Diff)
		if remaining < 0 {
			return nil, false
		}
		// Filter before building shared rows, so data files cannot suppress a code relationship.
		ext := strings.ToLower(path.Ext(file.NewPath))
		if commentPrefix(ext) == "" {
			continue
		}
		symbols, complete := changedSymbols(file.Diff, ext)
		contributed := false
		for name, occurrence := range symbols {
			if usefulSymbol(name) && len(postings[name]) <= maxEvidenceFanout {
				occurrence.index = index
				postings[name] = append(postings[name], occurrence)
				contributed = true
			}
		}
		if complete && contributed {
			indexedFiles++
		}
	}
	return postings, indexedFiles == len(diffs)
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
