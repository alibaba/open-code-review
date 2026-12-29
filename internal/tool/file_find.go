// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/alibaba/open-code-review/internal/diff"
)

const (
	fileFindMaxCount       = 100
	fileFindTimeout        = 10 * time.Second
	fileFindMaxSuggestions = 5
	fileFindNotFound       = "// The file was not found"
)

// FileFindProvider finds files by name or pattern in the repository using git ls-files.
type FileFindProvider struct {
	FileReader *FileReader
	Access     *CodeAccess
}

func NewFileFind(fr *FileReader) *FileFindProvider { return &FileFindProvider{FileReader: fr} }

func (p *FileFindProvider) Tool() Tool { return FileFind }

func (p *FileFindProvider) Execute(ctx context.Context, args map[string]any) (string, error) {
	return p.Access.execute(ctx, args, p.FileReader, func(reader *FileReader) (string, error) {
		selected := *p
		selected.FileReader = reader
		return selected.execute(ctx, args)
	})
}

func (p *FileFindProvider) execute(ctx context.Context, args map[string]any) (string, error) {
	query, err := ParseFileFindQuery(args)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(query.Name) == "" {
		return fileFindNotFound, nil
	}

	files, err := p.listGitFiles(ctx)
	if err != nil {
		return "", err
	}

	result, err := FindFiles(ctx, files, query, fileFindMaxCount, nil)
	if err != nil {
		return "", err
	}
	return result.Text(query), nil
}

type FileFindQuery struct {
	Name          string
	CaseSensitive bool
	Fuzzy         bool
	Offset        int
}

func ParseFileFindQuery(args map[string]any) (FileFindQuery, error) {
	query := FileFindQuery{}
	query.Name, _ = args["query_name"].(string)
	query.CaseSensitive, _ = args["case_sensitive"].(bool)
	query.Fuzzy, _ = args["fuzzy"].(bool)
	offset, err := ParseFileReadLine("offset", args["offset"])
	if err != nil {
		return query, err
	}
	if offset < 0 {
		return query, fmt.Errorf("offset must not be negative, got %d", offset)
	}
	query.Offset = offset
	return query, nil
}

type FileFindResult struct {
	Paths  []string
	Total  int
	Offset int
	// Normalized: the paths matched only once naming style was ignored.
	Normalized bool
	Fuzzy      bool
	// Suggestions are offered as hints when nothing matched, never as matches.
	Suggestions []string
}

// FindFiles tries each matcher only when the one before found nothing: exact,
// then naming style ignored, then approximate names offered as suggestions.
func FindFiles(ctx context.Context, files []string, query FileFindQuery, pageSize int, allowed func(string) bool) (FileFindResult, error) {
	result := FileFindResult{Offset: query.Offset, Fuzzy: query.Fuzzy}
	if strings.TrimSpace(query.Name) == "" {
		return result, nil
	}
	var matched []string
	var err error
	if query.Fuzzy {
		matched, err = fuzzyMatchFileNames(ctx, files, query.Name, allowed)
	} else {
		matched, err = MatchFileNames(ctx, files, query.Name, query.CaseSensitive, 0, allowed)
		if err == nil && len(matched) == 0 && !query.CaseSensitive {
			matched, err = matchNormalizedFileNames(ctx, files, query.Name, allowed)
			result.Normalized = len(matched) > 0
		}
		if err == nil && len(matched) == 0 {
			var suggestions []string
			suggestions, err = fuzzyMatchFileNames(ctx, files, query.Name, allowed)
			result.Suggestions = suggestions[:min(len(suggestions), fileFindMaxSuggestions)]
		}
	}
	if err != nil {
		return FileFindResult{}, err
	}
	result.Total = len(matched)
	pageSize = max(pageSize, 1)
	if query.Offset < len(matched) {
		result.Paths = matched[query.Offset:min(len(matched), query.Offset+pageSize)]
	}
	return result, nil
}

// A first page that holds every exact match renders as the bare path list,
// unchanged from before paging existed.
func (result FileFindResult) Text(query FileFindQuery) string {
	listing := result.Listing(query, fileFindNotFound)
	if len(result.Paths) == 0 {
		return listing
	}
	return listing + result.pagingNote()
}

// Listing is Text without the paging note, for callers that report paging
// separately; notFound is the message for an empty result.
func (result FileFindResult) Listing(query FileFindQuery, notFound string) string {
	if len(result.Paths) == 0 {
		switch {
		case result.Total > 0:
			return fmt.Sprintf("No more matches: offset %d is past the %d matches for %q.", result.Offset, result.Total, query.Name)
		case result.Fuzzy:
			return "// No approximate matches found"
		case len(result.Suggestions) > 0:
			return notFound + "\nClosest file names (approximate, not matches):\n" + strings.Join(result.Suggestions, "\n") +
				"\nRetry with fuzzy: true to list more approximate matches."
		default:
			return notFound
		}
	}
	var text strings.Builder
	if result.Fuzzy {
		fmt.Fprintf(&text, "Approximate matches for %q, closest first:\n", query.Name)
	}
	text.WriteString(strings.Join(result.Paths, "\n"))
	if result.Normalized {
		fmt.Fprintf(&text, "\n\nNo file name contains %q as written; these match when '_', '-', '.', spaces and letter case are ignored.", query.Name)
	}
	return text.String()
}

