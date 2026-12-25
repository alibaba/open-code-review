// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/alibaba/open-code-review/internal/gitcmd"
)

const wantLiteralSearchMiss = "No matches found\nSearch mode: literal. If you intended a regex search, set use_perl_regexp: true."

func TestBuildGrepArgs_WorkspaceMode(t *testing.T) {
	p := NewCodeSearch(&FileReader{RepoDir: "/tmp", Ref: ""})
	args := p.buildGrepArgs("myFunc", false, false, false, nil)

	assertContainsInOrder(t, args, "-e", "myFunc", "--")
	assertContains(t, args, "-i")
	assertContains(t, args, "--untracked")
	if idx := slices.Index(args, "--"); idx >= 0 {
		for i := range idx {
			if args[i] == "myFunc" && (i == 0 || args[i-1] != "-e") {
				t.Error("myFunc should only appear as argument to -e, not as positional")
			}
		}
	}
}

func TestBuildGrepArgs_CommitMode(t *testing.T) {
	p := NewCodeSearch(&FileReader{RepoDir: "/tmp", Ref: "abc1234"})
	args := p.buildGrepArgs("myFunc", false, false, false, []string{"pkg/"})

	assertContainsInOrder(t, args, "-e", "myFunc", "abc1234", "--", "pkg/")
	assertNotContains(t, args, "--untracked")
	assertNotContains(t, args, "--end-of-options")
}

func TestBuildGrepArgs_RejectsOptionLikeRef(t *testing.T) {
	p := NewCodeSearch(&FileReader{RepoDir: "/tmp", Ref: "-O./pwn.sh"})
	args := p.buildGrepArgs("myFunc", false, false, false, nil)
	if args != nil {
		t.Fatalf("expected buildGrepArgs to return nil for option-like ref, got %v", args)
	}
}

func TestGitGrep_RejectsOptionLikeRef(t *testing.T) {
	p := NewCodeSearch(&FileReader{RepoDir: "/tmp", Ref: "-O./pwn.sh"})
	result, err := p.gitGrep(context.Background(), "myFunc", false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result != "Error: ref must not start with '-'" {
		t.Fatalf("unexpected result: %s", result)
	}
}

func TestBuildGrepArgs_PatternStartingWithDash(t *testing.T) {
	p := NewCodeSearch(&FileReader{RepoDir: "/tmp", Ref: ""})
	args := p.buildGrepArgs("-myOption", false, false, false, nil)

	idx := slices.Index(args, "-e")
	if idx < 0 || idx+1 >= len(args) || args[idx+1] != "-myOption" {
		t.Errorf("expected -e to immediately precede -myOption, got %v", args)
	}
}

func TestBuildGrepArgs_CaseSensitive(t *testing.T) {
	p := NewCodeSearch(&FileReader{RepoDir: "/tmp", Ref: ""})
	args := p.buildGrepArgs("foo", true, false, false, nil)

	assertNotContains(t, args, "-i")
}

func TestBuildGrepArgs_CaseInsensitive(t *testing.T) {
	p := NewCodeSearch(&FileReader{RepoDir: "/tmp", Ref: ""})
	args := p.buildGrepArgs("foo", false, false, false, nil)

	assertContains(t, args, "-i")
}

func TestBuildGrepArgs_PerlRegexp(t *testing.T) {
	p := NewCodeSearch(&FileReader{RepoDir: "/tmp", Ref: ""})
	args := p.buildGrepArgs("foo", false, true, false, nil)

	assertContains(t, args, "-P")
	assertNotContains(t, args, "-F")
}

func TestBuildGrepArgs_FixedString(t *testing.T) {
	p := NewCodeSearch(&FileReader{RepoDir: "/tmp", Ref: ""})
	args := p.buildGrepArgs("foo", false, false, false, nil)

	assertContains(t, args, "-F")
	assertNotContains(t, args, "-E")
	assertNotContains(t, args, "-P")
}

func setupTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("setup %v: %v\n%s", args, err, out)
		}
	}
	run("git", "init")
	run("git", "config", "user.email", "test@test.com")
	run("git", "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(dir, "hello.go"), []byte("package main\n\nfunc Hello() {}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "pkg"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pkg", "util.go"), []byte("package pkg\n\nfunc Util() {}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	run("git", "add", ".")
	run("git", "commit", "-m", "init")
	return dir
}

func getHeadCommit(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestGitGrep_WorkspaceMode_Found(t *testing.T) {
	dir := setupTestRepo(t)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: "", Mode: ModeWorkspace})
	result, err := p.gitGrep(context.Background(), "Hello", false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "hello.go") {
		t.Errorf("expected hello.go in result, got: %s", result)
	}
}

func TestGitGrep_WorkspaceMode_NoMatch(t *testing.T) {
	dir := setupTestRepo(t)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: "", Mode: ModeWorkspace})
	result, err := p.gitGrep(context.Background(), "nonexistentXYZ", false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result != wantLiteralSearchMiss {
		t.Errorf("got %q, want %q", result, wantLiteralSearchMiss)
	}
}

func TestCodeSearchProvider_SearchModeFeedback(t *testing.T) {
	dir := setupTestRepo(t)
	writeTestFile(t, dir, "footer.txt", "Footer\n")
	provider := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})
	args := map[string]any{"search_text": "Footer|footer.contact", "file_patterns": []any{"footer.txt"}}
	if got, err := provider.Execute(t.Context(), args); err != nil || got != wantLiteralSearchMiss {
		t.Fatalf("default literal search: got %q, %v; want %q", got, err, wantLiteralSearchMiss)
	}
	args["use_perl_regexp"] = true
	if got, err := provider.Execute(t.Context(), args); err != nil || got != "File: footer.txt\nMatch lines: 1\n1|Footer\n\n" {
		t.Fatalf("explicit regex retry: got %q, %v", got, err)
	}
	args["search_text"] = "missing|absent"
	if got, err := provider.Execute(t.Context(), args); err != nil || got != "No matches found\nSearch mode: regex (use_perl_regexp: true)." {
		t.Errorf("regex miss: got %q, %v", got, err)
	}
	empty := NewCodeSearch(&FileReader{Mode: ModeEmpty})
	if got, err := empty.Execute(t.Context(), args); err != nil || got != "No matches found" {
		t.Errorf("empty tree: got %q, %v", got, err)
	}
}

