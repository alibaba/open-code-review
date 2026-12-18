// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package pathutil

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// ErrOutsideBase indicates that an opened file handle escaped the confinement base.
var ErrOutsideBase = errors.New("path escapes base directory")

// CanonicalPath returns an absolute path with symlinks resolved.
func CanonicalPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return canonicalPath(abs)
}

// WithinBase reports whether target is base itself or contained under base.
func WithinBase(base, target string) bool {
	_, ok := relWithinBase(base, target)
	return ok
}

func relWithinBase(base, target string) (string, bool) {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		rel = ".."
	}
	if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))) {
		return rel, true
	}

	return sameFileRelWithinBase(base, target)
}

func sameFileRelWithinBase(base, target string) (string, bool) {
	if !filepath.IsAbs(base) || !filepath.IsAbs(target) {
		return "", false
	}
	baseInfo, err := os.Stat(base)
	if err != nil {
		return "", false
	}
	var parts []string
	for cur := target; ; {
		info, err := os.Stat(cur)
		if err == nil && os.SameFile(baseInfo, info) {
			if len(parts) == 0 {
				return ".", true
			}
			slices.Reverse(parts)
			return filepath.Join(parts...), true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", false
		}
		parts = append(parts, filepath.Base(cur))
		cur = parent
	}
}

// verifyFileWithinBaseRoot anchors the post-open Lstat inside os.OpenRoot so an
// intermediate directory symlink swap between CanonicalPath and Lstat cannot
// resolve outside base.
func verifyFileWithinBaseRoot(base, expectedPath string, f *os.File) error {
	if f == nil {
		return os.ErrInvalid
	}
	openInfo, err := f.Stat()
	if err != nil {
		return err
	}
	canonBase, err := CanonicalPath(base)
	if err != nil {
		return err
	}
	recheck, err := CanonicalPath(expectedPath)
	if err != nil {
		return err
	}
	rel, ok := relWithinBase(canonBase, recheck)
	if !ok {
		return ErrOutsideBase
	}
	root, err := os.OpenRoot(canonBase)
	if err != nil {
		return err
	}
	defer root.Close()
	pathInfo, err := root.Lstat(rel)
	if err != nil {
		var errno syscall.Errno
		if errors.As(err, &errno) {
			return err
		}
		return fmt.Errorf("%w: %w", ErrOutsideBase, err)
	}
	if pathInfo.Mode()&os.ModeSymlink != 0 || !os.SameFile(openInfo, pathInfo) {
		return ErrOutsideBase
	}
	return nil
}

// Outside character classes, escaped '*' and '?' are likely Windows path
// separators before wildcards: neither character is legal in a Windows name.
const plausibleEscapes = `[]{}\!,/`

func patternBackslashIssue(pattern string) bool {
	inClass, escaped := false, false
	for _, char := range pattern {
		if escaped {
			if !inClass && !strings.ContainsRune(plausibleEscapes, char) {
				return true
			}
			escaped = false
			continue
		}
		switch char {
		case '\\':
			escaped = true
		case '[':
			inClass = true
		case ']':
			inClass = false
		}
	}
	return escaped
}

// WarnPatternBackslashes flags likely Windows separators without rewriting
// patterns, since a backslash may be an intentional glob escape.
func WarnPatternBackslashes(w io.Writer, goos, origin string, patterns []string) {
	if goos != "windows" {
		return
	}
	for _, pattern := range patterns {
		if !patternBackslashIssue(pattern) {
			continue
		}
		fmt.Fprintf(w, "[ocr] WARNING: %s pattern %q contains backslashes. Glob patterns treat '\\' as an escape. If you intended a path separator, use '/' instead.\n", origin, pattern)
	}
}
