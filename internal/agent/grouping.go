// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/groupsyntax"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/stdout"
	"github.com/alibaba/open-code-review/internal/telemetry"
)

const maxFilesPerGroup = 10

const groupingToolName = "submit_review_groups"

var groupingTools = []llm.ToolDef{{
	Type: "function",
	Function: llm.FunctionDef{
		Name:        groupingToolName,
		Description: "Submit the complete review partition exactly once.",
		Parameters: map[string]any{
			"type":     "object",
			"required": []any{"groups"},
			"properties": map[string]any{
				"groups": map[string]any{
					"type": "array", "minItems": 1,
					"items": map[string]any{
						"type":     "object",
						"required": []any{"label", "files"},
						"properties": map[string]any{
							"label": map[string]any{"type": "string", "description": "Short theme description"},
							"files": map[string]any{
								"type": "array", "minItems": 1, "maxItems": maxFilesPerGroup,
								"items": map[string]any{"type": "integer", "minimum": 0},
							},
						},
					},
				},
			},
		},
	},
}}

const smallChangeSetLabel = "small change set"

// FileGroup is a set of semantically related diffs to be reviewed in one LLM call.
type FileGroup struct {
	Label string
	Diffs []model.Diff
}

// FileGroupInfo is the exported, JSON-friendly representation of a file group.
type FileGroupInfo struct {
	Label string   `json:"label"`
	Files []string `json:"files"`
}

// groupingResponse is one group as returned by the LLM. Files holds the integer
// indices printed beside each file in buildFileList, not paths: an index costs a
// few output tokens where a path costs its full length, so the response stays
// well inside the completion limit even for large change sets and no longer
// truncates into a whole-set fallback.
type groupingResponse struct {
	Label string `json:"label"`
	Files []*int `json:"files"`
}

// groupDiffsResult holds the grouping output and any LLM usage to record.
type groupDiffsResult struct {
	groups []FileGroup
	usage  *llm.UsageInfo
}

// groupingSessionOpts carries optional session-recording context.
// When non-nil, callGroupingLLM writes an LLM request/response record into the
// session history so the grouping call is visible in retry reports and viewers.
type groupingSessionOpts struct {
	session  *session.SessionHistory
	provider string
	model    string
}

func groupDiffs(ctx context.Context, diffs []model.Diff, client llm.LLMClient, modelName string, tpl template.Template, tokenLimit int, sessOpts *groupingSessionOpts) groupDiffsResult {
	if len(diffs) <= 1 {
		// Nothing to partition, whatever the thresholds say. This short-circuit is
		// unconditional and must stay ahead of GroupingPlan, which returns
		// GroupingViaLLM once GroupingMinFiles is 0 — that would send a grouping
		// call for a single file. Keeping it here also keeps the group's label as
		// the file path rather than smallChangeSetLabel.
		//
		// The skip is still reported: someone counting skipped groupings must not
		// have to know about a hidden path. Telemetry only, though — it is
		// aggregated and has to be complete, whereas a reader of the terminal does
		// not need telling that one file needs no partition.
		if len(diffs) == 1 {
			totalChanged, _ := diffsChurn(diffs)
			emitGroupingSkipped(ctx, template.GroupingPerFile, len(diffs), totalChanged, tpl)
		}
		return groupDiffsResult{groups: toSingleFileGroups(diffs)}
	}

	if ctx == nil {
		ctx = context.Background()
	}
	totalChanged, _ := diffsChurn(diffs)
	strategy := tpl.GroupingPlan(len(diffs), totalChanged)
	facts := groupsyntax.Extract(ctx, diffs)
	if ctx.Err() != nil {
		return groupDiffsResult{groups: toSingleFileGroups(diffs)}
	}
	plan := newReviewPlan(ctx, diffs, tokenLimit, facts)
	if plan == nil || ctx.Err() != nil {
		return groupDiffsResult{groups: toSingleFileGroups(diffs)}
	}
	if strategy == template.GroupingBundleAll {
		plan.bundleUnknown()
	}
	var ids []int
	if strategy == template.GroupingViaLLM && tpl.GroupingTask != nil && len(tpl.GroupingTask.Messages) > 0 {
		ids = plan.candidates()
	}
	telemetry.Event(ctx, "grouping.planned",
		telemetry.AnyToAttr("syntax.files", len(facts)),
		telemetry.AnyToAttr("affinity.edges", len(plan.edges)),
		telemetry.AnyToAttr("candidate.files", len(ids)))
	if len(ids) > 1 {
		candidates, hints := plan.request(ids)
		groups, usage, err := callGroupingLLM(ctx, candidates, client, modelName, tpl, tokenLimit, sessOpts, hints)
		if err != nil {
			fmt.Fprintf(stdout.Writer(), "[ocr] LLM grouping failed (%v), keeping local groups\n", err)
		} else if !plan.apply(ids, groups) {
			fmt.Fprintln(stdout.Writer(), "[ocr] LLM split a fixed cluster, keeping local groups")
		}
		return groupDiffsResult{groups: plan.groups(), usage: usage}
	}
	groups := plan.groups()
	var shape string
	switch {
	case len(groups) == 1:
		strategy = template.GroupingBundleAll
		shape = "reviewing as one group"
	case len(groups) == len(diffs):
		strategy = template.GroupingPerFile
		shape = "reviewing per file"
	default:
		strategy = template.GroupingLocal
		shape = fmt.Sprintf("reviewing as %d groups", len(groups))
	}
	fmt.Fprintf(stdout.Writer(), "[ocr] Skipping LLM grouping for %d file(s), %d changed line(s) — %s\n",
		len(diffs), totalChanged, shape)
	emitGroupingSkipped(ctx, strategy, len(diffs), totalChanged, tpl)

	return groupDiffsResult{groups: groups}
}

