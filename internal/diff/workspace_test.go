// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/model"
)

func TestSnapshotNetPathChanges(test *testing.T) {
	for _, fixture := range []string{"rename", "type"} {
		test.Run(fixture, func(test *testing.T) {
			repo := initBareRepo(test)
			writeCommit(test, repo, "a.go", "original\n", "base")
			if fixture == "rename" {
				runGitTest(test, repo, "mv", "a.go", "b.go")
				if err := os.WriteFile(filepath.Join(repo, "a.go"), []byte("original\n"), 0600); err != nil {
					test.Fatal(err)
				}
			} else {
				runGitTest(test, repo, "rm", "a.go")
				if err := os.Symlink("target", filepath.Join(repo, "a.go")); err != nil {
					test.Skipf("symlink unavailable: %v", err)
				}
			}
			base := NewWorkspaceProvider(repo, nil).ResolveInput(test.Context())
			snapshot, err := CaptureWorkspace(test.Context(), repo, base, nil)
			if err != nil {
				test.Fatal(err)
			}
			defer snapshot.Close()
			changes := snapshot.Diffs()
			if len(changes) != 1 {
				test.Fatalf("net changes: %+v", changes)
			}
			if changes[0].NewFileContent != "" {
				test.Fatal("capture retained the full file before selection")
			}
			if err := os.Remove(filepath.Join(repo, changes[0].NewPath)); err != nil {
				test.Fatal(err)
			}
			if err := snapshot.LoadSelectedContent(test.Context(), repo, changes); err != nil {
				test.Fatal(err)
			}
			if snapshot.Diffs()[0].NewFileContent != "" {
				test.Fatal("selection mutated the shared snapshot")
			}
			change := changes[0]
			if fixture == "rename" {
				if !change.IsNew || change.NewPath != "b.go" || change.IsRenamed || change.NewFileContent != "original\n" {
					test.Fatalf("reoccupied rename source: %+v", change)
				}
			} else if change.IsDeleted || change.IsNew || !strings.Contains(change.Diff, "-original") || !strings.Contains(change.Diff, "+target") || change.NewFileContent != "target" {
				test.Fatalf("incomplete type change: %+v", change)
			} else if change.OldMode != "100644" || change.NewMode != "120000" {
				test.Fatalf("missing modes for regular file replaced by symlink: %+v", change)
			}
		})
	}
}

