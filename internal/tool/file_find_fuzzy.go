// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"path"
	"sort"
	"strings"
)

// fileFindMediaExtensions are left out of approximate matching: a near miss on
// an image, archive or compiled artifact is noise when the model is looking for
// code. Exact matching still lists them, so a referenced asset can be confirmed.
var fileFindMediaExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".bmp": true, ".ico": true,
	".webp": true, ".tif": true, ".tiff": true, ".psd": true, ".svg": true,
	".mp3": true, ".wav": true, ".ogg": true, ".flac": true, ".m4a": true,
	".mp4": true, ".mov": true, ".avi": true, ".mkv": true, ".webm": true,
	".woff": true, ".woff2": true, ".ttf": true, ".otf": true, ".eot": true,
	".pdf": true, ".zip": true, ".tar": true, ".gz": true, ".tgz": true, ".bz2": true,
	".xz": true, ".7z": true, ".rar": true, ".jar": true, ".war": true, ".class": true,
	".so": true, ".dll": true, ".dylib": true, ".exe": true, ".bin": true, ".o": true,
	".a": true, ".pyc": true, ".wasm": true,
}

func isMediaOrBinaryPath(filePath string) bool {
	return fileFindMediaExtensions[strings.ToLower(path.Ext(filePath))]
}

func normalizeFileName(name string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '_', '-', ' ', '.':
			return -1
		}
		return r
	}, strings.ToLower(name))
}

func fileBaseName(filePath string) string {
	if idx := strings.LastIndex(filePath, "/"); idx != -1 {
		return filePath[idx+1:]
	}
	return filePath
}

// Base-name matches win over full-path matches, as in MatchFileNames.
func matchNormalizedFileNames(ctx context.Context, files []string, queryName string, allowed func(string) bool) ([]string, error) {
	query := normalizeFileName(strings.ReplaceAll(queryName, "\\", "/"))
	if query == "" {
		return nil, nil
	}
	var baseMatches, pathMatches []string
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		normalized := normalizeFileName(f)
		if !strings.Contains(normalized, query) || (allowed != nil && !allowed(f)) {
			continue
		}
		if strings.Contains(normalizeFileName(fileBaseName(f)), query) {
			baseMatches = append(baseMatches, f)
		} else if len(baseMatches) == 0 {
			pathMatches = append(pathMatches, f)
		}
	}
	if len(baseMatches) > 0 {
		return baseMatches, nil
	}
	return pathMatches, nil
}

type fuzzyFileMatch struct {
	path string
	// subsequence marks a match found only as letters in order, ranked
	// after every match within the edit-distance budget.
	subsequence bool
	cost        int
	coverage    float64
}

// Queries shorter than three characters match too much to rank, so they
// return nothing.
func fuzzyMatchFileNames(ctx context.Context, files []string, queryName string, allowed func(string) bool) ([]string, error) {
	query := []rune(normalizeFileName(strings.ReplaceAll(queryName, "\\", "/")))
	if len(query) < 3 {
		return nil, nil
	}
	usePath := strings.ContainsRune(string(query), '/')
	maxCost := fuzzyMaxCost(len(query))
	var scorer substringCostScorer
	var matches []fuzzyFileMatch
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if isMediaOrBinaryPath(f) || (allowed != nil && !allowed(f)) {
			continue
		}
		candidate := fileBaseName(f)
		if usePath {
			candidate = f
		}
		target := []rune(normalizeFileName(candidate))
		match := fuzzyFileMatch{path: f, coverage: float64(len(query)) / float64(max(len(target), 1))}
		if cost := scorer.cost(query, target); cost <= maxCost {
			match.cost = cost
		} else if len(query) >= 5 {
			span := shortestSubsequenceSpan(query, target, 2*len(query))
			if span == 0 {
				continue
			}
			match.subsequence = true
			match.cost = span - len(query)
		} else {
			continue
		}
		matches = append(matches, match)
	}
	sort.SliceStable(matches, func(i, j int) bool {
		a, b := matches[i], matches[j]
		if a.subsequence != b.subsequence {
			return !a.subsequence
		}
		if a.cost != b.cost {
			return a.cost < b.cost
		}
		if a.coverage != b.coverage {
			return a.coverage > b.coverage
		}
		if len(a.path) != len(b.path) {
			return len(a.path) < len(b.path)
		}
		return a.path < b.path
	})
	paths := make([]string, len(matches))
	for i, match := range matches {
		paths[i] = match.path
	}
	return paths, nil
}

// fuzzyMaxCost is the edit budget for a query. A query of four characters or
// fewer gets none: one edit there matches nearly every name.
func fuzzyMaxCost(queryLen int) int {
	switch {
	case queryLen <= 4:
		return 0
	case queryLen <= 7:
		return 1
	case queryLen <= 12:
		return 2
	default:
		return 3
	}
}

// substringCostScorer keeps its rows between calls, so scoring every file in a
// large repository does not allocate per file.
type substringCostScorer struct {
	before, prev, cur []int
}

// cost is the fewest edits turning query into some substring of target; a swap
// of neighbors is one edit, the commonest typo.
func (scorer *substringCostScorer) cost(query, target []rune) int {
	width := len(target) + 1
	if cap(scorer.cur) < width {
		scorer.before, scorer.prev, scorer.cur = make([]int, width), make([]int, width), make([]int, width)
	}
	before, prev, cur := scorer.before[:width], scorer.prev[:width], scorer.cur[:width]
	clear(before)
	clear(prev)
	for i := 1; i <= len(query); i++ {
		cur[0] = i
		for j := 1; j <= len(target); j++ {
			cost := 1
			if query[i-1] == target[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j-1]+cost, prev[j]+1, cur[j-1]+1)
			if i > 1 && j > 1 && query[i-1] == target[j-2] && query[i-2] == target[j-1] {
				cur[j] = min(cur[j], before[j-2]+1)
			}
		}
		before, prev, cur = prev, cur, before
	}
	best := len(query)
	for _, cost := range prev {
		best = min(best, cost)
	}
	return best
}

// shortestSubsequenceSpan is the length of the shortest stretch of target, at
// most maxSpan long, that holds query's characters in order, or 0 when none.
func shortestSubsequenceSpan(query, target []rune, maxSpan int) int {
	best := 0
	for start := 0; start+len(query) <= len(target); start++ {
		if target[start] != query[0] {
			continue
		}
		next, end := 1, start
		for next < len(query) && end+1 < len(target) && end+1-start < maxSpan {
			end++
			if target[end] == query[next] {
				next++
			}
		}
		if next == len(query) && (best == 0 || end-start+1 < best) {
			best = end - start + 1
			if best == len(query) {
				return best
			}
		}
	}
	return best
}
