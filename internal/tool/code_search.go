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

	"github.com/alibaba/open-code-review/internal/gitcmd"
)

const (
	gitGrepMaxCount      = 100
	gitGrepTimeout       = 10 * time.Second
	maxLiteralQueryBytes = 256
	maxSearchRowBytes    = 512
	SearchExcerptHint    = "Matching lines over 512 bytes show only a window around the first match. To see another part of a long line, search for text there."
)

// CodeSearchProvider performs text search across the repository using git grep.
type CodeSearchProvider struct {
	FileReader *FileReader
	Access     *CodeAccess
}

func NewCodeSearch(fr *FileReader) *CodeSearchProvider { return &CodeSearchProvider{FileReader: fr} }

func (p *CodeSearchProvider) Tool() Tool { return CodeSearch }

func CodeSearchNoMatches(usePerlRegexp bool) string {
	if usePerlRegexp {
		return "No matches found\nSearch mode: regex (use_perl_regexp: true)."
	}
	return "No matches found\nSearch mode: literal. If you intended a regex search, set use_perl_regexp: true."
}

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

	patterns, err := NormalizeFilePatterns(args["file_patterns"])
	if err != nil {
		return "Error: " + err.Error(), nil
	}
	var pathspec []string
	for _, s := range patterns {
		if s == "" {
			continue
		}
		if hasTraversalPathComponent(s) {
			return "Error: file_patterns must not contain ..", nil
		}
		// Treat backslashes as separators so Windows pathspecs match.
		pathspec = append(pathspec, strings.ReplaceAll(s, "\\", "/"))
	}

	if message := ValidateSearchText(searchText, usePerlRegexp); message != "" {
		return message, nil
	}

	result, err := p.gitGrep(ctx, searchText, caseSensitive, usePerlRegexp, pathspec)
	if err != nil {
		return "", err
	}
	return result, nil
}

func ValidateSearchText(query string, usePerlRegexp bool) string {
	if strings.TrimSpace(query) == "" {
		return "Error: search_text is blank"
	}
	if !usePerlRegexp && len(query) > maxLiteralQueryBytes {
		return fmt.Sprintf("Error: literal search_text exceeds %d bytes; shorten the query and search again.", maxLiteralQueryBytes)
	}
	if !usePerlRegexp && strings.Contains(query, "\n") {
		return "Error: literal search_text must be a single line; search for each line separately."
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
		cmdArgs = append(cmdArgs, "-P")
	} else {
		cmdArgs = append(cmdArgs, "-F")
	}

	cmdArgs = append(cmdArgs, "-n", "--column", "--no-color")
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

func (p *CodeSearchProvider) runGitGrep(parentCtx context.Context, cmdArgs []string, visit func([]byte)) (bool, string, error) {
	ctx, cancel := context.WithTimeout(parentCtx, gitGrepTimeout)
	defer cancel()

	runner := p.FileReader.Runner
	if runner == nil {
		runner = gitcmd.New(1)
	}
	return runner.StreamGrep(ctx, p.FileReader.RepoDir, visit, cmdArgs...)
}

func (p *CodeSearchProvider) gitGrep(ctx context.Context, searchText string, caseSensitive bool, usePerlRegexp bool, pathspec []string) (string, error) {
	if p.FileReader.Mode == ModeEmpty {
		return "No matches found", nil
	}
	cmdArgs := p.buildGrepArgs(searchText, caseSensitive, usePerlRegexp, false, pathspec)
	if cmdArgs == nil {
		return "Error: ref must not start with '-'", nil
	}

	var results grepResults
	visit := func(line []byte) {
		results.add(line, searchText, p.FileReader.Ref != "", usePerlRegexp)
	}
	hasOutput, errStr, err := p.runGitGrep(ctx, cmdArgs, visit)

	// Non-git directory: `git grep` exits 128 with "not a git repository".
	// `ocr scan` supports plain directories, so retry in --no-index mode, which
	// searches the working tree directly while still honoring .gitignore.
	// Repository discovery fails before any matches. A later error mentioning
	// .git must not be hidden by a successful --no-index retry.
	if err != nil && !hasOutput && p.FileReader.Ref == "" && isNotGitRepoError(err, errStr) {
		cmdArgs = p.buildGrepArgs(searchText, caseSensitive, usePerlRegexp, true, pathspec)
		hasOutput, errStr, err = p.runGitGrep(ctx, cmdArgs, visit)
	}

	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return "", fmt.Errorf("git grep timed out; try narrowing file_patterns to a more specific path: %w", err)
		}
		if errors.Is(err, context.Canceled) {
			return "", err
		}
		var exitErr *exec.ExitError
		exitCode := -1
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		}
		if exitCode == 1 && !hasOutput && errStr == "" {
			return CodeSearchNoMatches(usePerlRegexp), nil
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

	var sb strings.Builder
	if results.count > gitGrepMaxCount {
		sb.WriteString(fmt.Sprintf("Note: Showing the first %d matches across %d matching files. Some files are partially shown or omitted entirely. Narrow file_patterns to see the rest.\n", gitGrepMaxCount, len(results.files)))
	}

	var hintShown bool
	for _, path := range results.order {
		matches := results.files[path]
		sb.WriteString(fmt.Sprintf("File: %s\nMatch lines: %d\n", path, len(matches)))
		for _, m := range matches {
			fmt.Fprintf(&sb, "%d|%s\n", m.lineNum, m.content)
			if m.excerpted && !hintShown {
				fmt.Fprintln(&sb, "Note:", SearchExcerptHint)
				hintShown = true
			}
		}
		sb.WriteString("\n")
	}

	return sb.String(), nil
}

