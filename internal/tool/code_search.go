// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	gitGrepMaxCount        = 100
	gitGrepTimeout         = 10 * time.Second
	maxLiteralQueryBytes   = 256
	maxContextBytesPerSide = 128
	maxLiteralRowBytes     = maxLiteralQueryBytes + 2*maxContextBytesPerSide
	SearchExcerptHint      = "Excerpted lines (N~|) show a window around the first match; text outside the window, including later matches, is omitted. Search for other text on the line to see its context."
)

// CodeSearchProvider performs text search across the repository using git grep.
type CodeSearchProvider struct {
	FileReader *FileReader
	Access     *CodeAccess
}

func NewCodeSearch(fr *FileReader) *CodeSearchProvider { return &CodeSearchProvider{FileReader: fr} }

func (p *CodeSearchProvider) Tool() Tool { return CodeSearch }

func (p *CodeSearchProvider) Execute(ctx context.Context, args map[string]any) (string, error) {
	return p.Access.execute(ctx, args, p.FileReader, func(reader *FileReader) (string, error) {
		selected := *p
		selected.FileReader = reader
		return selected.execute(ctx, args)
	})
}

func (p *CodeSearchProvider) execute(ctx context.Context, args map[string]any) (string, error) {
	searchText, _ := args["search_text"].(string)
	caseSensitive, _ := args["case_sensitive"].(bool)
	usePerlRegexp, _ := args["use_perl_regexp"].(bool)

	filePatternsIface, _ := args["file_patterns"].([]any)
	var patterns []string
	for _, item := range filePatternsIface {
		if s, ok := item.(string); ok && s != "" {
			if hasTraversalPathComponent(s) {
				return "Error: file_patterns must not contain ..", nil
			}
			// Treat backslashes as separators so Windows pathspecs match.
			patterns = append(patterns, strings.ReplaceAll(s, "\\", "/"))
		}
	}

	if message := ValidateSearchText(searchText, usePerlRegexp); message != "" {
		return message, nil
	}

	result, err := p.gitGrep(ctx, searchText, caseSensitive, usePerlRegexp, patterns)
	if err != nil {
		return "", err
	}
	return result, nil
}

func ValidateSearchText(query string, usePerlRegexp bool) string {
	if !usePerlRegexp && len(query) > maxLiteralQueryBytes {
		return fmt.Sprintf("Error: literal search_text exceeds %d bytes; shorten the query and search again.", maxLiteralQueryBytes)
	}
	if strings.TrimSpace(query) == "" {
		return "Error: search_text is blank"
	}
	return ""
}

func (p *CodeSearchProvider) buildGrepArgs(searchText string, caseSensitive bool, usePerlRegexp bool, noIndex bool, pathspec []string) []string {
	// core.quotepath=false reports non-ASCII paths literally instead of as
	// quoted octal escapes, which file_read cannot open.
	//
	// -I keeps binary files out of the match set. Without it git answers a
	// binary hit with "Binary file <path> matches", a line with no line number
	// that the parser below drops, so a search whose hits are all binary would
	// return an empty result instead of the documented no-match string.
	cmdArgs := []string{"--no-pager", "-c", "core.quotepath=false", "grep", "-I"}

	if noIndex {
		// Non-git directory: search the working tree directly while still
		// honoring .gitignore and skipping .git (via --exclude-standard).
		cmdArgs = append(cmdArgs, "--no-index", "--exclude-standard")
	} else if p.FileReader.Ref == "" {
		cmdArgs = append(cmdArgs, "--untracked")
	}

	if !caseSensitive {
		cmdArgs = append(cmdArgs, "-i")
	}
	if usePerlRegexp {
		cmdArgs = append(cmdArgs, "-P", "--no-column")
	} else {
		cmdArgs = append(cmdArgs, "-F", "--column")
	}

	cmdArgs = append(cmdArgs, "-n", "--no-color")
	// git grep limits matches per file. Fetch one extra to distinguish an exact
	// limit from truncated results, then enforce the global limit below.
	cmdArgs = append(cmdArgs, "--max-count", fmt.Sprintf("%d", gitGrepMaxCount+1))

	cmdArgs = append(cmdArgs, "-e", searchText)

	if ref := p.FileReader.Ref; ref != "" {
		if strings.HasPrefix(ref, "-") {
			// Defense-in-depth: reject option-like refs here even though
			// validateReviewRefs already verifies the ref upstream.
			// NOTE: git grep < 2.45 does not support --end-of-options before
			// the revision, so this is the one git invocation where we can't
			// rely on that separator.
			return nil
		}
		cmdArgs = append(cmdArgs, ref)
	}

	cmdArgs = append(cmdArgs, "--")
	cmdArgs = append(cmdArgs, pathspec...)

	return cmdArgs
}

