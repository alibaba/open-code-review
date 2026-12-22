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
)

const (
	evidenceHeader = "\n## Change evidence\n\n"
	maxHintTokens  = 800
	maxSharedNames = 3
	maxConfigKeys  = 5
)

type groupingHints []string

func (h *groupingHints) add(format string, args ...any) {
	if len(*h) < maxEvidenceRows {
		*h = append(*h, "- "+fmt.Sprintf(format, args...))
	}
}

func (a *groupingAnalysis) hints() groupingHints {
	if len(a.files) > maxEvidenceFiles {
		return nil
	}
	var h groupingHints
	for _, edge := range a.edges {
		if edge.reason == "" {
			continue
		}
		from, to := edge.left, edge.right
		if edge.reverse {
			from, to = to, from
		}
		h.add("[%d] %s [%d]", from, edge.reason, to)
		if len(h) == maxEvidenceRows {
			return h
		}
	}

	// Do not promote bare values in configuration, data or prose to symbols.
	eligible := make([]bool, len(a.files))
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
		summary, allowNames := changeSummary(file.Diff, ext)
		eligible[i] = allowNames
		if summary != "" {
			h.add("[%d] %s", i, summary)
		}
	}
	// Prefer coordinated edits over generic overlaps when space is limited.
	var shared []string
	for _, row := range sharedChanges(a.postings) {
		if slices.ContainsFunc(row.files, func(f nameOccurrence) bool { return !eligible[f.index] }) {
			continue
		}
		names := row.names[:min(len(row.names), maxSharedNames)]
		label, coordinated := changeLabel(row.files)
		line := label + ": " + strings.Join(names, ", ")
		if coordinated {
			h.add("%s", line)
		} else {
			shared = append(shared, line)
		}
	}
	for _, line := range shared {
		h.add("%s", line)
	}
	return h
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

func changeSummary(patch, ext string) (summary string, allowNames bool) {
	var key *regexp.Regexp
	switch ext {
	case ".json":
		key = jsonKey
	case ".yaml", ".yml":
		key = yamlKey
	}
	prefix := commentPrefix(ext)
	if key == nil && prefix == "" {
		return "", false
	}
	allowNames = prefix != ""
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
				return "", false
			}
			if allowNames && (multilineDelimiter.MatchString(line.Content) || strings.Count(line.Content, "`")%2 != 0) {
				allowNames = false
			}
			if line.Type == diff.HunkContext {
				continue
			}
			if key != nil {
				if m := key.FindStringSubmatch(line.Content); m != nil && len(keys) < maxConfigKeys && !slices.Contains(keys, m[1]) {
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
	if continuous && comments && !other && allowNames {
		return "Comment-only change", false
	}
	if len(keys) > 0 {
		return "Changed config keys: " + strings.Join(keys, ", "), false
	}
	return "", allowNames
}
