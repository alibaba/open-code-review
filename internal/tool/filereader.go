// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	gitpath "path"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/pathutil"
)

// ReviewMode represents the active review mode.
type ReviewMode int

const (
	// ModeWorkspace reads files from the current working tree.
	ModeWorkspace ReviewMode = iota
	// ModeRange reads files as they exist at a specific git ref (--to value).
	ModeRange
	// ModeCommit reads files as they exist at a specific commit hash.
	ModeCommit
	ModeEmpty
)

// ParseReviewMode returns the correct ReviewMode based on provided flag values.
func ParseReviewMode(from, to, commit string) ReviewMode {
	if commit != "" {
		return ModeCommit
	}
	if from != "" && to != "" {
		return ModeRange
	}
	return ModeWorkspace
}

// RefValue returns the git ref that should be used for reading file contents
// in range or commit mode. Returns ("", false) for workspace mode.
func (m ReviewMode) RefValue(toRef, commit string) (string, bool) {
	switch m {
	case ModeRange:
		return toRef, true
	case ModeCommit:
		return commit, true
	default:
		return "", false
	}
}

// FileReader resolves file contents according to the active review mode.
type FileReader struct {
	RepoDir string
	Mode    ReviewMode
	// Ref is the git ref to use for ModeRange (--to) or ModeCommit (--commit).
	// Empty for ModeWorkspace.
	Ref    string
	Runner *gitcmd.Runner
}

// Read returns the full content of a file path (relative to RepoDir),
// resolved according to the active review mode.
// - Workspace: reads directly from the filesystem.
// - Range / Commit: reads the object at the given ref.
func (fr *FileReader) Read(ctx context.Context, path string) (string, error) {
	switch fr.Mode {
	case ModeEmpty:
		return "", &PathNotFoundError{Path: path, Target: "in the empty tree"}
	case ModeWorkspace:
		return fr.readFromDisk(path)
	case ModeRange, ModeCommit:
		var content string
		err := fr.readAtRef(ctx, path, func(stdout io.Reader) error {
			data, err := io.ReadAll(stdout)
			content = string(data)
			return err
		})
		if err != nil {
			return "", err
		}
		return content, nil
	default:
		return fr.readFromDisk(path)
	}
}

func (fr *FileReader) readFromDisk(path string) (string, error) {
	fullPath, err := fr.resolveWorkspacePath(path)
	if err != nil {
		return "", err
	}
	content, err := os.ReadFile(fullPath)
	if err != nil {
		return "", fmt.Errorf("read file %q: %w", path, err)
	}
	return string(content), nil
}

func (fr *FileReader) resolveWorkspacePath(path string) (string, error) {
	repoRoot, err := pathutil.CanonicalPath(fr.RepoDir)
	if err != nil {
		return "", fmt.Errorf("resolve repository path %q: %w", fr.RepoDir, err)
	}

	fullPath := filepath.Join(repoRoot, path)
	if !pathutil.WithinBase(repoRoot, fullPath) {
		return "", fmt.Errorf("file path %q is outside repository", path)
	}

	resolvedPath, pathErr := filepath.EvalSymlinks(fullPath)
	err = pathErr
	if missingPathComponent(err) && fullPath != repoRoot {
		resolvedPath, err = nearestResolvedAncestor(filepath.Dir(fullPath))
	}
	if err != nil {
		return "", fmt.Errorf("resolve file %q: %w", path, err)
	}
	if !pathutil.WithinBase(repoRoot, resolvedPath) {
		return "", fmt.Errorf("file path %q is outside repository", path)
	}
	if pathErr != nil {
		return "", pathNotFoundInWorkspace(path, pathErr)
	}
	info, err := os.Stat(resolvedPath)
	if err != nil {
		return "", fmt.Errorf("stat file %q: %w", path, err)
	}
	if err := validateWorkspaceFileMode(path, info.Mode()); err != nil {
		return "", err
	}
	return resolvedPath, nil
}