func hasTraversalPathComponent(pathspec string) bool {
	norm := strings.ReplaceAll(pathspec, "\\", "/")
	return slices.Contains(strings.Split(norm, "/"), "..")
}

func (p *CodeSearchProvider) runGitGrep(parentCtx context.Context, cmdArgs []string) (string, string, error) {
	ctx, cancel := context.WithTimeout(parentCtx, gitGrepTimeout)
	defer cancel()

	if p.FileReader.Runner != nil {
		stdout, stderr, err := p.FileReader.Runner.RunSplit(ctx, p.FileReader.RepoDir, cmdArgs...)
		if ctx.Err() != nil && err != nil {
			return "", "", ctx.Err()
		}
		return stdout, stderr, err
	}

	cmd := exec.CommandContext(ctx, "git", cmdArgs...)
	cmd.Dir = p.FileReader.RepoDir

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if ctx.Err() != nil && err != nil && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == -1 {
		return "", "", ctx.Err()
	}
	return stdout.String(), stderr.String(), err
}

func (p *CodeSearchProvider) gitGrep(ctx context.Context, searchText string, caseSensitive bool, usePerlRegexp bool, pathspec []string) (string, error) {
	if p.FileReader.Mode == ModeEmpty {
		return "No matches found", nil
	}
	cmdArgs := p.buildGrepArgs(searchText, caseSensitive, usePerlRegexp, false, pathspec)
	if cmdArgs == nil {
		return "Error: ref must not start with '-'", nil
	}

	outStr, errStr, err := p.runGitGrep(ctx, cmdArgs)

	// Non-git directory: `git grep` exits 128 with "not a git repository".
	// `ocr scan` supports plain directories, so retry in --no-index mode, which
	// searches the working tree directly while still honoring .gitignore.
	// Ref-based search needs a real repo, so it is not retried.
	if err != nil && p.FileReader.Ref == "" && isNotGitRepoError(err, errStr) {
		cmdArgs = p.buildGrepArgs(searchText, caseSensitive, usePerlRegexp, true, pathspec)
		outStr, errStr, err = p.runGitGrep(ctx, cmdArgs)
	}

	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return "", fmt.Errorf("git grep timed out; try narrowing file_patterns to a more specific path: %w", err)
		}
		if errors.Is(err, context.Canceled) {
			return "", err
		}
		if outStr == "" {
			var exitErr *exec.ExitError
			exitCode := -1
			if errors.As(err, &exitErr) {
				exitCode = exitErr.ExitCode()
			}
			if errStr == "" && exitCode == 1 {
				return "No matches found", nil
			}
			trimmedErr := trimGitUsage(errStr, exitCode)
			if trimmedErr == "" {
				return "", fmt.Errorf("git grep failed: %w", err)
			}
			if usePerlRegexp && exitCode == 128 && isPerlRegexpCompileError(trimmedErr) {
				trimmedErr += `; fix the regular expression (e.g. use \( for a literal opening parenthesis), or set use_perl_regexp=false to search for the entire text literally`
			}
			return "", fmt.Errorf("git grep failed: %w: %s", err, trimmedErr)
		}
	}

	lines := strings.Split(strings.TrimRight(outStr, "\n"), "\n")

	type match struct {
		lineNum   int
		content   string
		excerpted bool
	}
	fileMatches := make(map[string][]match)
	var fileOrder []string
	seen := make(map[string]bool)

	hasRef := p.FileReader.Ref != ""
	splitN := 3
	offset := 0
	if hasRef {
		splitN = 4
		offset = 1
	}

	matchCount := 0
	truncated := false
	hasExcerpts := false
	matchedFiles := make(map[string]bool)
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", splitN)
		if len(parts) < splitN {
			continue
		}
		fname := parts[offset]
		ln, parseErr := strconv.Atoi(parts[offset+1])
		if parseErr != nil {
			// Skip lines whose line-number field is not numeric.
			continue
		}
		// Count every file with a text match, including those beyond the render
		// budget, so the truncation note can report the true matched-file count.
		matchedFiles[fname] = true
		if matchCount >= gitGrepMaxCount {
			// Keep scanning to finish counting matched files, but render no more.
			truncated = true
			continue
		}
		m := match{lineNum: ln, content: parts[offset+2]}
		if !usePerlRegexp {
			columnText, text, ok := strings.Cut(m.content, ":")
			column, err := strconv.Atoi(columnText)
			if !ok || err != nil || column < 1 || column-1 > len(text) {
				continue
			}
			m.content = literalSearchSnippet(text, searchText, column-1, caseSensitive)
			m.excerpted = len(m.content) < len(text)
			hasExcerpts = hasExcerpts || m.excerpted
		}
		if !seen[fname] {
			seen[fname] = true
			fileOrder = append(fileOrder, fname)
		}
		fileMatches[fname] = append(fileMatches[fname], m)
		matchCount++
	}

	var sb strings.Builder
	if truncated {
		sb.WriteString(fmt.Sprintf("Note: Showing the first %d matches across %d matching files. Some files are partially shown or omitted entirely. Narrow file_patterns to see the rest.\n", gitGrepMaxCount, len(matchedFiles)))
	}

	for _, path := range fileOrder {
		matches := fileMatches[path]
		sb.WriteString(fmt.Sprintf("File: %s\nMatch lines: %d\n", path, len(matches)))
		for _, m := range matches {
			marker := "|"
			if m.excerpted {
				marker = "~|"
			}
			fmt.Fprintf(&sb, "%d%s%s\n", m.lineNum, marker, m.content)
		}
		sb.WriteString("\n")
	}

	if hasExcerpts {
		fmt.Fprintln(&sb, "Note:", SearchExcerptHint)
	}
	if err != nil && errStr != "" {
		sb.WriteString(fmt.Sprintf("Warning: %s\n", strings.TrimSpace(errStr)))
	}

	return sb.String(), nil
}

