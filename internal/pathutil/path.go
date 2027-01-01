// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package pathutil

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// CanonicalPath returns an absolute path with symlinks resolved.
func CanonicalPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// WithinBase reports whether target is base itself or contained under base.
func WithinBase(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		rel = ".."
	}
	if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))) {
		return true
	}

	return sameFileWithinBase(base, target)
}

func sameFileWithinBase(base, target string) bool {
	if !filepath.IsAbs(base) || !filepath.IsAbs(target) {
		return false
	}
	baseInfo, err := os.Stat(base)
	if err != nil {
		return false
	}
	for cur := target; ; {
		info, err := os.Stat(cur)
		if err == nil && os.SameFile(baseInfo, info) {
			return true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false
		}
		cur = parent
	}
}

// Outside character classes, escaped '*' and '?' are likely Windows path
// separators before wildcards: neither character is legal in a Windows name.
const plausibleEscapes = `[]{}\!,/`

func patternBackslashIssue(pattern string) bool {
	inClass, classFirst, negationUsed, escaped := false, false, false, false
	for _, char := range pattern {
		if escaped {
			if !inClass && !strings.ContainsRune(plausibleEscapes, char) {
				return true
			}
			escaped = false
			classFirst = false
			continue
		}
		switch char {
		case '\\':
			escaped = true
		case '[':
			if !inClass {
				inClass, classFirst, negationUsed = true, true, false
			}
		case '^', '!':
			// One negation right after '[' keeps a following ']' literal;
			// a second '^'/'!' is an ordinary class member.
			if classFirst && !negationUsed {
				negationUsed = true
			} else {
				classFirst = false
			}
		case ']':
			if classFirst {
				classFirst = false
			} else {
				inClass = false
			}
		default:
			classFirst = false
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
