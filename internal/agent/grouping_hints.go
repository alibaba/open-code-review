// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/groupsyntax"
)

const (
	evidenceHeader = "\n## Change evidence\n\n"
	maxHintTokens  = 800
	maxPairSymbols = 3
	maxFileSymbols = 5
)

type groupingHints struct {
	profiles      []fileProfile
	rows          []string
	relationships int
}

var hintName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

// Generic names can contribute to overlap counts but cannot establish a move.
func usefulSymbol(name string) bool {
	if len(name) < 4 || !hintName.MatchString(name) {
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

func (h *groupingHints) add(format string, args ...any) {
	if len(h.rows) < maxEvidenceRows {
		h.rows = append(h.rows, "- "+fmt.Sprintf(format, args...))
	}
}

func (a *groupingAnalysis) hints(facts map[int]groupsyntax.Facts) groupingHints {
	if len(a.files) > maxEvidenceFiles {
		return groupingHints{}
	}
	h := groupingHints{profiles: a.profiles}
	used := make(map[string]bool)
	h.addRelationships(a.edges, used)
	h.relationships = len(h.rows)
	if len(h.rows) == maxEvidenceRows {
		return h
	}

	// Do not promote bare values in configuration, data or prose to symbols.
	eligible := make([]symbolSource, len(a.files))
	remaining := maxEvidenceBytes
	for i, file := range a.files {
		if file.IsBinary || file.IsDeleted || len(file.Diff) > maxEvidenceFileBytes {
			continue
		}
		remaining -= len(file.Diff)
		if remaining < 0 {
			break
		}
		ext := strings.ToLower(a.profiles[i].ext)
		summary, source := changeSummary(file.Diff, ext)
		eligible[i] = source
		if summary != "" {
			h.add("[%d] %s", i, summary)
		}
	}
	// Prefer specific edits over generic overlaps. A symbol already named
	// in a relationship does not need another definition or lexical hint.
	var shared []string
	for _, row := range a.shared {
		var names []string
		for _, name := range row.names {
			if used[name] || !usefulSymbol(name) || !codeName(row.files, name, facts, eligible) {
				continue
			}
			names = append(names, name)
			used[name] = true
			if len(names) == maxPairSymbols {
				break
			}
		}
		if len(names) == 0 {
			continue
		}
		label, coordinated := changeLabel(row.files)
		line := label + ": " + strings.Join(names, ", ")
		if coordinated {
			h.add("%s", line)
		} else {
			shared = append(shared, line)
		}
	}
	for id, source := range eligible {
		if !source.code {
			continue
		}
		var names []string
		for _, name := range facts[id].Definitions {
			if !used[name] && usefulSymbol(name) && !slices.Contains(names, name) {
				names = append(names, name)
				if len(names) == maxFileSymbols {
					break
				}
			}
		}
		if len(names) > 0 {
			h.add("[%d] Changed definitions: %s", id, strings.Join(names, ", "))
		}
	}
	for _, line := range shared {
		h.add("%s", line)
	}
	return h
}

func (h *groupingHints) addRelationships(edges []affinityEdge, used map[string]bool) {
	for _, e := range edges {
		if len(h.rows) == maxEvidenceRows {
			return
		}
		if e.reason != "" {
			from, to := e.left, e.right
			if e.reverse {
				from, to = to, from
			}
			h.add("[%d] %s [%d]", from, e.reason, to)
		}
		for caller, names := range e.uses {
			if len(names) == 0 {
				continue
			}
			from, to := e.left, e.right
			if caller == 1 {
				from, to = to, from
			}
			var refs []string
			for _, name := range names {
				if !usefulSymbol(name) {
					continue
				}
				if len(refs) < maxPairSymbols && !slices.Contains(refs, name) {
					refs = append(refs, name)
					used[name] = true
				}
			}
			if len(refs) > 0 {
				h.add("[%d] possibly references [%d]: %s", from, to, strings.Join(refs, ", "))
			}
		}
	}
}

func changeLabel(files []nameOccurrence) (string, bool) {
	var ids, added, removed []string
	for _, f := range files {
		id := strconv.Itoa(f.index)
		ids = append(ids, id)
		switch f.side {
		case addedSide:
			added = append(added, id)
		case removedSide:
			removed = append(removed, id)
		}
	}
	group := "[" + strings.Join(ids, ", ") + "] "
	switch {
	case len(removed) == len(ids):
		return group + "Removed", true
	case len(added) == len(ids):
		return group + "Added", true
	case len(removed) == 1 && len(added) == 1 && len(ids) == 2:
		return "[" + removed[0] + " -> " + added[0] + "] Possible migration", true
	default:
		return group + "Shared", false
	}
}

func commentPrefix(ext string) string {
	switch ext {
	case ".go", ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".java", ".kt", ".kts", ".cs", ".php", ".rs", ".swift", ".scala", ".c", ".cc", ".cpp", ".cxx", ".h", ".hh", ".hpp":
		return "//"
	case ".py", ".pyi", ".rb":
		return "#"
	}
	return ""
}

type symbolSource struct{ code, lexical bool }

func codeName(files []nameOccurrence, name string, facts map[int]groupsyntax.Facts, eligible []symbolSource) bool {
	for _, f := range files {
		if !eligible[f.index].code {
			return false
		}
		info := facts[f.index]
		if info.Clean && f.side&addedSide != 0 {
			if !slices.Contains(info.References, name) && !slices.Contains(info.Definitions, name) {
				return false
			}
		} else if !eligible[f.index].lexical {
			return false
		}
	}
	return true
}

var (
	// Diff-only matching cannot establish the lexical state inside a block.
	multilineDelimiter = regexp.MustCompile(`/\*|\*/|"""|\x27{3}`)
	jsonKey            = regexp.MustCompile(`^\s*\{?\s*"([a-zA-Z_][a-zA-Z0-9_]{0,63})"\s*:`)
	encodingDirective  = regexp.MustCompile(`(?i)\b(?:coding|encoding)\s*[:=]|\bfrozen_string_literal\s*:`)
	yamlKey            = regexp.MustCompile(`^([a-zA-Z_][a-zA-Z0-9_]{0,63})\s*:`)
)

func commentDirective(text, ext string) bool {
	if strings.HasPrefix(text, "#!") {
		return true
	}
	switch ext {
	case ".py", ".pyi", ".rb":
		return encodingDirective.MatchString(text)
	case ".go":
		body := strings.TrimSpace(strings.TrimPrefix(text, "//"))
		return strings.HasPrefix(text, "//go:") || strings.HasPrefix(text, "//line ") || strings.HasPrefix(text, "//export ") ||
			strings.HasPrefix(body, "#cgo") || strings.HasPrefix(body, "+build")
	case ".ts", ".tsx", ".mts", ".cts", ".js", ".jsx", ".mjs", ".cjs":
		body := strings.TrimSpace(strings.TrimLeft(text, "/"))
		return strings.HasPrefix(body, "@ts-") || (strings.HasPrefix(text, "///") && strings.HasPrefix(body, "<"))
	}
	return false
}

func changeSummary(patch, ext string) (string, symbolSource) {
	var key *regexp.Regexp
	switch ext {
	case ".json":
		key = jsonKey
	case ".yaml", ".yml":
		key = yamlKey
	}
	prefix := commentPrefix(ext)
	if key == nil && prefix == "" {
		return "", symbolSource{}
	}
	code := symbolSource{code: prefix != "", lexical: prefix != ""}
	var keys []string
	comments, other := false, false
	// A gap can hide the start of a multiline literal on either side.
	oldNext, newNext := 1, 1
	continuous := true
	for _, hunk := range diff.ParseHunks(patch) {
		if max(1, hunk.OldStart) != oldNext || max(1, hunk.NewStart) != newNext {
			continuous = false
		}
		oldNext = max(1, hunk.OldStart) + hunk.OldCount
		newNext = max(1, hunk.NewStart) + hunk.NewCount
		for _, line := range hunk.Lines {
			if len(line.Content) > 4096 {
				return "", symbolSource{code: code.code}
			}
			if code.lexical && (multilineDelimiter.MatchString(line.Content) || strings.Count(line.Content, "`")%2 != 0) {
				code.lexical = false
			}
			if line.Type == diff.HunkContext {
				continue
			}
			if key != nil {
				if m := key.FindStringSubmatch(line.Content); m != nil && len(keys) < maxFileSymbols && !slices.Contains(keys, m[1]) {
					keys = append(keys, m[1])
				}
				continue
			}
			text := strings.TrimSpace(line.Content)
			if text == "" {
				continue
			}
			if strings.HasPrefix(text, prefix) && !commentDirective(text, ext) {
				comments = true
			} else {
				other = true
			}
		}
	}
	if continuous && comments && !other && code.lexical {
		return "Comment-only change", symbolSource{}
	}
	if len(keys) > 0 {
		return "Changed config keys: " + strings.Join(keys, ", "), symbolSource{}
	}
	return "", code
}
