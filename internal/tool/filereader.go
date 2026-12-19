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
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/model"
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
	Ref     string
	Runner  *gitcmd.Runner
	Omitted model.SnapshotOmissions
}

type FileReadPathError struct {
	message string
	cause   error
}

func (err *FileReadPathError) Error() string { return err.message }
func (err *FileReadPathError) Unwrap() error { return err.cause }

func missingFile(path, target string, cause error) error {
	return &FileReadPathError{message: fmt.Sprintf("file %q does not exist in %s.", path, target), cause: cause}
}

func directoryReadError(path string) error {
	return &FileReadPathError{message: fmt.Sprintf("%q is a directory; file_read does not support directories.", path)}
}

func isGitTreeRoot(path string) bool {
	return path == "." || path == "./"
}

func (fr *FileReader) Read(ctx context.Context, path string) (string, error) {
	var content strings.Builder
	err := fr.read(ctx, path, func(source io.Reader) error {
		_, err := io.Copy(&content, source)
		return err
	})
	if err != nil {
		return "", err
	}
	return content.String(), nil
}

func (fr *FileReader) read(ctx context.Context, path string, consume func(io.Reader) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := fr.Omitted.ReadError(path); err != nil {
		return &FileReadPathError{message: err.Error(), cause: err}
	}
	switch fr.Mode {
	case ModeEmpty:
		if isGitTreeRoot(path) {
			return directoryReadError(path)
		}
		return missingFile(path, "the empty tree", os.ErrNotExist)
	case ModeCommit, ModeRange:
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return fr.readGitBlob(ctx, path, consume)
	}
	err := fr.readWorkspace(path, consume)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (fr *FileReader) readWorkspace(path string, consume func(io.Reader) error) error {
	repoRoot, fullPath, err := fr.resolveWorkspacePath(path)
	if err != nil {
		return err
	}
	file, err := os.Open(fullPath)
	if err != nil {
		return fmt.Errorf("read file %q: %w", path, err)
	}
	defer file.Close()

	if err := pathutil.VerifyFileWithinBase(repoRoot, fullPath, file); err != nil {
		if errors.Is(err, pathutil.ErrOutsideBase) {
			return fmt.Errorf("file path %q is outside repository", path)
		}
		return fmt.Errorf("verify file %q: %w", path, err)
	}
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("stat file %q: %w", path, err)
	}
	if err := validateWorkspaceFileMode(path, info.Mode()); err != nil {
		return err
	}
	return consume(file)
}

func (fr *FileReader) resolveWorkspacePath(path string) (string, string, error) {
	repoRoot, err := pathutil.CanonicalPath(fr.RepoDir)
	if err != nil {
		return "", "", fmt.Errorf("resolve repository path %q: %w", fr.RepoDir, err)
	}

	fullPath := filepath.Join(repoRoot, path)
	if !pathutil.WithinBase(repoRoot, fullPath) {
		return "", "", fmt.Errorf("file path %q is outside repository", path)
	}

	resolvedPath, err := pathutil.CanonicalPath(fullPath)
	if err != nil {
		if isPathLookupMiss(err) {
			return "", "", workspaceMissingError(repoRoot, fullPath, path, err)
		}
		return "", "", fmt.Errorf("resolve file %q: %w", path, err)
	}
	if !pathutil.WithinBase(repoRoot, resolvedPath) {
		return "", "", fmt.Errorf("file path %q is outside repository", path)
	}
	info, err := os.Stat(resolvedPath)
	if err != nil {
		return "", "", fmt.Errorf("stat file %q: %w", path, err)
	}
	if err := validateWorkspaceFileMode(path, info.Mode()); err != nil {
		return "", "", err
	}
	return repoRoot, resolvedPath, nil
}

func isPathLookupMiss(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

func workspaceMissingError(root, fullPath, path string, cause error) error {
	for current := fullPath; ; current = filepath.Dir(current) {
		_, err := os.Lstat(current)
		if isPathLookupMiss(err) && current != root {
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect %q: %w", path, err)
		}
		ancestor, err := pathutil.CanonicalPath(current)
		if err != nil {
			return fmt.Errorf("resolve %q: %w", path, err)
		}
		if !pathutil.WithinBase(root, ancestor) {
			return fmt.Errorf("file path %q is outside repository", path)
		}
		return missingFile(path, "the working tree", errors.Join(os.ErrNotExist, cause))
	}
}

func validateWorkspaceFileMode(path string, mode os.FileMode) error {
	if mode.IsDir() {
		return directoryReadError(path)
	}
	// Opening a FIFO can block before a reader is available to observe cancellation.
	if mode&os.ModeNamedPipe != 0 {
		return fmt.Errorf("file %q is a named pipe", path)
	}
	return nil
}

func (fr *FileReader) readGitBlob(ctx context.Context, path string, consume func(io.Reader) error) error {
	if fr.Ref == "" {
		return errors.New("file read requires a revision")
	}
	runner := fr.Runner
	if runner == nil {
		runner = gitcmd.New(1)
	}
	object := fr.Ref + ":" + path
	root := isGitTreeRoot(path)
	if root {
		object = fr.Ref + ":"
	}
	readErr := runner.Stream(ctx, fr.RepoDir, consume, "cat-file", "blob", "--end-of-options", object)
	if readErr == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if !errors.As(readErr, &exitErr) && !errors.Is(readErr, gitcmd.ErrAnalysisGitRead) {
		return fmt.Errorf("read %s: %w", object, readErr)
	}
	if !root {
		kind, diagnostic, err := runner.RunSplit(ctx, fr.RepoDir, "--literal-pathspecs", "ls-tree", "--full-tree", "--format=%(objecttype)", "--end-of-options", fr.Ref, "--", strings.TrimSuffix(path, "/"))
		if err != nil {
			return fmt.Errorf("inspect %s: %w: %s", object, err, strings.TrimSpace(diagnostic))
		}
		switch kind {
		case "":
			return missingFile(path, "revision "+fr.Ref, os.ErrNotExist)
		case "tree\n":
		default:
			return fmt.Errorf("read %s: %w", object, readErr)
		}
	}
	err := runner.Stream(ctx, fr.RepoDir, func(source io.Reader) error {
		_, err := io.Copy(io.Discard, source)
		return err
	}, "cat-file", "tree", "--end-of-options", object)
	if err != nil {
		return fmt.Errorf("inspect %s: %w", object, err)
	}
	return directoryReadError(path)
}

// ReadLines returns a window of lines from the file plus the total line count.
// startLine is 1-based; maxLines is the maximum number of lines to collect.
func (fr *FileReader) ReadLines(ctx context.Context, path string, startLine, maxLines int) ([]string, int, error) {
	var lines []string
	var total int
	err := fr.read(ctx, path, func(source io.Reader) error {
		var err error
		lines, total, err = scanLines(source, startLine, maxLines)
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	return lines, total, nil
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