func (result FileFindResult) pagingNote() string {
	end := result.Offset + len(result.Paths)
	if result.Offset == 0 && end >= result.Total {
		return ""
	}
	note := fmt.Sprintf("\n\nShowing %d-%d of %d matches.", result.Offset+1, end, result.Total)
	if end < result.Total {
		note += fmt.Sprintf(" For the next page, call file_find again with the same arguments and offset: %d, or narrow query_name, for example with a directory such as 'src/'.", end)
	}
	return note
}

func MatchFileNames(ctx context.Context, files []string, queryName string, caseSensitive bool, limit int, allowed func(string) bool) ([]string, error) {
	if strings.TrimSpace(queryName) == "" {
		return nil, nil
	}
	query := strings.ReplaceAll(queryName, "\\", "/")
	// Precompute the query comparison form once; the file list can be
	// large, so avoid recomputing strings.ToLower(query) on every iter.
	var queryCmp string
	if caseSensitive {
		queryCmp = query
	} else {
		queryCmp = strings.ToLower(query)
	}

	// 1. First pass: match against base filename (maintains precision for pure filename queries).
	var matched []string
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		base := f
		if idx := strings.LastIndex(f, "/"); idx != -1 {
			base = f[idx+1:]
		}
		baseCmp := base
		if !caseSensitive {
			baseCmp = strings.ToLower(base)
		}
		if strings.Contains(baseCmp, queryCmp) && (allowed == nil || allowed(f)) {
			matched = append(matched, f)
		}
		if limit > 0 && len(matched) >= limit {
			break
		}
	}

	// 2. Fallback pass: if basename match returned no results, match against the full relative path
	// (enables directory-scoped queries such as `pkg/util` or `internal/diff`).
	if len(matched) == 0 {
		for _, f := range files {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			pathCmp := f
			if !caseSensitive {
				pathCmp = strings.ToLower(f)
			}
			if strings.Contains(pathCmp, queryCmp) && (allowed == nil || allowed(f)) {
				matched = append(matched, f)
			}
			if limit > 0 && len(matched) >= limit {
				break
			}
		}
	}

	return matched, nil
}

// listGitFiles returns tracked and untracked files (respecting .gitignore) via git ls-files.
// In range/commit mode it uses git ls-tree to list files at the reviewed ref.
func (p *FileFindProvider) listGitFiles(parentCtx context.Context) ([]string, error) {
	if p.FileReader.Mode == ModeEmpty {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(parentCtx, fileFindTimeout)
	defer cancel()

	var output []byte
	var err error

	// core.quotepath=false reports non-ASCII paths literally instead of as
	// quoted octal escapes, which file_find cannot match and file_read cannot open.
	var args []string
	if ref := p.FileReader.Ref; ref != "" {
		args = []string{"-c", "core.quotepath=false", "ls-tree", "-r", "--name-only", "--end-of-options", ref}
	} else {
		args = []string{"-c", "core.quotepath=false", "ls-files", "--cached", "--others", "--exclude-standard"}
	}

	if p.FileReader.Runner != nil {
		output, err = p.FileReader.Runner.Output(ctx, p.FileReader.RepoDir, args...)
	} else {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = p.FileReader.RepoDir
		output, err = cmd.Output()
	}

	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Non-git directory (git ls-files exits 128) and no specific ref:
		// fall back to a filesystem walk so file_find still works for
		// `ocr scan` on plain directories. Ref-based lookups can't be
		// satisfied without git, so those still error.
		if p.FileReader.Ref == "" {
			return p.listWalkFiles(ctx)
		}
		return nil, err
	}

	var files []string
	lines := bytes.SplitSeq(bytes.TrimRight(output, "\n"), []byte{'\n'})
	for line := range lines {
		if len(line) > 0 {
			s := string(line)
			// Skip binary-like files that lack meaningful extensions patterns
			// and filter out paths in common generated/artifact directories.
			if shouldSkipFile(s) {
				continue
			}
			files = append(files, s)
		}
	}
	return files, nil
}

// listWalkFiles is the non-git fallback for listGitFiles: it walks the repo
// directory honoring the root .gitignore and the default excluded-dir
// blocklist (.git, node_modules, vendor, ...). Used when `git ls-files`
// fails because the directory is not a git repository.
func (p *FileFindProvider) listWalkFiles(ctx context.Context) ([]string, error) {
	root := p.FileReader.RepoDir
	gitignorePatterns := diff.LoadGitignorePatterns(root)
	var files []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if err != nil {
			return nil // skip unreadable entries
		}
		if path == root {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)

		if d.IsDir() {
			if diff.IsDirectoryExcluded(rel, gitignorePatterns) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if diff.IsPathExcluded(root, rel, gitignorePatterns) {
			return nil
		}
		if shouldSkipFile(rel) {
			return nil
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

// shouldSkipFile returns true if a git ls-files output path should be skipped.
// Keeps only widely useful files (those with recognizable extensions).
func shouldSkipFile(path string) bool {
	// Keep extensionless build/config files like Makefile, Dockerfile, LICENSE
	base := path
	if idx := strings.LastIndex(path, "/"); idx != -1 {
		base = path[idx+1:]
	}
	hasExt := strings.Contains(base, ".")
	if !hasExt {
		// Allow well-known extensionless files
		switch base {
		case "Makefile", "Dockerfile", "LICENSE", "Vagrantfile", "Containerfile", "BUILD", "WORKSPACE":
			return false
		}
		return true // skip other extensionless files
	}
	return false
}
