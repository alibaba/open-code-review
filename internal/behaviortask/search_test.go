// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package behaviortask

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/tool"
)

type searchBoundaryProvider func(context.Context, map[string]any) (string, error)

func (provider searchBoundaryProvider) Tool() tool.Tool { return tool.CodeSearch }

func (provider searchBoundaryProvider) Execute(ctx context.Context, args map[string]any) (string, error) {
	return provider(ctx, args)
}

func TestSearchProviderBoundaryFiltering(test *testing.T) {
	input := fixture(test)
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
				otherSidePath := "renamed.go"
				if side == "new" {
					otherSidePath = "consumer.go"
				}
				calls := 0
				provider := searchBoundaryProvider(func(ctx context.Context, args map[string]any) (string, error) {
					calls++
					if ctx != test.Context() || args["search_text"] != "needle" || args["side"] != side || args["case_sensitive"] != true {
						test.Fatalf("provider request changed: %+v", args)
					}
					patterns, ok := args["file_patterns"].([]any)
					if !ok || len(patterns) == 0 {
						test.Fatalf("missing literal search scope: %+v", args)
					}
					for _, raw := range patterns {
						pattern, ok := raw.(string)
						if !ok || !strings.HasPrefix(pattern, ":(top,literal)") || !code.allowed[side][strings.TrimPrefix(pattern, ":(top,literal)")] {
							test.Fatalf("unauthorized provider pattern: %v", raw)
						}
					}
					content := strings.Join([]string{
						"1|ORPHAN_PRIVATE_SENTINEL",
						"Warning: simulated search diagnostic",
						"File: excluded.go", "Match lines: 1", "2|EXCLUDED_PRIVATE_SENTINEL",
						"File: main.go", "Match lines: 2", "7|AUTHORIZED_FIRST", "8|AUTHORIZED_SECOND",
						"File: " + otherSidePath, "Match lines: 1", "3|OTHER_SIDE_PRIVATE_SENTINEL",
						"File: missing.go", "Match lines: 1", "4|MISSING_PRIVATE_SENTINEL",
						"File: .env", "Match lines: 1", "5|SECRET_PRIVATE_SENTINEL",
						"UNNUMBERED_PRIVATE_SENTINEL",
						"Error: simulated search failure",
						"File: main.go", "Match lines: 1", "9|AUTHORIZED_LAST",
					}, "\n")
					if side == "old" {
						content = "SIDE: old\nREVISION: " + code.comparison.Old + "\n" + content
					}
					return content, nil
				})
				args := map[string]any{"search_text": "needle", "side": side, "case_sensitive": true, "file_patterns": []any{"*.go"}}
				content, _, err := code.search(test.Context(), provider, args, side)
				if err != nil {
					test.Fatal(err)
				}
				want := "Warning: simulated search diagnostic\nFile: main.go\nMatch lines: 2\n7|AUTHORIZED_FIRST\n8|AUTHORIZED_SECOND\n\n" +
					"Error: simulated search failure\nFile: main.go\nMatch lines: 1\n9|AUTHORIZED_LAST\n\n"
				if side == "old" {
					want = "SIDE: old\nREVISION: " + code.comparison.Old + "\n" + want
				}
				if content != want || calls != 1 {
					test.Fatalf("filtered result: calls=%d\ngot: %q\nwant: %q", calls, content, want)
				}
				if !slices.Equal(args["file_patterns"].([]any), []any{"*.go"}) {
					test.Fatalf("caller patterns mutated: %+v", args)
				}
			})
		}
	}
}

