// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewtask"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/stdout"
)

// maybeRunDedup, when the template has a DedupTask and the batch produced
// at least DedupMinComments comments, invokes the DEDUP_TASK LLM to merge
// near-duplicate findings. On any failure (LLM error / malformed JSON /
// invalid grouping) the original batch comments are kept unchanged — dedup
// is a best-effort optimization, never a correctness gate. The returned map
// contains safe per-file checkpoints: canonical comments for same-file groups
// and original comments for cross-file groups.
func (a *Agent) maybeRunDedup(ctx context.Context, batchIdx, batchStart int) map[string][]model.LlmComment {
	if !a.dedupEnabled() {
		return nil
	}
	dt := a.args.Template.DedupTask
	minN := a.args.Template.DedupMinComments
	if minN <= 0 {
		minN = 2
	}

	batchComments := a.args.CommentCollector.Since(batchStart)
	if len(batchComments) < minN {
		return nil
	}

	messages := reviewtask.RenderMessages(dt.Messages, "{{batch_comments}}", reviewtask.CommentsJSON(batchComments))
	// Use a synthetic file path keyed by batch index so the session JSONL
	// keeps dedup records distinct from per-file plan/main records.
	pathKey := fmt.Sprintf("__scan_dedup_batch_%d__", batchIdx)
	resp, err := a.runner.RunPhase(ctx, pathKey, session.MemoryCompressionTask, messages, nil)
	if err != nil {
		fmt.Fprintf(stdout.Writer(), "[ocr] scan dedup failed for batch #%d: %v (keeping originals)\n", batchIdx, err)
		return nil
	}

	deduped, dedupCheckpoints, ok := applyDedupGroupsWithCheckpoints(resp.Content(), batchComments)
	if !ok {
		fmt.Fprintf(stdout.Writer(), "[ocr] scan dedup batch #%d: malformed groups, keeping originals\n", batchIdx)
		return nil
	}
	if len(deduped) == len(batchComments) {
		// No-op result — don't bother rewriting the collector.
		return nil
	}
	a.args.CommentCollector.ReplaceSince(batchStart, deduped)
	fmt.Fprintf(stdout.Writer(), "[ocr] scan dedup batch #%d: %d → %d comments\n", batchIdx, len(batchComments), len(deduped))
	return dedupCheckpoints
}

// applyDedupGroups parses the DEDUP_TASK output and returns the deduped
// comment slice. Returns (nil, false) when the response is malformed OR
// when the groups don't cover every input id exactly once (safety: we
// refuse to silently drop comments we can't account for).
func applyDedupGroups(rawJSON string, originals []model.LlmComment) ([]model.LlmComment, bool) {
	comments, _, ok := applyDedupGroupsWithCheckpoints(rawJSON, originals)
	return comments, ok
}

func applyDedupGroupsWithCheckpoints(
	rawJSON string,
	originals []model.LlmComment,
) ([]model.LlmComment, map[string][]model.LlmComment, bool) {
	stripped := llmloop.StripMarkdownFences(rawJSON)
	stripped = strings.TrimSpace(stripped)
	if stripped == "" {
		return nil, nil, false
	}
	var parsed struct {
		Groups []struct {
			Members       []string `json:"members"`
			MergedContent string   `json:"merged_content,omitempty"`
		} `json:"groups"`
	}
	if err := json.Unmarshal([]byte(stripped), &parsed); err != nil {
		return nil, nil, false
	}

	idToIdx := make(map[string]int, len(originals))
	for i := range originals {
		idToIdx[fmt.Sprintf("c-%d", i)] = i
	}

	seen := make(map[string]bool, len(originals))
	var out []model.LlmComment
	checkpoints := make(map[string][]model.LlmComment)
	for _, g := range parsed.Groups {
		if len(g.Members) == 0 {
			return nil, nil, false
		}
		canonicalIdx, ok := idToIdx[g.Members[0]]
		if !ok {
			return nil, nil, false
		}
		memberPaths := make(map[string]bool)
		memberIndices := make([]int, 0, len(g.Members))
		for _, id := range g.Members {
			idx, exists := idToIdx[id]
			if !exists {
				return nil, nil, false // unknown id
			}
			if seen[id] {
				return nil, nil, false // duplicate assignment
			}
			seen[id] = true
			memberPaths[originals[idx].Path] = true
			memberIndices = append(memberIndices, idx)
		}
		canonical := originals[canonicalIdx]
		if len(g.Members) > 1 && g.MergedContent != "" {
			canonical.Content = g.MergedContent
		}
		out = append(out, canonical)
		if len(memberPaths) == 1 {
			checkpoints[canonical.Path] = append(checkpoints[canonical.Path], canonical)
			continue
		}
		for _, idx := range memberIndices {
			original := originals[idx]
			checkpoints[original.Path] = append(checkpoints[original.Path], original)
		}
	}

	if len(seen) != len(originals) {
		return nil, nil, false // some id missing
	}
	return out, checkpoints, true
}
