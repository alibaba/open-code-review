// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	allowedext "github.com/alibaba/open-code-review/internal/config/allowlist"
)

const fileReadMaxLines = 500

// Byte bounds for the rendered tool result. A line-count cap alone cannot
// bound the result: committed minified or generated files (bundles, lockfiles,
// JSON exports) pack megabytes into one line, and 500 capped lines still add
// up.
const (
	// fileReadMaxLineBytes caps one rendered line, cutting at a UTF-8 rune
	// boundary with an explicit omission marker.
	fileReadMaxLineBytes = 2048
	// fileReadMaxResultBytes caps the total bytes a rendered result may hold,
	// counted over the fully formatted lines (line-number prefix, content and
	// trailing newline) after the per-line cap.
	fileReadMaxResultBytes = 256 * 1024
)

func ParseFileReadLine(name string, value any) (int, error) {
	switch line := value.(type) {
	case nil:
		return 0, nil
	case int:
		return line, nil
	case float64:
		if line >= math.MinInt && line < -float64(math.MinInt) && math.Trunc(line) == line {
			return int(line), nil
		}
		return 0, fmt.Errorf("%s must be an integer, got %v", name, line)
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(line))
		if err != nil {
			return 0, fmt.Errorf("%s must be an integer, got %q", name, line)
		}
		return parsed, nil
	default:
		return 0, fmt.Errorf("%s must be an integer, got %T", name, value)
	}
}

// FileReadProvider reads file content at a given path and optional line range.
type FileReadProvider struct {
	FileReader *FileReader
	Access     *CodeAccess
}

func NewFileRead(fr *FileReader) *FileReadProvider { return &FileReadProvider{FileReader: fr} }

func (p *FileReadProvider) Tool() Tool { return FileRead }

func (p *FileReadProvider) Execute(ctx context.Context, args map[string]any) (string, error) {
	return p.Access.execute(ctx, args, p.FileReader, func(reader *FileReader) (string, error) {
		selected := *p
		selected.FileReader = reader
		return selected.execute(ctx, args)
	})
}

func (p *FileReadProvider) execute(ctx context.Context, args map[string]any) (string, error) {
	filePath, _ := args["file_path"].(string)
	if filePath == "" {
		return "Error: file_path is required", nil
	}
	if allowedext.IsSecretPath(strings.ReplaceAll(filePath, "\\", "/")) {
		return fmt.Sprintf("Error: reading secret file %q is not allowed", filePath), nil
	}

	startLine, err := ParseFileReadLine("start_line", args["start_line"])
	if err != nil {
		return "", err
	}
	endLine, err := ParseFileReadLine("end_line", args["end_line"])
	if err != nil {
		return "", err
	}
	startLine = max(startLine, 1)
	endLine = max(endLine, 0)

	maxLines := fileReadMaxLines
	if endLine > 0 {
		requested := endLine - startLine + 1
		if requested <= 0 {
			return "", fmt.Errorf("invalid line range: start_line %d is greater than end_line %d", startLine, endLine)
		}
		if requested < maxLines {
			maxLines = requested
		}
	}

	lines, totalLines, err := p.FileReader.ReadLines(ctx, filePath, startLine, maxLines)
	if err != nil {
		return "", err
	}

	if totalLines > 0 && startLine > totalLines {
		return "", fmt.Errorf("file %q has only %d lines, requested range %d-%d", filePath, totalLines, startLine, endLine)
	}

	effectiveEnd := totalLines
	if endLine > 0 && endLine < effectiveEnd {
		effectiveEnd = endLine
	}
	fullRange := effectiveEnd - (startLine - 1)
	truncated := fullRange > fileReadMaxLines

	// Render the lines under the byte bounds before assembling the header, so
	// LINE_RANGE and IS_TRUNCATED always describe the lines actually shown.
	var body strings.Builder
	shown, renderedBytes := 0, 0
	lineTruncated, outputTruncated := false, false
	for i, line := range lines {
		text, cut := capFileReadLine(line)
		// Budget the fully formatted line: the line-number prefix and the
		// trailing newline are body bytes too, so counting only len(text)
		// would let the rendered body drift past the cap.
		entry := fmt.Sprintf("%d|%s\n", startLine+i, text)
		if renderedBytes > 0 && renderedBytes+len(entry) > fileReadMaxResultBytes {
			outputTruncated = true
			break
		}
		if cut {
			lineTruncated = true
		}
		renderedBytes += len(entry)
		shown = i + 1
		body.WriteString(entry)
	}
	truncated = truncated || lineTruncated || outputTruncated

	displayEnd := startLine - 1 + shown

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("File: %s (Total lines: %d)\n", filePath, totalLines))
	sb.WriteString(fmt.Sprintf("IS_TRUNCATED: %t\n", truncated))
	sb.WriteString(fmt.Sprintf("LINE_RANGE: %d-%d\n", startLine, displayEnd))
	sb.WriteString(body.String())
	if lineTruncated {
		sb.WriteString(fmt.Sprintf("\nNote: Lines longer than %d bytes were cut mid-line and the omitted bytes are not part of this result. Reason about the visible part only.\n", fileReadMaxLineBytes))
	}
	if outputTruncated {
		sb.WriteString(fmt.Sprintf("\nNote: Output truncated at %d bytes. Re-read the remaining lines with a narrower start_line/end_line range.\n", fileReadMaxResultBytes))
	}
	if fullRange > fileReadMaxLines {
		sb.WriteString(fmt.Sprintf("\nNote: Results truncated to %d lines. Please narrow your line range.\n", fileReadMaxLines))
	}
	return sb.String(), nil
}

// capFileReadLine caps one rendered line at fileReadMaxLineBytes. The cut
// backs off to a UTF-8 rune boundary so a multibyte character is never split
// mid-sequence, and the marker reports the omitted byte count so the model
// knows the line was not shown in full.
func capFileReadLine(s string) (string, bool) {
	if len(s) <= fileReadMaxLineBytes {
		return s, false
	}
	cut := fileReadMaxLineBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return fmt.Sprintf("%s …[line truncated, %d more bytes omitted]", s[:cut], len(s)-cut), true
}
