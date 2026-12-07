// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"strings"

	"github.com/alibaba/open-code-review/internal/model"
)

func ResolvePatchFinding(cm *model.LlmComment, d *model.Diff) bool {
	if d == nil || d.IsDeleted || cm.Path != d.NewPath {
		return false
	}
	snippet := strings.Trim(cm.ExistingCode, "\r\n")
	if strings.TrimSpace(snippet) == "" {
		return false
	}
	code := strings.Split(snippet, "\n")
	target := strings.Split(strings.TrimSuffix(d.NewFileContent, "\n"), "\n")
	start := 0
	for i := range target {
		if patchSnippetMatches(target[i:], code) {
			if start != 0 {
				return false
			}
			start = i + 1
		}
	}
	hunks := ParseHunks(d.Diff)
	if start == 0 {
		return resolvePatchDeletion(cm, hunks, target, code)
	}
	end := start + len(code) - 1
	for _, hunk := range hunks {
		if start < hunk.NewStart || end >= hunk.NewStart+hunk.NewCount {
			continue
		}
		line := hunk.NewStart
		for _, row := range hunk.Lines {
			if row.Type == HunkDeleted {
				continue
			}
			if line >= start && line <= end && row.Type != HunkAdded {
				return false
			}
			line++
		}
		cm.StartLine, cm.EndLine = start, end
		return true
	}
	return false
}

func resolvePatchDeletion(cm *model.LlmComment, hunks []Hunk, target, code []string) bool {
	matches, anchor := 0, 0
	for _, hunk := range hunks {
		if hunk.OldCount <= hunk.NewCount || hunk.NewCount == 0 {
			continue
		}
		var added bool
		for _, row := range hunk.Lines {
			added = added || row.Type == HunkAdded
		}
		if added {
			continue
		}
		line := hunk.NewStart
		for i := 0; i < len(hunk.Lines); {
			if hunk.Lines[i].Type == HunkContext {
				line++
				i++
				continue
			}
			start := i
			var removed []string
			for i < len(hunk.Lines) && hunk.Lines[i].Type == HunkDeleted {
				removed = append(removed, hunk.Lines[i].Content)
				i++
			}
			for j := range removed {
				if !patchSnippetMatches(removed[j:], code) {
					continue
				}
				matches++
				if start > 0 {
					anchor = line - 1
				} else if i < len(hunk.Lines) {
					anchor = line
				}
			}
		}
	}
	if matches != 1 || anchor < 1 || anchor > len(target) {
		return false
	}
	cm.StartLine, cm.EndLine = anchor, anchor
	cm.Content = "Deletion: " + cm.Content
	cm.ExistingCode = target[anchor-1]
	// A replacement for the removed code must not overwrite the context anchor.
	cm.SuggestionCode = ""
	return true
}

func patchSnippetMatches(lines, code []string) bool {
	if len(lines) < len(code) {
		return false
	}
	for i, line := range code {
		if strings.TrimSpace(lines[i]) != strings.TrimSpace(line) {
			return false
		}
	}
	return true
}