// emitGroupingSkipped records a partition that was decided without an LLM round
// trip. Both skip paths report through here so their attribute sets cannot drift
// apart.
//
// The count rides on file.count, not group.file_count: the event fires before any
// FileGroup exists, so it describes the change set the way review.started does,
// rather than the group-scoped spans that pair group.file_count with a
// group.label there is none of here.
func emitGroupingSkipped(ctx context.Context, strategy template.GroupingStrategy, fileCount int, totalChanged int64, tpl template.Template) {
	telemetry.Event(ctx, "grouping.skipped",
		telemetry.AnyToAttr("strategy", strategy.String()),
		telemetry.AnyToAttr("file.count", fileCount),
		telemetry.AnyToAttr("lines.changed", totalChanged),
		telemetry.AnyToAttr("threshold.files", tpl.GroupingMinFiles),
		telemetry.AnyToAttr("threshold.lines", tpl.GroupingBundleLineThreshold))
}

func callGroupingLLM(ctx context.Context, diffs []model.Diff, client llm.LLMClient, modelName string, tpl template.Template, tokenLimit int, sessOpts *groupingSessionOpts, hints groupingHints) (groups []indexGroup, usage *llm.UsageInfo, err error) {
	var rec *session.TaskRecord
	startTime := time.Now()
	defer func() {
		if r := recover(); r != nil {
			groups = nil
			err = fmt.Errorf("grouping LLM panicked: %v", r)
			if rec != nil {
				rec.Response = nil
				rec.SetError(err, time.Since(startTime))
			}
		}
	}()

	messages := groupingMessages(ctx, diffs, tpl, tokenLimit, hints)
	if tokenLimit > 0 && groupingPromptTokens(messages) > tokenLimit {
		return nil, nil, fmt.Errorf("grouping request exceeds prompt budget")
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	const groupingFileKey = "__grouping__"

	if sessOpts != nil && sessOpts.session != nil {
		fs := sessOpts.session.GetOrCreateFileSession(groupingFileKey)
		rec = fs.AppendTaskRecord(session.GroupingTask, messages)
		ctx = llm.ContextWithSessionKey(ctx,
			llm.SessionTaskKey(sessOpts.session.SessionID, string(session.GroupingTask), groupingFileKey))
		ctx = llm.WithRequestMeta(ctx, llm.RequestMeta{
			Provider:  sessOpts.provider,
			Model:     sessOpts.model,
			FilePath:  groupingFileKey,
			TaskType:  string(session.GroupingTask),
			RequestNo: rec.RequestNo,
		})
	}

	maxTokens := tpl.CompletionTokenLimit()
	if maxTokens <= 0 {
		maxTokens = 4096
	}

	resp, err := client.CompletionsWithCtx(ctx, llm.ChatRequest{
		Model:     modelName,
		Messages:  messages,
		Tools:     groupingTools,
		MaxTokens: maxTokens,
	})
	duration := time.Since(startTime)

	if err != nil {
		if rec != nil {
			rec.SetError(err, duration)
		}
		return nil, nil, fmt.Errorf("grouping LLM call: %w", err)
	}

	usage = resp.Usage

	groups, err = parseGroupingResponse(resp.ToolCalls(), diffs)
	if rec != nil {
		if err != nil {
			rec.SetError(fmt.Errorf("grouping response parse failed: %w", err), duration)
		} else {
			rec.SetResponse(resp, duration)
		}
	}
	return groups, usage, err
}

func groupingPromptTokens(messages []llm.Message) int {
	tools, _ := json.Marshal(groupingTools)
	return countMessagesTokens(messages) + llm.CountTokens(string(tools))
}

func groupingMessages(ctx context.Context, diffs []model.Diff, tpl template.Template, tokenLimit int, hints groupingHints) []llm.Message {
	fileList := buildFileList(diffs) + hints.fixed
	messages := make([]llm.Message, 0, len(tpl.GroupingTask.Messages))
	userIndex := -1
	for index, message := range tpl.GroupingTask.Messages {
		if message.Role == "user" && strings.Contains(message.Content, "{{file_list}}") {
			userIndex = index
		}
		content := strings.ReplaceAll(message.Content, "{{file_list}}", fileList)
		messages = append(messages, llm.NewTextMessage(message.Role, content))
	}
	if userIndex < 0 {
		return messages
	}
	user := tpl.GroupingTask.Messages[userIndex]
	appendHint := func(hint string) {
		if hint == "" {
			return
		}
		original := messages[userIndex]
		content := strings.ReplaceAll(user.Content, "{{file_list}}", fileList+hint)
		messages[userIndex] = llm.NewTextMessage(user.Role, content)
		if tokenLimit > 0 && groupingPromptTokens(messages) > tokenLimit {
			messages[userIndex] = original
			return
		}
		fileList += hint
	}
	appendHint(hints.optional)
	if tokenLimit > 0 {
		appendHint(groupingEvidence(ctx, diffs))
	}
	return messages
}

// buildFileList renders the change set for the grouping prompt, one file per
// line, each prefixed with its zero-based index. The index is what the model
// groups by (see groupingResponse): it maps back to diffs[i] in
// parseGroupingResponse, so the two must agree on ordering — both walk diffs in
// slice order. formatDiffEntry is left untouched because it is shared with the
// other-changed-files block, which has no index to show.
func buildFileList(diffs []model.Diff) string {
	var sb strings.Builder
	for i, d := range diffs {
		fmt.Fprintf(&sb, "[%d] %s\n", i, formatDiffEntry(d))
	}
	return sb.String()
}

func parseGroupingResponse(calls []llm.ToolCall, diffs []model.Diff) ([]indexGroup, error) {
	if len(calls) != 1 || calls[0].Function.Name != groupingToolName {
		return nil, fmt.Errorf("expected exactly one %s tool call", groupingToolName)
	}
	var submission struct {
		Groups []groupingResponse `json:"groups"`
	}
	if err := json.Unmarshal([]byte(calls[0].Function.Arguments), &submission); err != nil {
		return nil, fmt.Errorf("parse %s arguments: %w", groupingToolName, err)
	}
	if len(submission.Groups) == 0 {
		return nil, fmt.Errorf("%s returned no groups", groupingToolName)
	}

	seen := make([]bool, len(diffs))
	var groups []indexGroup

	for _, g := range submission.Groups {
		if strings.TrimSpace(g.Label) == "" || len(g.Files) == 0 {
			return nil, fmt.Errorf("%s requires a label and files for each group", groupingToolName)
		}
		var indices []int
		for _, index := range g.Files {
			if index == nil {
				return nil, fmt.Errorf("%s returned a null file index", groupingToolName)
			}
			idx := *index
			if idx < 0 || idx >= len(diffs) {
				// Skip an index that names no file — the index equivalent of the
				// unknown-path case the path-based version skipped.
				continue
			}
			if seen[idx] {
				// Skip duplicate — file already assigned to an earlier group.
				continue
			}
			seen[idx] = true
			indices = append(indices, idx)
		}
		if len(indices) > 0 {
			groups = append(groups, indexGroup{Label: g.Label, Indices: indices})
		}
	}

	// Files not covered by any group get their own single-file group
	for i, d := range diffs {
		if !seen[i] {
			groups = append(groups, indexGroup{Label: d.NewPath, Indices: []int{i}})
		}
	}

	return groups, nil
}

// fileGroupKey returns a deterministic key for a file group: sorted paths joined by comma.
func fileGroupKey(diffs []model.Diff) string {
	if len(diffs) == 1 {
		return diffs[0].NewPath
	}
	paths := make([]string, len(diffs))
	for i, d := range diffs {
		paths[i] = d.NewPath
	}
	sort.Strings(paths)
	return strings.Join(paths, ",")
}

func toSingleFileGroups(diffs []model.Diff) []FileGroup {
	groups := make([]FileGroup, 0, len(diffs))
	for _, d := range diffs {
		groups = append(groups, FileGroup{
			Label: d.NewPath,
			Diffs: []model.Diff{d},
		})
	}
	return groups
}