func TestGitGrep_ResultLimit(t *testing.T) {
	for _, mode := range []string{"workspace", "commit", "plain_directory"} {
		for _, tc := range []struct {
			name        string
			binaryCount int
			firstCount  int
			secondCount int
			wantCount   int
			truncated   bool
			wantFiles   int
		}{
			{name: "below_limit", firstCount: 49, secondCount: 50, wantCount: 99},
			{name: "exact_limit", firstCount: 50, secondCount: 50, wantCount: 100},
			{name: "single_file_exact_limit", firstCount: 100, wantCount: 100},
			{name: "across_files", firstCount: 60, secondCount: 60, wantCount: 100, truncated: true, wantFiles: 2},
			{name: "single_file", firstCount: 101, wantCount: 100, truncated: true, wantFiles: 1},
			{name: "binary_before_text", binaryCount: 100, firstCount: 1, wantCount: 1},
			{name: "binary_with_exact_limit", binaryCount: 1, firstCount: 100, wantCount: 100},
			{name: "binary_with_truncation", binaryCount: 100, firstCount: 101, wantCount: 100, truncated: true, wantFiles: 1},
			{name: "binary_only", binaryCount: 101},
		} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				dir := t.TempDir()
				if mode != "plain_directory" {
					dir = setupTestRepo(t)
				}
				for path, count := range map[string]int{"a.go": tc.firstCount, "b.go": tc.secondCount} {
					if err := os.WriteFile(filepath.Join(dir, path), []byte(strings.Repeat("result_limit_needle\n", count)), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				for i := 0; i < tc.binaryCount; i++ {
					// Sort binary diagnostics before valid text matches.
					path := filepath.Join(dir, fmt.Sprintf("0_binary_%03d.bin", i))
					if err := os.WriteFile(path, []byte("\x00result_limit_needle\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}

				fr := &FileReader{RepoDir: dir, Mode: ModeWorkspace}
				if mode == "commit" {
					for _, args := range [][]string{{"add", "."}, {"commit", "-m", "add search fixtures"}} {
						cmd := exec.Command("git", args...)
						cmd.Dir = dir
						if out, err := cmd.CombinedOutput(); err != nil {
							t.Fatalf("git %v: %v\n%s", args, err, out)
						}
					}
					fr.Mode, fr.Ref = ModeCommit, getHeadCommit(t, dir)
					fr.Runner = gitcmd.New(1)
				}

				got, err := NewCodeSearch(fr).Execute(context.Background(), map[string]any{"search_text": "result_limit_needle"})
				if err != nil {
					t.Fatal(err)
				}
				if count := strings.Count(got, "|result_limit_needle\n"); count != tc.wantCount {
					t.Errorf("returned %d matches, want %d", count, tc.wantCount)
				}
				if truncated := strings.Contains(got, "Some files are partially shown or omitted entirely"); truncated != tc.truncated {
					t.Errorf("truncation notice = %v, want %v", truncated, tc.truncated)
				}
				if tc.truncated {
					if want := fmt.Sprintf("across %d matching files", tc.wantFiles); !strings.Contains(got, want) {
						t.Errorf("expected note to report %q, got:\n%s", want, got)
					}
				}
				if tc.name == "binary_only" {
					// Every hit is in a binary file. The tool must still answer
					// with its documented no-match string rather than an empty
					// result, which the tool-use loop reads as a failed call.
					if got != wantLiteralSearchMiss {
						t.Errorf("binary-only search = %q, want %q", got, wantLiteralSearchMiss)
					}
				}
				if tc.name == "across_files" {
					if !strings.Contains(got, "File: a.go\nMatch lines: 60\n") || !strings.Contains(got, "File: b.go\nMatch lines: 40\n") {
						t.Errorf("expected the first 100 matches in file order, got:\n%s", got)
					}
				}
			})
		}
	}
}

func TestGitGrep_StreamedOutput(t *testing.T) {
	dir := setupTestRepo(t)
	pad := strings.Repeat("x", 128<<10)
	writeTestFile(t, dir, "a.txt", pad+"needle"+pad+"\nneedle: next\n")
	writeTestFile(t, dir, "b.txt", strings.Repeat("needle\n", 98))
	writeTestFile(t, dir, "c.txt", strings.Repeat("y", len(pad))+"needle\nneedle\n")
	writeTestFile(t, dir, "d.txt", "needle\n")
	comparisonGit(t, dir, "add", ".")

	var want strings.Builder
	want.WriteString("Note: Showing the first 100 matches across 4 matching files. Some files are partially shown or omitted entirely. Narrow file_patterns to see the rest.\n")
	want.WriteString("File: a.txt\nMatch lines: 2\n1|" + pad[:253] + "needle" + pad[:253] + "\n")
	want.WriteString("Note: " + SearchExcerptHint + "\n2|needle: next\n\n")
	want.WriteString("File: b.txt\nMatch lines: 98\n")
	for i := 1; i <= 98; i++ {
		fmt.Fprintf(&want, "%d|needle\n", i)
	}
	want.WriteString("\n")

	runner := gitcmd.New(1)
	analysis, err := runner.ForAnalysis(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []*gitcmd.Runner{nil, runner, analysis} {
		search := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace, Runner: r})
		got, err := search.gitGrep(t.Context(), "needle", true, false, nil)
		if err != nil || got != want.String() {
			t.Fatalf("streamed search: got %q, %v, want %q", got, err, want.String())
		}
		got, err = search.gitGrep(t.Context(), "absent", true, false, nil)
		if err != nil || got != wantLiteralSearchMiss {
			t.Fatalf("streamed miss: got %q, %v", got, err)
		}
	}
}

func TestGrepResultsIncompleteRecords(t *testing.T) {
	var results grepResults
	for _, line := range []string{"a.go", "a.go:12", "a.go:12:3", "a.go:12:3:"} {
		results.add([]byte(line), "^", false, true)
		results.add([]byte("HEAD:"+line), "^", true, true)
	}
	if results.count != 0 || len(results.files) != 0 || len(results.order) != 0 {
		t.Fatalf("invalid records changed results: %+v", results)
	}
	// A zero-width match at column one is valid even on an empty line.
	results.add([]byte("a.go:12:1:"), "^", false, true)
	if matches := results.files["a.go"]; len(matches) != 1 || matches[0].content != "" {
		t.Fatalf("missing empty-line match: %+v", results)
	}
}

func TestGrepResultsPostLimitAccounting(t *testing.T) {
	var results grepResults
	for i := 1; i <= gitGrepMaxCount; i++ {
		line := fmt.Sprintf("HEAD:a:%d:1:needle", i)
		results.add([]byte(line), "needle", true, false)
	}
	if results.count != gitGrepMaxCount || len(results.files) != 1 || len(results.order) != 1 {
		t.Fatalf("exact limit state mismatch: count=%d files=%d order=%v", results.count, len(results.files), results.order)
	}

	results.add([]byte("HEAD:z:1:foo:1:1:needle"), "needle", true, false)
	if results.count <= gitGrepMaxCount || len(results.files) != 2 || !slices.Equal(results.order, []string{"a"}) {
		t.Fatalf("post-limit colon path not counted: count=%d files=%d order=%v", results.count, len(results.files), results.order)
	}

	// Duplicate post-limit hits and malformed records must not increase the file count.
	for _, line := range []string{"HEAD:z:1:foo:2:1:needle", "HEAD:bad:1:2", "HEAD:bad:x:1:needle"} {
		results.add([]byte(line), "needle", true, false)
	}
	if len(results.files) != 2 || !slices.Equal(results.order, []string{"a"}) {
		t.Fatalf("unexpected post-limit file count: files=%v order=%v", results.files, results.order)
	}
}

func TestGitGrep_CommitMode_PostLimitColonPath(t *testing.T) {
	createCommit := func(t *testing.T, dir, secondPath string) string {
		t.Helper()
		gitPipe := func(stdin string, args ...string) string {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = dir
			cmd.Stdin = strings.NewReader(stdin)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
			return strings.TrimSpace(string(out))
		}
		blobA := gitPipe(strings.Repeat("needle\n", gitGrepMaxCount), "hash-object", "-w", "--stdin")
		blobZ := gitPipe("needle\n", "hash-object", "-w", "--stdin")
		treeSpec := fmt.Sprintf("100644 blob %s\ta\n100644 blob %s\t%s\n", blobA, blobZ, secondPath)
		tree := gitPipe(treeSpec, "mktree")
		return gitPipe("fixture\n", "-c", "user.name=Test", "-c", "user.email=test@test.com", "commit-tree", tree)
	}

	var outputs [2]string
	for i, secondPath := range []string{"z:1:foo", "z"} {
		t.Run(secondPath, func(t *testing.T) {
			dir := setupTestRepo(t)
			commit := createCommit(t, dir, secondPath)
			search := NewCodeSearch(&FileReader{RepoDir: dir, Ref: commit, Mode: ModeCommit, Runner: gitcmd.New(1)})
			got, err := search.gitGrep(t.Context(), "needle", true, false, nil)
			if err != nil {
				t.Fatal(err)
			}
			const wantPrefix = "Note: Showing the first 100 matches across 2 matching files."
			if !strings.HasPrefix(got, wantPrefix) {
				t.Fatalf("missing truncation notice:\n%s", got)
			}
			if !strings.Contains(got, "File: a\nMatch lines: 100\n") || strings.Contains(got, "File: z") {
				t.Fatalf("unexpected file sections:\n%s", got)
			}
			if count := strings.Count(got, "|needle\n"); count != gitGrepMaxCount {
				t.Fatalf("rendered %d matches, want %d", count, gitGrepMaxCount)
			}
			outputs[i] = got
		})
	}
	if outputs[0] != outputs[1] {
		t.Fatalf("colon path output diverged from control:\n--- colon ---\n%s\n--- control ---\n%s", outputs[0], outputs[1])
	}
}

func BenchmarkGitGrep(b *testing.B) {
	for _, files := range []int{10, 100, 300} {
		dir := b.TempDir()
		data := []byte(strings.Repeat("needle"+strings.Repeat("x", 505)+"\n", 101))
		for i := range files {
			if i == files-1 {
				copy(data[len("needle"):], "sparse")
			}
			path := filepath.Join(dir, fmt.Sprintf("file%03d.txt", i))
			if err := os.WriteFile(path, data, 0o600); err != nil {
				b.Fatal(err)
			}
		}
		runner := gitcmd.New(1)
		for _, args := range [][]string{{"init", "-q"}, {"add", "."}} {
			if out, err := runner.Run(b.Context(), dir, args...); err != nil {
				b.Fatalf("git %v: %v: %s", args, err, out)
			}
		}
		search := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace, Runner: runner})
		for _, tc := range []struct {
			name, query, want string
		}{
			{"broad", "needle", fmt.Sprintf("across %d matching files", files)},
			{"sparse", "sparse", "Match lines: 1\n"},
		} {
			b.Run(fmt.Sprintf("%s/%d", tc.name, files), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					got, err := search.gitGrep(b.Context(), tc.query, true, false, nil)
					if err != nil || !strings.Contains(got, tc.want) {
						b.Fatalf("expected %q, got %q, %v", tc.want, got, err)
					}
				}
			})
		}
	}
}

