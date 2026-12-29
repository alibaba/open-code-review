// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseFileFindQuery(t *testing.T) {
	tests := []struct {
		name    string
		args    map[string]any
		want    FileFindQuery
		wantErr string
	}{
		{name: "defaults", args: map[string]any{"query_name": "util"}, want: FileFindQuery{Name: "util"}},
		{name: "json number offset", args: map[string]any{"query_name": "util", "offset": float64(200)}, want: FileFindQuery{Name: "util", Offset: 200}},
		{name: "string offset", args: map[string]any{"query_name": "util", "offset": " 100 "}, want: FileFindQuery{Name: "util", Offset: 100}},
		{name: "flags", args: map[string]any{"query_name": "util", "fuzzy": true, "case_sensitive": true}, want: FileFindQuery{Name: "util", Fuzzy: true, CaseSensitive: true}},
		{name: "negative offset", args: map[string]any{"query_name": "util", "offset": float64(-1)}, wantErr: "must not be negative"},
		{name: "fractional offset", args: map[string]any{"query_name": "util", "offset": 1.5}, wantErr: "must be an integer"},
		{name: "non-numeric offset", args: map[string]any{"query_name": "util", "offset": true}, wantErr: "must be an integer"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseFileFindQuery(tc.args)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func handlerFiles(n int) []string {
	files := make([]string, n)
	for i := range files {
		files[i] = fmt.Sprintf("pkg/handler_%03d.go", i)
	}
	return files
}

func TestFindFilesPaginates(t *testing.T) {
	files := handlerFiles(250)
	page := func(offset int) (FileFindResult, string) {
		t.Helper()
		query := FileFindQuery{Name: "handler", Offset: offset}
		result, err := FindFiles(t.Context(), files, query, 100, nil)
		if err != nil {
			t.Fatal(err)
		}
		return result, result.Text(query)
	}

	first, text := page(0)
	if first.Total != 250 || len(first.Paths) != 100 || first.Paths[0] != "pkg/handler_000.go" {
		t.Fatalf("first page = %d paths of %d, starting %q", len(first.Paths), first.Total, first.Paths[0])
	}
	if !strings.Contains(text, "Showing 1-100 of 250 matches.") || !strings.Contains(text, "offset: 100") {
		t.Errorf("first page should report the total and the next offset, got tail %q", text[strings.LastIndex(text, "\n\n"):])
	}

	second, _ := page(100)
	if len(second.Paths) != 100 || second.Paths[0] != "pkg/handler_100.go" {
		t.Fatalf("second page starts at %q with %d paths", second.Paths[0], len(second.Paths))
	}

	last, text := page(200)
	if len(last.Paths) != 50 || !strings.Contains(text, "Showing 201-250 of 250 matches.") || strings.Contains(text, "offset:") {
		t.Errorf("last page should end the listing without a next offset, got tail %q", text[strings.LastIndex(text, "\n\n"):])
	}

	past, text := page(250)
	if len(past.Paths) != 0 || !strings.Contains(text, "offset 250 is past the 250 matches") {
		t.Errorf("offset past the end = %q", text)
	}
}

// A result that fits one page renders exactly as before the paging and
// approximate matching were added.
func TestFindFilesKeepsSmallExactOutputUnchanged(t *testing.T) {
	files := []string{"a/user_service.go", "b/UserServiceTest.java", "README.md"}
	query := FileFindQuery{Name: "service"}
	result, err := FindFiles(t.Context(), files, query, 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := result.Text(query), "a/user_service.go\nb/UserServiceTest.java"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

func TestFindFilesIgnoresNamingStyleOnlyAfterExactMiss(t *testing.T) {
	files := []string{"internal/file_reader.go", "cmd/main.go", "web/file-reader.ts"}

	query := FileFindQuery{Name: "fileReader"}
	result, err := FindFiles(t.Context(), files, query, 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Normalized || !slices.Equal(result.Paths, []string{"internal/file_reader.go", "web/file-reader.ts"}) {
		t.Fatalf("got %+v", result)
	}
	if !strings.Contains(result.Text(query), "'_', '-', '.', spaces and letter case are ignored") {
		t.Errorf("a style-insensitive match should say why it matched: %q", result.Text(query))
	}

	exact, err := FindFiles(t.Context(), files, FileFindQuery{Name: "file_reader"}, 100, nil)
	if err != nil || exact.Normalized || !slices.Equal(exact.Paths, []string{"internal/file_reader.go"}) {
		t.Fatalf("an exact hit must not widen to style-insensitive matches: %+v, %v", exact, err)
	}

	dotted, err := FindFiles(t.Context(), []string{"web/providers.test.ts", "web/providers.ts"}, FileFindQuery{Name: "providers-test"}, 100, nil)
	if err != nil || !dotted.Normalized || !slices.Equal(dotted.Paths, []string{"web/providers.test.ts"}) {
		t.Fatalf("dots should count as a naming-style separator: %+v, %v", dotted, err)
	}

	sensitive, err := FindFiles(t.Context(), files, FileFindQuery{Name: "fileReader", CaseSensitive: true}, 100, nil)
	if err != nil || len(sensitive.Paths) != 0 || sensitive.Normalized {
		t.Fatalf("a case-sensitive query must not ignore letter case: %+v, %v", sensitive, err)
	}
}

func TestFindFilesSuggestsOnlyOnMiss(t *testing.T) {
	files := []string{"pkg/client.go", "pkg/server.go", "assets/client.png", "docs/clients.md"}

	query := FileFindQuery{Name: "clinet"}
	result, err := FindFiles(t.Context(), files, query, 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 0 || result.Total != 0 {
		t.Fatalf("suggestions must not be reported as matches: %+v", result)
	}
	if !slices.Equal(result.Suggestions, []string{"pkg/client.go", "docs/clients.md"}) {
		t.Fatalf("suggestions = %v, want the closest code files and no media", result.Suggestions)
	}
	text := result.Text(query)
	if !strings.HasPrefix(text, fileFindNotFound+"\nClosest file names (approximate, not matches):\npkg/client.go") || !strings.Contains(text, "fuzzy: true") {
		t.Errorf("text = %q", text)
	}

	hit, err := FindFiles(t.Context(), files, FileFindQuery{Name: "client"}, 100, nil)
	if err != nil || len(hit.Suggestions) != 0 {
		t.Fatalf("an exact hit must not carry suggestions: %+v, %v", hit, err)
	}

	many := make([]string, 0, 10)
	for i := range 10 {
		many = append(many, fmt.Sprintf("pkg/client%d.go", i))
	}
	capped, err := FindFiles(t.Context(), many, FileFindQuery{Name: "clinet"}, 100, nil)
	if err != nil || len(capped.Suggestions) != fileFindMaxSuggestions {
		t.Fatalf("suggestions should be capped at %d: %v, %v", fileFindMaxSuggestions, capped.Suggestions, err)
	}
}

func TestFindFilesFuzzyRanksClosestFirst(t *testing.T) {
	files := []string{
		"src/UserServiceImpl.java",
		"src/user_service_test.go",
		"src/UserService.java",
		"src/UsersView.java",
		"docs/user_service.png",
	}
	query := FileFindQuery{Name: "userservise", Fuzzy: true}
	result, err := FindFiles(t.Context(), files, query, 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"src/UserService.java", "src/user_service_test.go", "src/UserServiceImpl.java"}
	if !slices.Equal(result.Paths, want) {
		t.Fatalf("fuzzy order = %v, want %v", result.Paths, want)
	}
	if !strings.HasPrefix(result.Text(query), `Approximate matches for "userservise", closest first:`) {
		t.Errorf("text = %q", result.Text(query))
	}

	short := FileFindQuery{Name: "us", Fuzzy: true}
	none, err := FindFiles(t.Context(), files, short, 100, nil)
	if err != nil || len(none.Paths) != 0 || none.Text(short) != "// No approximate matches found" {
		t.Fatalf("a two-letter fuzzy query should match nothing: %+v, %v", none, err)
	}
}

func TestFindFilesFuzzyComparesFullPathForPathQueries(t *testing.T) {
	files := []string{"internal/llm/client.go", "internal/tool/client.go", "llm/README.md"}
	result, err := FindFiles(t.Context(), files, FileFindQuery{Name: "internl/llm/cli", Fuzzy: true}, 100, nil)
	if err != nil || len(result.Paths) == 0 || result.Paths[0] != "internal/llm/client.go" {
		t.Fatalf("got %+v, %v", result, err)
	}
}

func TestFindFilesFuzzyPaginates(t *testing.T) {
	files := handlerFiles(150)
	query := FileFindQuery{Name: "handlr", Fuzzy: true, Offset: 100}
	result, err := FindFiles(t.Context(), files, query, 100, nil)
	if err != nil || result.Total != 150 || len(result.Paths) != 50 {
		t.Fatalf("got %d of %d paths, %v", len(result.Paths), result.Total, err)
	}
	if !strings.Contains(result.Text(query), "Showing 101-150 of 150 matches.") {
		t.Errorf("text tail = %q", result.Text(query))
	}
}

// Every matching mode, suggestions included, must stay inside the files the
// caller is allowed to see.
func TestFindFilesNeverReturnsDisallowedFiles(t *testing.T) {
	files := []string{"secret/clinet.go", "secret/file_reader.go", "pkg/client.go"}
	allowed := func(name string) bool { return !strings.HasPrefix(name, "secret/") }
	for _, query := range []FileFindQuery{
		{Name: "clinet"},
		{Name: "clinet", Fuzzy: true},
		{Name: "fileReader"},
		{Name: "fileReader", Fuzzy: true},
	} {
		result, err := FindFiles(t.Context(), files, query, 100, allowed)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range append(slices.Clone(result.Paths), result.Suggestions...) {
			if !allowed(name) {
				t.Errorf("%+v returned disallowed %q", query, name)
			}
		}
	}
}

func TestApproximateSubstringCost(t *testing.T) {
	tests := []struct {
		query, target string
		want          int
	}{
		{"client", "client.go", 0},
		{"clinet", "client.go", 1},
		{"clent", "client.go", 1},
		{"cliient", "client.go", 1},
		{"clxent", "client.go", 1},
		{"server", "client.go", 5},
	}
	for _, tc := range tests {
		var scorer substringCostScorer
		if got := scorer.cost([]rune(tc.query), []rune(tc.target)); got != tc.want {
			t.Errorf("cost(%q, %q) = %d, want %d", tc.query, tc.target, got, tc.want)
		}
	}
}

func TestShortestSubsequenceSpan(t *testing.T) {
	tests := []struct {
		query, target string
		maxSpan, want int
	}{
		{"usrsvc", "userservice.java", 12, 10},
		{"abc", "abc", 6, 3},
		{"abc", "axxbxxc", 7, 7},
		{"abc", "axxbxxc", 6, 0},
		{"cab", "abc", 6, 0},
		{"usrsvc", "a_very_long_prefix_userservice.java", 12, 10},
	}
	for _, tc := range tests {
		if got := shortestSubsequenceSpan([]rune(tc.query), []rune(tc.target), tc.maxSpan); got != tc.want {
			t.Errorf("span(%q, %q, %d) = %d, want %d", tc.query, tc.target, tc.maxSpan, got, tc.want)
		}
	}
}

// Approximate matching runs over the same listing as exact matching, so it
// can never surface an ignored file, or a working-tree file when a commit is
// being reviewed.
func TestFileFind_ApproximateMatchingStaysInRepositoryScope(t *testing.T) {
	dir := setupFileFindRepo(t)
	write := func(rel string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("package x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	commit := strings.TrimSpace(string(out))
	write(".gitignore")
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("ignored_handler.go\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	write("ignored_handler.go")
	write("pkg/new_handler.go")

	workspace := NewFileFind(&FileReader{RepoDir: dir, Mode: ModeWorkspace})
	got, err := workspace.Execute(context.Background(), map[string]any{"query_name": "handlr", "fuzzy": true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "ignored_handler.go") || !strings.Contains(got, "pkg/new_handler.go") {
		t.Errorf("workspace fuzzy search should list the untracked file and skip the ignored one, got: %s", got)
	}

	reviewed := NewFileFind(&FileReader{RepoDir: dir, Mode: ModeCommit, Ref: commit})
	got, err = reviewed.Execute(context.Background(), map[string]any{"query_name": "handlr", "fuzzy": true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "handler.go") {
		t.Errorf("commit-mode fuzzy search must stay inside the reviewed commit, got: %s", got)
	}
}

func TestFileFind_RejectsInvalidOffset(t *testing.T) {
	p := NewFileFind(&FileReader{RepoDir: setupFileFindRepo(t), Mode: ModeWorkspace})
	if _, err := p.Execute(context.Background(), map[string]any{"query_name": "main", "offset": float64(-5)}); err == nil || !strings.Contains(err.Error(), "offset must not be negative") {
		t.Fatalf("err = %v", err)
	}
}
