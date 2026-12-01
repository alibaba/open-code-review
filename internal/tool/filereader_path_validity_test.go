// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/gitcmd"
)

func TestReadLines_CommitMode_MissingPathIsStructural(t *testing.T) {
	dir := setupTestRepo(t)
	commit := getHeadCommit(t, dir)

	fr := &FileReader{RepoDir: dir, Mode: ModeCommit, Ref: commit}
	_, _, err := fr.ReadLines(context.Background(), "missing.go", 1, 10)
	if err == nil {
		t.Fatal("ReadLines(missing.go) error = nil, want a rejection")
	}
	if !errors.Is(err, ErrPathNotFound) {
		t.Fatalf("ReadLines(missing.go) error = %v, want ErrPathNotFound", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, `read file "missing.go"`) {
		t.Errorf("error = %q, want it to name the path", msg)
	}
	if !strings.Contains(msg, commit) {
		t.Errorf("error = %q, want it to name the ref", msg)
	}
	if strings.Contains(msg, "git show") || strings.Contains(msg, "exit status") {
		t.Errorf("error = %q, want no trace of the read command", msg)
	}
	if strings.Contains(msg, dir) {
		t.Errorf("error = %q, want no absolute filesystem path", msg)
	}

	// The rejection carries its details as data, so a consumer can read them
	// without parsing the message.
	var rejected *PathNotFoundError
	if !errors.As(err, &rejected) {
		t.Fatalf("error = %v, want it to carry a *PathNotFoundError", err)
	}
	if rejected.Path != "missing.go" {
		t.Errorf("rejected.Path = %q, want %q", rejected.Path, "missing.go")
	}
	if !strings.Contains(rejected.Target, commit) {
		t.Errorf("rejected.Target = %q, want it to name the ref", rejected.Target)
	}

	// The exported Read path must reach the same verdict.
	if _, err := fr.Read(context.Background(), "missing.go"); !errors.Is(err, ErrPathNotFound) {
		t.Fatalf("Read(missing.go) error = %v, want ErrPathNotFound", err)
	}
}

// TestReadLines_CommitMode_PresentAndDirectoryPathsStillRead pins the paths
// that must keep working: a file that is present, and a directory, which the
// underlying read presents as a tree listing.
func TestReadLines_CommitMode_PresentAndDirectoryPathsStillRead(t *testing.T) {
	dir := setupTestRepo(t)
	commit := getHeadCommit(t, dir)

	fr := &FileReader{RepoDir: dir, Mode: ModeCommit, Ref: commit}
	lines, total, err := fr.ReadLines(context.Background(), "hello.go", 1, 10)
	if err != nil {
		t.Fatalf("ReadLines(hello.go) error = %v, want nil", err)
	}
	if total == 0 || len(lines) == 0 {
		t.Fatalf("ReadLines(hello.go) = %d lines, want content", total)
	}

	// A directory exists in the tree, so it is present: the read keeps
	// today's behaviour and returns the tree listing.
	if _, _, err := fr.ReadLines(context.Background(), "pkg", 1, 10); err != nil {
		t.Fatalf("ReadLines(pkg) error = %v, want nil for a directory", err)
	}
}

// TestReadLines_CommitMode_GlobPathIsStructural covers a path that names no
// file: the underlying read treats it as a pathspec that matches nothing and
// yields an empty body, while the existence decision reports it as absent.
func TestReadLines_CommitMode_GlobPathIsStructural(t *testing.T) {
	dir := setupTestRepo(t)
	commit := getHeadCommit(t, dir)

	for _, path := range []string{"*.go", "hello*", "?.go", "[h]ello.go", "pkg/*"} {
		t.Run(path, func(t *testing.T) {
			fr := &FileReader{RepoDir: dir, Mode: ModeCommit, Ref: commit}
			_, _, err := fr.ReadLines(context.Background(), path, 1, 10)
			if err == nil {
				t.Fatalf("ReadLines(%q) error = nil, want a rejection", path)
			}
			if !errors.Is(err, ErrPathNotFound) {
				t.Fatalf("ReadLines(%q) error = %v, want ErrPathNotFound", path, err)
			}
		})
	}
}

// TestReadLines_CommitMode_LegitimatePathSpellings pins the path spellings
// that must keep reading exactly as before: unicode, a space, a colon,
// brackets, a leading dash, an empty file, and a path in a subdirectory.
func TestReadLines_CommitMode_LegitimatePathSpellings(t *testing.T) {
	dir := setupSpellingRepo(t)
	commit := getHeadCommit(t, dir)

	for _, path := range spellingFixturePaths() {
		t.Run(path, func(t *testing.T) {
			fr := &FileReader{RepoDir: dir, Mode: ModeCommit, Ref: commit}
			if _, _, err := fr.ReadLines(context.Background(), path, 1, 100); err != nil {
				t.Fatalf("ReadLines(%q) error = %v, want nil", path, err)
			}
		})
	}
}

// spellingFixturePaths lists one file per path spelling that must keep
// working. The colon spelling cannot exist on Windows, where ':' is not a
// valid file-name character, so it is excluded there.
func spellingFixturePaths() []string {
	paths := []string{
		"docs/云配置项.md", // allow-non-english: fixture exercises a non-ASCII path
		"we ird/space file.go",
		"we:ird/colon.txt",
		"br[ack]et.txt",
		"-weird.txt",
		"empty.txt",
		"pkg/sub/impl.go",
	}
	if runtime.GOOS == "windows" {
		paths = slices.DeleteFunc(paths, func(p string) bool { return strings.Contains(p, ":") })
	}
	return paths
}

// setupSpellingRepo builds a repository holding one file per path spelling
// that must keep working.
func setupSpellingRepo(t *testing.T) string {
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
	for _, rel := range spellingFixturePaths() {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		content := "package x\n"
		if rel == "empty.txt" {
			content = ""
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("git", "add", ".")
	run("git", "commit", "-m", "init")
	return dir
}

// TestReadLines_CommitMode_RunnerBackedMissingPathIsStructural covers the
// ref-backed decision on the runner-backed path, which is the one production
// uses: the shared runner reports the same exit status as a direct call.
func TestReadLines_CommitMode_RunnerBackedMissingPathIsStructural(t *testing.T) {
	dir := setupTestRepo(t)
	commit := getHeadCommit(t, dir)

	fr := &FileReader{RepoDir: dir, Mode: ModeCommit, Ref: commit, Runner: gitcmd.New(4)}
	_, _, err := fr.ReadLines(context.Background(), "missing.go", 1, 10)
	if !errors.Is(err, ErrPathNotFound) {
		t.Fatalf("ReadLines(missing.go) error = %v, want ErrPathNotFound", err)
	}
	if strings.Contains(err.Error(), "git show") {
		t.Errorf("error = %q, want no trace of the read command", err)
	}
}

// TestReadLines_CommitMode_CancelledContextFallsBackToRead covers the
// cancelled-context arm of the fail-open: a context that has already ended
// makes the decision impossible, and the read's own error must surface.
func TestReadLines_CommitMode_CancelledContextFallsBackToRead(t *testing.T) {
	dir := setupTestRepo(t)
	commit := getHeadCommit(t, dir)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	fr := &FileReader{RepoDir: dir, Mode: ModeCommit, Ref: commit}
	_, _, err := fr.ReadLines(ctx, "missing.go", 1, 10)
	if err == nil {
		t.Fatal("ReadLines(missing.go) error = nil, want the read's own error")
	}
	if errors.Is(err, ErrPathNotFound) {
		t.Fatalf("ReadLines(missing.go) error = %v, want the read's own error, not a rejection", err)
	}
}

func TestCancellationDuringMissingPathLookup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the git shim is a shell script")
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "lookup")
	t.Setenv("OCR_TEST_LOOKUP_MARKER", marker)
	shim := "#!/bin/sh\ncase \" $* \" in *' ls-tree '*) touch \"$OCR_TEST_LOOKUP_MARKER\"; exec sleep 30;; esac\nexit 128\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		reader := FileReader{RepoDir: dir, Mode: ModeCommit, Ref: "HEAD"}
		_, err := reader.Read(ctx, "missing")
		result <- err
	}()
	for {
		if _, err := os.Stat(marker); err == nil {
			cancel()
			break
		}
		select {
		case err := <-result:
			t.Fatalf("lookup did not start: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("read error = %v, want context.Canceled", err)
	}
}

// TestReadLines_Workspace_DanglingSymlinkIsAbsent covers a symlink inside the
// repository whose target does not exist: its own parent is inside the
// repository, so the absence is what is reported — the same class as before
// the change.
func TestReadLines_Workspace_DanglingSymlinkIsAbsent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink privileges vary on Windows")
	}
	base := t.TempDir()
	repoDir := filepath.Join(base, "repo")
	if err := os.Mkdir(repoDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "nowhere.txt"), filepath.Join(repoDir, "link.txt")); err != nil {
		t.Fatal(err)
	}

	fr := &FileReader{RepoDir: repoDir, Mode: ModeWorkspace}
	_, _, err := fr.ReadLines(context.Background(), "link.txt", 1, 10)
	if !errors.Is(err, ErrPathNotFound) {
		t.Fatalf("ReadLines(link.txt) error = %v, want ErrPathNotFound", err)
	}
}

