// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewtask"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/stdout"
	"github.com/alibaba/open-code-review/internal/telemetry"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// filterTools defines the two mutually exclusive tools for the review filter.
// The model MUST call exactly one: either report incorrect comments, or approve all.
var filterTools = []llm.ToolDef{
	{
		Type: "function",
		Function: llm.FunctionDef{
			Name: "report_incorrect_comments",
			Description: "Report review comments that this diff proves to be factually wrong: either the code they target is absent from the diff, " +
				"or one diff line literally contradicts their central claim. For every id listed you must be able to name that line. " +
				"Do not use this for comments you merely find unconvincing, unverifiable, or low-value, nor for comments about memory safety, " +
				"concurrency, linkage consistency, unused parameters, or behavioral changes.",
			// Field order matters and is load-bearing. Go serializes these
			// properties alphabetically, so "analysis" is emitted before
			// "comment_ids" and the model reasons before it commits. With the
			// order reversed it picks ids first and cannot retract them: replaying
			// recorded sessions showed it writing "this is a protected subject, I
			// should not remove it" in the later field while the id stayed in the
			// earlier one. Do not rename these fields into a different relative
			// order.
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"analysis": map[string]any{
						"type": "array",
						"description": "Work through every candidate comment BEFORE deciding. One entry per candidate: its id, " +
							"whether its subject hits the protected-subject veto (Step 1) or the value veto (Step 2), " +
							"the exact diff line that refutes it if any, and your final call. " +
							"Only ids you conclude here as removable may appear in comment_ids.",
						"items": map[string]any{"type": "string"},
					},
					"comment_ids": map[string]any{
						"type":        "array",
						"description": "IDs concluded removable in analysis, e.g. [\"c-0\", \"c-2\"]. Must not be empty.",
						"items":       map[string]any{"type": "string"},
					},
				},
				"required": []any{"analysis", "comment_ids"},
			},
		},
	},
	{
		Type: "function",
		Function: llm.FunctionDef{
			Name: "approve_all_comments",
			Description: "Keep every review comment. Call this whenever no comment clears the removal bar — including when comments look doubtful, " +
				"cannot be verified from the diff alone, or seem minor. This is the expected outcome for most files.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	},
}

// executeGroupReviewFilter runs the REVIEW_FILTER_TASK for a file group.
// When from is non-nil, only comments at indices >= from[path] for each path
// are candidates for filtering (per-round isolation). When from is nil, all
// comments for the group's paths are filtered (legacy full-group behavior).
func (a *Agent) executeGroupReviewFilter(ctx context.Context, g FileGroup, from map[string]int) {
	groupKey := fileGroupKey(g.Diffs)
	ctx, span := telemetry.StartSpan(ctx, "review_filter.execute")
	defer span.End()
	telemetry.SetAttr(span, "group.label", groupKey)

	ft := a.args.Template.ReviewFilterTask
	if ft == nil || len(ft.Messages) == 0 {
		return
	}

	if a.args.SkipFilter {
		telemetry.SetAttr(span, "skipped", true)
		fmt.Fprintf(stdout.Writer(), "[ocr] Review filter skipped for group %q (--no-filter)\n", groupKey)
		return
	}

	// Collect candidate comments with their true per-path indices.
	type filterCandidate struct {
		cm      model.LlmComment
		pathIdx int
	}
	var candidates []filterCandidate
	for _, d := range g.Diffs {
		all := a.args.CommentCollector.CommentsForPath(d.NewPath)
		start := 0
		if from != nil {
			start = min(from[d.NewPath], len(all))
		}
		for i := start; i < len(all); i++ {
			candidates = append(candidates, filterCandidate{cm: all[i], pathIdx: i})
		}
	}
	if len(candidates) == 0 {
		return
	}
	telemetry.SetAttr(span, "comments.before", len(candidates))

	candidateComments := make([]model.LlmComment, len(candidates))
	for i, c := range candidates {
		candidateComments[i] = c.cm
	}
	messages := reviewtask.RenderMessages(ft.Messages,
		"{{path}}", groupKey,
		"{{diff}}", buildConcatenatedDiffs(g.Diffs),
		"{{comments}}", reviewtask.CommentsJSON(candidateComments),
	)

	resp, err := a.runner.RunPhase(ctx, groupKey, session.ReviewFilterTask, messages, filterTools)
	if err != nil {
		fmt.Fprintf(stdout.Writer(), "[ocr] Review filter failed for group %q: %v\n", groupKey, err)
		span.SetStatus(codes.Error, err.Error())
		span.RecordError(err)
		return
	}
	indices := parseFilterToolCalls(resp.ToolCalls(), len(candidates))
	if indices == nil {
		indices = parseFilterResponse(resp.Content(), len(candidates))
	}
	telemetry.SetAttr(span, "comments.filtered", len(indices))
	if len(indices) == 0 {
		telemetry.Event(ctx, "review_filter.completed",
			attribute.String("group.label", groupKey),
			attribute.Int("total_comments", len(candidates)),
			attribute.Int("removed", 0))
		return
	}

	// Map candidate indices to per-path removals using the true pathIdx.
	perPath := make(map[string]map[int]struct{})
	for i, c := range candidates {
		if _, remove := indices[i]; !remove {
			continue
		}
		if perPath[c.cm.Path] == nil {
			perPath[c.cm.Path] = make(map[int]struct{})
		}
		perPath[c.cm.Path][c.pathIdx] = struct{}{}
	}
	var totalRemoved int
	for path, idxSet := range perPath {
		a.args.CommentCollector.RemoveByPathAndIndices(path, idxSet)
		totalRemoved += len(idxSet)
	}
	telemetry.Event(ctx, "review_filter.completed",
		attribute.String("group.label", groupKey),
		attribute.Int("total_comments", len(candidates)),
		attribute.Int("removed", totalRemoved))
	fmt.Fprintf(stdout.Writer(), "[ocr] Review filter removed %d comment(s) for group %q\n", totalRemoved, groupKey)
}

// parseFilterToolCalls extracts comment indices from the filter tool call response.
// Returns nil if no matching tool call is found, allowing fallback to text-based parsing.
// Returns an empty map (non-nil) for approve_all_comments or an empty comment_ids list.
func parseFilterToolCalls(calls []llm.ToolCall, total int) map[int]struct{} {
	var indices map[int]struct{}
	for _, call := range calls {
		switch call.Function.Name {
		case "approve_all_comments":
			if indices == nil {
				indices = make(map[int]struct{})
			}
		case "report_incorrect_comments":
			var args struct {
				CommentIDs []string `json:"comment_ids"`
			}
			if err := json.Unmarshal([]byte(call.Function.Arguments), &args); err != nil {
				fmt.Fprintf(stdout.Writer(), "[ocr] Review filter: failed to parse tool call arguments: %v\n", err)
				continue
			}
			if indices == nil {
				indices = make(map[int]struct{})
			}
			for _, id := range args.CommentIDs {
				var idx int
				if _, err := fmt.Sscanf(id, "c-%d", &idx); err == nil && idx >= 0 && idx < total {
					indices[idx] = struct{}{}
				}
			}
		}
	}
	return indices
}

// parseFilterResponse extracts comment indices from the LLM filter response.
// Returns a set of 0-based indices. Invalid IDs or out-of-range indices are ignored.
func parseFilterResponse(raw string, total int) map[int]struct{} {
	raw = llmloop.StripMarkdownFences(raw)
	var ids []string
	if err := json.Unmarshal([]byte(raw), &ids); err != nil {
		preview := raw
		if len(preview) > 200 {
			preview = preview[:200] + "..."
		}
		fmt.Fprintf(stdout.Writer(), "[ocr] Review filter: failed to parse LLM response: %v, raw: %s\n", err, preview)
		return nil
	}
	indices := make(map[int]struct{})
	for _, id := range ids {
		var idx int
		if _, err := fmt.Sscanf(id, "c-%d", &idx); err == nil && idx >= 0 && idx < total {
			indices[idx] = struct{}{}
		}
	}
	return indices
}
