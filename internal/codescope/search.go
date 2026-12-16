// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package codescope

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/tool"
)

var numberedLine = regexp.MustCompile(`^(\d+)\|`)

const PathBytes = 16 * 1024
const searchMatchLimit = 100

func literalPathBatches(groups [][]string) ([][]string, error) {
	return PathBatches(groups, func(name string) string { return ":(top,literal)" + name })
}

func PathBatches(groups [][]string, pathspec func(string) string) ([][]string, error) {
	var batches [][]string
	var batch []string
	batchBytes := 0
	for _, group := range groups {
		var patterns []string
		groupBytes := 0
		for _, filePath := range group {
			pattern := pathspec(filePath)
			patterns = append(patterns, pattern)
			groupBytes += len(pattern) + 1
		}
		if groupBytes > PathBytes {
			return nil, fmt.Errorf("path group exceeds the safe Git argument limit")
		}
		if batchBytes+groupBytes > PathBytes {
			batches = append(batches, batch)
			batch, batchBytes = nil, 0
		}
		batch = append(batch, patterns...)
		batchBytes += groupBytes
	}
	if len(batch) > 0 {
		batches = append(batches, batch)
	}
	return batches, nil
}

func (code *Scope) SearchPaths(ctx context.Context, args map[string]any, side string) ([][]string, error) {
	revision := code.head
	if side == "old" {
		if code.old == "" {
			return nil, nil
		}
		revision = code.old
	}
	command := []string{"--attr-source=" + revision, "ls-files", "-z", "--cached", "--with-tree=" + revision, "--"}
	patterns, err := tool.NormalizeFilePatterns(args["file_patterns"])
	if err != nil {
		return nil, err
	}
	patternBytes := 0
	for _, pattern := range patterns {
		pattern = strings.ReplaceAll(pattern, "\\", "/")
		if slices.Contains(strings.Split(pattern, "/"), "..") {
			return nil, fmt.Errorf("file_patterns must not contain ..")
		}
		if pattern != "" {
			patternBytes += len(pattern) + 1
			command = append(command, pattern)
		}
	}
	if patternBytes > PathBytes {
		return nil, fmt.Errorf("file_patterns exceed the safe Git argument limit; narrow the search")
	}
	data, err := code.runner.Output(ctx, code.repo, command...)
	if err != nil {
		return nil, fmt.Errorf("list search scope: %w", err)
	}
	seen := map[string]bool{}
	var paths []string
	for filePath := range strings.SplitSeq(string(data), "\x00") {
		if !seen[filePath] && code.allowed[side][filePath] {
			seen[filePath] = true
			paths = append(paths, filePath)
		}
	}
	sort.Strings(paths)
	groups := make([][]string, 0, len(paths))
	for _, filePath := range paths {
		groups = append(groups, []string{filePath})
	}
	return literalPathBatches(groups)
}

func (code *Scope) search(ctx context.Context, provider tool.Provider, args map[string]any, side string) (string, bool, error) {
	if side != "old" && side != "new" {
		return "", false, fmt.Errorf("side must be new or old")
	}
	searchText, _ := args["search_text"].(string)
	usePerlRegexp, _ := args["use_perl_regexp"].(bool)
	if message := tool.ValidateSearchText(searchText, usePerlRegexp); message != "" {
		return message, false, nil
	}
	batches, err := code.SearchPaths(ctx, args, side)
	if err != nil {
		return "", false, err
	}
	var body strings.Builder
	count := 0
	truncated := false
	hasExcerpts := false
	for _, batch := range batches {
		providerArgs := maps.Clone(args)
		patterns := make([]any, len(batch))
		for index, pattern := range batch {
			patterns[index] = pattern
		}
		providerArgs["file_patterns"] = patterns
		content, err := provider.Execute(ctx, providerArgs)
		if err != nil {
			return "", false, err
		}
		filePath := ""
		var matches []string
		flush := func() {
			if len(matches) > 0 {
				fmt.Fprintf(&body, "File: %s\nMatch lines: %d\n%s\n\n", filePath, len(matches), strings.Join(matches, "\n"))
				matches = nil
			}
		}
		lastRowReturned := false
		for line := range strings.SplitSeq(StripSide(content), "\n") {
			if line == "Note: "+tool.SearchExcerptHint && lastRowReturned {
				hasExcerpts = true
			}
			lastRowReturned = false
			switch {
			case strings.HasPrefix(line, "File: "):
				flush()
				filePath = diff.UnquotePath(strings.TrimPrefix(line, "File: "))
			case numberedLine.MatchString(line) && code.allowed[side][filePath]:
				if count < searchMatchLimit {
					matches = append(matches, line)
					count++
					lastRowReturned = true
				} else {
					truncated = true
				}
			case strings.HasPrefix(line, "Note: Showing the first "):
				truncated = true
			case strings.HasPrefix(line, "Error:") || strings.HasPrefix(line, "Warning:"):
				flush()
				fmt.Fprintln(&body, line)
			}
		}
		flush()
		if truncated {
			break
		}
	}
	result := body.String()
	if result == "" {
		result = "No matches found"
		if len(batches) > 0 {
			result = tool.CodeSearchNoMatches(usePerlRegexp)
		}
	}
	if truncated {
		result = fmt.Sprintf("Note: Showing the first %d matches. Narrow file_patterns to see the rest.\n", searchMatchLimit) + result
	}
	return code.sidePrefix(side) + result, hasExcerpts, nil
}

func (code *Scope) sidePrefix(side string) string {
	if side != "old" {
		return ""
	}
	if code.old == "" {
		return "SIDE: old\nSOURCE: empty-tree\n"
	}
	return "SIDE: old\nREVISION: " + code.old + "\n"
}

func StripSide(content string) string {
	if strings.HasPrefix(content, "SIDE: old\n") {
		parts := strings.SplitN(content, "\n", 3)
		if len(parts) == 3 {
			return parts[2]
		}
	}
	return content
}
