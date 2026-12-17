// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/gitcmd"
)

func TestResolveCommitComparison(test *testing.T) {
	repo := initBareRepo(test)
	writeCommit(test, repo, "base.txt", "base\n", "root")
	root := gitOut(test, repo, "rev-parse", "HEAD")
	resolution, err := NewCommitProvider(repo, "HEAD", gitcmd.New(1)).ResolveCommitComparison(context.Background())
	if err != nil || resolution.ResolvedHead != root || !resolution.BaseIsEmpty || resolution.ResolvedBase != "" {
		test.Fatalf("root comparison: %+v %v", resolution, err)
	}
	writeCommit(test, repo, "base.txt", "next\n", "next")
	parent := gitOut(test, repo, "rev-parse", "HEAD")
	resolution, err = NewCommitProvider(repo, "HEAD", nil).ResolveCommitComparison(context.Background())
	if err != nil || resolution.ResolvedBase != root || resolution.BaseIsEmpty || resolution.ExactRange != root+".."+parent {
		test.Fatalf("ordinary comparison: %+v %v", resolution, err)
	}
	branch := gitOut(test, repo, "branch", "--show-current")
	runGitTest(test, repo, "checkout", "-b", "side", root)
	writeCommit(test, repo, "side.txt", "side\n", "side")
	runGitTest(test, repo, "checkout", branch)
	runGitTest(test, repo, "merge", "--no-ff", "side", "-m", "merge")
	resolution, err = NewCommitProvider(repo, "HEAD", nil).ResolveCommitComparison(context.Background())
	if err != nil || resolution.ResolvedBase != parent || resolution.BaseIsEmpty {
		test.Fatalf("merge comparison: %+v %v", resolution, err)
	}
	for _, ref := range []string{"missing-ref", strings.Repeat("f", 40)} {
		if _, err := NewCommitProvider(repo, ref, nil).ResolveCommitComparison(context.Background()); err == nil {
			test.Fatalf("resolved missing commit %s", ref)
		}
	}
}

func TestComparisonPreservesContextErrors(test *testing.T) {
	repo := initBareRepo(test)
	writeCommit(test, repo, "base.txt", "base\n", "root")
	canceled, cancel := context.WithCancel(test.Context())
	cancel()
	expired, stop := context.WithTimeout(test.Context(), 0)
	defer stop()
	for _, ctx := range []context.Context{canceled, expired} {
		if _, err := NewProvider(repo, "HEAD", "HEAD", nil).ResolveRangeComparison(ctx); !errors.Is(err, ctx.Err()) {
			test.Errorf("range error = %v, want %v", err, ctx.Err())
		}
		if _, err := NewCommitProvider(repo, "HEAD", nil).ResolveCommitComparison(ctx); !errors.Is(err, ctx.Err()) {
			test.Errorf("commit error = %v, want %v", err, ctx.Err())
		}
	}
}

func TestResolveCommitComparisonIgnoresGitTrace(t *testing.T) {
	repo := initBareRepo(t)
	writeCommit(t, repo, "file.go", "package p\n", "root")
	base := gitOut(t, repo, "rev-parse", "HEAD")
	writeCommit(t, repo, "file.go", "package p\nconst X = 1\n", "edit")
	head := gitOut(t, repo, "rev-parse", "HEAD")

	t.Setenv("GIT_TRACE", "1")
	for _, runner := range []*gitcmd.Runner{nil, gitcmd.New(1)} {
		got, err := NewCommitProvider(repo, "HEAD", runner).ResolveCommitComparison(t.Context())
		if err != nil || got.ResolvedHead != head || got.ResolvedBase != base {
			t.Errorf("comparison with Git tracing (runner=%t) = %+v, %v; want %s..%s", runner != nil, got, err, base, head)
		}
	}
}

func TestResolveCommitRejectsDiagnosticsOnStdout(t *testing.T) {
	shimGit(t, "echo 'trace: built-in: git rev-parse'\necho "+strings.Repeat("a", 40)+"\n")
	provider := NewCommitProvider(t.TempDir(), "HEAD", gitcmd.New(1))
	if got := provider.resolveCommit(t.Context(), "HEAD"); got != "" {
		t.Fatalf("accepted %q as a commit ID", got)
	}
}

