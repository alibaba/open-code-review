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
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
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
	_, err := fr.read(ctx, path, func(source io.Reader) error {
		_, err := io.Copy(&content, source)
		return err
	})
	if err != nil {
		return "", err
	}
	return content.String(), nil
}

func (fr *FileReader) read(ctx context.Context, rawPath string, consume func(io.Reader) error) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := fr.Omitted.ReadError(rawPath); err != nil {
		return "", &FileReadPathError{message: err.Error(), cause: err}
	}
	if norm := normalizePath(rawPath); norm != "" && norm != rawPath {
		if err := fr.Omitted.ReadError(norm); err != nil {
			return "", &FileReadPathError{message: err.Error(), cause: err}
		}
	}
	switch fr.Mode {
	case ModeEmpty:
		if isGitTreeRoot(rawPath) {
			return "", directoryReadError(rawPath)
		}
		return "", missingFile(rawPath, "the empty tree", os.ErrNotExist)
	case ModeCommit, ModeRange:
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return fr.readGitBlob(ctx, rawPath, consume)
	}
	resolvedRel, err := fr.readWorkspace(ctx, rawPath, consume)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return resolvedRel, err
}

func (fr *FileReader) readWorkspace(ctx context.Context, rawPath string, consume func(io.Reader) error) (string, error) {
	fullPath, resolvedRel, err := fr.resolveWorkspacePath(ctx, rawPath)
	if err != nil {
		return "", err
	}
	file, err := os.Open(fullPath)
	if err != nil {
		return "", fmt.Errorf("read file %q: %w", rawPath, err)
	}
	defer file.Close()
	if err := consume(file); err != nil {
		return "", err
	}
	return resolvedRel, nil
}

type ambiguousPathError struct {
	requested  string
	candidates []string
	ref        string
}

func (e *ambiguousPathError) Error() string {
	if e.ref != "" {
		return fmt.Sprintf("file path %q is ambiguous at ref %s; matching files: %s", e.requested, e.ref, strings.Join(e.candidates, ", "))
	}
	return fmt.Sprintf("file path %q is ambiguous; matching files: %s", e.requested, strings.Join(e.candidates, ", "))
}

// cleanRepoPath cleans a repository-relative path without rewriting
// backslashes so literal-backslash filenames on POSIX remain distinct.
func cleanRepoPath(p string) string {
	if p == "" {
		return ""
	}
	p = path.Clean(p)
	if p == "." {
		return ""
	}
	return strings.TrimPrefix(p, "/")
}

// cleanNativeRepoPath cleans a repository-relative path according to the host
// OS path semantics. On Windows backslashes are directory separators; on POSIX
// backslashes are preserved as literal filename characters.
func cleanNativeRepoPath(p string) string {
	if runtime.GOOS == "windows" {
		return normalizePath(p)
	}
	return cleanRepoPath(p)
}

// normalizePath standardizes relative file paths across platforms by converting
// Windows backslashes to forward slashes, cleaning redundant segments, and stripping
// leading slashes or "./".
func normalizePath(p string) string {
	return cleanRepoPath(strings.ReplaceAll(p, "\\", "/"))
}