// TestExecute_MissingFileIsStructural covers the tool layer's own message
// composition: the rejection reaches the model intact, and it is not
// re-labelled as a not-found failure.
func TestExecute_MissingFileIsStructural(t *testing.T) {
	dir := t.TempDir()
	p := NewFileRead(&FileReader{RepoDir: dir, Mode: ModeWorkspace})

	_, err := p.Execute(context.Background(), map[string]any{"file_path": "missing.txt"})
	if err == nil {
		t.Fatal("Execute(missing.txt) error = nil, want a rejection")
	}
	if !errors.Is(err, ErrPathNotFound) {
		t.Fatalf("Execute(missing.txt) error = %v, want ErrPathNotFound", err)
	}
	msg := err.Error()
	if strings.Contains(msg, "not found") {
		t.Errorf("error = %q, want the rejection not to be labelled as a not-found failure", msg)
	}
	if !strings.HasPrefix(msg, `read file "missing.txt": `) {
		t.Errorf("error = %q, want the rejection's own message", msg)
	}
	if strings.Contains(msg, dir) {
		t.Errorf("error = %q, want no absolute filesystem path", msg)
	}
}

// TestExecute_NonAbsenceFailureIsNotLabelledNotFound covers the other half of
// the message composition: a failure that is not an absence must not be
// reported as a missing file.
func TestExecute_NonAbsenceFailureIsNotLabelledNotFound(t *testing.T) {
	dir := t.TempDir()
	p := NewFileRead(&FileReader{RepoDir: dir, Mode: ModeWorkspace})

	_, err := p.Execute(context.Background(), map[string]any{"file_path": "../outside.txt"})
	if err == nil {
		t.Fatal("Execute(../outside.txt) error = nil, want an error")
	}
	if strings.Contains(err.Error(), "not found") {
		t.Errorf("error = %q, want a failure that is not an absence not to be labelled not found", err)
	}
}

