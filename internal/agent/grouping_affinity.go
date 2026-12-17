// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"cmp"
	"context"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/groupsyntax"
	"github.com/alibaba/open-code-review/internal/model"
)

const (
	strongAffinity = 80
	syntaxAffinity = 90
)

type filePair struct{ left, right int }

func pair(left, right int) filePair {
	return filePair{min(left, right), max(left, right)}
}

type affinityEdge struct {
	filePair
	score   int
	reason  string
	reverse bool
	uses    [2][]string
}

type fileProfile struct {
	stem, pairStem, ext, dir string
	test, header, docs       bool
	tokens                   int
}

var testSuffix = regexp.MustCompile(`(?:[._-](?:test|spec)|Test)$`)
var quotedFile = regexp.MustCompile(`["']([a-zA-Z0-9_./-]{1,240}\.[a-zA-Z0-9]{1,10})["']`)

var quotedInclude = regexp.MustCompile(`^#\s*include\s*"`)

func profile(name string) fileProfile {
	base := path.Base(name)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	trimmed := strings.TrimPrefix(strings.TrimPrefix(testSuffix.ReplaceAllString(stem, ""), "test_"), "test-")
	info := fileProfile{stem: stem, pairStem: trimmed, ext: ext, dir: path.Dir(name), test: trimmed != stem}
	switch ext {
	case ".h", ".hpp", ".hh":
		info.header = true
	case ".md", ".rst", ".adoc":
		info.docs = true
	}
	return info
}

func affinityGraph(ctx context.Context, files []model.Diff, profiles []fileProfile, facts map[int]groupsyntax.Facts, postings map[string][]nameOccurrence) []affinityEdge {
	if len(files) > maxEvidenceFiles {
		return nil
	}
	byStem := make(map[string][]int)
	paths := make(map[string]int)
	basenames := make(map[string]int)
	definitions := make(map[string]int)
	references := make(map[string]int)
	indexUnique := func(index map[string]int, key string, id int) {
		if previous, ok := index[key]; ok && previous != id {
			index[key] = -1
		} else {
			index[key] = id
		}
	}
	for id, file := range files {
		stem := profiles[id].pairStem
		byStem[stem] = append(byStem[stem], id)
		indexUnique(paths, file.NewPath, id)
		indexUnique(basenames, path.Base(file.NewPath), id)
		for _, name := range facts[id].Definitions {
			indexUnique(definitions, name, id)
		}
	}
	for id := range files {
		for _, name := range facts[id].References {
			if def, ok := definitions[name]; ok && def >= 0 && def != id {
				references[name]++
			}
		}
	}
	links := make(map[filePair]affinityEdge)
	record := func(from, to, score int, reason string) {
		key := pair(from, to)
		edge := links[key]
		if reason != "" && (edge.reason == "" || score > edge.score) {
			edge.reason, edge.reverse = reason, from != key.left
		}
		edge.filePair, edge.score = key, max(score, edge.score)
		links[key] = edge
	}
	shared := make(map[filePair]int)
	for _, occurrences := range postings {
		if len(occurrences) > maxEvidenceFanout {
			continue
		}
		for offset, left := range occurrences {
			for _, right := range occurrences[offset+1:] {
				if left.side != addedSide|removedSide || right.side != addedSide|removedSide {
					shared[pair(left.index, right.index)]++
				}
			}
		}
	}
	for key, count := range shared {
		if count >= 2 {
			record(key.left, key.right, 55, "")
		}
	}
	remaining := maxEvidenceBytes
	for id, file := range files {
		if ctx.Err() != nil {
			return nil
		}
		info := profiles[id]
		if matches := byStem[info.pairStem]; len(matches) <= maxEvidenceFanout && info.pairStem != "" {
			for _, other := range matches {
				if other <= id {
					continue
				}
				peer := profiles[other]
				key := pair(id, other)
				switch {
				case info.ext == peer.ext && info.test != peer.test:
					if info.dir == peer.dir || (len(matches) == 2 && shared[key] > 0) {
						record(id, other, 85, "forms a test/source pair with")
					} else {
						record(id, other, 45, "may form a test/source pair with")
					}
				case info.dir == peer.dir && info.stem == peer.stem && info.header != peer.header:
					if slices.Contains([]string{".c", ".cpp", ".cc", ".cxx"}, info.ext) || slices.Contains([]string{".c", ".cpp", ".cc", ".cxx"}, peer.ext) {
						record(id, other, 85, "forms a header/source pair with")
					}
				}
			}
		}
		for _, name := range facts[id].References {
			other, found := definitions[name]
			if !found || other < 0 || other == id || references[name] > maxEvidenceFanout {
				continue
			}
			key := pair(id, other)
			peer := profiles[other]
			score := 60
			if info.ext == peer.ext && len(name) >= 6 && (peer.stem == name || (info.dir == peer.dir && shared[key] >= 2)) {
				score = syntaxAffinity
			}
			record(other, id, score, "")
			edge := links[key]
			// Keep both directions even when a stronger edge wins the routing score.
			caller := 0
			if id == key.right {
				caller = 1
			}
			edge.uses[caller] = append(edge.uses[caller], name)
			links[key] = edge
		}
		if file.IsBinary || file.IsDeleted || len(file.Diff) > maxEvidenceFileBytes || len(file.Diff) > remaining {
			continue
		}
		remaining -= len(file.Diff)
		cpp := info.header || info.ext == ".c" || info.ext == ".cpp" || info.ext == ".cc" || info.ext == ".cxx" || info.ext == ".hxx"
		for _, hunk := range diff.ParseHunks(file.Diff) {
			for _, line := range hunk.Lines {
				if line.Type != diff.HunkAdded || len(line.Content) > 4096 {
					continue
				}
				code := strings.TrimSpace(line.Content)
				include := cpp && quotedInclude.MatchString(code)
				if strings.HasPrefix(code, "//") || (!include && strings.HasPrefix(code, "# ")) || strings.HasPrefix(code, "*") {
					continue
				}
				for pos, match := range quotedFile.FindAllStringSubmatch(code, 8) {
					if include && pos > 0 {
						break
					}
					name := match[1]
					relative := strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../")
					lookup := paths
					if relative {
						name = path.Join(info.dir, name)
					} else if !strings.Contains(name, "/") {
						lookup = basenames
					}
					other, ok := lookup[name]
					if include && !relative {
						if local, found := paths[path.Join(info.dir, name)]; found {
							other, ok = local, true
						}
					}
					if !ok && relative && (info.ext == ".ts" || info.ext == ".tsx") && strings.HasSuffix(name, ".js") {
						other, ok = paths[strings.TrimSuffix(name, ".js")+".ts"]
						ok = ok && shared[pair(id, other)] != 0
					}
					if ok && other >= 0 && other != id {
						record(id, other, strongAffinity, "mentions a file matching")
					}
				}
			}
		}
	}
	edges := make([]affinityEdge, 0, len(links))
	for _, edge := range links {
		edges = append(edges, edge)
	}
	distance := func(edge affinityEdge) int {
		if profiles[edge.left].dir == profiles[edge.right].dir {
			return 0
		}
		return 1
	}
	slices.SortFunc(edges, func(left, right affinityEdge) int {
		return cmp.Or(right.score-left.score, distance(left)-distance(right),
			shared[right.filePair]-shared[left.filePair], left.left-right.left, left.right-right.right)
	})
	return edges
}
