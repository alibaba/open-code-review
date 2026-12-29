// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"slices"
	"strings"

	"github.com/alibaba/open-code-review/internal/model"
)

// ResolveLineNumbers populates StartLine/EndLine on each comment by matching
// the ExistingCode against the corresponding file's diff hunks (primary), or
// falling back to scanning the full new-file content line-by-line.
func ResolveLineNumbers(comments []model.LlmComment, diffs []model.Diff) []model.LlmComment {
	if len(comments) == 0 || len(diffs) == 0 {
		return comments
	}

	diffByPath := make(map[string]*model.Diff, len(diffs))
	for i := range diffs {
		d := &diffs[i]
		if d.NewPath != "/dev/null" && d.NewPath != "" {
			diffByPath[d.NewPath] = d
		}
		if d.OldPath != "/dev/null" && d.OldPath != "" {
			diffByPath[d.OldPath] = d
		}
	}

	result := slices.Clone(comments)
	for i := range result {
		if d := diffByPath[result[i].Path]; d != nil {
			ResolveComment(&result[i], d)
		}
	}

	return result
}

// ResolveComment attempts to resolve StartLine/EndLine for a single comment
// by matching ExistingCode against the diff. Returns true on success.
func ResolveComment(cm *model.LlmComment, d *model.Diff) bool {
	if cm.StartLine > 0 || cm.EndLine > 0 {
		return true
	}
	return newExcerpt(cm.ExistingCode).resolve(cm, d)
}

// RelocateAcrossFiles moves a comment and its line range only when exactly
// one other file matches ExistingCode. Missing or ambiguous matches leave cm
// untouched. Try this after resolving cm.Path but before asking the model to
// relocate: a guess based on the wrong file can overwrite the original excerpt.
func RelocateAcrossFiles(cm *model.LlmComment, diffs []model.Diff) (string, bool) {
	if cm == nil || cm.ExistingCode == "" || len(diffs) == 0 {
		return "", false
	}

	target := newExcerpt(cm.ExistingCode)
	var match model.LlmComment
	found := false
	hasRealPath := cm.Path != "" && cm.Path != "/dev/null"
	for i := range diffs {
		d := &diffs[i]
		if hasRealPath && (d.NewPath == cm.Path || d.OldPath == cm.Path) {
			continue
		}
		path := diffTargetPath(d)
		if path == "" {
			continue
		}
		var probe model.LlmComment
		if !target.resolve(&probe, d) {
			continue
		}
		if found {
			return "", false
		}
		found = true
		match = probe
		match.Path = path
	}
	if !found {
		return "", false
	}
	cm.Path, cm.StartLine, cm.EndLine = match.Path, match.StartLine, match.EndLine
	return cm.Path, true
}

type excerpt struct {
	lines     []string
	prefix    []int
	positions []int
}

func newExcerpt(code string) *excerpt {
	return &excerpt{lines: splitAndNormalize(code)}
}

func (e *excerpt) resolve(cm *model.LlmComment, d *model.Diff) bool {
	if len(e.lines) == 0 {
		return false
	}
	return (d.Diff != "" && resolveFromHunk(d, cm, e.lines)) || e.resolveFromFileContent(d.NewFileContent, cm)
}

// diffTargetPath returns the non-sentinel file path for d. Deleted diffs store
// "/dev/null" in NewPath and keep the removed file's path in OldPath.
func diffTargetPath(d *model.Diff) string {
	if d.NewPath != "" && d.NewPath != "/dev/null" {
		return d.NewPath
	}
	if d.OldPath != "" && d.OldPath != "/dev/null" {
		return d.OldPath
	}
	return ""
}

// indexedLine pairs a normalized line with its absolute file line number.
type indexedLine struct {
	lineNum int
	content string
}