func TestGitGrep_CommitMode_Found(t *testing.T) {
	dir := setupTestRepo(t)
	commit := getHeadCommit(t, dir)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: commit, Mode: ModeCommit})
	result, err := p.gitGrep(context.Background(), "Hello", false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "hello.go") {
		t.Errorf("expected hello.go in result, got: %s", result)
	}
	if !strings.Contains(result, "Match lines: 1") {
		t.Errorf("expected 1 match line, got: %s", result)
	}
}

func TestGitGrep_CommitMode_NoMatch(t *testing.T) {
	dir := setupTestRepo(t)
	commit := getHeadCommit(t, dir)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: commit, Mode: ModeCommit})
	result, err := p.gitGrep(context.Background(), "nonexistentXYZ", false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result != wantLiteralSearchMiss {
		t.Errorf("got %q, want %q", result, wantLiteralSearchMiss)
	}
}

func TestGitGrep_CommitMode_WithPathspec(t *testing.T) {
	dir := setupTestRepo(t)
	commit := getHeadCommit(t, dir)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: commit, Mode: ModeCommit})

	result, err := p.gitGrep(context.Background(), "Util", false, false, []string{"pkg/"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "util.go") {
		t.Errorf("expected util.go in result, got: %s", result)
	}

	result2, err2 := p.gitGrep(context.Background(), "Hello", false, false, []string{"pkg/"})
	if err2 != nil {
		t.Fatal(err2)
	}
	if result2 != wantLiteralSearchMiss {
		t.Errorf("excluded match: got %q, want %q", result2, wantLiteralSearchMiss)
	}
}

