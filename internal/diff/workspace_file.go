// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/pathutil"
)

var errWorkspaceFileTooLarge = fmt.Errorf("untracked workspace file exceeds the %d MiB capture limit", model.MaxUntrackedFileBytes>>20)

func readWorkspaceFileForDiff(repoDir, relPath string) ([]byte, error) {
	return readWorkspaceFileForDiffWithLimit(repoDir, relPath, 0)
}

func readWorkspaceFileForDiffWithLimit(repoDir, relPath string, maxSize int64) ([]byte, error) {
	repoRoot, err := pathutil.CanonicalPath(repoDir)
	if err != nil {
		return nil, fmt.Errorf("resolve repository path %q: %w", repoDir, err)
	}
	if filepath.IsAbs(relPath) {
		return nil, fmt.Errorf("file path %q must be relative, not absolute", relPath)
	}

	fullPath := filepath.Join(repoRoot, relPath)
	if !pathutil.WithinBase(repoRoot, fullPath) {
		return nil, fmt.Errorf("file path %q is outside repository", relPath)
	}

	parent, err := pathutil.CanonicalPath(filepath.Dir(fullPath))
	if err != nil {
		return nil, fmt.Errorf("resolve parent path for %q: %w", relPath, err)
	}
	if !pathutil.WithinBase(repoRoot, parent) {
		return nil, fmt.Errorf("file path %q is outside repository", relPath)
	}

	info, err := os.Lstat(fullPath)
	if err != nil {
		return nil, fmt.Errorf("stat file %q: %w", relPath, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("file path %q is a directory", relPath)
	}
	if info.Mode()&os.ModeNamedPipe != 0 {
		return nil, fmt.Errorf("file path %q is a named pipe", relPath)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(fullPath)
		if err != nil {
			return nil, fmt.Errorf("read symlink %q: %w", relPath, err)
		}
		return []byte(target), nil
	}
	if maxSize > 0 && info.Size() > maxSize {
		return nil, errWorkspaceFileTooLarge
	}

	resolvedPath, err := pathutil.CanonicalPath(fullPath)
	if err != nil {
		return nil, fmt.Errorf("resolve file %q: %w", relPath, err)
	}
	if !pathutil.WithinBase(repoRoot, resolvedPath) {
		return nil, fmt.Errorf("file path %q is outside repository", relPath)
	}
	f, err := os.Open(resolvedPath)
	if err != nil {
		return nil, fmt.Errorf("read file %q: %w", relPath, err)
	}
	defer f.Close()

	if err := pathutil.VerifyFileWithinBase(repoRoot, resolvedPath, f); err != nil {
		if errors.Is(err, pathutil.ErrOutsideBase) {
			return nil, fmt.Errorf("file path %q is outside repository", relPath)
		}
		return nil, fmt.Errorf("verify file %q: %w", relPath, err)
	}

	openInfo, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat file %q: %w", relPath, err)
	}
	if openInfo.IsDir() {
		return nil, fmt.Errorf("file path %q is a directory", relPath)
	}
	if openInfo.Mode()&os.ModeNamedPipe != 0 {
		return nil, fmt.Errorf("file path %q is a named pipe", relPath)
	}
	if maxSize > 0 && openInfo.Size() > maxSize {
		return nil, errWorkspaceFileTooLarge
	}

	var r io.Reader = f
	if maxSize > 0 {
		r = io.LimitReader(f, maxSize+1)
	}
	content, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read file %q: %w", relPath, err)
	}
	if maxSize > 0 && int64(len(content)) > maxSize {
		return nil, errWorkspaceFileTooLarge
	}
	return content, nil
}