func (fr *FileReader) resolveWorkspacePath(ctx context.Context, rawPath string) (string, string, error) {
	if isGitTreeRoot(rawPath) {
		return "", "", directoryReadError(rawPath)
	}
	cleanRel := cleanNativeRepoPath(rawPath)
	if cleanRel == "" {
		return "", "", fmt.Errorf("file path %q is empty or invalid", rawPath)
	}
	repoRoot, err := pathutil.CanonicalPath(fr.RepoDir)
	if err != nil {
		return "", "", fmt.Errorf("resolve repository path %q: %w", fr.RepoDir, err)
	}

	primaryFull := filepath.Join(repoRoot, filepath.FromSlash(cleanRel))
	if !pathutil.WithinBase(repoRoot, primaryFull) {
		return "", "", fmt.Errorf("file path %q is outside repository", rawPath)
	}

	resolvedPrimary, err := filepath.EvalSymlinks(primaryFull)
	if err == nil {
		if !pathutil.WithinBase(repoRoot, resolvedPrimary) {
			return "", "", fmt.Errorf("file path %q is outside repository", rawPath)
		}
		if err := validateWorkspaceFile(rawPath, resolvedPrimary); err != nil {
			return "", "", err
		}
		return resolvedPrimary, cleanRel, nil
	}
	if !isPathLookupMiss(err) {
		return "", "", fmt.Errorf("resolve file %q: %w", rawPath, err)
	}

	// Only fall back to Windows-style separator normalization when the query
	// contains backslashes on POSIX (where winNorm differs from cleanRel).
	if !strings.Contains(rawPath, "\\") {
		return "", "", workspaceMissingError(repoRoot, primaryFull, rawPath, err)
	}
	winNorm := normalizePath(rawPath)
	if winNorm == cleanRel {
		return "", "", workspaceMissingError(repoRoot, primaryFull, rawPath, err)
	}
	if winNorm == "" {
		return "", "", fmt.Errorf("file path %q is empty or invalid", rawPath)
	}

	winFull := filepath.Join(repoRoot, filepath.FromSlash(winNorm))
	if !pathutil.WithinBase(repoRoot, winFull) {
		return "", "", fmt.Errorf("file path %q is outside repository", rawPath)
	}

	matches, walkErr := findWorkspaceNormalizedMatches(ctx, repoRoot, winNorm)
	if walkErr != nil {
		return "", "", walkErr
	}
	switch len(matches) {
	case 0:
		resolvedWin, winErr := filepath.EvalSymlinks(winFull)
		if winErr == nil {
			if !pathutil.WithinBase(repoRoot, resolvedWin) {
				return "", "", fmt.Errorf("file path %q is outside repository", rawPath)
			}
			if err := validateWorkspaceFile(rawPath, resolvedWin); err != nil {
				return "", "", err
			}
			return resolvedWin, winNorm, nil
		}
		if !isPathLookupMiss(winErr) {
			return "", "", fmt.Errorf("resolve file %q: %w", rawPath, winErr)
		}
		return "", "", workspaceMissingError(repoRoot, primaryFull, rawPath, err)
	case 1:
		matchRel := matches[0]
		matchFull := filepath.Join(repoRoot, filepath.FromSlash(matchRel))
		if !pathutil.WithinBase(repoRoot, matchFull) {
			return "", "", fmt.Errorf("file path %q is outside repository", rawPath)
		}
		resolvedMatch, matchErr := filepath.EvalSymlinks(matchFull)
		if matchErr == nil {
			if !pathutil.WithinBase(repoRoot, resolvedMatch) {
				return "", "", fmt.Errorf("file path %q is outside repository", rawPath)
			}
			if err := validateWorkspaceFile(rawPath, resolvedMatch); err != nil {
				return "", "", err
			}
			return resolvedMatch, matchRel, nil
		}
		if isPathLookupMiss(matchErr) {
			return "", "", workspaceMissingError(repoRoot, matchFull, rawPath, matchErr)
		}
		return "", "", fmt.Errorf("resolve file %q: %w", rawPath, matchErr)
	default:
		sort.Strings(matches)
		return "", "", &ambiguousPathError{
			requested:  rawPath,
			candidates: matches,
		}
	}
}