func TestGitGrep_OptionLikeRefDoesNotLaunchPager(t *testing.T) {
	dir := setupTestRepo(t)
	proofPath := filepath.Join(dir, "PROOF")
	pagerPath := filepath.Join(dir, "pwn.sh")
	if err := os.WriteFile(pagerPath, []byte("#!/bin/sh\nprintf pwned > PROOF\n"), 0755); err != nil {
		t.Fatal(err)
	}

	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: "-O./pwn.sh", Mode: ModeCommit})
	result, err := p.gitGrep(context.Background(), "Hello", false, false, []string{"hello.go"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(result, "Error:") {
		t.Fatalf("expected git error for invalid ref, got: %s", result)
	}
	if _, err := os.Stat(proofPath); err == nil {
		t.Fatal("option-like ref launched pager and created proof file")
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestGitGrep_CommitMode_WithBadPathspec(t *testing.T) {
	dir := setupTestRepo(t)
	commit := getHeadCommit(t, dir)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: commit, Mode: ModeCommit})

	result, err := p.gitGrep(context.Background(), "Hello", false, false, []string{"nonexistent/"})
	if err != nil {
		t.Fatal(err)
	}
	if result != wantLiteralSearchMiss {
		t.Errorf("bad pathspec: got %q, want %q", result, wantLiteralSearchMiss)
	}
}

func TestGitGrep_LiteralWithRegexMetaChars(t *testing.T) {
	dir := setupTestRepo(t)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: "", Mode: ModeWorkspace})
	result, err := p.gitGrep(context.Background(), "Hello()", false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "hello.go") {
		t.Errorf("expected hello.go in result for literal 'Hello()' search, got: %s", result)
	}
}

func TestGitGrep_CommitMode_LiteralWithRegexMetaChars(t *testing.T) {
	dir := setupTestRepo(t)
	commit := getHeadCommit(t, dir)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: commit, Mode: ModeCommit})
	result, err := p.gitGrep(context.Background(), "Hello()", false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "hello.go") {
		t.Errorf("expected hello.go in result for literal 'Hello()' search at commit, got: %s", result)
	}
}

func TestGitGrep_InvalidRef_ReturnsError(t *testing.T) {
	dir := setupTestRepo(t)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: "nonexistent_ref_abc123", Mode: ModeCommit})
	result, err := p.gitGrep(context.Background(), "Hello", false, true, nil)
	if err == nil {
		t.Fatal("expected invalid ref to return an error")
	}
	if result != "" {
		t.Errorf("expected empty result for invalid ref, got: %s", result)
	}
	if !strings.Contains(err.Error(), "git grep failed") {
		t.Errorf("expected git grep failure, got: %v", err)
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 128 || !strings.Contains(err.Error(), p.FileReader.Ref) {
		t.Errorf("expected git exit 128 and the bad revision in stderr, got %v", err)
	}
	if strings.Contains(err.Error(), "use_perl_regexp") {
		t.Errorf("invalid ref got regex advice: %v", err)
	}
}

