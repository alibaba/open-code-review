// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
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

// groupingSessionOpts connects grouping to the active review session.
// When non-nil, callGroupingLLM writes an LLM request/response record into the
// session history so the grouping call is visible in retry reports and viewers.
type groupingSessionOpts struct {
	promptFits func([]model.Diff) bool
	session    *session.SessionHistory
	provider   string
	model      string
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
	facts := groupsyntax.Extract(ctx, diffs)
	if ctx.Err() != nil {
		return groupDiffsResult{groups: toSingleFileGroups(diffs)}
	}
	analysis := analyzeGrouping(ctx, diffs, tokenLimit, facts)
	if analysis == nil || ctx.Err() != nil {
		return groupDiffsResult{groups: toSingleFileGroups(diffs)}
	}
	local, certain := analysis.localGroups(tpl, totalChanged)
	if sessOpts != nil && tokenLimit > 0 {
		analysis.promptFits = sessOpts.promptFits
	}
	ask := !certain && client != nil && tpl.GroupingTask != nil && len(tpl.GroupingTask.Messages) > 0
	candidates := 0
	if ask {
		candidates = len(diffs)
	}
	telemetry.Event(ctx, "grouping.planned",
		telemetry.AnyToAttr("syntax.files", len(facts)),
		telemetry.AnyToAttr("affinity.edges", len(analysis.edges)),
		telemetry.AnyToAttr("candidate.files", candidates))
	if ask {
		groups, usage, err := callGroupingLLM(ctx, diffs, client, modelName, tpl, tokenLimit, sessOpts, analysis.hints(facts))
		if err != nil {
			fmt.Fprintf(stdout.Writer(), "[ocr] LLM grouping failed (%v), keeping local groups\n", err)
			groups = local
		}
		return groupDiffsResult{groups: analysis.validate(groups), usage: usage}
	}
	groups := analysis.validate(local)
	var strategy template.GroupingStrategy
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

	messages := groupingMessages(diffs, tpl, tokenLimit, hints)
	if messages == nil {
		return nil, nil, fmt.Errorf("grouping prompt has no user file list")
	}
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

func groupingMessages(diffs []model.Diff, tpl template.Template, tokenLimit int, hints groupingHints) []llm.Message {
	plain := buildFileList(diffs, nil)
	var base []llm.Message
	user := -1
	for i, msg := range tpl.GroupingTask.Messages {
		if msg.Role == "user" && strings.Contains(msg.Content, "{{file_list}}") {
			user = i
		}
		base = append(base, llm.NewTextMessage(msg.Role, strings.ReplaceAll(msg.Content, "{{file_list}}", plain)))
	}
	if user < 0 {
		return nil
	}
	if len(hints.profiles) == 0 {
		return base
	}
	cost := groupingPromptTokens(base)
	budget := cost + maxHintTokens
	if tokenLimit > 0 {
		budget = min(budget, tokenLimit)
	}
	if cost >= budget {
		return base
	}

	// Prefer relationships over work estimates. Fit whole rows without
	// changing the mandatory list or copying identifiers to the system role.
	list := plain
	render := func(n int) []llm.Message {
		text := list
		if n > 0 {
			text += evidenceHeader + strings.Join(hints.rows[:n], "\n")
		}
		messages := slices.Clone(base)
		content := strings.ReplaceAll(tpl.GroupingTask.Messages[user].Content, "{{file_list}}", text)
		messages[user] = llm.NewTextMessage("user", content)
		return messages
	}
	list = buildFileList(diffs, hints.profiles) + fmt.Sprintf("\nSuggested workload: %d units per group (soft guideline).\n", targetWork)
	if groupingPromptTokens(render(hints.relationships)) > budget {
		list = plain
	}
	if all := render(len(hints.rows)); groupingPromptTokens(all) <= budget {
		return all
	}
	count := sort.Search(len(hints.rows), func(i int) bool { return groupingPromptTokens(render(i+1)) > budget })
	return render(count)
}

// buildFileList renders the change set for the grouping prompt, one file per
// line, each prefixed with its zero-based index. The index is what the model
// groups by (see groupingResponse): it maps back to diffs[i] in
// parseGroupingResponse, so the two must agree on ordering — both walk diffs in
// slice order. formatDiffEntry is left untouched because it is shared with the
// other-changed-files block, which has no index to show.
func buildFileList(diffs []model.Diff, profiles []fileProfile) string {
	var sb strings.Builder
	for i, d := range diffs {
		fmt.Fprintf(&sb, "[%d] %s", i, formatDiffEntry(d))
		if len(profiles) == len(diffs) {
			fmt.Fprintf(&sb, " work=%d", profiles[i].work)
		}
		sb.WriteByte('\n')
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

	if len(groups) == 0 {
		return nil, fmt.Errorf("%s returned no valid file indices", groupingToolName)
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