func literalSearchSnippet(line, query string, first int, caseSensitive bool) string {
	if len(line) <= maxContextBytesPerSide {
		return line
	}
	width := -1
	maxWidth := 0
	for pattern := range strings.SplitSeq(query, "\n") {
		end := first
		for range pattern {
			_, size := utf8.DecodeRuneInString(line[end:])
			end += size
		}
		maxWidth = max(maxWidth, end-first)
		matched := line[first:end]
		if matched == pattern || (!caseSensitive && strings.EqualFold(matched, pattern)) {
			width = max(width, end-first)
		}
	}
	if width < 0 {
		width = maxWidth
	}
	available := max(0, maxLiteralRowBytes-width)
	left := min(first, maxContextBytesPerSide)
	right := min(len(line)-first-width, maxContextBytesPerSide)
	if left+right > available {
		left = min(left, max(available-right, available/2))
		right = min(right, available-left)
	}
	start := first - left
	for start < first && !utf8.RuneStart(line[start]) {
		start++
	}
	end := first + min(width+right, maxLiteralRowBytes)
	for end < len(line) && end > first && !utf8.RuneStart(line[end]) {
		end--
	}
	return line[start:end]
}

func trimGitUsage(stderr string, exitCode int) string {
	stderr = strings.TrimSpace(stderr)
	if exitCode == 129 {
		if idx := strings.IndexByte(stderr, '\n'); idx >= 0 {
			stderr = stderr[:idx]
		}
	}
	return strings.TrimSpace(stderr)
}

func isNotGitRepoError(err error, stderr string) bool {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 128 &&
		(strings.Contains(stderr, "not a git repository") || strings.Contains(stderr, ".git")) {
		return true
	}
	return false
}

func isPerlRegexpCompileError(stderr string) bool {
	for line := range strings.SplitSeq(stderr, "\n") {
		line = strings.Replace(line, "\uFF1A", ":", 1)
		_, diagnostic, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		diagnostic = strings.TrimSpace(diagnostic)
		if strings.HasPrefix(diagnostic, "-e option, '") ||
			strings.HasPrefix(diagnostic, "pcre2_compile failed") {
			return true
		}
	}
	return false
}
