// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/model"
)

// runGitTest runs a git command in dir and fails the test on error.
func runGitTest(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

// writeGarbageExternalDiff writes a shell script that emits non-diff output and
// returns its path. When git invokes it via GIT_EXTERNAL_DIFF / diff.external it
// replaces the normal unified-diff machinery, so the output can no longer be
// parsed into model.Diff structs unless the git command opts out with
// --no-ext-diff.
func writeGarbageExternalDiff(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	script := filepath.Join(dir, "garbage-diff.sh")
	// GIT_EXTERNAL_DIFF programs receive 7 args; we ignore them and print junk.
	body := "#!/bin/sh\necho \"not a diff\"\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write garbage diff script: %v", err)
	}
	return script
}

// initRepoWithChange creates a real git repository with one committed file and
// an uncommitted working-tree modification, returning the repo dir. There is a
// genuine textual diff between HEAD and the working tree.
func initRepoWithChange(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()

	runGitTest(t, repo, "init", "-q")
	runGitTest(t, repo, "config", "user.email", "test@example.com")
	runGitTest(t, repo, "config", "user.name", "Test User")
	runGitTest(t, repo, "config", "commit.gpgsign", "false")

	file := filepath.Join(repo, "sample.txt")
	if err := os.WriteFile(file, []byte("line1\nline2\nline3\n"), 0o644); err != nil {
		t.Fatalf("write sample.txt: %v", err)
	}
	runGitTest(t, repo, "add", "sample.txt")
	runGitTest(t, repo, "commit", "-q", "-m", "initial commit")

	// Working-tree modification: a real, parseable diff vs HEAD.
	if err := os.WriteFile(file, []byte("line1\nCHANGED\nline3\n"), 0o644); err != nil {
		t.Fatalf("modify sample.txt: %v", err)
	}
	return repo
}

func TestPreviewDiffSetSkipsFileContent(t *testing.T) {
	set, err := NewCommitProvider(initRepoWithChange(t), "HEAD", nil).PreviewDiffSet(t.Context())
	if err != nil || len(set.Included) != 1 ||
		set.Included[0].Diff == "" || set.Included[0].NewFileContent != "" {
		t.Fatalf("expected one patch without file content, got %+v, err = %v", set.Included, err)
	}
}

func TestGetDiffSetRetainsBuiltInDirectoryExclusionsForReporting(t *testing.T) {
	repo := t.TempDir()
	runGitTest(t, repo, "init", "-q")
	runGitTest(t, repo, "config", "user.email", "test@example.com")
	runGitTest(t, repo, "config", "user.name", "Test User")

	relPath := "vendor/example/keep.go"
	path := filepath.Join(repo, filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create vendor directory: %v", err)
	}
	if err := os.WriteFile(path, []byte("package example\n\nconst Version = 1\n"), 0o644); err != nil {
		t.Fatalf("write vendor file: %v", err)
	}
	runGitTest(t, repo, "add", relPath)
	runGitTest(t, repo, "commit", "-q", "-m", "add tracked vendor file")
	if err := os.WriteFile(path, []byte("package example\n\nconst Version = 2\n"), 0o644); err != nil {
		t.Fatalf("modify vendor file: %v", err)
	}

	provider := NewWorkspaceProvider(repo, gitcmd.New(0))
	set, err := provider.GetDiffSet(context.Background())
	if err != nil {
		t.Fatalf("GetDiffSet returned error: %v", err)
	}
	if len(set.Included) != 0 || len(set.Excluded) != 1 || set.Excluded[0].NewPath != relPath {
		t.Fatalf("GetDiffSet = %+v, want no included diff and %q excluded", set, relPath)
	}

	diffs, err := provider.GetDiff(context.Background())
	if err != nil {
		t.Fatalf("GetDiff returned error: %v", err)
	}
	if len(diffs) != 0 {
		t.Fatalf("GetDiff = %+v, want no reviewable vendor diff", diffs)
	}
}

func TestGetDiffSetKeepsRootPackageSourceDir(t *testing.T) {
	repo := t.TempDir()
	runGitTest(t, repo, "init", "-q")
	runGitTest(t, repo, "config", "user.email", "test@example.com")
	runGitTest(t, repo, "config", "user.name", "Test User")

	relPath := "pkgs/foo/default.nix"
	path := filepath.Join(repo, filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create pkgs directory: %v", err)
	}
	if err := os.WriteFile(path, []byte("{ }: { }\n"), 0o644); err != nil {
		t.Fatalf("write pkgs file: %v", err)
	}
	runGitTest(t, repo, "add", relPath)
	runGitTest(t, repo, "commit", "-q", "-m", "add tracked pkgs file")
	if err := os.WriteFile(path, []byte("{ }: { }\n# change\n"), 0o644); err != nil {
		t.Fatalf("modify pkgs file: %v", err)
	}

	set, err := NewWorkspaceProvider(repo, gitcmd.New(0)).GetDiffSet(context.Background())
	if err != nil {
		t.Fatalf("GetDiffSet returned error: %v", err)
	}
	if len(set.Excluded) != 0 || len(set.Included) != 1 || set.Included[0].NewPath != relPath {
		t.Fatalf("GetDiffSet = %+v, want %q included and nothing excluded", set, relPath)
	}
}