func TestResolveCommitComparisonRejectsGraftedRoot(t *testing.T) {
	repo := initBareRepo(t)
	writeCommit(t, repo, "file.go", "package p\n", "base")
	base := gitOut(t, repo, "rev-parse", "HEAD")
	root := gitOut(t, repo, "commit-tree", "HEAD^{tree}", "-m", "another root")

	// A graft adds a parent to Git's history without changing the commit header.
	grafts := filepath.Join(t.TempDir(), "grafts")
	if err := os.WriteFile(grafts, []byte(root+" "+base+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_GRAFT_FILE", grafts)
	got, err := NewCommitProvider(repo, root, nil).ResolveCommitComparison(t.Context())
	if err == nil || got.BaseIsEmpty {
		t.Fatalf("grafted root comparison = %+v, %v; want a parent mismatch", got, err)
	}
}

func TestCommitResolutionRejectsInvalidHistory(t *testing.T) {
	head := strings.Repeat("a", 40)
	for name, command := range map[string]string{
		"failed":         "exit 128",
		"empty":          "exit 0",
		"different head": "echo " + strings.Repeat("b", 40),
		"non-hex parent": "echo " + head + " " + strings.Repeat("z", 40),
		"mixed formats":  "echo " + head + " " + strings.Repeat("b", 64),
	} {
		t.Run(name, func(t *testing.T) {
			shimGit(t, `case "$1" in
rev-parse) echo `+head+` ;;
cat-file) echo "tree `+strings.Repeat("c", 40)+`" ;;
rev-list) `+command+` ;;
esac`)
			provider := NewCommitProvider(t.TempDir(), "HEAD", nil)
			got, err := provider.ResolveCommitComparison(t.Context())
			if err == nil || got.BaseIsEmpty {
				t.Fatalf("unverified root comparison = %+v, %v", got, err)
			}
			if got := provider.ResolveInput(t.Context()); got != (InputResolution{ResolvedHead: head}) {
				t.Errorf("expected only the verified head, got %+v", got)
			}
		})
	}
}

func TestResolveCommitComparisonRejectsShallowParent(test *testing.T) {
	repo := initBareRepo(test)
	writeCommit(test, repo, "base.txt", "base\n", "root")
	root := gitOut(test, repo, "rev-parse", "HEAD")
	writeCommit(test, repo, "base.txt", "next\n", "next")
	head := gitOut(test, repo, "rev-parse", "HEAD")
	shallow := initBareRepo(test)
	runGitTest(test, shallow, "-c", "protocol.file.allow=always", "fetch", "--depth=1", filepath.ToSlash(repo), "HEAD")
	_, err := NewCommitProvider(shallow, "FETCH_HEAD", nil).ResolveCommitComparison(context.Background())
	if err == nil || !strings.Contains(err.Error(), "parent") {
		test.Fatalf("shallow boundary treated as empty tree: %v", err)
	}
	runGitTest(test, shallow, "-c", "protocol.file.allow=always", "fetch", "--depth=1", filepath.ToSlash(repo), root)
	if gitOut(test, shallow, "cat-file", "-t", root) != "commit" {
		test.Fatal("parent object is not available")
	}
	_, err = NewCommitProvider(shallow, head, nil).ResolveCommitComparison(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Git history") {
		test.Fatalf("accepted a parent hidden by the shallow boundary: %v", err)
	}
	runGitTest(test, shallow, "-c", "protocol.file.allow=always", "fetch", "--unshallow", filepath.ToSlash(repo), "HEAD")
	resolution, err := NewCommitProvider(shallow, head, nil).ResolveCommitComparison(context.Background())
	if err != nil || resolution.ResolvedBase != root || resolution.BaseIsEmpty {
		test.Fatalf("deepened comparison: %+v %v", resolution, err)
	}
}