func validateWorkspaceFile(rawPath, resolvedPath string) error {
	info, err := os.Stat(resolvedPath)
	if err != nil {
		return fmt.Errorf("stat file %q: %w", rawPath, err)
	}
	return validateWorkspaceFileMode(rawPath, info.Mode())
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
		ancestor, err := filepath.EvalSymlinks(current)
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

const (
	// Bounds for workspace Windows-separator fallback walks so model-supplied
	// paths with deep segments or large directories cannot stall past deadlines.
	maxWorkspaceFallbackDepth   = 64
	maxWorkspaceFallbackEntries = 10000

	// Bounds for cached git tree alias indexes used during backslash fallback.
	maxGitTreeCacheEntries    = 16
	maxGitFallbackTreeEntries = 100000
)

var errGitTreeFallbackLimit = errors.New("git tree entry limit reached")

type gitTreeAliasKey struct {
	repoRoot string
	treeOID  string
}

type gitTreeAliasIndex struct {
	// aliases maps normalizePath(entry) -> exact git tree paths whose raw
	// spelling differs from their normalized form (e.g. literal backslashes).
	aliases map[string][]string
}

type gitTreeAliasCache struct {
	mu      sync.Mutex
	entries map[gitTreeAliasKey]*gitTreeAliasIndex
	order   []gitTreeAliasKey
}

var sharedGitTreeAliases = &gitTreeAliasCache{
	entries: make(map[gitTreeAliasKey]*gitTreeAliasIndex),
}

func (c *gitTreeAliasCache) get(key gitTreeAliasKey) (*gitTreeAliasIndex, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	idx, ok := c.entries[key]
	return idx, ok
}

func (c *gitTreeAliasCache) put(key gitTreeAliasKey, idx *gitTreeAliasIndex) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.entries[key]; exists {
		return
	}
	if len(c.order) >= maxGitTreeCacheEntries {
		evict := c.order[0]
		c.order = c.order[1:]
		delete(c.entries, evict)
	}
	c.entries[key] = idx
	c.order = append(c.order, key)
}

func findWorkspaceNormalizedMatches(ctx context.Context, repoRoot, winNorm string) ([]string, error) {
	var matches []string
	var walkErr error
	visited := map[string]struct{}{repoRoot: {}}
	visitedEntries := 0

	var walkDir func(curDiskDir, relDir string, depth int)
	walkDir = func(curDiskDir, relDir string, depth int) {
		if walkErr != nil {
			return
		}
		if err := ctx.Err(); err != nil {
			walkErr = err
			return
		}
		if depth > maxWorkspaceFallbackDepth || visitedEntries >= maxWorkspaceFallbackEntries {
			return
		}
		entries, err := os.ReadDir(curDiskDir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			if walkErr != nil {
				return
			}
			if err := ctx.Err(); err != nil {
				walkErr = err
				return
			}
			visitedEntries++
			if visitedEntries > maxWorkspaceFallbackEntries {
				return
			}
			name := entry.Name()
			if relDir == "" && name == ".git" {
				continue
			}
			entryRel := name
			if relDir != "" {
				entryRel = relDir + "/" + name
			}
			normRel := normalizePath(entryRel)
			canDescend := (normRel != "" && strings.HasPrefix(winNorm, normRel+"/")) || (normRel == "" && strings.Trim(name, "\\") == "")
			entryDiskPath := filepath.Join(curDiskDir, name)

			if entry.IsDir() {
				if canDescend {
					resolved, symErr := filepath.EvalSymlinks(entryDiskPath)
					if symErr == nil && pathutil.WithinBase(repoRoot, resolved) {
						if _, seen := visited[resolved]; !seen {
							visited[resolved] = struct{}{}
							walkDir(entryDiskPath, entryRel, depth+1)
						}
					}
				}
				continue
			}

			if entry.Type()&os.ModeSymlink != 0 {
				resolved, symErr := filepath.EvalSymlinks(entryDiskPath)
				if symErr == nil {
					if info, statErr := os.Stat(resolved); statErr == nil && info.IsDir() {
						if pathutil.WithinBase(repoRoot, resolved) && canDescend {
							if _, seen := visited[resolved]; !seen {
								visited[resolved] = struct{}{}
								walkDir(resolved, entryRel, depth+1)
							}
						}
						continue
					}
				}
			}

			if normRel == winNorm {
				matches = append(matches, entryRel)
			}
		}
	}

	walkDir(repoRoot, "", 0)
	if walkErr != nil {
		return nil, walkErr
	}
	return matches, nil
}

