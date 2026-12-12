// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"regexp"
	"strconv"
	"strings"
)

// HunkLineType represents the type of a line in a diff hunk.
type HunkLineType int

const (
	HunkContext HunkLineType = iota // ' ' prefix: unchanged context line
	HunkAdded                       // '+' prefix: added line
	HunkDeleted                     // '-' prefix: removed line
)

// HunkLine is a single line within a hunk.
type HunkLine struct {
	Type    HunkLineType
	Content string // content without the leading +/-/ marker
}

// Hunk represents one @@ ... @@ block in a unified diff.
type Hunk struct {
	OldStart int        // starting line in the old file (1-indexed)
	OldCount int        // number of lines in the old file
	NewStart int        // starting line in the new file (1-indexed)
	NewCount int        // number of lines in the new file
	Lines    []HunkLine // all lines in sequence
}

var hunkHeaderRe = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

func hunkHeader(line string) (Hunk, bool) {
	if !strings.HasPrefix(line, "@@ ") {
		return Hunk{}, false
	}
	match := hunkHeaderRe.FindStringSubmatch(line)
	if match == nil {
		return Hunk{}, false
	}
	count := func(value string) int {
		if value == "" {
			return 1
		}
		parsed, _ := strconv.Atoi(value)
		return parsed
	}
	oldStart, _ := strconv.Atoi(match[1])
	newStart, _ := strconv.Atoi(match[3])
	return Hunk{OldStart: oldStart, OldCount: count(match[2]), NewStart: newStart, NewCount: count(match[4])}, true
}

func HunkRanges(patch string) []Hunk {
	var ranges []Hunk
	for line := range strings.SplitSeq(patch, "\n") {
		if header, ok := hunkHeader(line); ok {
			ranges = append(ranges, header)
		}
	}
	return ranges
}

// ParseHunks parses raw unified diff text for a single file into a slice of Hunks.
// Lines before the first @@ header (file-level headers like "diff --git", "---", "+++") are ignored.
func ParseHunks(rawDiffText string) []Hunk {
	lines := splitDiffLines(rawDiffText)
	var hunks []Hunk
	var current *Hunk
	var fileHeader string

	for _, line := range lines {
		if strings.HasPrefix(line, "diff --git ") {
			if fileHeader == "" && current == nil {
				fileHeader = line
				continue
			}
			// Type-change diffs repeat the same file's "diff --git" header for
			// the replacement section; flush the prior hunk and skip its header
			// preamble instead of truncating the file.
			if line == fileHeader {
				if current != nil {
					hunks = append(hunks, *current)
					current = nil
				}
				continue
			}
			break
		}

		if header, ok := hunkHeader(line); ok {
			// Flush previous hunk
			if current != nil {
				hunks = append(hunks, *current)
			}
			current = &header
			continue
		}

		if current == nil {
			continue // skip file-level headers and preamble
		}

		// Skip metadata lines that can appear inside hunks
		if strings.HasPrefix(line, "\\ No newline at end of file") {
			continue
		}

		switch {
		case strings.HasPrefix(line, "+"):
			current.Lines = append(current.Lines, HunkLine{
				Type:    HunkAdded,
				Content: line[1:],
			})
		case strings.HasPrefix(line, "-"):
			current.Lines = append(current.Lines, HunkLine{
				Type:    HunkDeleted,
				Content: line[1:],
			})
		default:
			// Context line (' ' prefix) or other — treat as context
			content := line
			if len(content) > 0 && content[0] == ' ' {
				content = content[1:]
			}
			current.Lines = append(current.Lines, HunkLine{
				Type:    HunkContext,
				Content: content,
			})
		}
	}

	// Flush last hunk
	if current != nil {
		hunks = append(hunks, *current)
	}

	return hunks
}