func TestGitGrep_RejectsPartialOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Git shim requires a POSIX shell")
	}
	// A successful retry would hide the failure of the original search.
	const script = `#!/bin/sh
for arg do
    if [ "$arg" = --no-index ]; then
        echo 'retry.txt:1:1:needle'
        exit 0
    fi
done
echo 'partial.txt:1:1:needle'
printf '%s' "$GREP_TEST_STDERR" >&2
exit "$GREP_TEST_EXIT"
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, tc := range []struct {
		name       string
		code       int
		diagnostic string
	}{
		{"miss_with_output", 1, ""},
		{"miss_with_diagnostic", 1, "incomplete search"},
		{"index_error", 128, "fatal: cannot read .git/index"},
		{"usage_error", 129, "error: invalid option"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GREP_TEST_STDERR", tc.diagnostic)
			t.Setenv("GREP_TEST_EXIT", fmt.Sprint(tc.code))
			for _, runner := range []*gitcmd.Runner{nil, gitcmd.New(1)} {
				search := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace, Runner: runner})
				got, err := search.gitGrep(t.Context(), "needle", true, false, nil)
				var exit *exec.ExitError
				if got != "" || !errors.As(err, &exit) || exit.ExitCode() != tc.code {
					t.Fatalf("expected exit %d without matches, got %q, %v", tc.code, got, err)
				}
				if !strings.Contains(err.Error(), tc.diagnostic) || strings.Contains(err.Error(), "partial.txt") {
					t.Fatalf("expected only the Git diagnostic %q, got %v", tc.diagnostic, err)
				}
			}
		})
	}
}

func TestGitGrep_PerlRegexp_InvalidPattern_ReturnsError(t *testing.T) {
	provider := NewCodeSearch(&FileReader{RepoDir: setupTestRepo(t), Mode: ModeWorkspace})
	for _, pattern := range []string{"(unclosed", "a[", "*a", `\x{zz}`} {
		t.Run(pattern, func(t *testing.T) {
			result, err := provider.gitGrep(t.Context(), pattern, false, true, nil)
			if result != "" || err == nil || !strings.Contains(err.Error(), "use_perl_regexp=false") {
				t.Errorf("invalid pattern: result=%q err=%v; want failure with retry guidance", result, err)
			}
		})
	}
}

func TestIsPerlRegexpCompileError(t *testing.T) {
	for _, test := range []struct {
		stderr string
		want   bool
	}{
		{"trace: built-in: git grep -P\nfatal: -e option, 'FS(': missing closing parenthesis", true},
		{"fatal\u00A0: -e option, 'FS(': missing closing parenthesis", true},
		{"\u81F4\u547D\u9519\u8BEF\uFF1A-e option, 'FS(': missing closing parenthesis", true},
		{"fatal: pcre2_compile failed at offset 3: missing closing parenthesis", true},
		{"fatal: unable to resolve revision: pcre2_compile failed", false},
		{"fatal: invalid pathspec: -e option", false},
	} {
		if got := isPerlRegexpCompileError(test.stderr); got != test.want {
			t.Errorf("isPerlRegexpCompileError(%q) = %v, want %v", test.stderr, got, test.want)
		}
	}
}

func TestGitGrep_PerlRegexp_InvalidPatternAndRetry(t *testing.T) {
	dir := setupTestRepo(t)
	const fixture = "mvp_setImage(withURL: url, imageSize: size)\nFS(_ value)\nfunc FS()\n"
	if err := os.WriteFile(filepath.Join(dir, "calls.txt"), []byte(fixture), 0644); err != nil {
		t.Fatal(err)
	}
	provider := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})
	for _, test := range []struct {
		invalid, corrected, want string
	}{
		{`mvp_setImage(withURL:.*imageSize:`, `mvp_setImage\(withURL:.*imageSize:`, "1|mvp_setImage(withURL: url, imageSize: size)"},
		{`define FS|FS(_|FS = |func FS`, `define FS|FS\(_|FS = |func FS`, "2|FS(_ value)\n3|func FS()"},
	} {
		t.Run(test.invalid, func(t *testing.T) {
			result, err := provider.gitGrep(t.Context(), test.invalid, false, true, nil)
			var exitErr *exec.ExitError
			if result != "" || !errors.As(err, &exitErr) || exitErr.ExitCode() != 128 {
				t.Fatalf("invalid pattern: result=%q err=%v; want git exit 128", result, err)
			}
			for _, want := range []string{test.invalid, `\(`, "use_perl_regexp=false"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
			result, err = provider.gitGrep(t.Context(), test.corrected, false, true, nil)
			if err != nil || !strings.Contains(result, test.want) {
				t.Errorf("corrected pattern: result=%q err=%v; want %q", result, err, test.want)
			}
		})
	}
	result, err := provider.Execute(t.Context(), map[string]any{"search_text": "FS(_"})
	if err != nil || !strings.Contains(result, "2|FS(_ value)") {
		t.Errorf("default literal search: result=%q err=%v", result, err)
	}
}

func TestTrimGitUsage(t *testing.T) {
	tests := []struct {
		name   string
		stderr string
		want   string
	}{
		{
			name:   "English",
			stderr: "error: unknown option `max-count'\nusage: git grep [<options>]\n\n    --cached",
			want:   "error: unknown option `max-count'",
		},
		{
			name:   "Chinese",
			stderr: "\u9519\u8bef\uff1a\u672a\u77e5\u9009\u9879 `max-count'\n\u7528\u6cd5\uff1agit grep [<\u9009\u9879>]\n\n    --cached",
			want:   "\u9519\u8bef\uff1a\u672a\u77e5\u9009\u9879 `max-count'",
		},
		{
			name:   "French",
			stderr: "erreur : option inconnue `max-count'\nutilisation : git grep [<options>]\n\n    --cached",
			want:   "erreur : option inconnue `max-count'",
		},
		{
			name:   "Japanese",
			stderr: "\u30a8\u30e9\u30fc: \u4e0d\u660e\u306a\u30aa\u30d7\u30b7\u30e7\u30f3 `max-count'\n\u4f7f\u7528\u6cd5: git grep [<\u30aa\u30d7\u30b7\u30e7\u30f3>]\n\n    --cached",
			want:   "\u30a8\u30e9\u30fc: \u4e0d\u660e\u306a\u30aa\u30d7\u30b7\u30e7\u30f3 `max-count'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := trimGitUsage(tt.stderr, 129); got != tt.want {
				t.Errorf("trimGitUsage() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTrimGitUsage_PreservesDiagnosticWithoutUsage(t *testing.T) {
	stderr := "fatal: ambiguous argument 'missing': unknown revision\nhint: verify the revision name"
	got := trimGitUsage(stderr, 128)
	if got != stderr {
		t.Errorf("trimGitUsage() = %q, want %q", got, stderr)
	}
}

func TestTrimGitUsage_WhitespaceOnly(t *testing.T) {
	if got := trimGitUsage(" \n\t", 129); got != "" {
		t.Errorf("trimGitUsage() = %q, want empty string", got)
	}
}

func assertContains(t *testing.T, args []string, val string) {
	t.Helper()
	if !slices.Contains(args, val) {
		t.Errorf("expected args to contain %q, got %v", val, args)
	}
}

func assertNotContains(t *testing.T, args []string, val string) {
	t.Helper()
	if slices.Contains(args, val) {
		t.Errorf("expected args NOT to contain %q, got %v", val, args)
	}
}

func assertContainsInOrder(t *testing.T, args []string, vals ...string) {
	t.Helper()
	idx := 0
	for _, a := range args {
		if idx < len(vals) && a == vals[idx] {
			idx++
		}
	}
	if idx != len(vals) {
		t.Errorf("expected args to contain %v in order, got %v (matched up to index %d)", vals, args, idx)
	}
}

func TestGitGrep_WorkspaceMode_UntrackedFile(t *testing.T) {
	dir := setupTestRepo(t)
	untrackedDir := filepath.Join(dir, "newpkg")
	if err := os.MkdirAll(untrackedDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(untrackedDir, "untracked.go"), []byte("package newpkg\n\nfunc UntrackedFunc() {}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: "", Mode: ModeWorkspace})
	result, err := p.gitGrep(context.Background(), "UntrackedFunc", false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "untracked.go") {
		t.Errorf("expected untracked.go in result, got: %s", result)
	}
}

// TestGitGrep_NonGitDirectoryFallback verifies code_search works in a plain
// (non-git) directory by retrying git grep in --no-index mode instead of
// failing with git's exit 128, while still honoring .gitignore.
func TestGitGrep_NonGitDirectoryFallback(t *testing.T) {
	dir := t.TempDir() // plain dir, no `git init`

	write := func(rel, content string) {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("server.go", "package main\n\nfunc Handler() {}\n")
	write("internal/svc.go", "package internal\n\nfunc Handler() {}\n")
	write(".gitignore", "node_modules/\n")
	write("node_modules/lib.js", "function Handler() {}\n") // excluded by .gitignore

	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: "", Mode: ModeWorkspace})

	out, err := p.gitGrep(context.Background(), "Handler", false, false, nil)
	if err != nil {
		t.Fatalf("gitGrep should not error in a non-git dir, got: %v", err)
	}
	if !strings.Contains(out, "server.go") || !strings.Contains(out, "internal/svc.go") {
		t.Errorf("expected matches in tracked-like files, got:\n%s", out)
	}
	if strings.Contains(out, "node_modules") {
		t.Errorf("node_modules should be excluded via --exclude-standard, got:\n%s", out)
	}
}

// TestGitGrep_NonGitDirectoryNoMatch verifies the no-match path in a non-git
// dir returns the sentinel rather than an error.
func TestGitGrep_NonGitDirectoryNoMatch(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: "", Mode: ModeWorkspace})

	out, err := p.gitGrep(context.Background(), "nonexistentXYZ", false, false, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != wantLiteralSearchMiss {
		t.Errorf("got %q, want %q", out, wantLiteralSearchMiss)
	}
}

func TestCodeSearchProvider_Tool(t *testing.T) {
	p := NewCodeSearch(&FileReader{RepoDir: "/tmp"})
	if p.Tool() != CodeSearch {
		t.Errorf("Tool() = %v, want CodeSearch", p.Tool())
	}
}

func TestCodeSearchProvider_Execute_BlankSearchText(t *testing.T) {
	search := NewCodeSearch(nil)
	for _, query := range []string{"  ", strings.Repeat(" ", 257)} {
		got, err := search.Execute(t.Context(), map[string]any{"search_text": query})
		if err != nil || got != "Error: search_text is blank" {
			t.Errorf("%d bytes of whitespace: got %q, %v; want blank error", len(query), got, err)
		}
	}
}

func TestCodeSearchProvider_Execute_Found(t *testing.T) {
	dir := setupTestRepo(t)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})

	got, err := p.Execute(context.Background(), map[string]any{
		"search_text": "Hello",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "hello.go") {
		t.Errorf("expected hello.go in result, got: %s", got)
	}
}

func TestCodeSearchProvider_Execute_PropagatesGitFailure(t *testing.T) {
	dir := setupTestRepo(t)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: "nonexistent_ref_abc123", Mode: ModeCommit})

	got, err := p.Execute(context.Background(), map[string]any{
		"search_text": "Hello",
	})
	if err == nil {
		t.Fatal("expected git grep failure to propagate from Execute")
	}
	if got != "" {
		t.Errorf("expected empty result on git grep failure, got: %s", got)
	}
	if !strings.Contains(err.Error(), "git grep failed") {
		t.Errorf("expected git grep failure, got: %v", err)
	}
}

func TestCodeSearchProvider_Execute_WithFilePatterns(t *testing.T) {
	dir := setupTestRepo(t)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})

	tests := []struct {
		name    string
		pattern string
	}{
		{name: "forward slash", pattern: "pkg/"},
		{name: "backslash", pattern: "pkg\\"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := p.Execute(context.Background(), map[string]any{
				"search_text":   "Util",
				"file_patterns": []any{test.pattern},
			})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, "util.go") {
				t.Errorf("expected util.go for pattern %q, got: %s", test.pattern, got)
			}
		})
	}
}

