// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"sync"

	"github.com/alibaba/open-code-review/internal/model"
)

// CommentCollector is a thread-safe, per-Agent comment store.
// Each Agent instance owns its own collector so reviews across different repos do not interfere.
type CommentCollector struct {
	mu       sync.Mutex
	comments []model.LlmComment
	byPath   map[string][]int
}

// NewCommentCollector creates an empty collector.
func NewCommentCollector() *CommentCollector {
	return &CommentCollector{}
}

// Add appends a comment to the collector.
func (c *CommentCollector) Add(cm model.LlmComment) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byPath != nil {
		c.byPath[cm.Path] = append(c.byPath[cm.Path], len(c.comments))
	}
	c.comments = append(c.comments, cm)
}

// Comments returns all collected comments.
func (c *CommentCollector) Comments() []model.LlmComment {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]model.LlmComment, len(c.comments))
	copy(out, c.comments)
	return out
}

// A direct scan is cheaper for small collections. BenchmarkCommentPaths
// measures both sides of the crossover, including the cost of building the index.
const commentIndexThreshold = 64

func (c *CommentCollector) CountForPath(path string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byPath != nil {
		return len(c.byPath[path])
	}
	n := 0
	for i := range c.comments {
		if c.comments[i].Path == path {
			n++
		}
	}
	return n
}

// CommentsForPath returns an independent snapshot in collection order.
func (c *CommentCollector) CommentsForPath(path string) []model.LlmComment {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.comments) < commentIndexThreshold {
		var out []model.LlmComment
		for i := range c.comments {
			if c.comments[i].Path == path {
				out = append(out, c.comments[i])
			}
		}
		return out
	}
	// Only per-path reads need the index. Compaction invalidates positions.
	if c.byPath == nil {
		c.byPath = make(map[string][]int)
		for i := range c.comments {
			p := c.comments[i].Path
			c.byPath[p] = append(c.byPath[p], i)
		}
	}
	indices := c.byPath[path]
	if len(indices) == 0 {
		return nil
	}
	out := make([]model.LlmComment, len(indices))
	for i, index := range indices {
		out[i] = c.comments[index]
	}
	return out
}

// Snapshot returns the current count of stored comments. Pair with Since /
// ReplaceSince to operate on the comments added between two points in time
// (e.g. before / after a scan batch).
func (c *CommentCollector) Snapshot() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.comments)
}

// Since returns a copy of all comments stored at index ≥ start. Returns nil
// when no new comments have been added since the snapshot.
func (c *CommentCollector) Since(start int) []model.LlmComment {
	c.mu.Lock()
	defer c.mu.Unlock()
	if start < 0 {
		start = 0
	}
	if start >= len(c.comments) {
		return nil
	}
	out := make([]model.LlmComment, len(c.comments)-start)
	copy(out, c.comments[start:])
	return out
}

// ReplaceSince replaces comments[start:] with the given replacements.
// Useful for batch-level dedup: take a Snapshot, run a batch, dedup the
// new comments, then apply the deduped list back. Indices > len(comments)
// are ignored (no-op).
func (c *CommentCollector) ReplaceSince(start int, replacements []model.LlmComment) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if start < 0 {
		start = 0
	}
	if start > len(c.comments) {
		return
	}
	c.byPath = nil
	clear(c.comments[start:])
	c.comments = append(c.comments[:start], replacements...)
}

// RemoveByPathAndIndices removes comments for a given path whose per-path index
// (0-based position among all comments with that path) is in the indices set.
func (c *CommentCollector) RemoveByPathAndIndices(path string, indices map[int]struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	kept := c.comments[:0]
	pathIdx := 0
	for _, cm := range c.comments {
		if cm.Path == path {
			if _, remove := indices[pathIdx]; remove {
				pathIdx++
				continue
			}
			pathIdx++
		}
		kept = append(kept, cm)
	}
	if len(kept) != len(c.comments) {
		c.byPath = nil
		clear(c.comments[len(kept):])
	}
	c.comments = kept
}