// TestReadLines_CommitMode_UndecidableRefFallsBackToRead covers the
// fail-open path: when the existence decision cannot be made, the ordinary
// read proceeds and its own error surfaces — the decision must never report
// a transport failure as an absent path.
func TestReadLines_CommitMode_UndecidableRefFallsBackToRead(t *testing.T) {
	dir := setupTestRepo(t)

	fr := &FileReader{RepoDir: dir, Mode: ModeCommit, Ref: "nosuchref"}
	_, _, err := fr.ReadLines(context.Background(), "missing.go", 1, 10)
	if err == nil {
		t.Fatal("ReadLines(missing.go) error = nil, want the read's own error")
	}
	if errors.Is(err, ErrPathNotFound) {
		t.Fatalf("ReadLines(missing.go) error = %v, want the read's own error, not a rejection", err)
	}
	if !strings.Contains(err.Error(), "git cat-file") {
		t.Errorf("error = %q, want the read's own error", err)
	}
}

// TestReadLines_CommitMode_NonRepoDirFallsBackToRead covers the other
// fail-open branch: the existence decision itself fails (the directory is
// not a git repository, so git exits with a status other than 1), and the
// read's own error must surface — a transport failure must never be
// reported as an absent path.
func TestReadLines_CommitMode_NonRepoDirFallsBackToRead(t *testing.T) {
	fr := &FileReader{RepoDir: t.TempDir(), Mode: ModeCommit, Ref: "HEAD"}
	_, _, err := fr.ReadLines(context.Background(), "missing.go", 1, 10)
	if err == nil {
		t.Fatal("ReadLines(missing.go) error = nil, want the read's own error")
	}
	if errors.Is(err, ErrPathNotFound) {
		t.Fatalf("ReadLines(missing.go) error = %v, want the read's own error, not a rejection", err)
	}
	if !strings.Contains(err.Error(), "git cat-file") {
		t.Errorf("error = %q, want the read's own error", err)
	}
}

