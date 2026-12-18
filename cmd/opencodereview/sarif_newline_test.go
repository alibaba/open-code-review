// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestEmitSARIFQuotedLineTerminator(t *testing.T) {
	for _, tc := range []struct {
		name       string
		source     string
		existing   string
		suggestion string
		want       string
	}{
		{
			name:     "LF",
			source:   "payload = \"\"\"\nold\n\"\"\"\n",
			existing: "old\n", suggestion: "new\n",
			want: "payload = \"\"\"\nnew\n\"\"\"\n",
		},
		{
			name:     "CRLF",
			source:   "payload = \"\"\"\r\nold\r\n\"\"\"\r\n",
			existing: "old\r\n", suggestion: "new\r\n",
			want: "payload = \"\"\"\r\nnew\r\n\"\"\"\r\n",
		},
		{
			name:     "multiline",
			source:   "payload = \"\"\"\nold\nvalue\n\"\"\"\n",
			existing: "old\nvalue\n", suggestion: "new\nvalue\n",
			want: "payload = \"\"\"\nnew\nvalue\n\"\"\"\n",
		},
		{
			name:     "intentional blank line",
			source:   "payload = \"\"\"\nold\n\"\"\"\n",
			existing: "old\n", suggestion: "new\n\n",
			want: "payload = \"\"\"\nnew\n\n\"\"\"\n",
		},
		{
			name:   "EOF LF",
			source: "old\n", existing: "old\n", suggestion: "new\n", want: "new\n",
		},
		{
			name:   "EOF CRLF",
			source: "old\r\n", existing: "old\r\n", suggestion: "new\r\n", want: "new\r\n",
		},
		{
			name:   "EOF Unicode CRLF",
			source: "old \U0001f680\r\n", existing: "old \U0001f680\r\n", suggestion: "new \U0001f680\r\n", want: "new \U0001f680\r\n",
		},
		{
			name:   "remove EOF newline",
			source: "old\n", existing: "old\n", suggestion: "new", want: "new",
		},
		{
			name:   "add EOF newline",
			source: "old", existing: "old", suggestion: "new\n", want: "new\n",
		},
		{
			name:   "anchor delimiter absent at EOF",
			source: "old", existing: "old\n", suggestion: "new\n", want: "new\n",
		},
		{
			name:     "snippets without terminal delimiters",
			source:   "payload = \"\"\"\nold\n\"\"\"\n",
			existing: "old", suggestion: "new",
			want: "payload = \"\"\"\nnew\n\"\"\"\n",
		},
		{
			name:   "first-line BOM uses legacy range",
			source: "\ufeffold\n", existing: "\ufeffold\n", suggestion: "new\n", want: "\ufeffnew\n\n",
		},
		{
			name:   "BOM before a later-line fix",
			source: "\ufeffheader\nold\nfooter\n", existing: "old\n", suggestion: "new\n", want: "\ufeffheader\nnew\nfooter\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ag := &mockResultProvider{
				filesReviewed: 1,
				diffs:         []model.Diff{{OldPath: "main.py", NewPath: "main.py", NewFileContent: tc.source}},
			}
			comments := []model.LlmComment{{
				Path: "main.py", Content: "Correct the payload.",
				ExistingCode: tc.existing, SuggestionCode: tc.suggestion,
			}}
			var out bytes.Buffer
			if err := emitRunResult(context.Background(), ag, comments, time.Now(), "sarif", "developer", nil, nil, &out, nil); err != nil {
				t.Fatal(err)
			}
			doc := mustUnmarshal(t, out.String())
			result := mustGetResult(t, doc)
			fix := result["fixes"].([]any)[0].(map[string]any)
			change := fix["artifactChanges"].([]any)[0].(map[string]any)
			replacement := change["replacements"].([]any)[0].(map[string]any)
			if got := applySARIFLineReplacement(t, tc.source, replacement); got != tc.want {
				t.Errorf("applied SARIF fix = %q, want %q", got, tc.want)
			}
			if text := replacement["insertedContent"].(map[string]any)["text"]; text != tc.suggestion {
				t.Errorf("suggestion was changed: got %q, want %q", text, tc.suggestion)
			}
			if column, ok := replacement["deletedRegion"].(map[string]any)["endColumn"].(float64); ok && column > 1 {
				run := doc["runs"].([]any)[0].(map[string]any)
				if run["columnKind"] != "unicodeCodePoints" {
					t.Errorf("explicit columns need the matching unit, got %v", run["columnKind"])
				}
			}
		})
	}
}

