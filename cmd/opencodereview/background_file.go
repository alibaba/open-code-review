// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	backgroundSoftLimit    = 2000
	backgroundHardLimit    = 8000
	backgroundOpenTag      = "<ocr_user_background>"
	backgroundCloseTag     = "</ocr_user_background>"
	maxBackgroundFileBytes = 1 << 20 // 1 MB
)

func resolveBackgroundFilePath(repoDir, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(repoDir, path)
}

// selectBackground returns the effective background. --background and
// --background-file are two entry points for the same capability, so only one
// takes effect: the file wins when both are provided.
func selectBackground(inline, fromFile string) string {
	if fromFile == "" {
		return inline
	}
	if inline != "" {
		fmt.Fprintln(os.Stderr,
			"[ocr] both --background and --background-file were provided; "+
				"--background-file takes precedence and --background is ignored")
	}
	return fromFile
}

// resolveBackground determines the effective background from the flag
// combination. --background-file wins over --background; the commit-message
// fallback fires only when neither entry point was used.
func resolveBackground(repoDir, inline, backgroundFile, commit string) (string, error) {
	if backgroundFile != "" {
		fileBg, err := loadBackgroundFile(resolveBackgroundFilePath(repoDir, backgroundFile))
		if err != nil {
			return "", err
		}
		return selectBackground(inline, fileBg), nil
	}
	if inline == "" && commit != "" {
		if msg, err := getCommitMessage(repoDir, commit); err == nil && msg != "" {
			return msg, nil
		}
	}
	return inline, nil
}

func loadBackgroundFile(path string) (string, error) {
	raw, err := readBoundedRegularFile(path, maxBackgroundFileBytes)
	if err != nil {
		return "", err
	}

	cleaned := sanitizeMarkdown(string(raw))
	if cleaned == "" {
		return "", fmt.Errorf("background file %q is empty after sanitisation", path)
	}

	if strings.Contains(cleaned, backgroundOpenTag) || strings.Contains(cleaned, backgroundCloseTag) {
		return "", fmt.Errorf(
			"background file %q must not contain the reserved delimiters %q or %q",
			path, backgroundOpenTag, backgroundCloseTag,
		)
	}

	// Enforce the limits on the cleaned content only: the wrapper delimiters add
	// overhead the user cannot control, so counting them would make the reported
	// character count misleading.
	if n := len([]rune(cleaned)); n > backgroundHardLimit {
		return "", fmt.Errorf(
			"background content is %d characters, exceeding the hard limit of %d (aborting)",
			n, backgroundHardLimit,
		)
	} else if n > backgroundSoftLimit {
		fmt.Fprintf(os.Stderr,
			"[ocr] --background-file content is %d characters, exceeding the recommended %d (continuing but review quality might be impacted)\n",
			n, backgroundSoftLimit,
		)
	}

	return backgroundOpenTag + "\n" + cleaned + "\n" + backgroundCloseTag, nil
}

func readBoundedRegularFile(path string, maxBytes int64) ([]byte, error) {
	f, err := openBackgroundFile(path)
	if err != nil {
		return nil, fmt.Errorf("read background file %q: %w", path, err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("read background file %q: %w", path, err)
	}
	return readBoundedBackground(f, info, path, maxBytes)
}

func readBoundedBackground(r io.Reader, info os.FileInfo, path string, maxBytes int64) ([]byte, error) {
	if info.IsDir() {
		return nil, fmt.Errorf("background file %q is a directory, not a file", path)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("background file %q is not a regular file", path)
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf(
			"background file %q is %d bytes, exceeding the maximum of %d bytes; please provide a smaller file",
			path, info.Size(), maxBytes,
		)
	}

	raw, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read background file %q: %w", path, err)
	}
	if int64(len(raw)) > maxBytes {
		return nil, fmt.Errorf(
			"background file %q exceeds the maximum of %d bytes; please provide a smaller file",
			path, maxBytes,
		)
	}
	return raw, nil
}

func sanitizeMarkdown(s string) string {
	var buf []byte
	runStart := 0
	trimmedStart := -1
	trimmedEnd := 0
	newlines := 0

	flush := func(dropStart, nextStart int) {
		if buf == nil {
			buf = make([]byte, 0, len(s))
		}
		buf = append(buf, s[runStart:dropStart]...)
		runStart = nextStart
	}

	for i := 0; i < len(s); {
		if b := s[i]; b < utf8.RuneSelf {
			startPos := i
			if buf != nil {
				startPos = len(buf) + (i - runStart)
			}
			i++
			switch b {
			case '\n':
				newlines++
				if newlines <= 2 {
					continue
				}
			case '\r':
				// Strip CR so CRLF normalizes to LF.
			case '\t':
				newlines = 0
				continue
			default:
				if b <= 0x1F || b == 0x7F {
					// Strip C0/DEL control characters.
				} else {
					newlines = 0
					if b != ' ' {
						if trimmedStart < 0 {
							trimmedStart = startPos
						}
						trimmedEnd = startPos + 1
					}
					continue
				}
			}
			flush(i-1, i)
			continue
		}

		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			flush(i, i+1)
			startPos := len(buf)
			buf = utf8.AppendRune(buf, utf8.RuneError)
			if trimmedStart < 0 {
				trimmedStart = startPos
			}
			trimmedEnd = len(buf)
			newlines = 0
			i++
			continue
		}
		startPos := i
		if buf != nil {
			startPos = len(buf) + (i - runStart)
		}
		i += size
		if isForbiddenChar(r) {
			flush(i-size, i)
			continue
		}
		newlines = 0
		if !unicode.IsSpace(r) {
			if trimmedStart < 0 {
				trimmedStart = startPos
			}
			trimmedEnd = startPos + size
		}
	}

	if trimmedStart < 0 {
		return ""
	}
	if buf == nil {
		return s[trimmedStart:trimmedEnd]
	}
	buf = append(buf, s[runStart:]...)
	return string(buf[trimmedStart:trimmedEnd])
}

func isForbiddenChar(r rune) bool {
	switch {
	case r <= 0x1F: // C0 control characters (includes NUL)
		return true
	case r >= 0x7F && r <= 0x9F: // DEL and C1 control characters
		return true
	}

	// The runes below all belong to Unicode category Cf and are therefore
	// already caught by the unicode.Is(unicode.Cf, r) check at the end. They are
	// listed explicitly only as documentation of the most common invisible
	// characters we strip; the switch is redundant, not a correctness necessity.
	switch r {
	case '\u200B', // zero-width space
		'\u200C', // zero-width non-joiner
		'\u200D', // zero-width joiner
		'\u200E', // left-to-right mark
		'\u200F', // right-to-left mark
		'\u2060', // word joiner
		'\u00AD', // soft hyphen
		'\uFEFF': // BOM / zero-width no-break space
		return true
	}

	return unicode.Is(unicode.Cf, r)
}