// TestReadLines_CommitMode_NoRefFallsBackToRead covers the reader without a
// ref: there is nothing to resolve the path against, so there is nothing to
// decide and the ordinary read reports what it finds.
func TestReadLines_CommitMode_NoRefFallsBackToRead(t *testing.T) {
	fr := &FileReader{RepoDir: setupTestRepo(t), Mode: ModeCommit}
	_, _, err := fr.ReadLines(context.Background(), "missing.go", 1, 10)
	if err == nil {
		t.Fatal("ReadLines(missing.go) error = nil, want the read's own error")
	}
	if errors.Is(err, ErrPathNotFound) {
		t.Fatalf("ReadLines(missing.go) error = %v, want the read's own error, not a rejection", err)
	}
}

// TestReadLines_CommitMode_DotDotPathIsStructural covers a path whose last
// segment is "..": git parses that as a revision suffix, so the underlying
// read returns the parent commit's diff rather than file content. The path
// names no file, so the existence decision reports it as absent.
func TestReadLines_CommitMode_DotDotPathIsStructural(t *testing.T) {
	dir := setupTestRepo(t)
	commit := getHeadCommit(t, dir)

	for _, path := range []string{"..", "pkg/..", "./..", "hello.go..", "./hello.go/", "./hello.go/.", "./hello.go/sub/.."} {
		t.Run(path, func(t *testing.T) {
			fr := &FileReader{RepoDir: dir, Mode: ModeCommit, Ref: commit}
			_, _, err := fr.ReadLines(context.Background(), path, 1, 10)
			if err == nil {
				t.Fatalf("ReadLines(%q) error = nil, want a rejection", path)
			}
			if !errors.Is(err, ErrPathNotFound) {
				t.Fatalf("ReadLines(%q) error = %v, want ErrPathNotFound", path, err)
			}
		})
	}
}

// TestReadLines_Workspace_MissingPathIsStructural covers the workspace
// decision: a path that is not in the working tree is rejected as a
// structural rejection, and the rejection still satisfies the existing
// workspace read contract.
func TestReadLines_Workspace_MissingPathIsStructural(t *testing.T) {
	dir := t.TempDir()

	fr := &FileReader{RepoDir: dir, Mode: ModeWorkspace}
	_, _, err := fr.ReadLines(context.Background(), "missing.txt", 1, 10)
	if err == nil {
		t.Fatal("ReadLines(missing.txt) error = nil, want a rejection")
	}
	if !errors.Is(err, ErrPathNotFound) {
		t.Fatalf("ReadLines(missing.txt) error = %v, want ErrPathNotFound", err)
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ReadLines(missing.txt) error = %v, want os.ErrNotExist to survive", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, `read file "missing.txt"`) {
		t.Errorf("error = %q, want it to name the file", msg)
	}
	if strings.Contains(msg, "resolve file") {
		t.Errorf("error = %q, want it not to read as a path-resolution failure", msg)
	}
	if strings.Contains(msg, dir) {
		t.Errorf("error = %q, want no absolute filesystem path", msg)
	}
}