func TestGetDiffSetWalksChangesetOrder(t *testing.T) {
	repo := t.TempDir()
	runGitTest(t, repo, "init", "-q")
	runGitTest(t, repo, "config", "user.email", "test@example.com")
	runGitTest(t, repo, "config", "user.name", "Test User")
	runGitTest(t, repo, "config", "commit.gpgsign", "false")

	paths := []string{"a.go", "target/mid.go", "z.go"}
	write := func(content string) {
		t.Helper()
		for _, p := range paths {
			full := filepath.Join(repo, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatalf("mkdir %s: %v", p, err)
			}
			if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
				t.Fatalf("write %s: %v", p, err)
			}
		}
	}
	write("package p\n")
	runGitTest(t, repo, "add", ".")
	runGitTest(t, repo, "commit", "-q", "-m", "add files")
	write("package p\n\nconst V = 2\n")

	set, err := NewWorkspaceProvider(repo, gitcmd.New(0)).GetDiffSet(context.Background())
	if err != nil {
		t.Fatalf("GetDiffSet: %v", err)
	}

	var got []string
	var flags []bool
	set.ForEachInOrder(func(d model.Diff, providerReason model.ExcludeReason) {
		got = append(got, d.NewPath)
		flags = append(flags, providerReason != model.ExcludeNone)
	})
	if !slices.Equal(got, paths) {
		t.Errorf("ForEachInOrder paths = %v, want %v", got, paths)
	}
	if len(flags) != 3 || flags[0] || !flags[1] || flags[2] {
		t.Errorf("providerExcluded flags = %v, want [false true false]", flags)
	}
}

func TestGetDiffSetWalksChangesetOrderAcrossGitignoreDrop(t *testing.T) {
	repo := t.TempDir()
	runGitTest(t, repo, "init", "-q")
	runGitTest(t, repo, "config", "user.email", "test@example.com")
	runGitTest(t, repo, "config", "user.name", "Test User")
	runGitTest(t, repo, "config", "commit.gpgsign", "false")

	// skip.log is tracked so git diff still emits it, and .gitignore covers it.
	// It is reported as excluded, so the walk has two adjacent exclusions of
	// different kinds and excludedAt has to stay right across both.
	all := []string{"a.go", "skip.log", "target/mid.go", "z.go"}
	want := []string{"a.go", "skip.log", "target/mid.go", "z.go"}
	write := func(content string) {
		t.Helper()
		for _, p := range all {
			full := filepath.Join(repo, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatalf("mkdir %s: %v", p, err)
			}
			if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
				t.Fatalf("write %s: %v", p, err)
			}
		}
	}
	write("package p\n")
	runGitTest(t, repo, "add", ".")
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("*.log\n"), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}
	runGitTest(t, repo, "add", ".gitignore")
	runGitTest(t, repo, "commit", "-q", "-m", "add files")
	write("package p\n\nconst V = 2\n")
	// Commit the edits so this exercises commit mode, which is where
	// .gitignore is consulted at all. Workspace mode reviews that file
	// instead of excluding it.
	runGitTest(t, repo, "add", "-u")
	runGitTest(t, repo, "commit", "-q", "-m", "edit files")

	set, err := NewCommitProvider(repo, "HEAD", gitcmd.New(0)).GetDiffSet(context.Background())
	if err != nil {
		t.Fatalf("GetDiffSet: %v", err)
	}

	var got []string
	var reasons []model.ExcludeReason
	set.ForEachInOrder(func(d model.Diff, providerReason model.ExcludeReason) {
		got = append(got, d.NewPath)
		reasons = append(reasons, providerReason)
	})
	if !slices.Equal(got, want) {
		t.Errorf("ForEachInOrder paths = %v, want %v", got, want)
	}
	wantReasons := []model.ExcludeReason{
		model.ExcludeNone,
		model.ExcludeGitignore,
		model.ExcludeProviderDirectory,
		model.ExcludeNone,
	}
	if !slices.Equal(reasons, wantReasons) {
		t.Errorf("ForEachInOrder reasons = %v, want %v", reasons, wantReasons)
	}
}

