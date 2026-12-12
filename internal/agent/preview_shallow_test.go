// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// previewGitEnv neutralizes the developer's git config and pins a fixture
// identity, so fixture commits never depend on a signing directive or a
// missing user.name in the environment running the tests.
func previewGitEnv(t *testing.T) []string {
	t.Helper()
	return append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
}

// runPreviewGit runs a git command in dir and fails the test on error,
// returning its combined output for callers that need to read a SHA back.
func runPreviewGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = previewGitEnv(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// writePreviewFile writes a fixture file that a later commit can capture.
func writePreviewFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// TestPreviewCommitShallowBoundary pins Preview to the same comparison
// resolution a real run performs before loading diffs. Git renders a shallow
// boundary commit as a root, so a diff loaded without that resolve reports
// unchanged files as added. The preview must instead fail with the comparison
// error, keep previewing a genuine root commit against the empty tree, keep
// working on a shallow workspace with a readable HEAD, and report only the
// real change once the clone is deepened.
func TestPreviewCommitShallowBoundary(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	source := t.TempDir()
	runPreviewGit(t, source, "init")
	runPreviewGit(t, source, "config", "user.email", "t@t")
	runPreviewGit(t, source, "config", "user.name", "t")
	writePreviewFile(t, filepath.Join(source, "kept.go"), "package demo\n")
	writePreviewFile(t, filepath.Join(source, "changed.go"), "package demo\n")
	runPreviewGit(t, source, "add", "kept.go", "changed.go")
	runPreviewGit(t, source, "commit", "-m", "base")
	root := runPreviewGit(t, source, "rev-parse", "HEAD")
	writePreviewFile(t, filepath.Join(source, "changed.go"), "package demo\n\nconst Value = 1\n")
	runPreviewGit(t, source, "commit", "-am", "edit")

	// A genuine root commit previews against the empty tree: both files are
	// added, and the comparison resolve must keep accepting it.
	rootPreview, err := Preview(context.Background(), Args{RepoDir: source, Commit: root})
	if err != nil {
		t.Fatalf("root commit preview error: %v", err)
	}
	if rootPreview.TotalFiles != 2 {
		t.Fatalf("root commit total_files = %d, want 2 added files: %+v", rootPreview.TotalFiles, rootPreview.Entries)
	}
	for _, entry := range rootPreview.Entries {
		if entry.Status != "added" {
			t.Errorf("root commit entry %s status = %q, want added", entry.Path, entry.Status)
		}
	}

	// A depth-one clone hides the parent of HEAD behind the shallow boundary.
	shallow := filepath.Join(t.TempDir(), "shallow")
	origin := filepath.ToSlash(source)
	runPreviewGit(t, source, "-c", "protocol.file.allow=always",
		"clone", "--no-local", "--depth=1", origin, shallow)

	// The boundary must fail the preview with the same comparison error the
	// review path reports, not list the whole tree as added.
	_, err = Preview(context.Background(), Args{RepoDir: shallow, Commit: "HEAD"})
	if err == nil {
		t.Fatal("shallow boundary commit previewed successfully; want a comparison parent error")
	}
	if !strings.Contains(err.Error(), "comparison parent") {
		t.Fatalf("shallow boundary preview error = %v, want a comparison parent error", err)
	}

	// Workspace previews keep working with a readable shallow HEAD.
	workspacePreview, err := Preview(context.Background(), Args{RepoDir: shallow})
	if err != nil {
		t.Fatalf("workspace preview error on a shallow clone: %v", err)
	}
	if workspacePreview.TotalFiles != 0 {
		t.Fatalf("workspace preview total_files = %d, want 0 on a clean shallow clone: %+v",
			workspacePreview.TotalFiles, workspacePreview.Entries)
	}

	// Deepening by one commit reveals the parent; the preview then reports
	// only the real change.
	runPreviewGit(t, shallow, "-c", "protocol.file.allow=always", "fetch", "--deepen=1", "origin")
	deepenedPreview, err := Preview(context.Background(), Args{RepoDir: shallow, Commit: "HEAD"})
	if err != nil {
		t.Fatalf("deepened preview error: %v", err)
	}
	if deepenedPreview.TotalFiles != 1 {
		t.Fatalf("deepened total_files = %d, want 1 modified file: %+v", deepenedPreview.TotalFiles, deepenedPreview.Entries)
	}
	entry := deepenedPreview.Entries[0]
	if entry.Path != "changed.go" || entry.Status != "modified" {
		t.Fatalf("deepened entry = %+v, want changed.go modified", entry)
	}
}