// TestReadLines_Workspace_OutOfRepoDirSymlinkIsRefused covers the containment
// ordering: a path that leaves the repository through a symlinked directory
// must still be refused as out-of-repository even when the file it names does
// not exist. Today the missing file hides that escape behind a bare
// "does not exist".
func TestReadLines_Workspace_OutOfRepoDirSymlinkIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink privileges vary on Windows")
	}
	base := t.TempDir()
	repoDir := filepath.Join(base, "repo")
	if err := os.Mkdir(repoDir, 0755); err != nil {
		t.Fatal(err)
	}
	outsideDir := filepath.Join(base, "outside")
	if err := os.Mkdir(outsideDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(repoDir, "link")); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, outsideDir, "regular", "content")
	if err := os.Symlink(filepath.Join("..", "outside", "regular", "child"), filepath.Join(repoDir, "unresolved")); err != nil {
		t.Fatal(err)
	}

	fr := &FileReader{RepoDir: repoDir, Mode: ModeWorkspace}
	for _, path := range []string{"link/missing.txt", "link/missing/nested/file", "unresolved/file"} {
		_, _, err := fr.ReadLines(context.Background(), path, 1, 10)
		if err == nil || errors.Is(err, ErrPathNotFound) || !strings.Contains(err.Error(), "outside repository") {
			t.Fatalf("ReadLines(%q) error = %v, want outside repository", path, err)
		}
	}
}

func TestWorkspaceMissingComponents(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "regular", "content")
	reader := FileReader{RepoDir: dir, Mode: ModeWorkspace}
	for _, path := range []string{"regular/child", "regular/nested/file", "missing/nested/file"} {
		_, err := reader.Read(context.Background(), path)
		if !errors.Is(err, ErrPathNotFound) || !errors.Is(err, os.ErrNotExist) {
			t.Errorf("Read(%q) = %v, want structural rejection", path, err)
		}
	}
}

func TestNearestAncestorResolvesLinkBeforeParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink privileges vary on Windows")
	}
	dir := t.TempDir()
	base := filepath.Join(dir, "base")
	if err := os.MkdirAll(filepath.Join(base, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "subdir"), filepath.Join(dir, "hop")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("hop/../missing", filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	got, err := nearestResolvedAncestor(filepath.Join(dir, "alias"))
	if err != nil || got != want {
		t.Fatalf("nearest ancestor = %q, %v; want %q", got, err, want)
	}
}

func TestReadAtRefLiteralTreeLookup(t *testing.T) {
	dir := setupTestRepo(t)
	base := getHeadCommit(t, dir)
	writeTestFile(t, dir, "--", "sibling\n")
	comparisonGit(t, dir, "add", "--", "--")
	comparisonGit(t, dir, "commit", "-m", "Add double-dash sibling")
	head := getHeadCommit(t, dir)

	for _, tc := range []struct{ name, ref, env string }{
		{"glob environment", base, "GIT_GLOB_PATHSPECS"},
		{"double-dash sibling", head, ""},
		{"case-insensitive environment with sibling", head, "GIT_ICASE_PATHSPECS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.env != "" {
				t.Setenv(tc.env, "1")
			}
			reader := FileReader{RepoDir: dir, Ref: tc.ref, Mode: ModeCommit}
			lines, _, err := reader.ReadLines(t.Context(), "pkg", 1, 10)
			if err != nil || !slices.Contains(lines, "util.go") {
				t.Fatalf("ReadLines(pkg) = %q, %v; want directory containing util.go", lines, err)
			}
			for _, missing := range []string{"missing.go", "p*", "PKG"} {
				if _, err := reader.Read(t.Context(), missing); !errors.Is(err, ErrPathNotFound) {
					t.Errorf("Read(%q) = %v; want ErrPathNotFound", missing, err)
				}
			}
		})
	}
}