func TestCodeSearchProvider_Execute_StringFilePatterns(t *testing.T) {
	dir := setupTestRepo(t)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})

	search := func(patterns any) string {
		t.Helper()
		got, err := p.Execute(context.Background(), map[string]any{
			"search_text":   "package",
			"file_patterns": patterns,
		})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got, "util.go") || strings.Contains(got, "hello.go") {
			t.Errorf("expected only pkg/util.go for file_patterns %v, got: %s", patterns, got)
		}
		return got
	}

	// Compare both forms in one test so each subtest is independently
	// runnable (-run 'TestCodeSearchProvider_Execute_StringFilePatterns').
	arrayResult := search([]any{"pkg/"})
	stringResult := search("pkg/")
	if stringResult != arrayResult {
		t.Errorf("string file_patterns result differs from array form:\ngot:  %s\nwant: %s", stringResult, arrayResult)
	}
}

func TestCodeSearchProvider_Execute_RejectsIllegalFilePatterns(t *testing.T) {
	dir := setupTestRepo(t)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})
	want := "Error: " + FilePatternsTypeError
	for _, test := range []struct {
		name     string
		patterns any
	}{
		{name: "number", patterns: float64(1)},
		{name: "object", patterns: map[string]any{"pkg": true}},
		{name: "bool", patterns: true},
		{name: "array with number", patterns: []any{"pkg/", float64(1)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := p.Execute(context.Background(), map[string]any{
				"search_text":   "package",
				"file_patterns": test.patterns,
			})
			if err != nil {
				t.Fatalf("illegal file_patterns should be returned as an Error observation, got %v", err)
			}
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
			if strings.Contains(got, "hello.go") || strings.Contains(got, "util.go") {
				t.Errorf("illegal file_patterns searched the whole repo, got: %s", got)
			}
		})
	}
}

func TestCodeSearchProvider_Execute_RejectsTraversalPattern(t *testing.T) {
	dir := setupTestRepo(t)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})
	tests := []struct {
		name    string
		pattern string
		want    string
	}{
		{name: "leading parent", pattern: "../pkg", want: "Error: file_patterns must not contain .."},
		{name: "middle parent", pattern: "pkg/../internal", want: "Error: file_patterns must not contain .."},
		{name: "trailing parent", pattern: "pkg/..", want: "Error: file_patterns must not contain .."},
		{name: "leading parent backslash", pattern: `..\pkg`, want: "Error: file_patterns must not contain .."},
		{name: "middle parent backslash", pattern: `pkg\..\internal`, want: "Error: file_patterns must not contain .."},
		{name: "trailing parent backslash", pattern: `pkg\..`, want: "Error: file_patterns must not contain .."},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := p.Execute(context.Background(), map[string]any{
				"search_text":   "Hello",
				"file_patterns": []any{test.pattern},
			})
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Errorf("Execute() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestCodeSearchProvider_Execute_AllowsDoubleDotInFilename(t *testing.T) {
	dir := setupTestRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "foo..bar.go"), []byte("package main\n\nfunc DoubleDotName() {}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	p := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})
	got, err := p.Execute(context.Background(), map[string]any{
		"search_text":   "DoubleDotName",
		"file_patterns": []any{"foo..bar.go"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "foo..bar.go") {
		t.Errorf("expected foo..bar.go in result, got: %s", got)
	}
}

func TestCodeSearchProvider_Execute_CaseSensitive(t *testing.T) {
	dir := setupTestRepo(t)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})

	got, err := p.Execute(context.Background(), map[string]any{
		"search_text":    "hello",
		"case_sensitive": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "Hello") {
		t.Errorf("case-sensitive search for 'hello' should not match 'Hello', got: %s", got)
	}
}

func TestCodeSearchProvider_Execute_PerlRegexp(t *testing.T) {
	dir := setupTestRepo(t)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})

	got, err := p.Execute(context.Background(), map[string]any{
		"search_text":     "Hell\\w+",
		"use_perl_regexp": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "hello.go") {
		t.Errorf("expected hello.go in perl regexp result, got: %s", got)
	}
}

func TestGitGrep_WithRunner(t *testing.T) {
	dir := setupTestRepo(t)
	runner := gitcmd.New(4)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace, Runner: runner})

	result, err := p.gitGrep(context.Background(), "Hello", false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "hello.go") {
		t.Errorf("expected hello.go in result via Runner, got: %s", result)
	}
}

func TestGitGrep_WithRunner_NoMatch(t *testing.T) {
	dir := setupTestRepo(t)
	runner := gitcmd.New(4)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace, Runner: runner})

	result, err := p.gitGrep(context.Background(), "nonexistentXYZ", false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result != wantLiteralSearchMiss {
		t.Errorf("got %q, want %q", result, wantLiteralSearchMiss)
	}
}

func TestGitGrep_WithRunner_CommitMode(t *testing.T) {
	dir := setupTestRepo(t)
	commit := getHeadCommit(t, dir)
	runner := gitcmd.New(4)
	p := NewCodeSearch(&FileReader{RepoDir: dir, Ref: commit, Mode: ModeCommit, Runner: runner})

	result, err := p.gitGrep(context.Background(), "Hello", false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "hello.go") {
		t.Errorf("expected hello.go in result via Runner commit mode, got: %s", result)
	}
}

func TestGitGrep_Timeout(t *testing.T) {
	dir := setupTestRepo(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	expired, stop := context.WithTimeout(t.Context(), -time.Second)
	defer stop()
	for _, runner := range []*gitcmd.Runner{nil, gitcmd.New(1)} {
		p := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace, Runner: runner})
		if got, err := p.gitGrep(ctx, "Hello", false, false, nil); got != "" || !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled search: got %q, %v", got, err)
		}
		got, err := p.gitGrep(expired, "Hello", false, false, nil)
		if got != "" || !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "git grep timed out") {
			t.Fatalf("expired search: got %q, %v", got, err)
		}
	}
}

