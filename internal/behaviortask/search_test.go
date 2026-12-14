// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package behaviortask

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/codescope"
	"github.com/alibaba/open-code-review/internal/tool"
)

func TestScopedSearchExcerptWithWarning(test *testing.T) {
	code, err := prepareCodeTools(test.Context(), fixture(test))
	if err != nil {
		test.Fatal(err)
	}
	for _, tc := range []struct {
		row       string
		limitNote string
		excerpt   bool
	}{
		{"7|needle", "", true},
		{"7|Note: " + tool.SearchExcerptHint, "", false},
		{"7|needle", "Note: Showing the first 100 matches. Narrow file_patterns to see the rest.\n", false},
		{"7|needle", "Note: Showing the first 100 matches. Narrow file_patterns to see the rest.\n", true},
	} {
		want := tc.limitNote + "File: main.go\nMatch lines: 1\n" + tc.row + "\n\nWarning: diagnostic\n"
		found, err := code.observe("code_search", map[string]any{"search_text": "needle"}, codescope.Result{Content: want, HasExcerpts: tc.excerpt}, nil)
		if err != nil || found.ReturnedContent != want || found.Truncated != (tc.excerpt || tc.limitNote != "") || found.ErrorClass != "tool_error" ||
			strings.Contains(found.Continuation, tool.SearchExcerptHint) != tc.excerpt ||
			strings.Contains(found.Continuation, "file_patterns") != (tc.limitNote != "") ||
			len(found.Locations) != 1 || found.Locations[0].StartLine != 7 {
			test.Fatalf("unexpected scoped result for %q: %+v, %v", tc.row, found, err)
		}
	}
}

func writeSearchBoundaryFile(test *testing.T, repository, name, content string) {
	test.Helper()
	filePath := filepath.Join(repository, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(filePath), 0700); err != nil {
		test.Fatal(err)
	}
	if err := os.WriteFile(filePath, []byte(content), 0600); err != nil {
		test.Fatal(err)
	}
}

func assertSearchBoundaryPaths(test *testing.T, code *codeTools, side string, patterns []any, want []string) {
	test.Helper()
	batches, err := code.SearchPaths(test.Context(), map[string]any{"file_patterns": patterns}, side)
	if err != nil {
		test.Fatal(err)
	}
	var paths []string
	for _, batch := range batches {
		for _, pattern := range batch {
			if !strings.HasPrefix(pattern, ":(top,literal)") {
				test.Fatalf("nonliteral provider pathspec: %q", pattern)
			}
			paths = append(paths, strings.TrimPrefix(pattern, ":(top,literal)"))
		}
	}
	if !slices.Equal(paths, want) {
		test.Fatalf("patterns=%v side=%s: got=%q want=%q", patterns, side, paths, want)
	}
}

func TestSearchPathsBoundaryIndexConflicts(test *testing.T) {
	input := fixture(test)
	for _, name := range []string{"file-to-directory", "directory-to-file/child.go", "removed.go"} {
		writeSearchBoundaryFile(test, input.RepoDir, name, "historical needle\n")
	}
	git(test, input.RepoDir, "add", ".")
	git(test, input.RepoDir, "commit", "-qm", "Historical search paths")
	input.Resolution.ResolvedBase = git(test, input.RepoDir, "rev-parse", "HEAD")
	git(test, input.RepoDir, "commit", "--allow-empty", "-qm", "Search comparison head")
	input.Resolution.ResolvedHead = git(test, input.RepoDir, "rev-parse", "HEAD")
	input.Diffs = nil
	git(test, input.RepoDir, "rm", "-q", "file-to-directory", "directory-to-file/child.go", "removed.go")
	writeSearchBoundaryFile(test, input.RepoDir, "file-to-directory/current.go", "current needle\n")
	writeSearchBoundaryFile(test, input.RepoDir, "directory-to-file", "current needle\n")
	writeSearchBoundaryFile(test, input.RepoDir, "index-only.go", "current needle\n")
	git(test, input.RepoDir, "add", ".")
	for _, mode := range []string{"range", "commit"} {
		for _, side := range []string{"old", "new"} {
			test.Run(mode+"/"+side, func(test *testing.T) {
				current := input
				current.Mode = mode
				code, err := prepareCodeTools(test.Context(), current)
				if err != nil {
					test.Fatal(err)
				}
				for _, name := range []string{"file-to-directory", "directory-to-file/child.go", "removed.go"} {
					assertSearchBoundaryPaths(test, code, side, []any{name}, []string{name})
				}
				assertSearchBoundaryPaths(test, code, side, []any{"directory-to-file/"}, []string{"directory-to-file/child.go"})
				wantAll := []string{"directory-to-file/child.go", "file-to-directory", "main.go", "removed.go", "renamed.go"}
				assertSearchBoundaryPaths(test, code, side, nil, wantAll)
			})
		}
	}
}

func TestSearchPathsBoundaryWindowsAndLiteralPatterns(test *testing.T) {
	input := fixture(test)
	literalPath := "source/nested/unit[case].go"
	for name, content := range map[string]string{
		"source/nested/main.go":  "needle MAIN_SENTINEL\n",
		literalPath:              "needle LITERAL_SENTINEL\n",
		"source/nested/unitc.go": "needle DECOY_SENTINEL\n",
	} {
		writeSearchBoundaryFile(test, input.RepoDir, name, content)
	}
	git(test, input.RepoDir, "add", ".")
	git(test, input.RepoDir, "commit", "-qm", "Literal search filenames")
	input.Resolution.ResolvedBase = git(test, input.RepoDir, "rev-parse", "HEAD")
	git(test, input.RepoDir, "commit", "--allow-empty", "-qm", "Literal search comparison head")
	input.Resolution.ResolvedHead = git(test, input.RepoDir, "rev-parse", "HEAD")
	input.Diffs = nil
	for _, mode := range []string{"range", "commit"} {
		for _, side := range []string{"old", "new"} {
			test.Run(mode+"/"+side, func(test *testing.T) {
				current := input
				current.Mode = mode
				code, err := prepareCodeTools(test.Context(), current)
				if err != nil {
					test.Fatal(err)
				}
				assertSearchBoundaryPaths(test, code, side, []any{`source\nested\main.go`}, []string{"source/nested/main.go"})
				assertSearchBoundaryPaths(test, code, side, []any{`source\nested\`}, []string{"source/nested/main.go", literalPath, "source/nested/unitc.go"})
				for _, pattern := range []string{":(top,literal)" + literalPath, `:(top,literal)source\nested\unit[case].go`} {
					assertSearchBoundaryPaths(test, code, side, []any{pattern}, []string{literalPath})
					observation, err := code.execute(test.Context(), "code_search", map[string]any{"search_text": "needle", "side": side, "file_patterns": []any{pattern}})
					if err != nil || len(observation.Locations) != 1 || observation.Locations[0].Path != literalPath || !strings.Contains(observation.ReturnedContent, "LITERAL_SENTINEL") || strings.Contains(observation.ReturnedContent, "DECOY_SENTINEL") {
						test.Fatalf("literal filename search broadened: %+v error=%v", observation, err)
					}
				}
			})
		}
	}
}