func TestReadPrecomposedTreeName(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Git precomposes file names on macOS")
	}
	dir := setupTestRepo(t)
	comparisonGit(t, dir, "config", "core.precomposeUnicode", "true")
	if err := os.Mkdir(filepath.Join(dir, "caf\u00e9"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, dir, "caf\u00e9/item", "content")
	comparisonGit(t, dir, "add", ".")
	comparisonGit(t, dir, "commit", "-m", "Add directory")
	path := "cafe\u0301"
	want, err := exec.Command("git", "-C", dir, "show", "HEAD:"+path, "--").Output()
	if err != nil {
		t.Skipf("Git does not compose the directory argument: %v", err)
	}
	reader := FileReader{RepoDir: dir, Mode: ModeCommit, Ref: "HEAD"}
	got, err := reader.Read(context.Background(), path)
	if err != nil || got != string(want) {
		t.Fatalf("read directory = %q, %v; want %q", got, err, want)
	}
}

func TestUnreadableGitObjectIsNotAMissingPath(t *testing.T) {
	for _, object := range []string{"HEAD^{tree}", "HEAD:pkg", "HEAD:pkg/util.go"} {
		t.Run(object, func(t *testing.T) {
			dir := setupTestRepo(t)
			output, err := exec.Command("git", "-C", dir, "rev-parse", "--verify", object).Output()
			if err != nil {
				t.Fatal(err)
			}
			oid := strings.TrimSpace(string(output))
			if err := os.Rename(filepath.Join(dir, ".git", "objects", oid[:2], oid[2:]), filepath.Join(dir, "unavailable")); err != nil {
				t.Fatal(err)
			}
			reader := FileReader{RepoDir: dir, Mode: ModeCommit, Ref: "HEAD"}
			_, err = reader.Read(context.Background(), "pkg/util.go")
			if err == nil || errors.Is(err, ErrPathNotFound) {
				t.Fatalf("unavailable %s: got %v, want read error", object, err)
			}
		})
	}
}

func TestFileReader_GitInvocationCount(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the git shim is a shell script")
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found in PATH")
	}

	dir := setupTestRepo(t)
	commit := getHeadCommit(t, dir)

	shimDir := t.TempDir()
	logPath := filepath.Join(shimDir, "git.log")
	shim := filepath.Join(shimDir, "git")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"" + logPath + "\"\nexec \"" + realGit + "\" \"$@\"\n"
	if err := os.WriteFile(shim, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	for _, runner := range []*gitcmd.Runner{nil, gitcmd.New(4)} {
		reader := FileReader{RepoDir: dir, Mode: ModeCommit, Ref: commit, Runner: runner}
		for _, path := range []string{"hello.go", "missing.go"} {
			for _, full := range []bool{false, true} {
				if err := os.WriteFile(logPath, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				var err error
				if full {
					_, err = reader.Read(context.Background(), path)
				} else {
					_, _, err = reader.ReadLines(context.Background(), path, 1, 10)
				}
				log, logErr := os.ReadFile(logPath)
				if logErr != nil {
					t.Fatal(logErr)
				}
				commands := strings.Split(strings.TrimSuffix(string(log), "\n"), "\n")
				if path == "hello.go" {
					if err != nil || len(commands) != 1 || !strings.Contains(commands[0], "cat-file blob") {
						t.Fatalf("read %q: commands %q, error %v; want a single blob read", path, commands, err)
					}
				} else if !errors.Is(err, ErrPathNotFound) || len(commands) != 2 || !strings.Contains(commands[1], "ls-tree") {
					t.Fatalf("read %q: commands %q, error %v; want confirmed absence", path, commands, err)
				}
			}
		}
	}
}