// nonASCIIPath is committed by setupNonASCIIPathRepo. Git prints it as a
// quoted octal escape unless core.quotepath is disabled.
const nonASCIIPath = "src/café/文件.go" // allow-non-english: fixture exercises non-ASCII paths

// setupNonASCIIPathRepo commits nonASCIIPath with core.quotepath forced on, so
// tests do not depend on the user's global Git config, and returns the
// repository and its HEAD commit.
func setupNonASCIIPathRepo(t *testing.T) (string, string) {
	t.Helper()
	dir := setupTestRepo(t)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("config", "core.quotepath", "true")
	full := filepath.Join(dir, filepath.FromSlash(nonASCIIPath))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("package cafe\n\nfunc Needle() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "--", nonASCIIPath)
	git("commit", "-q", "-m", "add non-ASCII path")
	return dir, getHeadCommit(t, dir)
}

func TestGitGrep_NonASCIIPath(t *testing.T) {
	dir, commit := setupNonASCIIPathRepo(t)
	for _, tc := range []struct {
		name string
		mode ReviewMode
		ref  string
	}{
		{name: "workspace", mode: ModeWorkspace},
		{name: "commit", mode: ModeCommit, ref: commit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := NewCodeSearch(&FileReader{RepoDir: dir, Mode: tc.mode, Ref: tc.ref})
			result, err := p.gitGrep(context.Background(), "Needle", true, false, nil)
			if err != nil {
				t.Fatal(err)
			}
			if want := "File: " + nonASCIIPath + "\n"; !strings.Contains(result, want) {
				t.Errorf("expected %q in result, got: %s", want, result)
			}
		})
	}
}

func TestBuildGrepArgs_NoIndex(t *testing.T) {
	p := NewCodeSearch(&FileReader{RepoDir: "/tmp", Ref: ""})
	args := p.buildGrepArgs("foo", false, false, true, nil)

	assertContains(t, args, "--no-index")
	assertContains(t, args, "--exclude-standard")
	assertNotContains(t, args, "--untracked")
}

func TestCodeSearchLongLineWindows(t *testing.T) {
	dir := setupTestRepo(t)
	pad := strings.Repeat("x", 1000)
	line := pad + "NEEDLE() nearby needle()" + pad + "needle()" + pad
	writeTestFile(t, dir, "sample.txt", "short needle()\n"+line+"\n")
	reader := &FileReader{RepoDir: dir, Mode: ModeWorkspace}
	search := NewCodeSearch(reader)
	result, err := search.Execute(t.Context(), map[string]any{"search_text": "needle()"})
	if err != nil {
		t.Fatal(err)
	}
	window := strings.Repeat("x", 252)
	want := "1|short needle()\n2|" + window + "NEEDLE() nearby needle()" + window[len(" nearby needle()"):] + "\n"
	if !strings.Contains(result, want) || !strings.Contains(result, SearchExcerptHint) {
		t.Fatalf("unexpected search output: %s", result)
	}
}

func TestRegexSearchLineWindows(t *testing.T) {
	dir := setupTestRepo(t)
	writeTestFile(t, dir, "bundle.js", "")
	comparisonGit(t, dir, "add", "bundle.js")
	search := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})
	pad := strings.Repeat("x", 4096)
	short := "1:baseUrl:" + pad[:502]
	const pattern = `base(Url|Path)`
	const runeText = "\u754c"
	multibyte := strings.Repeat(runeText, 100)
	for _, tc := range []struct{ name, pattern, line, want string }{
		{"exactly_512", pattern, short, short},
		{"first_of_two", pattern, pad + "baseUrl" + pad + "basePath", pad[:256] + "baseUrl" + pad[:249]},
		{"line_start", pattern, "basePath" + pad[:505], "basePath" + pad[:248]},
		{"wide_match", `x{600}`, "prefix:" + pad, "prefix:" + pad[:256]},
		{"utf8_edges", pattern, multibyte + "basePath" + multibyte, strings.Repeat(runeText, 85) + "basePath" + strings.Repeat(runeText, 82)},
		{"zero_width_at_end", `$`, pad, pad[:256]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeTestFile(t, dir, "bundle.js", "\n"+tc.line+"\n")
			result, err := search.Execute(t.Context(), map[string]any{"search_text": tc.pattern, "use_perl_regexp": true, "file_patterns": []any{"bundle.js"}})
			want := "2|" + tc.want + "\n"
			if err != nil || !strings.Contains(result, "\n"+want) || strings.Contains(result, SearchExcerptHint) != (len(tc.line) > 512) {
				t.Fatalf("search for %q: got %q, %v; want row %q", tc.pattern, result, err, want)
			}
		})
	}
}

func TestLiteralRowBudget(t *testing.T) {
	const query = "token"
	pad := strings.Repeat("x", 600)
	for _, row := range []struct{ source, want string }{
		{query + pad[:506], query + pad[:506]},
		{pad[:507] + query, pad[:507] + query},
		{query + pad[:507], query + pad[:507]},
		{query + pad[:508], query + pad[:254]},
		{pad[:508] + query, pad[:253] + query},
		{pad[:254] + query + pad[:254], pad[:253] + query + pad[:254]},
		{strings.Repeat(query+pad, 1000), query + pad[:254]},
		{pad + "\u00e9" + pad[:252] + "TOKEN", pad[:252] + "TOKEN"},
	} {
		dir := t.TempDir()
		writeTestFile(t, dir, "sample.txt", row.source+"\n")
		search := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})
		result, err := search.Execute(t.Context(), map[string]any{"search_text": query})
		if err != nil || !strings.Contains(result, "\n1|"+row.want+"\n") || strings.Contains(result, SearchExcerptHint) != (len(row.source) > 512) {
			t.Fatalf("search in %d bytes: got %q, %v; want %q", len(row.source), result, err, row.want)
		}
	}
}

func TestLiteralExcerptHintAppearsOnce(t *testing.T) {
	dir := t.TempDir()
	long := "hit" + strings.Repeat("x", 510)
	writeTestFile(t, dir, "many.txt", "hit\n"+long+"\n"+long+"\n")
	search := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})
	result, err := search.Execute(t.Context(), map[string]any{"search_text": "hit"})
	snippet := long[:258]
	want := "File: many.txt\nMatch lines: 3\n1|hit\n2|" + snippet + "\nNote: " + SearchExcerptHint + "\n3|" + snippet + "\n\n"
	if err != nil || result != want {
		t.Fatalf("unexpected excerpt notice: %q, %v", result, err)
	}
}