// An exact new-side hit in any hunk beats a blank-tolerant match. Save
// the first relaxed match while the normalized new side is still available.
// Deleted lines are a last resort and never skip blanks.
func resolveFromHunk(d *model.Diff, cm *model.LlmComment, target []string) bool {
	hunks := ParseHunks(d.Diff)
	var start, end int
	var relaxed bool
	for i := range hunks {
		lines := extractSideLines(&hunks[i], true)
		if first, last, ok := matchConsecutive(lines, target); ok {
			cm.StartLine, cm.EndLine = first, last
			return true
		}
		if !relaxed && len(target) > 1 {
			compact := slices.DeleteFunc(lines, func(l indexedLine) bool { return l.content == "" })
			if len(compact) != len(lines) {
				start, end, relaxed = matchConsecutive(compact, target)
			}
		}
	}
	if relaxed {
		cm.StartLine, cm.EndLine = start, end
		return true
	}
	for i := range hunks {
		if first, last, ok := matchConsecutive(extractSideLines(&hunks[i], false), target); ok {
			cm.StartLine, cm.EndLine = first, last
			return true
		}
	}
	return false
}

func extractSideLines(hunk *Hunk, newSide bool) []indexedLine {
	first, skip, count := hunk.OldStart, HunkAdded, hunk.OldCount
	if newSide {
		first, skip, count = hunk.NewStart, HunkDeleted, hunk.NewCount
	}
	lines := make([]indexedLine, 0, min(count, len(hunk.Lines)))
	for _, l := range hunk.Lines {
		if l.Type != skip {
			lines = append(lines, indexedLine{first + len(lines), normalizeLine(l.Content)})
		}
	}
	return lines
}

// matchConsecutive scans sideLines for a consecutive run matching all targetLines.
func matchConsecutive(sideLines []indexedLine, targetLines []string) (startLine, endLine int, found bool) {
	if len(targetLines) == 0 || len(sideLines) < len(targetLines) {
		return 0, 0, false
	}
	for i := 0; i <= len(sideLines)-len(targetLines); i++ {
		matched := true
		for j, target := range targetLines {
			if sideLines[i+j].content != target {
				matched = false
				break
			}
		}
		if matched {
			return sideLines[i].lineNum, sideLines[i+len(targetLines)-1].lineNum, true
		}
	}
	return 0, 0, false
}

// The prefix table lets overlapping excerpts match in one pass. Keep only
// the last excerpt-sized window of physical line numbers: blank lines do
// not participate in the match but still count toward the reported range.
func (e *excerpt) resolveFromFileContent(content string, cm *model.LlmComment) bool {
	if content == "" {
		return false
	}
	if e.prefix == nil {
		e.prefix = make([]int, len(e.lines))
		for i := 1; i < len(e.lines); i++ {
			e.prefix[i] = e.advance(e.prefix[i-1], e.lines[i])
		}
		e.positions = make([]int, len(e.lines))
	}
	line, next, matched := 0, 0, 0
	for raw := range strings.SplitSeq(content, "\n") {
		line++
		text := normalizeLine(raw)
		if text == "" {
			continue
		}
		e.positions[next] = line
		next++
		if next == len(e.positions) {
			next = 0
		}
		matched = e.advance(matched, text)
		if matched == len(e.lines) {
			cm.StartLine, cm.EndLine = e.positions[next], line
			return true
		}
	}
	return false
}

func (e *excerpt) advance(matched int, line string) int {
	for matched > 0 && e.lines[matched] != line {
		matched = e.prefix[matched-1]
	}
	if e.lines[matched] == line {
		matched++
	}
	return matched
}

// splitAndNormalize splits code text into lines and normalizes each one.
func splitAndNormalize(code string) []string {
	var result []string
	for line := range strings.SplitSeq(code, "\n") {
		n := normalizeLine(line)
		if n == "" {
			continue
		}
		result = append(result, n)
	}
	return result
}

// normalizeLine removes leading/trailing whitespace and strips any leading
// '+' or '-' diff marker.
func normalizeLine(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "+")
	s = strings.TrimPrefix(s, "-")
	return strings.TrimSpace(s)
}