func TestScopedSearchExcerptWithWarning(test *testing.T) {
	code, err := prepareCodeTools(test.Context(), fixture(test))
	if err != nil {
		test.Fatal(err)
	}
	note := "\nNote: " + tool.SearchExcerptHint
	for _, tc := range []struct {
		row       string
		extra     string
		limitNote string
		truncated bool
	}{
		{"7|needle", note, "", true},
		{"7|Note: " + tool.SearchExcerptHint, "", "", false},
		{"7|needle", "\nFile: .env\n1|secret" + note, "", false},
		{"7|needle", note, "Note: Showing the first 100 matches. Narrow file_patterns to see the rest.\n", true},
	} {
		code.registry = tool.NewRegistry()
		code.registry.Register(searchBoundaryProvider(func(context.Context, map[string]any) (string, error) {
			return tc.limitNote + "File: main.go\n" + tc.row + tc.extra + "\nWarning: diagnostic\n", nil
		}))
		code.registry.Freeze()
		found, err := code.execute(test.Context(), "code_search", map[string]any{"search_text": "needle"})
		want := tc.limitNote + "File: main.go\nMatch lines: 1\n" + tc.row + "\n\nWarning: diagnostic\n"
		if err != nil || found.ReturnedContent != want || found.Truncated != tc.truncated || found.ErrorClass != "tool_error" ||
			strings.Contains(found.Continuation, tool.SearchExcerptHint) != tc.truncated ||
			strings.Contains(found.Continuation, "file_patterns") != (tc.limitNote != "") ||
			len(found.Locations) != 1 || found.Locations[0].StartLine != 7 {
			test.Fatalf("unexpected scoped result for %q: %+v, %v", tc.row, found, err)
		}
	}
}

func TestScopedLiteralValidationBeforeGit(t *testing.T) {
	var code codeTools
	for _, tc := range []struct{ query, message string }{
		{strings.Repeat("x", 257), "exceeds 256 bytes; shorten the query"},
		{"a\naK", "search for each line separately"},
	} {
		args := map[string]any{"search_text": tc.query, "file_patterns": []any{"../invalid"}}
		content, _, err := code.search(t.Context(), nil, args, "new")
		if err != nil || !strings.Contains(content, tc.message) {
			t.Fatalf("expected a query error before scope enumeration; got %q, %v", content, err)
		}
	}
}