func TestSnapshotUsesCopiedIndex(test *testing.T) {
	repo := initBareRepo(test)
	writeCommit(test, repo, "tracked.go", "tracked\n", "base")
	runner := gitcmd.New(1)
	base := NewWorkspaceProvider(repo, runner).ResolveInput(test.Context())
	view, err := runner.ForAnalysis(test.Context(), repo)
	if err != nil {
		test.Fatal(err)
	}
	snapshot := WorkspaceSnapshot{Base: base, directory: test.TempDir()}
	snapshot.Runner, err = view.WithSnapshotStorage(test.Context(), snapshot.directory)
	if err != nil {
		test.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
	if err != nil {
		test.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(snapshot.directory, "index"))
	if err != nil || !bytes.Equal(got, want) {
		test.Fatalf("private index did not preserve the stat cache: %v", err)
	}
	if err := os.Rename(filepath.Join(repo, "tracked.go"), filepath.Join(repo, "new.go")); err != nil {
		test.Fatal(err)
	}
	runGitTest(test, repo, "add", "new.go")
	if err := snapshot.capture(test.Context(), repo, false); err != nil {
		test.Fatal(err)
	}
	changes := snapshot.Diffs()
	if len(changes) != 2 || !changes[0].IsDeleted || !changes[1].IsNew || changes[1].NewPath != "new.go" {
		test.Fatalf("staging during capture lost an addition: %+v", changes)
	}
}

func TestSnapshotUntrackedSizeBound(test *testing.T) {
	var output bytes.Buffer
	if err := copyBounded(&output, strings.NewReader("abcd"), 4); err != nil || output.String() != "abcd" {
		test.Fatalf("at limit: %q, %v", output.String(), err)
	}
	large := strings.NewReader("abcdefghijklmnop")
	if err := copyBounded(io.Discard, large, 4); !errors.Is(err, errWorkspaceFileTooLarge) || large.Len() != 11 {
		test.Fatalf("over limit: remaining=%d, err=%v", large.Len(), err)
	}
	failing := iotest.DataErrReader(io.MultiReader(strings.NewReader("abcde"), iotest.ErrReader(io.ErrUnexpectedEOF)))
	if err := copyBounded(io.Discard, failing, 4); !errors.Is(err, io.ErrUnexpectedEOF) {
		test.Fatalf("size limit masked a read error: %v", err)
	}
	repo := initBareRepo(test)
	const eightMiB = 8 << 20
	for name, size := range map[string]int64{"at-limit.bin": eightMiB, "growing.log": eightMiB + 1, "ignored.log": eightMiB + 1} {
		file := filepath.Join(repo, name)
		if err := os.WriteFile(file, nil, 0600); err != nil {
			test.Fatal(err)
		}
		if err := os.Truncate(file, size); err != nil {
			test.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "info", "exclude"), []byte("ignored.log\n"), 0600); err != nil {
		test.Fatal(err)
	}
	base := NewWorkspaceProvider(repo, nil).ResolveInput(test.Context())
	snapshot, err := CaptureWorkspace(test.Context(), repo, base, nil)
	if err != nil {
		test.Fatal(err)
	}
	defer snapshot.Close()
	if !snapshot.Omitted["growing.log"] || len(snapshot.Omitted) != 1 || len(snapshot.Patches()) != 2 {
		test.Fatalf("missing omission: %v", snapshot.Omitted)
	}
	if entries, err := snapshot.Runner.Output(test.Context(), repo, "ls-tree", "-r", "--name-only", snapshot.Head); err != nil || string(entries) != "at-limit.bin\n" {
		test.Fatalf("expected only the file at the limit in the snapshot: %q, %v", entries, err)
	}
}

func TestOversizedUntrackedPathInBaseFailsCapture(t *testing.T) {
	for _, kind := range []string{"file", "directory", "empty tree"} {
		t.Run(kind, func(t *testing.T) {
			repo := initBareRepo(t)
			name := filepath.Join(repo, "asset")
			switch kind {
			case "file":
				writeCommit(t, repo, "asset", "tracked", "base")
				runGitTest(t, repo, "rm", "--cached", "asset")
			case "directory":
				if err := os.Mkdir(name, 0700); err != nil {
					t.Fatal(err)
				}
				writeCommit(t, repo, "asset/file", "tracked", "base")
				runGitTest(t, repo, "rm", "-r", "asset")
			case "empty tree":
				empty := gitOut(t, repo, "mktree")
				tree, err := gitcmd.New(1).OutputWithInput(t.Context(), repo, strings.NewReader("040000 tree "+empty+"\tasset\n"), "mktree")
				if err != nil {
					t.Fatal(err)
				}
				runGitTest(t, repo, "update-ref", "HEAD", gitOut(t, repo, "commit-tree", strings.TrimSpace(string(tree)), "-m", "base"))
			}
			if kind != "file" {
				if err := os.WriteFile(name, nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Truncate(name, model.MaxUntrackedFileBytes+1); err != nil {
				t.Fatal(err)
			}
			base := NewWorkspaceProvider(repo, nil).ResolveInput(t.Context())
			if snapshot, err := CaptureWorkspace(t.Context(), repo, base, nil); snapshot != nil || !errors.Is(err, errWorkspaceFileTooLarge) {
				t.Fatalf("base path omitted instead of failing: %v, %v", snapshot, err)
			}
		})
	}
}

func TestSnapshotSeparatesUntrackedPatchFromResumeIdentity(t *testing.T) {
	repo := initBareRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "new.go"), []byte("package p\r\nconst Value = 3"), 0600); err != nil {
		t.Fatal(err)
	}
	provider := NewWorkspaceProvider(repo, nil)
	live, err := provider.GetDiff(t.Context())
	if err != nil || len(live) != 1 {
		t.Fatalf("live changes: %v, %v", live, err)
	}
	snapshot, err := CaptureWorkspace(t.Context(), repo, provider.ResolveInput(t.Context()), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	changes := snapshot.Diffs()
	if len(changes) != 1 {
		t.Fatalf("snapshot changes: %v", changes)
	}
	captured := changes[0]
	if !strings.Contains(captured.Diff, "new file mode ") || !strings.Contains(captured.Diff, `\ No newline at end of file`) || snapshot.Patches()[0].Diff != captured.Diff {
		t.Fatalf("lost Git evidence: %q", captured.Diff)
	}
	if parent, ok := snapshot.ReusableParentDiff(captured); !ok || !captured.WorkspaceRegularAddition || parent != captured {
		t.Fatal("fresh snapshot did not keep its own identity")
	}
	snapshot.UseHistoricalSnapshotParent()
	if parent, ok := snapshot.ReusableParentDiff(captured); !ok || parent.WorkspaceRegularAddition || parent.Diff != captured.Diff {
		t.Fatal("old snapshot checkpoint did not retain its Git patch identity")
	}
	historical, err := CaptureWorkspaceForLiveParent(t.Context(), repo, snapshot.Base, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer historical.Close()
	if parent, ok := historical.ReusableParentDiff(captured); !ok || parent.Diff != live[0].Diff {
		t.Fatal("old live checkpoint did not retain its synthesized patch identity")
	}
}

func TestLiveParentKeepsGitHeaderForMultilinePaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not allow line breaks in file names")
	}
	repo := initBareRepo(t)
	name := "line\nbreak.go"
	if err := os.WriteFile(filepath.Join(repo, name), []byte("package p\n"), 0600); err != nil {
		t.Fatal(err)
	}
	base := NewWorkspaceProvider(repo, nil).ResolveInput(t.Context())
	snapshot, err := CaptureWorkspaceForLiveParent(t.Context(), repo, base, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	changes := snapshot.ParentDiffs(snapshot.Diffs())
	if len(changes) != 1 || changes[0].NewPath != name || !strings.HasPrefix(changes[0].Diff, `diff --git "a/line\nbreak.go"`) {
		t.Fatalf("ambiguous historical patch header: %+v", changes)
	}
}

func TestWorkspaceOversizedAttributesStopCapture(t *testing.T) {
	for _, name := range []string{".gitattributes", "vendor/nested/.gitattributes"} {
		t.Run(name, func(t *testing.T) {
			repo := initBareRepo(t)
			path := filepath.Join(repo, name)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("payload.go -diff\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(path, model.MaxUntrackedFileBytes+1); err != nil {
				t.Fatal(err)
			}
			base := NewWorkspaceProvider(repo, nil).ResolveInput(t.Context())
			for _, capture := range []func(context.Context, string, InputResolution, *gitcmd.Runner) (*WorkspaceSnapshot, error){CaptureWorkspace, CaptureWorkspacePreview} {
				if snapshot, err := capture(t.Context(), repo, base, nil); snapshot != nil || !errors.Is(err, errWorkspaceFileTooLarge) || !strings.Contains(err.Error(), name) {
					t.Fatalf("expected %s to stop capture, got %v", name, err)
				}
			}
		})
	}
}

func TestSnapshotSkipsUntrackedNestedRepositories(t *testing.T) {
	repo := initBareRepo(t)
	writeCommit(t, repo, "tracked.go", "package p\n", "base")
	for _, dir := range []string{"nested", "vendor/lib"} {
		runGitTest(t, repo, "init", "-q", dir)
		if err := os.WriteFile(filepath.Join(repo, dir, "inner.go"), []byte("package inner\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "added.go"), []byte("package p\n"), 0600); err != nil {
		t.Fatal(err)
	}
	base := NewWorkspaceProvider(repo, nil).ResolveInput(t.Context())
	for _, preview := range []bool{false, true} {
		snapshot, err := captureWorkspace(t.Context(), repo, base, nil, nil, preview)
		if err != nil {
			t.Fatal(err)
		}
		defer snapshot.Close()
		entries, err := snapshot.Runner.Output(t.Context(), repo, "ls-tree", "-r", "--name-only", snapshot.Head)
		if err != nil || string(entries) != "added.go\ntracked.go\n" {
			t.Fatalf("snapshot contents: %q, %v", entries, err)
		}
		if patches := snapshot.Patches(); len(patches) != 1 || patches[0].NewPath != "added.go" || len(snapshot.Omitted) != 0 {
			t.Fatalf("unexpected snapshot inventory: %+v, omissions: %v", patches, snapshot.Omitted)
		}
	}
}

func TestSnapshotRejectsNestedRepositoryReplacingBasePath(t *testing.T) {
	for _, kind := range []string{"file", "directory"} {
		t.Run(kind, func(t *testing.T) {
			repo := initBareRepo(t)
			name := "nested"
			if kind == "directory" {
				if err := os.Mkdir(filepath.Join(repo, name), 0700); err != nil {
					t.Fatal(err)
				}
				name += "/tracked.go"
			}
			writeCommit(t, repo, name, "tracked\n", "base")
			runGitTest(t, repo, "rm", "-r", "nested")
			runGitTest(t, repo, "init", "-q", "nested")
			base := NewWorkspaceProvider(repo, nil).ResolveInput(t.Context())
			for _, preview := range []bool{false, true} {
				snapshot, err := captureWorkspace(t.Context(), repo, base, nil, nil, preview)
				if snapshot != nil || !errors.Is(err, ErrWorkspaceSnapshot) || !strings.Contains(err.Error(), `nested repository replaces a base path: "nested"`) {
					t.Fatalf("preview=%v: expected a base path conflict, got %v", preview, err)
				}
			}
		})
	}
}

func TestPreviewDoesNotCaptureUntrackedDependencies(t *testing.T) {
	repo := initBareRepo(t)
	if err := os.Mkdir(filepath.Join(repo, "node_modules"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sample.go", "node_modules/asset.js", "node_modules/oversize.js"} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte("new content\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Truncate(filepath.Join(repo, "node_modules/oversize.js"), model.MaxUntrackedFileBytes+1); err != nil {
		t.Fatal(err)
	}
	base := NewWorkspaceProvider(repo, nil).ResolveInput(t.Context())
	full, err := CaptureWorkspace(t.Context(), repo, base, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer full.Close()
	preview, err := CaptureWorkspacePreview(t.Context(), repo, base, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer preview.Close()
	if !slices.Equal(full.Diffs(), preview.Diffs()) || !preview.Omitted["node_modules/oversize.js"] {
		t.Fatalf("preview selection differs: %+v, %+v", full.Diffs(), preview.Diffs())
	}
	for _, snapshot := range []*WorkspaceSnapshot{full, preview} {
		entries, err := snapshot.Runner.Output(t.Context(), repo, "ls-tree", snapshot.Head, "--", "node_modules/asset.js")
		if err != nil || (len(entries) > 0) != (snapshot == full) {
			t.Fatalf("dependency tree entry %q: %v", entries, err)
		}
	}
}

func TestLiveParentPreservesMultiFilePatchDelimiters(t *testing.T) {
	repo := initBareRepo(t)
	writeCommit(t, repo, "tracked.go", "package before\n", "base")
	runGitTest(t, repo, "init", "-q", "another-repo")
	for _, name := range []string{"tracked.go", "a.go", "b.go"} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte("package after\n\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	provider := NewWorkspaceProvider(repo, nil)
	live, err := provider.GetDiff(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := CaptureWorkspaceForLiveParent(t.Context(), repo, provider.ResolveInput(t.Context()), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	parent := snapshot.ParentDiffs(snapshot.Diffs())
	if len(live) != 3 || len(parent) != 3 {
		t.Fatalf("unexpected counts %d and %d", len(live), len(parent))
	}
	for index, change := range live {
		if parent[index].Diff != change.Diff {
			t.Errorf("%s: got %q, want %q", change.NewPath, parent[index].Diff, change.Diff)
		}
	}
}

func TestSnapshotLeavesSharedIndexUntouched(test *testing.T) {
	repo := initBareRepo(test)
	writeCommit(test, repo, "main.go", "package main\n", "base")
	runGitTest(test, repo, "update-index", "--split-index")
	base := NewWorkspaceProvider(repo, nil).ResolveInput(test.Context())
	paths, err := filepath.Glob(filepath.Join(repo, ".git", "sharedindex.*"))
	if err != nil || len(paths) != 1 {
		test.Fatalf("shared indexes: %v, %v", paths, err)
	}
	old := time.Unix(1700000000, 0)
	if err := os.Chtimes(paths[0], old, old); err != nil {
		test.Fatal(err)
	}
	if _, err := CaptureWorkspace(test.Context(), repo, base, nil); !errors.Is(err, ErrWorkspaceSnapshot) {
		test.Fatalf("shared index was not rejected: %v", err)
	}
	info, err := os.Stat(paths[0])
	if err != nil || !info.ModTime().Equal(old) {
		test.Fatalf("snapshot freshened the user's shared index: %v, %v", info, err)
	}
	runGitTest(test, repo, "config", "splitIndex.sharedIndexExpire", "never")
	runGitTest(test, repo, "update-index", "--no-split-index")
	if err := os.Chtimes(paths[0], old, old); err != nil {
		test.Fatal(err)
	}
	snapshot, err := CaptureWorkspace(test.Context(), repo, base, nil)
	if err != nil {
		test.Fatalf("standalone index with an unused shared file: %v", err)
	}
	defer snapshot.Close()
	if info, err := os.Stat(paths[0]); err != nil || !info.ModTime().Equal(old) {
		test.Fatalf("snapshot touched a stale shared index: %v, %v", info, err)
	}
}

func TestSnapshotCopiesIndexBeingCommitted(test *testing.T) {
	repo := initBareRepo(test)
	for _, side := range []string{"base", "theirs", "ours"} {
		writeCommit(test, repo, "a.go", side+"\n", side)
	}
	runGitTest(test, repo, "read-tree", "-m", "HEAD~2", "HEAD", "HEAD~1")
	// An ignored a.go shows up as a change only while the index tracks it.
	for name, content := range map[string]string{"a.go": "resolved\n", "new.go": "new\n", ".git/info/exclude": "a.go\n"} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0600); err != nil {
			test.Fatal(err)
		}
	}
	base := NewWorkspaceProvider(repo, nil).ResolveInput(test.Context())
	if _, err := CaptureWorkspace(test.Context(), repo, base, nil); !errors.Is(err, ErrWorkspaceSnapshot) {
		test.Fatalf("unmerged index was not rejected: %v", err)
	}
	// commit -a stages the resolution in index.lock and leaves index unmerged
	// until its hooks have passed.
	lock := filepath.Join(repo, ".git", "index.lock")
	test.Setenv("GIT_INDEX_FILE", lock)
	runGitTest(test, repo, "add", "-f", "a.go")
	staged, err := os.ReadFile(lock)
	if err != nil {
		test.Fatal(err)
	}
	snapshot, err := CaptureWorkspace(test.Context(), repo, base, nil)
	if err != nil {
		test.Fatal(err)
	}
	defer snapshot.Close()
	if changes := snapshot.Diffs(); len(changes) != 2 || !strings.Contains(changes[0].Diff, "+resolved") {
		test.Fatalf("changes: %+v", changes)
	}
	if current, err := os.ReadFile(lock); err != nil || !bytes.Equal(staged, current) {
		test.Fatalf("snapshot wrote to the index being committed: %v", err)
	}
	if err := os.Remove(lock); err != nil {
		test.Fatal(err)
	}
	if _, err := CaptureWorkspace(test.Context(), repo, base, nil); !errors.Is(err, ErrWorkspaceSnapshot) {
		test.Fatalf("missing index was not rejected: %v", err)
	}
}

func TestSnapshotOutlivesPathLimitedCommit(test *testing.T) {
	repo := initBareRepo(test)
	writeCommit(test, repo, "a.go", "a\n", "base")
	// staged.go is ignored, so capture lists it only if it reads the default index.
	for name, content := range map[string]string{
		"a.go": "changed\n", "staged.go": "staged\n", ".git/info/exclude": "staged.go\n",
		".git/hooks/pre-commit": "#!/bin/sh\necho \"$GIT_INDEX_FILE\"\n",
	} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0700); err != nil {
			test.Fatal(err)
		}
	}
	runGitTest(test, repo, "add", "-f", "staged.go")
	base := NewWorkspaceProvider(repo, nil).ResolveInput(test.Context())
	// commit a.go runs its hook on a temporary index and then waits for the message.
	commit := exec.CommandContext(test.Context(), "git", "-c", "core.hooksPath=.git/hooks",
		"commit", "--allow-empty-message", "-F", "-", "a.go")
	commit.Dir = repo
	message, inErr := commit.StdinPipe()
	output, outErr := commit.StderrPipe()
	if err := errors.Join(inErr, outErr, commit.Start()); err != nil {
		test.Fatal(err)
	}
	lines := bufio.NewScanner(output)
	for lines.Scan() && !strings.HasSuffix(lines.Text(), ".lock") {
	}
	temporary := lines.Text()
	test.Setenv("GIT_INDEX_FILE", temporary)
	snapshot, err := CaptureWorkspace(test.Context(), repo, base, nil)
	if err != nil {
		test.Fatal(err)
	}
	defer snapshot.Close()
	if err := errors.Join(message.Close(), commit.Wait()); err != nil {
		test.Fatal(err)
	}
	if _, err := os.Stat(temporary); !errors.Is(err, os.ErrNotExist) {
		test.Fatalf("temporary index after the commit: %v", err)
	}
	changes := snapshot.Diffs()
	if err := snapshot.LoadSelectedContent(test.Context(), repo, changes); err != nil || len(changes) != 1 ||
		changes[0].NewFileContent != "changed\n" {
		test.Fatalf("snapshot after the commit: %+v, %v", changes, err)
	}
	os.Unsetenv("GIT_INDEX_FILE")
	staged := exec.CommandContext(test.Context(), "git", "diff", "--cached", "--name-only")
	staged.Dir = repo
	if names, err := staged.Output(); err != nil || string(names) != "staged.go\n" {
		test.Fatalf("staged after the commit: %q, %v", names, err)
	}
}

func TestStageDirectoryRejectsUnownedEntries(test *testing.T) {
	root, err := os.OpenRoot(test.TempDir())
	if err != nil {
		test.Fatal(err)
	}
	defer root.Close()
	directories := map[string]bool{".": true}
	for _, path := range []string{"pkg/sub", "pkg/sub", "pkg/other"} {
		if err := makeStageDirectory(root, directories, filepath.FromSlash(path)); err != nil {
			test.Fatal(err)
		}
	}
	if err := root.Mkdir("occupied", 0700); err != nil {
		test.Fatal(err)
	}
	if err := makeStageDirectory(root, directories, "occupied"); !errors.Is(err, os.ErrExist) {
		test.Fatalf("existing entry accepted as a new directory: %v", err)
	}
	if _, err := root.Stat("PKG"); err == nil {
		if err := makeStageDirectory(root, directories, "PKG"); !errors.Is(err, os.ErrExist) {
			test.Fatalf("directory alias accepted: %v", err)
		}
	}
}

func TestWorkspaceSnapshotIsolation(test *testing.T) {
	repo := initBareRepo(test)
	writeCommit(test, repo, "tracked.tmp", "before\n", "base")
	writeCommit(test, repo, "deleted.go", "removed\n", "delete later")
	writeCommit(test, repo, "recreated.go", "original\n", "recreate later")
	runGitTest(test, repo, "rm", "--cached", "recreated.go")
	write := func(name, content string) {
		test.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0600); err != nil {
			test.Fatal(err)
		}
	}
	write(".gitignore", "*.tmp\n")
	write("ignored.tmp", "ignored\n")
	write("added.go", "removed\n")
	write("recreated.go", "replacement\n")
	write("tracked.tmp", "after\n")
	if err := os.Remove(filepath.Join(repo, "deleted.go")); err != nil {
		test.Fatal(err)
	}
	index := func() []byte {
		test.Helper()
		data, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
		if err != nil {
			test.Fatal(err)
		}
		return data
	}
	objects := func() string {
		return gitOut(test, repo, "cat-file", "--batch-all-objects", "--batch-check=%(objectname)")
	}
	refs := func() string { return gitOut(test, repo, "show-ref") }
	beforeIndex, beforeObjects, beforeRefs := index(), objects(), refs()
	runner := gitcmd.New(1)
	base := NewWorkspaceProvider(repo, runner).ResolveInput(test.Context())
	parent := test.TempDir()
	test.Setenv("TMPDIR", parent)
	test.Setenv("TMP", parent)
	snapshot, err := CaptureWorkspace(test.Context(), repo, base, runner)
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { _ = snapshot.Close() })
	var paths []string
	for _, change := range snapshot.Diffs() {
		paths = append(paths, change.OldPath)
		if change.IsRenamed || (change.OldPath == "recreated.go" && (change.IsDeleted || change.IsNew || !strings.Contains(change.Diff, "-original") || !strings.Contains(change.Diff, "+replacement"))) {
			test.Fatalf("incorrect tracked/untracked change: %+v", change)
		}
	}
	slices.Sort(paths)
	if !slices.Equal(paths, []string{".gitignore", "added.go", "deleted.go", "recreated.go", "tracked.tmp"}) {
		test.Fatalf("workspace inventory: %v", paths)
	}
	if err := snapshot.Close(); err != nil {
		test.Fatal(err)
	}
	if _, err := os.Stat(snapshot.directory); !errors.Is(err, os.ErrNotExist) {
		test.Fatalf("snapshot not cleaned up: %v", err)
	}
	if !bytes.Equal(index(), beforeIndex) || objects() != beforeObjects || refs() != beforeRefs {
		test.Fatal("capture changed the repository index, objects or refs")
	}
	invalid := InputResolution{ResolvedBase: strings.Repeat("a", 40)}
	if _, err := CaptureWorkspace(test.Context(), repo, invalid, runner); !errors.Is(err, ErrWorkspaceSnapshot) {
		test.Fatalf("expected snapshot failure: %v", err)
	}
	ctx, cancel := context.WithCancel(test.Context())
	cancel()
	if _, err := CaptureWorkspace(ctx, repo, base, runner); !errors.Is(err, context.Canceled) {
		test.Fatalf("expected cancellation: %v", err)
	}
	if entries, err := os.ReadDir(parent); err != nil || len(entries) != 0 {
		test.Fatalf("leaked snapshot storage: %v %v", entries, err)
	}
}

func TestWorkspaceDiffUsesLiveTree(test *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		for _, unborn := range []bool{false, true} {
			name := format + "/committed"
			if unborn {
				name = format + "/unborn"
			}
			test.Run(name, func(test *testing.T) {
				repo := test.TempDir()
				runGitTest(test, repo, "init", "-q", "--object-format="+format)
				runGitTest(test, repo, "config", "user.name", "Test")
				runGitTest(test, repo, "config", "user.email", "test@example.com")
				runGitTest(test, repo, "config", "commit.gpgsign", "false")
				if !unborn {
					writeCommit(test, repo, "version.go", "package example\nconst Value = 1\n", "base")
				}
				path := filepath.Join(repo, "version.go")
				write := func(content string) {
					test.Helper()
					if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
						test.Fatal(err)
					}
				}
				write("package example\nconst Value = 2\n")
				runGitTest(test, repo, "add", "version.go")
				write("package example\nconst Value = 3\n")
				indexBefore, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
				if err != nil {
					test.Fatal(err)
				}
				provider := NewWorkspaceProvider(repo, gitcmd.New(2))
				diffs, err := provider.GetDiff(context.Background())
				if err != nil || len(diffs) != 1 {
					test.Fatalf("workspace diff: %v %v", diffs, err)
				}
				indexAfterDiff, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
				if err != nil || !bytes.Equal(indexBefore, indexAfterDiff) {
					test.Fatalf("first diff modified the index: %v\nbefore: %x\nafter: %x", err, indexBefore, indexAfterDiff)
				}
				if !strings.Contains(diffs[0].Diff, "+const Value = 3") || strings.Contains(diffs[0].Diff, "Value = 2") || !strings.Contains(diffs[0].NewFileContent, "Value = 3") {
					test.Fatalf("diff or new content used the index: %+v", diffs[0])
				}
				resolution := provider.ResolveInput(context.Background())
				if resolution.BaseIsEmpty != unborn || resolution.ResolvedHead != "" || resolution.ExactRange != "" {
					test.Fatalf("incorrect workspace identity: %+v", resolution)
				}
				if !unborn && resolution.ResolvedBase != gitOut(test, repo, "rev-parse", "HEAD") {
					test.Fatalf("base not pinned: %+v", resolution)
				}
				if unborn {
					if err := os.Remove(path); err != nil {
						test.Fatal(err)
					}
				} else {
					write("package example\nconst Value = 1\n")
				}
				diffs, err = provider.GetDiff(context.Background())
				if err != nil || len(diffs) != 0 {
					test.Fatalf("empty workspace fell back to staged content: %v %v", diffs, err)
				}
				indexAfter, err := os.ReadFile(filepath.Join(repo, ".git", "index"))
				if err != nil || !bytes.Equal(indexBefore, indexAfter) {
					test.Fatalf("empty diff modified the index: %v\nbefore: %x\nafter: %x", err, indexBefore, indexAfter)
				}
			})
		}
	}
}

func TestWorkspaceBaseRemainsFrozen(test *testing.T) {
	for _, unborn := range []bool{false, true} {
		repo := initBareRepo(test)
		if !unborn {
			writeCommit(test, repo, "version.go", "package example\nconst Value = 1\n", "base")
		}
		provider := NewWorkspaceProvider(repo, nil)
		base, err := provider.ResolveWorkspaceComparison(context.Background())
		if err != nil {
			test.Fatal(err)
		}
		writeCommit(test, repo, "version.go", "package example\nconst Value = 2\n", "advance")
		if err := os.WriteFile(filepath.Join(repo, "version.go"), []byte("package example\nconst Value = 3\n"), 0o644); err != nil {
			test.Fatal(err)
		}
		for _, selected := range []*Provider{provider, NewWorkspaceProviderWithBase(repo, base, nil)} {
			diffs, err := selected.GetDiff(context.Background())
			if err != nil || len(diffs) != 1 || strings.Contains(diffs[0].Diff, "Value = 2") {
				test.Fatalf("base moved after resolution: %v %v", diffs, err)
			}
			if selected.ResolveInput(context.Background()) != base {
				test.Fatal("manifest resolution moved after loading the diff")
			}
		}
	}
}

func TestWorkspaceBaseRejectsInvalidInputs(test *testing.T) {
	repo := initBareRepo(test)
	for _, base := range []InputResolution{{}, {ResolvedHead: "head", BaseIsEmpty: true}, {ExactRange: "base..head", BaseIsEmpty: true}, {ResolvedBase: "base", BaseIsEmpty: true}} {
		if _, err := NewWorkspaceProviderWithBase(repo, base, nil).GetDiff(context.Background()); err == nil {
			test.Fatalf("invalid base accepted: %+v", base)
		}
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewWorkspaceProvider(repo, nil).ResolveWorkspaceComparison(cancelled); !errors.Is(err, context.Canceled) {
		test.Fatalf("cancellation lost: %v", err)
	}
	branch := gitOut(test, repo, "symbolic-ref", "HEAD")
	if err := os.WriteFile(filepath.Join(repo, ".git", filepath.FromSlash(branch)), []byte(strings.Repeat("f", 40)+"\n"), 0o644); err != nil {
		test.Fatal(err)
	}
	if _, err := NewWorkspaceProvider(repo, nil).GetDiff(context.Background()); err == nil {
		test.Fatal("missing HEAD object treated as an unborn repository")
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "HEAD"), []byte(strings.Repeat("f", 40)+"\n"), 0o644); err != nil {
		test.Fatal(err)
	}
	if _, err := NewWorkspaceProvider(repo, nil).GetDiff(context.Background()); err == nil {
		test.Fatal("invalid detached HEAD treated as an unborn repository")
	}
	if _, err := NewWorkspaceProvider(repo, &gitcmd.Runner{}).GetDiff(context.Background()); err == nil {
		test.Fatal("Git runner failure treated as an unborn repository")
	}
}

func TestWorkspaceShallowHeadComparison(test *testing.T) {
	repo := initBareRepo(test)
	writeCommit(test, repo, "version.go", "package example\nconst Value = 1\n", "root")
	writeCommit(test, repo, "version.go", "package example\nconst Value = 2\n", "head")
	shallow := initBareRepo(test)
	runGitTest(test, shallow, "-c", "protocol.file.allow=always", "fetch", "--depth=1", filepath.ToSlash(repo), "HEAD")
	runGitTest(test, shallow, "checkout", "--detach", "FETCH_HEAD")
	if err := os.WriteFile(filepath.Join(shallow, "version.go"), []byte("package example\nconst Value = 3\n"), 0o644); err != nil {
		test.Fatal(err)
	}
	provider := NewWorkspaceProvider(shallow, nil)
	diffs, err := provider.GetDiff(context.Background())
	if err != nil || len(diffs) != 1 {
		test.Fatalf("shallow workspace diff: %v %v", diffs, err)
	}
	if !strings.Contains(diffs[0].Diff, "-const Value = 2") || !strings.Contains(diffs[0].Diff, "+const Value = 3") || provider.ResolveInput(context.Background()).ResolvedBase != gitOut(test, shallow, "rev-parse", "HEAD") {
		test.Fatalf("shallow workspace did not use HEAD as its base: %+v", diffs[0])
	}
}