func TestEmitSARIFUnverifiedLineTerminator(t *testing.T) {
	for _, tc := range []struct {
		name     string
		diff     model.Diff
		existing string
		start    int
		end      int
	}{
		{"no source", model.Diff{NewPath: "main.py"}, "old\n", 1, 1},
		{"different content", model.Diff{NewPath: "main.py", NewFileContent: "other\n"}, "old\n", 1, 1},
		{"normalized whitespace", model.Diff{NewPath: "main.py", NewFileContent: "  old\n"}, "old\n", 1, 1},
		{"normalized CRLF", model.Diff{NewPath: "main.py", NewFileContent: "old\r\n"}, "old\n", 1, 1},
		{"extra blank line in anchor", model.Diff{NewPath: "main.py", NewFileContent: "old\n\n"}, "old\n\n", 1, 1},
		{"out of bounds", model.Diff{NewPath: "main.py", NewFileContent: "old\n"}, "old\n", 3, 3},
		{"old path only", model.Diff{OldPath: "main.py", NewPath: "renamed.py", NewFileContent: "old\n"}, "old\n", 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ag := &mockResultProvider{filesReviewed: 1, diffs: []model.Diff{tc.diff}}
			comments := []model.LlmComment{{
				Path: "main.py", Content: "Correct the payload.",
				ExistingCode: tc.existing, SuggestionCode: "new\n",
				StartLine: tc.start, EndLine: tc.end,
			}}
			var out bytes.Buffer
			if err := emitRunResult(context.Background(), ag, comments, time.Now(), "sarif", "developer", nil, nil, &out, nil); err != nil {
				t.Fatal(err)
			}
			result := mustGetResult(t, mustUnmarshal(t, out.String()))
			fix := result["fixes"].([]any)[0].(map[string]any)
			change := fix["artifactChanges"].([]any)[0].(map[string]any)
			replacement := change["replacements"].([]any)[0].(map[string]any)
			region := replacement["deletedRegion"].(map[string]any)
			if region["startLine"] != float64(tc.start) || region["endLine"] != float64(tc.end) || region["endColumn"] != nil {
				t.Errorf("unverified source changed replacement range: %+v", region)
			}
		})
	}
}

// SARIF 2.1.0 section 3.30.8 excludes the final line terminator when
// endColumn is omitted. Section 3.30.2 uses column 1 of the next line to include
// it, or an explicit column past the newline sequence at the end of the file.
func applySARIFLineReplacement(t *testing.T, source string, replacement map[string]any) string {
	t.Helper()
	region := replacement["deletedRegion"].(map[string]any)
	prefix := ""
	if strings.HasPrefix(source, "\ufeff") {
		prefix = "\ufeff"
		source = strings.TrimPrefix(source, prefix)
	}
	lines := strings.SplitAfter(source, "\n")
	if lines[len(lines)-1] == "" && len(lines) > 1 {
		lines = lines[:len(lines)-1]
	}
	lineStart := func(line int) int {
		if line < 1 || line > len(lines) {
			t.Fatalf("line %d is outside the source's %d lines", line, len(lines))
		}
		offset := 0
		for _, text := range lines[:line-1] {
			offset += len(text)
		}
		return offset
	}
	startLine := int(region["startLine"].(float64))
	endLine := int(region["endLine"].(float64))
	start := lineStart(startLine)
	end := lineStart(endLine)
	if column, ok := region["endColumn"].(float64); ok {
		runes := []rune(lines[endLine-1])
		if column < 1 || int(column) > len(runes)+1 {
			t.Fatalf("column %v is outside line %q", column, lines[endLine-1])
		}
		end += len(string(runes[:int(column)-1]))
	} else {
		text := strings.TrimSuffix(strings.TrimSuffix(lines[endLine-1], "\n"), "\r")
		end += len(text)
	}
	text := replacement["insertedContent"].(map[string]any)["text"].(string)
	return prefix + source[:start] + text + source[end:]
}