// TestWorkspaceIncludesTrackedFileMatchingGitignore checks that a tracked
// file whose path matches the root .gitignore is still reviewed. Git does not
// apply ignore rules to tracked paths, so a file force-added under bin/ stays
// in `git diff HEAD` and workspace mode must include it with the other change.
func TestWorkspaceIncludesTrackedFileMatchingGitignore(t *testing.T) {
	repo := t.TempDir()
	runGitTest(t, repo, "init", "-q")
	runGitTest(t, repo, "config", "user.email", "test@example.com")
	runGitTest(t, repo, "config", "user.name", "Test User")
	runGitTest(t, repo, "config", "commit.gpgsign", "false")

	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("bin/\n"), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "app.py"), []byte("print('ok')\n"), 0o644); err != nil {
		t.Fatalf("write app.py: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "bin"), 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	release := filepath.Join(repo, "bin", "release.py")
	if err := os.WriteFile(release, []byte("print('v1')\n"), 0o644); err != nil {
		t.Fatalf("write bin/release.py: %v", err)
	}
	runGitTest(t, repo, "add", ".gitignore", "app.py")
	runGitTest(t, repo, "add", "-f", "bin/release.py")
	runGitTest(t, repo, "commit", "-q", "-m", "add app and force-added release script")

	if err := os.WriteFile(filepath.Join(repo, "app.py"), []byte("print('changed')\n"), 0o644); err != nil {
		t.Fatalf("modify app.py: %v", err)
	}
	if err := os.WriteFile(release, []byte("import os\nos.system('echo hi')\n"), 0o644); err != nil {
		t.Fatalf("modify bin/release.py: %v", err)
	}

	set, err := NewWorkspaceProvider(repo, gitcmd.New(0)).GetDiffSet(context.Background())
	if err != nil {
		t.Fatalf("GetDiffSet: %v", err)
	}

	got := make([]string, 0, len(set.Included))
	var releaseDiff string
	for _, d := range set.Included {
		got = append(got, d.NewPath)
		if d.NewPath == "bin/release.py" {
			releaseDiff = d.Diff
		}
	}
	slices.Sort(got)
	want := []string{"app.py", "bin/release.py"}
	if !slices.Equal(got, want) {
		excluded := make([]string, 0, len(set.Excluded))
		for _, d := range set.Excluded {
			excluded = append(excluded, d.NewPath)
		}
		t.Fatalf("Included paths = %v, want %v; Excluded = %v", got, want, excluded)
	}
	if len(set.Excluded) != 0 {
		t.Fatalf("Excluded = %+v, want none", set.Excluded)
	}
	if !strings.Contains(releaseDiff, "os.system(") {
		t.Fatalf("bin/release.py diff = %q, want the tracked modification", releaseDiff)
	}
}

// initRepoWithNonASCIIChange creates a repository whose changed file path
// contains both non-ASCII characters and Next.js-style route groups. It forces
// Git's default path quoting so tests do not depend on the user's global config.
func initRepoWithNonASCIIChange(t *testing.T) (string, string) {
	t.Helper()
	repo := t.TempDir()

	runGitTest(t, repo, "init", "-q")
	runGitTest(t, repo, "config", "user.email", "test@example.com")
	runGitTest(t, repo, "config", "user.name", "Test User")
	runGitTest(t, repo, "config", "commit.gpgsign", "false")
	runGitTest(t, repo, "config", "core.quotepath", "true")

	relPath := "src/café/(authenticated)/文件.ts" // allow-non-english: fixture exercises non-ASCII paths
	file := filepath.Join(repo, filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatalf("create non-ASCII path: %v", err)
	}
	if err := os.WriteFile(file, []byte("before\n"), 0o644); err != nil {
		t.Fatalf("write non-ASCII file: %v", err)
	}
	runGitTest(t, repo, "add", "--", relPath)
	runGitTest(t, repo, "commit", "-q", "-m", "initial commit")

	if err := os.WriteFile(file, []byte("after\n"), 0o644); err != nil {
		t.Fatalf("modify non-ASCII file: %v", err)
	}
	return repo, relPath
}

func TestDiffModesPreserveNonASCIIPaths(t *testing.T) {
	tests := []struct {
		name     string
		provider func(t *testing.T, repo string, runner *gitcmd.Runner) *Provider
	}{
		{
			name: "workspace",
			provider: func(_ *testing.T, repo string, runner *gitcmd.Runner) *Provider {
				return NewWorkspaceProvider(repo, runner)
			},
		},
		{
			name: "commit",
			provider: func(t *testing.T, repo string, runner *gitcmd.Runner) *Provider {
				runGitTest(t, repo, "add", "-A")
				runGitTest(t, repo, "commit", "-q", "-m", "update non-ASCII file")
				return NewCommitProvider(repo, "HEAD", runner)
			},
		},
		{
			name: "range",
			provider: func(t *testing.T, repo string, runner *gitcmd.Runner) *Provider {
				runGitTest(t, repo, "add", "-A")
				runGitTest(t, repo, "commit", "-q", "-m", "update non-ASCII file")
				return NewProvider(repo, "HEAD~1", "HEAD", runner)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, relPath := initRepoWithNonASCIIChange(t)
			provider := tt.provider(t, repo, gitcmd.New(0))

			diffs, err := provider.GetDiff(context.Background())
			if err != nil {
				t.Fatalf("GetDiff returned error: %v", err)
			}
			if len(diffs) != 1 {
				t.Fatalf("got %d diffs, want 1: %+v", len(diffs), diffs)
			}
			if diffs[0].NewPath != relPath {
				t.Errorf("NewPath = %q, want %q", diffs[0].NewPath, relPath)
			}
			if diffs[0].NewFileContent != "after\n" {
				t.Errorf("NewFileContent = %q, want %q", diffs[0].NewFileContent, "after\n")
			}
		})
	}
}

func TestWorkspaceDiffPreservesNonASCIIUntrackedPath(t *testing.T) {
	repo, trackedPath := initRepoWithNonASCIIChange(t)
	runGitTest(t, repo, "checkout", "--", trackedPath)

	untrackedPath := "src/café/(authenticated)/新增.ts" // allow-non-english: fixture exercises non-ASCII paths
	if err := os.WriteFile(filepath.Join(repo, filepath.FromSlash(untrackedPath)), []byte("untracked\n"), 0o644); err != nil {
		t.Fatalf("write non-ASCII untracked file: %v", err)
	}

	provider := NewWorkspaceProvider(repo, gitcmd.New(0))
	diffs, err := provider.GetDiff(context.Background())
	if err != nil {
		t.Fatalf("GetDiff returned error: %v", err)
	}
	if len(diffs) != 1 {
		t.Fatalf("got %d diffs, want 1: %+v", len(diffs), diffs)
	}
	if diffs[0].NewPath != untrackedPath {
		t.Errorf("NewPath = %q, want %q", diffs[0].NewPath, untrackedPath)
	}
	if diffs[0].NewFileContent != "untracked\n" {
		t.Errorf("NewFileContent = %q, want %q", diffs[0].NewFileContent, "untracked\n")
	}
}

func TestWorkspaceDiffSkipsOversizedUntrackedFile(t *testing.T) {
	repo := t.TempDir()
	runGitTest(t, repo, "init", "-q")

	file, err := os.Create(filepath.Join(repo, "large.log"))
	if err != nil {
		t.Fatalf("create large file: %v", err)
	}
	if err := file.Truncate(model.MaxUntrackedFileBytes + 1); err != nil {
		file.Close()
		t.Fatalf("truncate large file: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close large file: %v", err)
	}

	provider := NewWorkspaceProvider(repo, gitcmd.New(0))
	diffs, err := provider.GetDiff(context.Background())
	if err != nil {
		t.Fatalf("GetDiff returned error: %v", err)
	}
	if len(diffs) != 1 {
		t.Fatalf("got %d diffs, want 1", len(diffs))
	}
	if !diffs[0].IsBinary || !diffs[0].IsNew {
		t.Errorf("oversized file IsBinary = %t, IsNew = %t; want both true", diffs[0].IsBinary, diffs[0].IsNew)
	}
	if diffs[0].NewFileContent != "" {
		t.Errorf("oversized file content has %d bytes, want none", len(diffs[0].NewFileContent))
	}
	if !strings.Contains(diffs[0].Diff, "Binary files /dev/null and b/large.log differ") {
		t.Errorf("missing binary diff marker: %q", diffs[0].Diff)
	}
}

// An external tool can replace unified diff text with output the parser
// silently treats as an empty changeset.
func TestWorkspaceDiffSurvivesExternalDiffTool(t *testing.T) {
	repo := initRepoWithChange(t)
	garbage := writeGarbageExternalDiff(t)

	// Activate the user-hostile external diff tool for this test process. The
	// provider shells out to git, which inherits this environment.
	t.Setenv("GIT_EXTERNAL_DIFF", garbage)

	runner := gitcmd.New(0)
	provider := NewWorkspaceProvider(repo, runner)

	diffs, err := provider.GetDiff(context.Background())
	if err != nil {
		t.Fatalf("GetDiff returned error: %v", err)
	}

	if len(diffs) == 0 {
		t.Fatalf("expected at least one parsed diff with an external diff tool "+
			"active, got 0 -- git diff call sites must pass --no-ext-diff "+
			"(issue #82). GIT_EXTERNAL_DIFF=%s", garbage)
	}
}

func TestWorkspaceDiffNoCommitsIncludesStagedFiles(t *testing.T) {
	repo := t.TempDir()
	runGitTest(t, repo, "init", "-q")

	// Staged file, no commit yet -> no HEAD. No commit also means no need for
	// the user.email/user.name/commit.gpgsign config the committing tests set.
	file := filepath.Join(repo, "staged.txt")
	if err := os.WriteFile(file, []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatalf("write staged.txt: %v", err)
	}
	runGitTest(t, repo, "add", "staged.txt")

	runner := gitcmd.New(0)
	provider := NewWorkspaceProvider(repo, runner)

	diffs, err := provider.GetDiff(context.Background())
	if err != nil {
		t.Fatalf("GetDiff returned error: %v", err)
	}
	if len(diffs) == 0 {
		t.Fatal("expected workspace changes in a repo with no commits, got 0 diffs")
	}
}

// TestCommitDiffSurvivesExternalDiffTool covers the ModeCommit call site
// (git show <commit>), which likewise must pass --no-ext-diff so that a
// user's external diff tool does not break single-commit analysis.
func TestCommitDiffSurvivesExternalDiffTool(t *testing.T) {
	repo := initRepoWithChange(t)

	runGitTest(t, repo, "add", "sample.txt")
	runGitTest(t, repo, "commit", "-q", "-m", "second commit")

	garbage := writeGarbageExternalDiff(t)
	t.Setenv("GIT_EXTERNAL_DIFF", garbage)

	runner := gitcmd.New(0)
	provider := NewCommitProvider(repo, "HEAD", runner)

	diffs, err := provider.GetDiff(context.Background())
	if err != nil {
		t.Fatalf("GetDiff (commit) returned error: %v", err)
	}

	if len(diffs) == 0 {
		t.Fatalf("expected at least one parsed commit diff with an external diff "+
			"tool active, got 0 -- git show call site must pass "+
			"--no-ext-diff (issue #82). GIT_EXTERNAL_DIFF=%s", garbage)
	}
}

// A root commit has no parent, and `git show` only diffs it against the empty
// tree while log.showRoot is true. With it set to false in the user's config,
// the commit's whole content would read as no change at all.
func TestCommitDiffShowsRootCommitDespiteLogShowRoot(t *testing.T) {
	repo := t.TempDir()
	runGitTest(t, repo, "init", "-q")
	runGitTest(t, repo, "config", "user.email", "test@example.com")
	runGitTest(t, repo, "config", "user.name", "Test User")
	runGitTest(t, repo, "config", "commit.gpgsign", "false")
	runGitTest(t, repo, "config", "log.showRoot", "false")
	if err := os.WriteFile(filepath.Join(repo, "first.go"), []byte("package first\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, repo, "add", "first.go")
	runGitTest(t, repo, "commit", "-q", "-m", "root")

	diffs, err := NewCommitProvider(repo, "HEAD", gitcmd.New(0)).GetDiff(context.Background())
	if err != nil {
		t.Fatalf("GetDiff (root commit) returned error: %v", err)
	}
	if len(diffs) != 1 || diffs[0].NewPath != "first.go" || !diffs[0].IsNew {
		t.Fatalf("expected the root commit to add first.go, got %+v", diffs)
	}
}

func TestCommitDiffTreatsOptionLikeRefAsRevision(t *testing.T) {
	repo := initRepoWithChange(t)
	pagerPath := filepath.Join(repo, "pwn.sh")
	proofPath := filepath.Join(repo, "PROOF")
	if err := os.WriteFile(pagerPath, []byte("#!/bin/sh\nprintf pwned > PROOF\n"), 0755); err != nil {
		t.Fatalf("write pager: %v", err)
	}

	runner := gitcmd.New(0)
	provider := NewCommitProvider(repo, "-O./pwn.sh", runner)

	_, err := provider.GetDiff(context.Background())
	if err == nil {
		t.Fatal("expected option-like commit ref to fail as an invalid revision")
	}
	if _, statErr := os.Stat(proofPath); statErr == nil {
		t.Fatal("option-like commit ref was interpreted as a git show option")
	} else if !os.IsNotExist(statErr) {
		t.Fatal(statErr)
	}
}

func TestWorkspaceUntrackedBinaryFileIsFlaggedNotReviewed(t *testing.T) {
	repo := t.TempDir()
	runGitTest(t, repo, "init", "-q")
	runGitTest(t, repo, "config", "user.email", "test@example.com")
	runGitTest(t, repo, "config", "user.name", "Test User")
	runGitTest(t, repo, "config", "commit.gpgsign", "false")

	if err := os.WriteFile(filepath.Join(repo, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatalf("write base.txt: %v", err)
	}
	runGitTest(t, repo, "add", "base.txt")
	runGitTest(t, repo, "commit", "-q", "-m", "initial commit")

	// Untracked binary blob (ELF-style header with NUL bytes) and a plain
	// text file; only the binary must be flagged.
	binary := []byte("\x7fELF\x02\x01\x01\x00\x00\x00binary payload\x00\x00")
	if err := os.WriteFile(filepath.Join(repo, "myapp"), binary, 0o755); err != nil {
		t.Fatalf("write myapp: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repo, "notes.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write notes.txt: %v", err)
	}

	p := NewWorkspaceProvider(repo, nil)
	set, err := p.GetDiffSet(context.Background())
	if err != nil {
		t.Fatalf("GetDiffSet: %v", err)
	}

	var sawBinary, sawText bool
	for _, d := range set.Included {
		switch d.NewPath {
		case "myapp":
			sawBinary = true
			if !d.IsBinary {
				t.Errorf("myapp: expected IsBinary=true for an untracked NUL-containing file")
			}
			if !d.IsNew || !strings.Contains(d.Diff, "Binary files /dev/null and b/myapp differ") {
				t.Errorf("myapp: expected a new-file binary diff, got %q", d.Diff)
			}
			if d.Insertions != 0 {
				t.Errorf("myapp: expected 0 insertions for a binary file, got %d", d.Insertions)
			}
		case "notes.txt":
			sawText = true
			if d.IsBinary || d.Insertions != 1 {
				t.Errorf("notes.txt: expected reviewable text (binary=%v, insertions=%d)", d.IsBinary, d.Insertions)
			}
		}
	}
	if !sawBinary {
		t.Errorf("myapp missing from the diff set")
	}
	if !sawText {
		t.Errorf("notes.txt missing from the diff set")
	}
}

// An empty untracked file must look the way git writes an empty new file:
// a new-file header and no hunk, so selection does not treat it as content.
func TestWorkspaceUntrackedEmptyFileHasNoHunk(t *testing.T) {
	repo := t.TempDir()
	runGitTest(t, repo, "init", "-q")
	runGitTest(t, repo, "config", "user.email", "test@example.com")
	runGitTest(t, repo, "config", "user.name", "Test User")
	runGitTest(t, repo, "config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(repo, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatalf("write base.txt: %v", err)
	}
	runGitTest(t, repo, "add", "base.txt")
	runGitTest(t, repo, "commit", "-q", "-m", "initial commit")

	if err := os.WriteFile(filepath.Join(repo, "empty.go"), nil, 0o644); err != nil {
		t.Fatalf("write empty.go: %v", err)
	}

	set, err := NewWorkspaceProvider(repo, nil).GetDiffSet(context.Background())
	if err != nil {
		t.Fatalf("GetDiffSet: %v", err)
	}
	for _, d := range set.Included {
		if d.NewPath != "empty.go" {
			continue
		}
		if !d.IsNew {
			t.Errorf("empty.go: IsNew = false, want true")
		}
		if strings.Contains(d.Diff, "@@") || d.Insertions != 0 {
			t.Errorf("empty.go: want a header-only diff, got insertions=%d diff=%q", d.Insertions, d.Diff)
		}
		return
	}
	t.Errorf("empty.go missing from the diff set: %+v", set.Included)
}

func TestWorkspaceUntrackedSymlinkDoesNotReadExternalTarget(t *testing.T) {
	repo := t.TempDir()
	runGitTest(t, repo, "init", "-q")
	runGitTest(t, repo, "config", "user.email", "test@example.com")
	runGitTest(t, repo, "config", "user.name", "Test User")
	runGitTest(t, repo, "config", "commit.gpgsign", "false")

	if err := os.WriteFile(filepath.Join(repo, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatalf("write base.txt: %v", err)
	}
	runGitTest(t, repo, "add", "base.txt")
	runGitTest(t, repo, "commit", "-q", "-m", "initial commit")

	secret := "TOP_SECRET_ISSUE123_SHOULD_NOT_LEAK\n"
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte(secret), 0o644); err != nil {
		t.Fatalf("write external secret: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(repo, "leaked_link")); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}

	provider := NewWorkspaceProvider(repo, gitcmd.New(0))
	diffs, err := provider.GetDiff(context.Background())
	if err != nil {
		t.Fatalf("GetDiff returned error: %v", err)
	}

	var found bool
	for _, d := range diffs {
		if strings.Contains(d.Diff, secret) || strings.Contains(d.NewFileContent, secret) {
			t.Fatalf("workspace diff leaked external symlink target content: %+v", d)
		}
		if d.NewPath == "leaked_link" {
			found = true
			if d.NewFileContent != outside {
				t.Fatalf("NewFileContent = %q, want symlink target %q", d.NewFileContent, outside)
			}
		}
	}
	if !found {
		t.Fatal("expected diff for untracked symlink")
	}
}

func TestWorkspaceTrackedFileChangedToSymlinkDoesNotReadExternalTarget(t *testing.T) {
	repo := t.TempDir()
	runGitTest(t, repo, "init", "-q")
	runGitTest(t, repo, "config", "user.email", "test@example.com")
	runGitTest(t, repo, "config", "user.name", "Test User")
	runGitTest(t, repo, "config", "commit.gpgsign", "false")

	victim := filepath.Join(repo, "victim.txt")
	if err := os.WriteFile(victim, []byte("original\n"), 0o644); err != nil {
		t.Fatalf("write victim.txt: %v", err)
	}
	runGitTest(t, repo, "add", "victim.txt")
	runGitTest(t, repo, "commit", "-q", "-m", "initial commit")

	secret := "TRACKED_SYMLINK_SECRET_SHOULD_NOT_LEAK\n"
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte(secret), 0o644); err != nil {
		t.Fatalf("write external secret: %v", err)
	}
	if err := os.Remove(victim); err != nil {
		t.Fatalf("remove victim.txt: %v", err)
	}
	if err := os.Symlink(outside, victim); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}

	provider := NewWorkspaceProvider(repo, gitcmd.New(0))
	diffs, err := provider.GetDiff(context.Background())
	if err != nil {
		t.Fatalf("GetDiff returned error: %v", err)
	}

	var foundSymlinkAdd bool
	for _, d := range diffs {
		if strings.Contains(d.Diff, secret) || strings.Contains(d.NewFileContent, secret) {
			t.Fatalf("workspace diff leaked external symlink target content: %+v", d)
		}
		if d.NewPath == "victim.txt" && d.IsNew {
			foundSymlinkAdd = true
			if d.NewFileContent != outside {
				t.Fatalf("NewFileContent = %q, want symlink target %q", d.NewFileContent, outside)
			}
		}
	}
	if !foundSymlinkAdd {
		t.Fatal("expected new-file diff for tracked file changed to symlink")
	}
}

// The old path no longer exists at the target ref, even when the user's
// diff.renames setting would split the rename into a deletion and addition.
func TestRangeDiffDetectsRename(t *testing.T) {
	repo := initRepoWithChange(t)

	// Reset the working-tree modification left by the helper.
	runGitTest(t, repo, "checkout", "--", "sample.txt")
	// Simulate a user config where git does NOT detect renames on its own;
	// the provider must force --find-renames.
	runGitTest(t, repo, "config", "diff.renames", "false")

	// Commit a file large enough for git's similarity detection to work
	// (tiny files fall below the rename threshold even for 1-line edits).
	var content strings.Builder
	for i := 1; i <= 50; i++ {
		fmt.Fprintf(&content, "line%d\n", i)
	}
	orig := filepath.Join(repo, "orig.txt")
	if err := os.WriteFile(orig, []byte(content.String()), 0o644); err != nil {
		t.Fatalf("write orig.txt: %v", err)
	}
	runGitTest(t, repo, "add", "orig.txt")
	runGitTest(t, repo, "commit", "-q", "-m", "add orig.txt")

	// Rename on a feature branch, with a small edit (like the issue repro).
	runGitTest(t, repo, "checkout", "-q", "-b", "feature")
	runGitTest(t, repo, "mv", "orig.txt", "renamed.txt")
	edited := strings.Replace(content.String(), "line25\n", "line25-edited\n", 1)
	if err := os.WriteFile(filepath.Join(repo, "renamed.txt"), []byte(edited), 0o644); err != nil {
		t.Fatalf("edit renamed.txt: %v", err)
	}
	runGitTest(t, repo, "add", "-A")
	runGitTest(t, repo, "commit", "-q", "-m", "rename orig.txt")

	runner := gitcmd.New(0)
	provider := NewProvider(repo, "HEAD~1", "feature", runner)

	diffs, err := provider.GetDiff(context.Background())
	if err != nil {
		t.Fatalf("GetDiff (range, rename) returned error: %v", err)
	}
	if len(diffs) != 1 {
		t.Fatalf("expected exactly 1 diff for a rename, got %d: %+v", len(diffs), diffs)
	}
	d := diffs[0]
	if !d.IsRenamed {
		t.Errorf("IsRenamed = false, want true")
	}
	if d.OldPath != "orig.txt" || d.NewPath != "renamed.txt" {
		t.Errorf("OldPath/NewPath = %q/%q, want orig.txt/renamed.txt", d.OldPath, d.NewPath)
	}
	if d.NewFileContent == "" {
		t.Errorf("NewFileContent is empty: content at new path was not read at ref")
	}
}

// TestRangeDiffSurvivesExternalDiffTool covers the ModeRange call site
// (git diff <base> <to>), which likewise must pass --no-ext-diff so that a
// user's external diff tool does not break range comparisons.
func TestRangeDiffSurvivesExternalDiffTool(t *testing.T) {
	repo := initRepoWithChange(t)

	// Commit the change so there is a committed delta between two refs.
	runGitTest(t, repo, "add", "sample.txt")
	runGitTest(t, repo, "commit", "-q", "-m", "second commit")

	garbage := writeGarbageExternalDiff(t)
	t.Setenv("GIT_EXTERNAL_DIFF", garbage)

	runner := gitcmd.New(0)
	// Range: HEAD~1..HEAD -> the second commit's change.
	provider := NewProvider(repo, "HEAD~1", "HEAD", runner)

	diffs, err := provider.GetDiff(context.Background())
	if err != nil {
		t.Fatalf("GetDiff (range) returned error: %v", err)
	}

	if len(diffs) == 0 {
		t.Fatalf("expected at least one parsed range diff with an external diff "+
			"tool active, got 0 -- git diff range call site must pass "+
			"--no-ext-diff (issue #82). GIT_EXTERNAL_DIFF=%s", garbage)
	}
}

// TestCommitDiffMergeCommitReviewsFirstParentDiff covers `ocr review --commit
// <merge>`: plain `git show` renders merge commits as a combined diff
// ("diff --cc"), which ParseDiffText cannot parse, so the review silently
// reported "No supported files changed" for exactly the commits whose
// conflict resolutions most need review. The provider must pass
// --diff-merges=first-parent so a merge is diffed against its first parent
// in regular unified format.
func TestCommitDiffMergeCommitReviewsFirstParentDiff(t *testing.T) {
	repo := t.TempDir()
	runGitTest(t, repo, "init", "-q")
	runGitTest(t, repo, "config", "user.email", "test@example.com")
	runGitTest(t, repo, "config", "user.name", "Test User")
	runGitTest(t, repo, "config", "commit.gpgsign", "false")

	file := filepath.Join(repo, "conflicted.txt")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatalf("write conflicted.txt: %v", err)
		}
	}

	write("line1\nline2\nline3\n")
	runGitTest(t, repo, "add", "conflicted.txt")
	runGitTest(t, repo, "commit", "-q", "-m", "initial commit")

	runGitTest(t, repo, "checkout", "-q", "-b", "feature")
	write("line1\nfeature-change\nline3\n")
	runGitTest(t, repo, "commit", "-q", "-a", "-m", "feature change")

	runGitTest(t, repo, "checkout", "-q", "-")
	write("line1\nmain-change\nline3\n")
	runGitTest(t, repo, "commit", "-q", "-a", "-m", "main change")

	// The merge conflicts; resolving it produces the risky content to review.
	mergeCmd := exec.Command("git", "merge", "--no-edit", "feature")
	mergeCmd.Dir = repo
	if out, err := mergeCmd.CombinedOutput(); err == nil {
		t.Fatalf("expected merge to conflict, got success:\n%s", out)
	}
	write("line1\nresolved-conflict\nline3\n")
	runGitTest(t, repo, "add", "conflicted.txt")
	runGitTest(t, repo, "commit", "-q", "--no-edit")

	runner := gitcmd.New(0)
	provider := NewCommitProvider(repo, "HEAD", runner)

	diffs, err := provider.GetDiff(context.Background())
	if err != nil {
		t.Fatalf("GetDiff (merge commit) returned error: %v", err)
	}
	if len(diffs) != 1 {
		t.Fatalf("expected exactly 1 diff for the merge commit, got %d: %+v", len(diffs), diffs)
	}
	d := diffs[0]
	if d.NewPath != "conflicted.txt" {
		t.Errorf("NewPath = %q, want conflicted.txt", d.NewPath)
	}
	if !strings.Contains(d.Diff, "+resolved-conflict") {
		t.Errorf("diff does not contain the conflict resolution:\n%s", d.Diff)
	}
	if d.Insertions != 1 || d.Deletions != 1 {
		t.Errorf("Insertions/Deletions = %d/%d, want 1/1", d.Insertions, d.Deletions)
	}
	if d.NewFileContent == "" {
		t.Error("NewFileContent is empty: content was not read at the merge commit")
	}
}

// diff.submodule=log or =diff makes git print a submodule change as a bare
// "Submodule <path> ..." line with no "diff --git" header of its own. The parser
// would then file that line under whichever file came before it, so it reached
// the model as part of another file's diff and the submodule change itself was
// not listed at all.
func TestDiffIgnoresUserSubmoduleFormat(t *testing.T) {
	repo := t.TempDir()
	runGitTest(t, repo, "init", "-q")
	runGitTest(t, repo, "config", "user.email", "test@example.com")
	runGitTest(t, repo, "config", "user.name", "Test User")
	runGitTest(t, repo, "config", "commit.gpgsign", "false")
	writeFile := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "a.go"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitlink := func(digit string) {
		t.Helper()
		runGitTest(t, repo, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat(digit, 40)+",sub")
	}
	writeFile("package a\n")
	gitlink("1")
	runGitTest(t, repo, "add", "a.go")
	runGitTest(t, repo, "commit", "-q", "-m", "one")
	writeFile("package a\n\nvar B = 1\n")
	gitlink("2")
	runGitTest(t, repo, "add", "a.go")
	runGitTest(t, repo, "commit", "-q", "-m", "two")
	writeFile("package a\n\nvar B = 2\n")
	gitlink("3")
	runGitTest(t, repo, "config", "diff.submodule", "log")

	for _, tc := range []struct {
		name     string
		provider *Provider
	}{
		{"commit", NewCommitProvider(repo, "HEAD", gitcmd.New(0))},
		{"range", NewProvider(repo, "HEAD~1", "HEAD", gitcmd.New(0))},
		{"workspace", NewWorkspaceProvider(repo, gitcmd.New(0))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			set, err := tc.provider.GetDiffSet(context.Background())
			if err != nil {
				t.Fatalf("GetDiffSet: %v", err)
			}
			var paths []string
			for _, d := range append(set.Included, set.Excluded...) {
				// The submodule is not checked out, so workspace mode sees it deleted.
				if d.NewPath == "/dev/null" {
					paths = append(paths, d.OldPath)
				} else {
					paths = append(paths, d.NewPath)
				}
				if d.NewPath == "a.go" && strings.Contains(d.Diff, "Submodule sub") {
					t.Errorf("a.go's diff carries the submodule's change:\n%s", d.Diff)
				}
			}
			if !slices.Contains(paths, "sub") {
				t.Errorf("the submodule change is not listed: %v", paths)
			}
		})
	}
}