func (fr *FileReader) gitTreeAliasIndex(ctx context.Context, runner *gitcmd.Runner) (string, *gitTreeAliasIndex, error) {
	out, err := runner.Output(ctx, fr.RepoDir, "rev-parse", "--verify", "--end-of-options", fr.Ref+"^{tree}")
	if err != nil {
		return "", nil, err
	}
	treeOID := strings.TrimSpace(string(out))
	if treeOID == "" {
		return "", nil, errors.New("empty git tree oid")
	}

	repoKey := fr.RepoDir
	if canon, canonErr := pathutil.CanonicalPath(fr.RepoDir); canonErr == nil {
		repoKey = canon
	}
	cacheKey := gitTreeAliasKey{repoRoot: repoKey, treeOID: treeOID}
	if cached, ok := sharedGitTreeAliases.get(cacheKey); ok {
		return treeOID, cached, nil
	}

	idx := &gitTreeAliasIndex{}
	entryCount := 0
	streamErr := runner.Stream(ctx, fr.RepoDir, func(r io.Reader) error {
		br := bufio.NewReader(r)
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			rec, err := br.ReadString(0)
			if len(rec) > 0 {
				entry := strings.TrimSuffix(rec, "\x00")
				if entry != "" {
					entryCount++
					if entryCount > maxGitFallbackTreeEntries {
						return errGitTreeFallbackLimit
					}
					if strings.Contains(entry, "\\") {
						if norm := normalizePath(entry); norm != "" && norm != entry {
							if idx.aliases == nil {
								idx.aliases = make(map[string][]string)
							}
							idx.aliases[norm] = append(idx.aliases[norm], entry)
						}
					}
				}
			}
			if err != nil {
				if errors.Is(err, io.EOF) {
					return nil
				}
				return err
			}
		}
	}, "-c", "core.quotepath=false", "ls-tree", "-r", "-z", "--name-only", "--end-of-options", treeOID)
	if errors.Is(streamErr, errGitTreeFallbackLimit) {
		idx.aliases = nil
	} else if streamErr != nil {
		return "", nil, streamErr
	}
	if ctx.Err() != nil {
		return "", nil, ctx.Err()
	}

	sharedGitTreeAliases.put(cacheKey, idx)
	return treeOID, idx, nil
}

func (fr *FileReader) resolveGitFallbackPath(ctx context.Context, runner *gitcmd.Runner, rawPath, cleanRel string) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	if !strings.Contains(rawPath, "\\") {
		return "", false, nil
	}
	winNorm := normalizePath(rawPath)
	if winNorm == cleanRel {
		return "", false, nil
	}
	if winNorm == "" {
		return "", false, fmt.Errorf("file path %q is empty or invalid", rawPath)
	}
	if winNorm == ".." || strings.HasPrefix(winNorm, "../") {
		return "", false, fmt.Errorf("file path %q is outside repository", rawPath)
	}

	treeOID, idx, err := fr.gitTreeAliasIndex(ctx, runner)
	if err != nil {
		if ctx.Err() != nil {
			return "", false, ctx.Err()
		}
		return "", false, nil
	}

	var matches []string
	if aliases := idx.aliases[winNorm]; len(aliases) > 0 {
		matches = append(matches, aliases...)
	}
	if kind, _, kindErr := runner.RunSplit(ctx, fr.RepoDir, "--literal-pathspecs", "ls-tree", "--full-tree", "--format=%(objecttype)", "--end-of-options", treeOID, "--", winNorm); kindErr == nil && kind == "blob\n" {
		matches = append(matches, winNorm)
	} else if ctx.Err() != nil {
		return "", false, ctx.Err()
	}

	switch len(matches) {
	case 0:
		return "", false, nil
	case 1:
		return matches[0], true, nil
	default:
		sort.Strings(matches)
		return "", false, &ambiguousPathError{
			requested:  rawPath,
			candidates: matches,
			ref:        fr.Ref,
		}
	}
}