func TestLiteralSearchRejectsLineFeedsBeforeGit(t *testing.T) {
	for _, query := range []string{"a\naK", "a\r\nb", "\na", "a\n"} {
		result, err := NewCodeSearch(nil).Execute(t.Context(), map[string]any{"search_text": query})
		if err != nil || result != "Error: literal search_text must be a single line; search for each line separately." {
			t.Fatalf("literal %q: got %q, %v", query, result, err)
		}
	}
	for _, query := range []string{`a\naK`, "hit\r"} {
		if message := ValidateSearchText(query, false); message != "" {
			t.Errorf("single-line literal %q rejected: %s", query, message)
		}
	}
	if message := ValidateSearchText("a\naK", true); message != "" {
		t.Errorf("literal validation applied to PCRE: %s", message)
	}
}

func TestLiteralByteLimits(t *testing.T) {
	dir := t.TempDir()
	query := strings.Repeat("\u754c", 85) + "z"
	tooLong := query + "x"
	pad := strings.Repeat("a", 1<<20)
	writeTestFile(t, dir, "bytes.txt", pad+query+pad+"\n"+tooLong+pad[:512]+"\n")
	search := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})
	result, err := search.Execute(t.Context(), map[string]any{"search_text": query})
	if err != nil || !strings.Contains(result, "1|"+pad[:128]+query+pad[:128]+"\n") {
		t.Fatalf("256-byte literal should produce a 512-byte excerpt: %q, %v", result, err)
	}
	result, err = NewCodeSearch(nil).Execute(t.Context(), map[string]any{"search_text": tooLong})
	if err != nil || !strings.Contains(result, "exceeds 256 bytes; shorten the query") {
		t.Fatalf("257-byte literal should fail before accessing Git: %q, %v", result, err)
	}
	result, err = search.Execute(t.Context(), map[string]any{"search_text": tooLong, "use_perl_regexp": true})
	if err != nil && strings.Contains(err.Error(), "Perl-compatible regular expressions") {
		t.Skipf("Git has no PCRE support: %v", err)
	}
	if err != nil || !strings.Contains(result, "2|"+query+"\n") {
		t.Fatalf("257-byte regex should still match and return an excerpt: %q, %v", result, err)
	}
}

func TestLiteralRuneBoundaries(t *testing.T) {
	pad := strings.Repeat("\u754c", 100)
	for _, tc := range []struct{ query, hit string }{
		{"k", "\u212a"},
		{"\u212a", "k"},
		{strings.Repeat("k", 120), strings.Repeat("\u212a", 120)},
		{"\u754c", "\u754c"},
	} {
		line := pad + "x" + tc.hit + "y" + pad
		got := searchSnippet([]byte(line), tc.query, len(pad)+1, false)
		if len(got) > 512 || len(got) < 508 || !utf8.ValidString(got) || !strings.Contains(got, tc.hit) || !strings.Contains(line, got) {
			t.Errorf("invalid window for %q: %q", tc.query, got)
		}
	}
	wideHit := strings.Repeat("\u212a", 256)
	got := searchSnippet([]byte(pad+wideHit+pad), strings.Repeat("k", 256), len(pad), false)
	if got != wideHit[:510] {
		t.Fatalf("a folded match larger than 512 bytes must stop at a rune boundary: %q", got)
	}
	if got := searchSnippet([]byte("hit"+strings.Repeat("\x80", 600)), "hit", 0, false); got != "hit" {
		t.Fatalf("invalid trailing bytes removed part of the match: %q", got)
	}
	query := strings.Repeat("k", 100)
	hit := strings.Repeat("\u212a", 100)
	context := strings.Repeat("x", 128)
	for _, line := range []string{hit + context, context + hit} {
		if got := searchSnippet([]byte(line), query, strings.Index(line, hit), false); got != line {
			t.Errorf("unnecessarily shortened edge match to %d of %d bytes", len(got), len(line))
		}
	}
}

func TestCodeSearchExcerptOnOldSide(t *testing.T) {
	dir := setupTestRepo(t)
	line := strings.Repeat("a", 3000) + "OldToken"
	writeTestFile(t, dir, "sample.txt", line)
	comparisonGit(t, dir, "add", "sample.txt")
	comparisonGit(t, dir, "commit", "-m", "old fixture")
	old := FileReader{RepoDir: dir, Mode: ModeCommit, Ref: getHeadCommit(t, dir)}
	writeTestFile(t, dir, "sample.txt", "new version")
	comparisonGit(t, dir, "commit", "-am", "new fixture")
	current := FileReader{RepoDir: dir, Mode: ModeCommit, Ref: getHeadCommit(t, dir)}
	access, err := NewComparisonCodeAccess(current, old)
	if err != nil {
		t.Fatal(err)
	}
	search := CodeSearchProvider{FileReader: &current, Access: access}
	result, err := search.Execute(t.Context(), map[string]any{"search_text": "oldtoken", "side": "old"})
	if err != nil || !strings.Contains(result, "1|"+strings.Repeat("a", 252)+"OldToken\n") || !strings.HasPrefix(result, "SIDE: old\n") {
		t.Fatalf("wrong old-side search: %q, %v", result, err)
	}
	result, err = search.Execute(t.Context(), map[string]any{"search_text": "OldT.ke.", "side": "old", "use_perl_regexp": true})
	if err != nil || !strings.HasPrefix(result, "SIDE: old\n") || !strings.Contains(result, "1|"+strings.Repeat("a", 256)+"OldToken\n") || !strings.Contains(result, SearchExcerptHint) {
		t.Fatalf("wrong old-side regex excerpt: %q, %v", result, err)
	}
}

func TestCodeSearchExcerptsWithCRLFAndGitColumns(t *testing.T) {
	dir := setupTestRepo(t)
	comparisonGit(t, dir, "config", "grep.column", "true")
	pad := strings.Repeat("x", 1000)
	writeTestFile(t, dir, "long.txt", pad+"needle\r\nhit\r"+pad+"hit\r\n")
	search := NewCodeSearch(&FileReader{RepoDir: dir, Mode: ModeWorkspace})
	for _, tc := range []struct{ query, want string }{
		{"needle", "1|" + pad[:253] + "needle\r\n"},
		{"needle\r", "1|" + pad[:252] + "needle\r\n"},
		{"hit\r", "2|hit\r" + pad[:254] + "\n"},
	} {
		result, err := search.Execute(t.Context(), map[string]any{"search_text": tc.query})
		if err != nil || !strings.Contains(result, tc.want) {
			t.Fatalf("search for %q: got %q, %v, want row %q", tc.query, result, err, tc.want)
		}
	}
}