type grepMatch struct {
	lineNum   int
	content   string
	excerpted bool
}

type grepResults struct {
	files map[string][]grepMatch
	order []string
	count int
}

func (r *grepResults) add(line []byte, query string, hasRef, usePerlRegexp bool) {
	if hasRef {
		_, line, _ = bytes.Cut(line, []byte(":"))
	}
	path, line, _ := bytes.Cut(line, []byte(":"))
	number, line, _ := bytes.Cut(line, []byte(":"))
	col, text, ok := bytes.Cut(line, []byte(":"))
	if !ok {
		return
	}
	ln, err := strconv.Atoi(string(number))
	if err != nil {
		return
	}
	// Once the render budget is full, column is unused; skipping it keeps
	// post-limit file counting and truncation working for colon-containing paths.
	var column int
	if r.count < gitGrepMaxCount {
		column, err = strconv.Atoi(string(col))
		if err != nil || column < 1 || column-1 > len(text) {
			return
		}
	}

	// Keep counting files after the render limit, without copying every path.
	if r.files == nil {
		r.files = make(map[string][]grepMatch)
	}
	r.count++
	if r.count > gitGrepMaxCount {
		if _, seen := r.files[string(path)]; !seen {
			r.files[string(path)] = nil
		}
		return
	}

	name := string(path)
	if len(r.files[name]) == 0 {
		r.order = append(r.order, name)
	}
	snippet := searchSnippet(text, query, column-1, usePerlRegexp)
	r.files[name] = append(r.files[name], grepMatch{lineNum: ln, content: snippet, excerpted: len(snippet) < len(text)})
}

func searchSnippet(line []byte, query string, first int, usePerlRegexp bool) string {
	if len(line) <= maxSearchRowBytes {
		return string(line)
	}
	width := 0
	if !usePerlRegexp {
		for range query {
			_, size := utf8.DecodeRune(line[first+width:])
			width += size
		}
	}
	available := max(0, maxSearchRowBytes-width)
	start := max(0, first-available/2)
	for start < first && !utf8.RuneStart(line[start]) {
		start++
	}
	end := min(len(line), first+min(width, maxSearchRowBytes)+(available+1)/2)
	matchEnd := first + width
	for end < len(line) && end > first && end != matchEnd && !utf8.RuneStart(line[end]) {
		end--
	}
	return string(line[start:end])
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