func TestSearchProviderBoundaryOutcomes(test *testing.T) {
	input := fixture(test)
	code, err := prepareCodeTools(test.Context(), input)
	if err != nil {
		test.Fatal(err)
	}
	providerErr := errors.New("provider unavailable")
	for _, scenario := range []struct {
		name          string
		side          string
		searchText    any
		usePerlRegexp bool
		patterns      []any
		baseIsEmpty   bool
		providerBody  string
		providerError error
		wantBody      string
		wantError     string
		wantCalls     int
	}{
		{name: "provider_error", side: "new", searchText: "needle", providerBody: "File: main.go\n1|discarded partial output", providerError: providerErr, wantError: providerErr.Error(), wantCalls: 1},
		{name: "empty_search", side: "new", searchText: "", wantBody: "Error: search_text is blank"},
		{name: "whitespace_search", side: "old", searchText: " \t\n", wantBody: "Error: search_text is blank"},
		{name: "missing_search", side: "new", wantBody: "Error: search_text is blank"},
		{name: "non_string_search", side: "new", searchText: 1, wantBody: "Error: search_text is blank"},
		{name: "invalid_side", side: "base", searchText: "needle", wantError: "side must be new or old"},
		{name: "invalid_side_before_blank_search", side: "", wantError: "side must be new or old"},
		{name: "no_matches", side: "new", searchText: "needle", usePerlRegexp: true, providerBody: tool.CodeSearchNoMatches(true), wantBody: tool.CodeSearchNoMatches(true), wantCalls: 1},
		{name: "only_unauthorized_matches", side: "old", searchText: "needle", providerBody: "File: excluded.go\nMatch lines: 1\n1|PRIVATE_SENTINEL\n", wantBody: tool.CodeSearchNoMatches(false), wantCalls: 1},
		{name: "empty_patterns_scope", side: "new", searchText: "needle", patterns: []any{"missing/"}, wantBody: "No matches found"},
		{name: "empty_old_tree", side: "old", searchText: "needle", baseIsEmpty: true, wantBody: "No matches found"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			current := *code
			current.comparison.BaseIsEmpty = scenario.baseIsEmpty
			if scenario.baseIsEmpty {
				current.comparison.Old = ""
			}
			calls := 0
			provider := searchBoundaryProvider(func(context.Context, map[string]any) (string, error) {
				calls++
				return scenario.providerBody, scenario.providerError
			})
			args := map[string]any{"search_text": scenario.searchText, "file_patterns": scenario.patterns, "side": scenario.side, "use_perl_regexp": scenario.usePerlRegexp}
			content, _, err := current.search(test.Context(), provider, args, scenario.side)
			if scenario.wantError != "" {
				if err == nil || err.Error() != scenario.wantError || content != "" {
					test.Fatalf("error result: content=%q error=%v", content, err)
				}
				if scenario.providerError != nil && !errors.Is(err, scenario.providerError) {
					test.Fatalf("provider error identity lost: %v", err)
				}
			} else {
				want := scenario.wantBody
				if scenario.side == "old" && strings.HasPrefix(want, "No matches found") {
					if scenario.baseIsEmpty {
						want = "SIDE: old\nSOURCE: empty-tree\n" + want
					} else {
						want = "SIDE: old\nREVISION: " + current.comparison.Old + "\n" + want
					}
				}
				if err != nil || content != want {
					test.Fatalf("search result: got=%q want=%q error=%v", content, want, err)
				}
			}
			if calls != scenario.wantCalls {
				test.Fatalf("provider calls: got=%d want=%d", calls, scenario.wantCalls)
			}
		})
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

func assertSearchBoundaryPaths(test *testing.T, code *codeTools, side string, patterns any, want []string) {
	test.Helper()
	batches, err := code.searchPaths(test.Context(), map[string]any{"file_patterns": patterns}, side)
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
				assertSearchBoundaryPaths(test, code, side, "directory-to-file/", []string{"directory-to-file/child.go"})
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

func TestSearchPathsRejectsIllegalFilePatterns(test *testing.T) {
	input := fixture(test)
	code, err := prepareCodeTools(test.Context(), input)
	if err != nil {
		test.Fatal(err)
	}
	for _, scenario := range []struct {
		name     string
		patterns any
	}{
		{name: "number", patterns: float64(1)},
		{name: "object", patterns: map[string]any{"pkg": true}},
		{name: "bool", patterns: true},
		{name: "array_with_number", patterns: []any{"*.go", float64(1)}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			batches, err := code.searchPaths(test.Context(), map[string]any{"file_patterns": scenario.patterns}, "new")
			if err == nil {
				test.Fatalf("got batches %v, want named file_patterns error", batches)
			}
			if err.Error() != tool.FilePatternsTypeError {
				test.Fatalf("got error %q, want %q", err, tool.FilePatternsTypeError)
			}
			if batches != nil {
				test.Fatalf("got batches %v, want nil on illegal file_patterns", batches)
			}
		})
	}
}

func TestDispatchCodeSearchStringFilePatternsContract(test *testing.T) {
	input := fixture(test)
	input.Diffs = nil
	runner := newTestRunner(test, input, nil, nil)
	patterns := runner.schemas["code_search"].Schema().Properties["file_patterns"]
	if patterns == nil || patterns.Type != "array" {
		test.Fatal("code_search must advertise file_patterns as an array")
	}

	request := func(value any) string {
		return marshal(test, map[string]any{"search_text": "old value", "side": "old", "file_patterns": value})
	}
	search := func(value any) string {
		test.Helper()
		outcome, err := runner.dispatch(test.Context(), "code_search", request(value))
		if err != nil {
			test.Fatalf("dispatch rejected file_patterns %v: %v", value, err)
		}
		var observation Observation
		if err := json.Unmarshal([]byte(outcome.Content), &observation); err != nil {
			test.Fatal(err)
		}
		if len(observation.Locations) != 1 || observation.Locations[0].Path != "main.go" || !strings.Contains(observation.ReturnedContent, "old value") {
			test.Fatalf("expected only a match in main.go, got %+v", observation)
		}
		return observation.ReturnedContent
	}

	arrayContent := search([]string{"main.go"})
	stringContent := search("main.go")
	if arrayContent != stringContent {
		test.Fatalf("string and array file_patterns diverged:\narray:  %s\nstring: %s", arrayContent, stringContent)
	}
	for _, value := range []any{[]any{"main.go", 1}, 1, map[string]any{"main.go": true}, nil} {
		if _, err := runner.dispatch(test.Context(), "code_search", request(value)); err == nil {
			test.Fatalf("dispatch accepted illegal file_patterns %v", value)
		}
	}
}