func missingPathComponent(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

func nearestResolvedAncestor(path string) (string, error) {
	for links := 0; ; {
		path = trimTrailingSeparators(path)
		dir, _ := filepath.Split(path)
		dir = trimTrailingSeparators(dir)
		resolved, err := filepath.EvalSymlinks(path)
		if !missingPathComponent(err) || dir == path {
			return resolved, err
		}
		target, linkErr := os.Readlink(path)
		if missingPathComponent(linkErr) {
			path = dir
			continue
		}
		if linkErr != nil {
			return "", linkErr
		}
		links++
		if links > 40 {
			return "", fmt.Errorf("too many symbolic links")
		}
		if !filepath.IsAbs(target) {
			parent, err := filepath.EvalSymlinks(dir)
			if err != nil {
				return "", err
			}
			target = parent + string(filepath.Separator) + target
		}
		path = target
	}
}

func trimTrailingSeparators(path string) string {
	rootLen := len(filepath.VolumeName(path)) + 1
	for len(path) > rootLen && os.IsPathSeparator(path[len(path)-1]) {
		path = path[:len(path)-1]
	}
	return path
}

func validateWorkspaceFileMode(path string, mode os.FileMode) error {
	// Opening a FIFO can block before a reader is available to observe cancellation.
	if mode&os.ModeNamedPipe != 0 {
		return fmt.Errorf("file %q is a named pipe", path)
	}
	return nil
}

func (fr *FileReader) readAtRef(parent context.Context, path string, consume func(io.Reader) error) error {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	runner := fr.Runner
	if runner == nil {
		runner = gitcmd.New(1)
	}
	spec := fr.Ref + ":" + path
	readErr := runner.Stream(ctx, fr.RepoDir, consume, "cat-file", "blob", "--", spec)
	if readErr == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if fr.Ref != "" && ctx.Err() == nil && errors.As(readErr, &exitErr) {
		kind, err := fr.lookupTreeEntry(ctx, runner, path)
		if err == nil {
			switch kind {
			case "":
				return pathNotFoundAtRef(path, fr.Ref)
			case "tree", "commit":
				return runner.Stream(ctx, fr.RepoDir, consume, "-c", "core.quotepath=false", "show", "--end-of-options", spec, "--")
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return fmt.Errorf("git cat-file %s: %w", spec, readErr)
}

func (fr *FileReader) lookupTreeEntry(ctx context.Context, runner *gitcmd.Runner, path string) (string, error) {
	if strings.HasPrefix(path, "./") {
		directory := strings.HasSuffix(path, "/") || strings.HasSuffix(path, "/.") || strings.HasSuffix(path, "/..")
		path = gitpath.Clean(path)
		if path == "." {
			path = ""
		} else if directory {
			path += "/"
		}
	}
	if path == "" {
		return "tree", nil
	}
	tree := fr.Ref
	for {
		name, rest, nested := strings.Cut(path, "/")
		if name == "" || name == "." || name == ".." {
			_, err := runner.Output(ctx, fr.RepoDir, "ls-tree", "--full-tree", "--end-of-options", tree, "--", ":(top,literal)..")
			return "", err
		}
		entries, err := runner.Output(ctx, fr.RepoDir, "--literal-pathspecs", "ls-tree", "-z", "--full-tree", "--end-of-options", tree, "--", name)
		if err != nil {
			return "", err
		}
		if len(entries) == 0 {
			return "", nil
		}
		record := string(entries)
		metadata, _, ok := strings.Cut(record, "\t")
		if !ok || strings.Count(record, "\x00") != 1 {
			return "", fmt.Errorf("unexpected ls-tree result for %q", name)
		}
		_, object, _ := strings.Cut(metadata, " ")
		kind, oid, _ := strings.Cut(object, " ")
		if !nested {
			return kind, nil
		}
		if kind != "tree" {
			return "", nil
		}
		if rest == "" {
			return kind, nil
		}
		tree, path = oid, rest
	}
}

// ReadLines returns a window of lines from the file plus the total line count.
// startLine is 1-based; maxLines is the maximum number of lines to collect.
func (fr *FileReader) ReadLines(ctx context.Context, path string, startLine, maxLines int) ([]string, int, error) {
	switch fr.Mode {
	case ModeEmpty:
		return nil, 0, &PathNotFoundError{Path: path, Target: "in the empty tree"}
	case ModeWorkspace:
		return fr.readLinesFromDisk(path, startLine, maxLines)
	case ModeRange, ModeCommit:
		var lines []string
		var total int
		err := fr.readAtRef(ctx, path, func(stdout io.Reader) error {
			var err error
			lines, total, err = scanLines(stdout, startLine, maxLines)
			return err
		})
		if err != nil {
			return nil, 0, err
		}
		return lines, total, nil
	default:
		return fr.readLinesFromDisk(path, startLine, maxLines)
	}
}

// scanLines reads from r line by line, collecting at most maxLines lines
// starting from startLine (1-based), while counting the total number of lines.
// The behavior matches strings.Split(content, "\n") for trailing-newline files.
func scanLines(r io.Reader, startLine, maxLines int) ([]string, int, error) {
	br := bufio.NewReader(r)
	var collected []string
	lineNum := 0
	lastHadNewline := false

	for {
		line, err := br.ReadString('\n')
		if len(line) > 0 {
			lineNum++
			lastHadNewline = line[len(line)-1] == '\n'
			trimmed := strings.TrimSuffix(line, "\n")
			trimmed = strings.TrimSuffix(trimmed, "\r")
			if lineNum >= startLine && len(collected) < maxLines {
				collected = append(collected, trimmed)
			}
		}
		if err != nil {
			if err != io.EOF {
				return nil, 0, err
			}
			break
		}
	}

	if lastHadNewline {
		lineNum++
		if lineNum >= startLine && len(collected) < maxLines {
			collected = append(collected, "")
		}
	}

	return collected, lineNum, nil
}

func (fr *FileReader) readLinesFromDisk(path string, startLine, maxLines int) ([]string, int, error) {
	fullPath, err := fr.resolveWorkspacePath(path)
	if err != nil {
		return nil, 0, err
	}
	f, err := os.Open(fullPath)
	if err != nil {
		return nil, 0, fmt.Errorf("read file %q: %w", path, err)
	}
	defer f.Close()

	return scanLines(f, startLine, maxLines)
}
