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

// IsHeaderOnly requires a Git file header: missing or non-Git text is not
// evidence that a file has no content changes.
func IsHeaderOnly(patch string) bool {
	return strings.HasPrefix(patch, "diff --git ") && !strings.Contains(patch, "\n@@")
}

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
// File-level headers and preamble lines before each @@ header (such as "diff --git",
// "---", "+++") are ignored. When a merged type-change diff repeats the same file's
// "diff --git" header (comparing parsed paths via parseDiffHeaderLine when available),
// ParseHunks flushes the current hunk and continues parsing the replacement section;
// any different file's header (or any header after bare hunks with no leading header)
// stops parsing.
func ParseHunks(rawDiffText string) []Hunk {
	lines := splitDiffLines(rawDiffText)
	var hunks []Hunk
	var current *Hunk
	var fileHeader string
	var firstOldPath, firstNewPath string
	var hasParsedHeader bool

	for _, line := range lines {
		if strings.HasPrefix(line, "diff --git ") {
			oldPath, newPath, parsed := parseDiffHeaderLine(line)
			if fileHeader == "" && current == nil {
				fileHeader = line
				firstOldPath, firstNewPath, hasParsedHeader = oldPath, newPath, parsed
				continue
			}
			sameFile := line == fileHeader ||
				(hasParsedHeader && parsed && oldPath == firstOldPath && newPath == firstNewPath)
			// Type-change diffs repeat the same file's "diff --git" header for
			// the replacement section; flush the prior hunk and skip its header
			// preamble instead of truncating the file.
			if sameFile {
				if current != nil {
					hunks = append(hunks, *current)
					current = nil
				}
				continue
			}
			break
		}

		if header, ok := hunkHeader(line); ok {
			hunks = append(hunks, header)
			current = &hunks[len(hunks)-1]
			continue
		}

		if current == nil {
			continue // skip file-level headers and preamble
		}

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

	return hunks
}
