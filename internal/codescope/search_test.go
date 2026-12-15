// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package codescope

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/tool"
)

type searchBoundaryProvider func(context.Context, map[string]any) (string, error)

func (provider searchBoundaryProvider) Tool() tool.Tool { return tool.CodeSearch }

func (provider searchBoundaryProvider) Execute(ctx context.Context, args map[string]any) (string, error) {
	return provider(ctx, args)
}

func TestSearchProviderBoundaryFiltering(test *testing.T) {
	input := fixture(test)
	for _, side := range []string{"old", "new"} {
		test.Run(side, func(test *testing.T) {
			code, err := input.Tools(nil)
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
					content = "SIDE: old\nREVISION: " + code.old + "\n" + content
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
				want = "SIDE: old\nREVISION: " + code.old + "\n" + want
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

func TestScopedSearchExcerptWithWarning(test *testing.T) {
	code, err := fixture(test).Tools(nil)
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
		found, err := code.Execute(test.Context(), "code_search", map[string]any{"search_text": "needle"})
		want := tc.limitNote + "File: main.go\nMatch lines: 1\n" + tc.row + "\n\nWarning: diagnostic\n"
		if err != nil || found.Content != want || found.HasExcerpts != tc.truncated {
			test.Fatalf("unexpected scoped result for %q: %+v, %v", tc.row, found, err)
		}
	}
}

func TestScopedLiteralValidationBeforeGit(t *testing.T) {
	var code Scope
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
	code, err := input.Tools(nil)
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
			current := *code.Scope
			if scenario.baseIsEmpty {
				current.old = ""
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
						want = "SIDE: old\nREVISION: " + current.old + "\n" + want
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

func TestLiteralPathBatches(test *testing.T) {
	groups := [][]string{{"first.go"}, {"old.go", "new.go"}, {strings.Repeat("x", PathBytes-40)}}
	batches, err := literalPathBatches(groups)
	if err != nil || len(batches) != 2 || !slices.Equal(batches[0], []string{":(top,literal)first.go", ":(top,literal)old.go", ":(top,literal)new.go"}) {
		test.Fatalf("path batches: %+v %v", batches, err)
	}
	for _, batch := range batches {
		if len(strings.Join(batch, "\x00"))+1 > PathBytes {
			test.Fatal("oversized path batch")
		}
	}
	if _, err := literalPathBatches([][]string{{strings.Repeat("x", PathBytes)}}); err == nil {
		test.Fatal("oversized group accepted")
	}
	if batches, err := literalPathBatches(nil); err != nil || len(batches) != 0 {
		test.Fatalf("empty scope broadened: %+v %v", batches, err)
	}
}

func TestFileFindFallbackUsesAuthorizedNames(test *testing.T) {
	code := &Tools{Scope: &Scope{allowed: map[string]map[string]bool{"new": {"service/main.go": true, "service.go": false}}}}
	observation, err := code.Execute(test.Context(), "file_find", map[string]any{"query_name": "service"})
	if err != nil || observation.Content != "service/main.go" || observation.Truncated {
		test.Fatalf("find: %+v %v", observation, err)
	}
}

func TestFileFindOldRevision(test *testing.T) {
	code := &Tools{Scope: &Scope{old: "base", allowed: map[string]map[string]bool{"old": {"main.go": true}}}}
	for query, want := range map[string]string{"main.go": "main.go", "missing.go": "No authorized files returned."} {
		result, err := code.Execute(test.Context(), "file_find", map[string]any{"side": "old", "query_name": query})
		if err != nil || result.Content != "SIDE: old\nREVISION: base\n"+want {
			test.Fatalf("find %s: %+v %v", query, result, err)
		}
	}
	empty := &Tools{Scope: &Scope{}}
	result, err := empty.Execute(test.Context(), "file_find", map[string]any{"side": "old", "query_name": "main.go"})
	if err != nil || result.Content != "SIDE: old\nSOURCE: empty-tree\nNo authorized files returned." {
		test.Fatalf("empty tree: %+v %v", result, err)
	}
}

func TestSearchQuotedPath(test *testing.T) {
	base := fixture(test)
	blob := git(test, base.repo, "rev-parse", "HEAD:main.go")
	command := exec.Command("git", "mktree", "-z")
	command.Dir = base.repo
	command.Stdin = strings.NewReader("100644 blob " + blob + "\ta\"b.go\x00")
	tree, err := command.CombinedOutput()
	if err != nil {
		test.Fatalf("tree fixture: %s: %v", tree, err)
	}
	head := git(test, base.repo, "commit-tree", strings.TrimSpace(string(tree)), "-p", base.head, "-m", "Quoted path")
	refs := diff.InputResolution{ResolvedBase: base.head, ResolvedHead: head}
	scope, err := New(test.Context(), Input{RepoDir: base.repo, Mode: tool.ModeRange, Resolution: refs})
	if err != nil {
		test.Fatal(err)
	}
	code, err := scope.Tools(nil)
	if err != nil {
		test.Fatal(err)
	}
	result, err := code.Execute(test.Context(), "code_search", map[string]any{"search_text": "needle"})
	if err != nil || result.Content != "File: a\"b.go\nMatch lines: 1\n1|needle PUBLIC_NEW\n\n" {
		test.Fatalf("quoted search: %+v %v", result, err)
	}
}

func git(test *testing.T, directory string, args ...string) string {
	test.Helper()
	command := exec.Command("git", args...)
	command.Dir = directory
	command.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com", "LC_ALL=C")
	data, err := command.CombinedOutput()
	if err != nil {
		test.Fatalf("git %v: %v: %s", args, err, data)
	}
	return strings.TrimSpace(string(data))
}

func fixture(test *testing.T) *Scope {
	test.Helper()
	repo := test.TempDir()
	git(test, repo, "init", "-q")
	for name, content := range map[string]string{"main.go": "needle PUBLIC_OLD", "consumer.go": "needle consumer", "excluded.go": "needle PRIVATE_OLD", ".env": "needle SECRET"} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0600); err != nil {
			test.Fatal(err)
		}
	}
	git(test, repo, "add", "-f", ".")
	git(test, repo, "commit", "-qm", "Before")
	base := git(test, repo, "rev-parse", "HEAD")
	git(test, repo, "mv", "consumer.go", "renamed.go")
	for name, content := range map[string]string{"main.go": "needle PUBLIC_NEW", "excluded.go": "needle PRIVATE_NEW"} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0600); err != nil {
			test.Fatal(err)
		}
	}
	git(test, repo, "commit", "-qam", "After")
	refs := diff.InputResolution{ResolvedBase: base, ResolvedHead: git(test, repo, "rev-parse", "HEAD")}
	scope, err := New(test.Context(), Input{RepoDir: repo, Mode: tool.ModeRange, Resolution: refs, Filter: &rules.FileFilter{Exclude: []string{"excluded.go"}}})
	if err != nil {
		test.Fatal(err)
	}
	return scope
}

func TestConcurrentScopeReuse(test *testing.T) {
	base := fixture(test)
	refs := diff.InputResolution{ResolvedBase: base.old}
	input := Input{RepoDir: base.repo, Mode: tool.ModeWorkspace, Resolution: refs,
		Snapshot: &diff.WorkspaceSnapshot{Base: refs, Head: base.head, Runner: base.GitRunner()}}
	ctx := WithCache(test.Context())
	var workers sync.WaitGroup
	var scopes [3]*Scope
	for index := range scopes {
		workers.Go(func() {
			request := input
			request.Filter = &rules.FileFilter{Exclude: []string{"excluded.go"}}
			if index == 0 {
				request.Filter.Include = []string{"main.go"}
			}
			scope, err := New(ctx, request)
			if err != nil {
				test.Error(err)
			}
			scopes[index] = scope
		})
	}
	workers.Wait()
	shared := scopes[0]
	if shared == nil || scopes[1] != shared || scopes[2] != shared || shared.Allows("new", "excluded.go") {
		test.Fatal("expected one shared, restricted path inventory")
	}
	input.Filter = &rules.FileFilter{Exclude: []string{"excluded.go"}}
	other, err := New(WithCache(test.Context()), input)
	if err != nil || other == shared {
		test.Fatalf("separate runs must not share scopes: %v", err)
	}
	otherSnapshot := *input.Snapshot
	otherSnapshot.Head = base.old
	input.Snapshot = &otherSnapshot
	other, err = New(ctx, input)
	if err != nil || other.Allows("new", "renamed.go") || !other.Allows("new", "consumer.go") {
		test.Fatalf("wrong inventory after switching snapshots: %v", err)
	}
}

func TestScopeCacheBoundaries(test *testing.T) {
	base := fixture(test)
	input := Input{RepoDir: base.repo, Mode: tool.ModeRange, Resolution: diff.InputResolution{ResolvedBase: base.old, ResolvedHead: base.head},
		Filter: &rules.FileFilter{Exclude: []string{"excluded.go"}}}
	ctx := WithCache(test.Context())
	test.Run("failed preparation is not cached", func(test *testing.T) {
		test.Setenv("GIT_CONFIG_COUNT", "1")
		if _, err := New(ctx, input); err == nil {
			test.Fatal("expected unsupported Git configuration to fail scope preparation")
		}
	})
	first, err := New(ctx, input)
	if err != nil {
		test.Fatal(err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := New(canceled, input); !errors.Is(err, context.Canceled) {
		test.Fatalf("canceled lookup: %v", err)
	}
	input.Filter.Exclude[0] = "main.go"
	second, err := New(ctx, input)
	if err != nil || second.Allows("new", "main.go") || !second.Allows("old", "excluded.go") || !first.Allows("new", "main.go") {
		test.Fatalf("exclusion change reused or modified the original scope: %v", err)
	}
	input.Resolution.ResolvedBase = base.head
	third, err := New(ctx, input)
	if err != nil || !third.Allows("old", "renamed.go") {
		test.Fatalf("changed base did not refresh the old inventory: %v", err)
	}
	input.Mode = tool.ModeCommit
	if _, err := New(ctx, input); err == nil {
		test.Fatal("range cache bypassed commit parent validation")
	}
	input.Mode = tool.ModeRange
	if scope, err := New(ctx, input); err != nil || scope != third {
		test.Fatalf("failed lookup displaced the valid scope: %v", err)
	}
}

func TestScopeRequiresMatchingComparison(test *testing.T) {
	base := fixture(test)
	refs := diff.InputResolution{ResolvedBase: base.old, ResolvedHead: base.head}
	input := Input{RepoDir: base.repo, Mode: tool.ModeCommit, Resolution: refs}
	if _, err := New(test.Context(), input); err != nil {
		test.Fatal(err)
	}
	input.Resolution.ResolvedBase = base.head
	if _, err := New(test.Context(), input); err == nil {
		test.Fatal("accepted the wrong commit parent")
	}
	input.Mode = tool.ModeWorkspace
	input.Resolution = diff.InputResolution{ResolvedBase: base.old}
	if _, err := New(test.Context(), input); err == nil {
		test.Fatal("accepted missing workspace snapshot")
	}
	input.Filter = &rules.FileFilter{Exclude: []string{"excluded.go"}}
	input.Snapshot = &diff.WorkspaceSnapshot{Base: input.Resolution, Head: base.head, Runner: base.GitRunner(), Omitted: model.SnapshotOmissions{"large.go": true, "excluded.go": true}}
	scope, err := New(test.Context(), input)
	if err != nil {
		test.Fatal(err)
	}
	code, err := scope.Tools(nil)
	if err != nil {
		test.Fatal(err)
	}
	for _, path := range []string{"large.go", "excluded.go"} {
		entry := scope.Describe(model.Diff{NewPath: path, IsNew: true})
		result, err := code.Execute(test.Context(), "file_read", map[string]any{"file_path": path})
		wantSizeLimit := path == "large.go"
		if !result.Unavailable || err == nil || entry.ExcludedReason == "" ||
			(entry.ExcludedReason == model.ExcludeSnapshotSize.Description()) != wantSizeLimit || strings.Contains(err.Error(), "capture limit") != wantSizeLimit {
			test.Errorf("wrong omission metadata: %+v, %v", entry, err)
		}
	}
}

func TestScopedTools(test *testing.T) {
	scope := fixture(test)
	changes := []model.Diff{
		{OldPath: "main.go", NewPath: "main.go", Diff: "PUBLIC_PATCH"},
		{OldPath: "excluded.go", NewPath: "excluded.go", Diff: "PRIVATE_PATCH"},
		{OldPath: "excluded.go", NewPath: "renamed.go", IsRenamed: true, Diff: "PRIVATE_RENAME"},
		{OldPath: "consumer.go", NewPath: "excluded.go", IsRenamed: true, Diff: "PRIVATE_RENAME"},
	}
	code, err := scope.Tools(changes)
	if err != nil {
		test.Fatal(err)
	}
	if _, err := scope.Tools(append(changes, changes[0])); err == nil {
		test.Fatal("accepted duplicate patch")
	}
	for side, path := range map[string]string{"old": "consumer.go", "new": "renamed.go"} {
		result, err := code.Execute(test.Context(), "file_read", map[string]any{"file_path": path, "side": side})
		if err != nil || !strings.Contains(result.Content, "needle consumer") {
			test.Fatalf("authorized side of rename %s: %+v %v", path, result, err)
		}
	}
	for _, side := range []string{"old", "new"} {
		for _, call := range []struct {
			name    string
			args    map[string]any
			want    string
			blocked bool
		}{
			{"file_read", map[string]any{"file_path": "excluded.go"}, "", true},
			{"file_read", map[string]any{"file_path": ".env"}, "", true},
			{"file_read", map[string]any{"file_path": "main.go"}, "PUBLIC_" + strings.ToUpper(side), false},
			{"file_find", map[string]any{"query_name": "excluded.go"}, "No authorized files", false},
			{"file_find", map[string]any{"query_name": "main.go"}, "main.go", false},
			{"code_search", map[string]any{"search_text": "needle"}, "PUBLIC_" + strings.ToUpper(side), false},
			{"file_read_diff", map[string]any{"path_array": []any{"main.go", "excluded.go", "renamed.go"}}, "PUBLIC_PATCH", false},
		} {
			call.args["side"] = side
			result, err := code.Execute(test.Context(), call.name, call.args)
			if !code.Supports(call.name) || (err != nil) != call.blocked || result.Unavailable != call.blocked || !strings.Contains(result.Content, call.want) || strings.Contains(result.Content, "PRIVATE") || strings.Contains(result.Content, "SECRET") {
				test.Errorf("%s %s: %+v %v", side, call.name, result, err)
			}
		}
	}
}