func (fr *FileReader) readGitBlob(ctx context.Context, rawPath string, consume func(io.Reader) error) (string, error) {
	if fr.Ref == "" {
		return "", errors.New("file read requires a revision")
	}
	runner := fr.Runner
	if runner == nil {
		runner = gitcmd.New(1)
	}
	root := isGitTreeRoot(rawPath)
	if root {
		object := fr.Ref + ":"
		err := runner.Stream(ctx, fr.RepoDir, func(source io.Reader) error {
			_, err := io.Copy(io.Discard, source)
			return err
		}, "cat-file", "tree", "--end-of-options", object)
		if err != nil {
			return "", fmt.Errorf("inspect %s: %w", object, err)
		}
		return "", directoryReadError(rawPath)
	}

	cleanRel := cleanNativeRepoPath(rawPath)
	if cleanRel == "" {
		return "", fmt.Errorf("file path %q is empty or invalid", rawPath)
	}
	if cleanRel == ".." || strings.HasPrefix(cleanRel, "../") {
		return "", fmt.Errorf("file path %q is outside repository", rawPath)
	}

	object := fr.Ref + ":" + cleanRel
	readErr := runner.Stream(ctx, fr.RepoDir, consume, "cat-file", "blob", "--end-of-options", object)
	if readErr == nil {
		return cleanRel, nil
	}
	var exitErr *exec.ExitError
	if !errors.As(readErr, &exitErr) && !errors.Is(readErr, gitcmd.ErrAnalysisGitRead) {
		return "", fmt.Errorf("read %s: %w", object, readErr)
	}

	kind, diagnostic, err := runner.RunSplit(ctx, fr.RepoDir, "--literal-pathspecs", "ls-tree", "--full-tree", "--format=%(objecttype)", "--end-of-options", fr.Ref, "--", strings.TrimSuffix(cleanRel, "/"))
	if err != nil {
		return "", fmt.Errorf("inspect %s: %w: %s", object, err, strings.TrimSpace(diagnostic))
	}
	switch kind {
	case "":
		target, resolved, fallbackErr := fr.resolveGitFallbackPath(ctx, runner, rawPath, cleanRel)
		if fallbackErr != nil {
			return "", fallbackErr
		}
		if resolved {
			fallbackObject := fr.Ref + ":" + target
			if err := runner.Stream(ctx, fr.RepoDir, consume, "cat-file", "blob", "--end-of-options", fallbackObject); err == nil {
				return target, nil
			} else if !errors.As(err, &exitErr) && !errors.Is(err, gitcmd.ErrAnalysisGitRead) {
				return "", fmt.Errorf("read %s: %w", fallbackObject, err)
			}
		}
		return "", missingFile(rawPath, "revision "+fr.Ref, os.ErrNotExist)
	case "tree\n":
	default:
		return "", fmt.Errorf("read %s: %w", object, readErr)
	}
	err = runner.Stream(ctx, fr.RepoDir, func(source io.Reader) error {
		_, err := io.Copy(io.Discard, source)
		return err
	}, "cat-file", "tree", "--end-of-options", object)
	if err != nil {
		return "", fmt.Errorf("inspect %s: %w", object, err)
	}
	return "", directoryReadError(rawPath)
}

// ReadLines returns a window of lines from the file plus the total line count.
// startLine is 1-based; maxLines is the maximum number of lines to collect.
func (fr *FileReader) ReadLines(ctx context.Context, path string, startLine, maxLines int) ([]string, int, error) {
	_, lines, total, err := fr.readLinesResolved(ctx, path, startLine, maxLines)
	return lines, total, err
}

func (fr *FileReader) readLinesResolved(ctx context.Context, path string, startLine, maxLines int) (string, []string, int, error) {
	var lines []string
	var total int
	resolvedPath, err := fr.read(ctx, path, func(source io.Reader) error {
		var err error
		lines, total, err = scanLines(source, startLine, maxLines)
		return err
	})
	if err != nil {
		return "", nil, 0, err
	}
	return resolvedPath, lines, total, nil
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
