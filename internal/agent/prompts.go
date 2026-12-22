// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"fmt"
	"slices"
	"strings"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewtask"
)

// Preflight and execution render the same group-specific inputs. Recompute
// them after a split because both the rules and the other files can change.
type groupPrompt struct {
	diffs   string
	others  string
	rule    string
	related string
}

func (a *Agent) promptFor(files []model.Diff) groupPrompt {
	return groupPrompt{
		diffs:  buildConcatenatedDiffs(files),
		others: a.buildChangeFilesExceptGroup(files),
		rule:   a.resolveGroupSystemRule(files),
	}
}

// buildMainTaskMessages renders the MAIN_TASK messages for one review round.
// planResult is "" for round 2+ (stripped via stripEmptyPlanBlock).
// confirmed is "" on round 1 (stripped via stripEmptyConfirmedBlock).
func (a *Agent) buildMainTaskMessages(prompt groupPrompt, planResult, confirmed string) []llm.Message {
	rawMsgs := a.args.Template.MainTask.Messages
	replacer := strings.NewReplacer(
		"{{current_system_date_time}}", a.currentDate,
		"{{system_rule}}", prompt.rule,
		"{{change_files}}", prompt.others,
		"{{related_changes}}", prompt.related,
		"{{diffs}}", prompt.diffs,
		"{{requirement_background}}", a.args.Background,
		"{{plan_guidance}}", planResult,
		"{{confirmed_comments}}", confirmed,
	)
	messages := make([]llm.Message, 0, len(rawMsgs))
	for _, m := range rawMsgs {
		content := m.Content
		if planResult == "" {
			content = stripEmptyPlanBlock(content)
		}
		if confirmed == "" {
			content = stripEmptyConfirmedBlock(content)
		}
		messages = append(messages, llm.NewTextMessage(m.Role, replacer.Replace(content)))
	}
	return messages
}

// Re-render after every split: both the merged rules and the other-file list
// depend on membership. Plan output is optional and not yet available here.
func (a *Agent) groupPromptFits(files []model.Diff) (fits bool) {
	// Keep resolver failures inside the normal per-subtask panic boundary.
	defer func() {
		if recover() != nil {
			fits = true
		}
	}()
	prompt := a.promptFor(files)
	limit := llmloop.PromptTokenLimit(a.args.Template.MaxTokens)
	if llmloop.CountMessagesTokens(a.buildMainTaskMessages(prompt, "", "")) > limit {
		return false
	}
	pt := a.args.Template.PlanTask
	total, largest := diffsChurn(files)
	return pt == nil || len(pt.Messages) == 0 || !a.args.Template.PlanRequired(len(files), total, largest) ||
		llmloop.CountMessagesTokens(a.buildGroupPlanMessages(prompt)) <= limit
}

// buildConcatenatedDiffs formats all diffs in the group as per-file XML elements.
func buildConcatenatedDiffs(diffs []model.Diff) string {
	var sb strings.Builder
	size := 0
	for _, d := range diffs {
		size += len(d.Diff) + len(d.NewPath) + len("<file path=\"\">\n\n</file>\n\n")
	}
	sb.Grow(size)
	for i, d := range diffs {
		sb.WriteString("<file path=\"")
		sb.WriteString(d.NewPath)
		sb.WriteString("\">\n")
		sb.WriteString(d.Diff)
		sb.WriteString("\n</file>")
		if i < len(diffs)-1 {
			sb.WriteString("\n\n")
		}
	}
	return sb.String()
}

// formatDiffEntry renders one changed file as STATUS   path (+N/-M). It is the
// shared shape for both the grouping file list and the other-changed-files
// block, so every prompt that enumerates files presents them identically.
func formatDiffEntry(d model.Diff) string {
	status := "MODIFIED"
	switch {
	case d.IsNew:
		status = "ADDED"
	case d.IsDeleted:
		status = "DELETED"
	case d.IsRenamed:
		status = "RENAMED"
	}
	return fmt.Sprintf("%s   %s (+%d/-%d)", status, effectivePath(d), d.Insertions, d.Deletions)
}

// resolveGroupSystemRule merges the rules for every file in a group. Files that
// resolve to identical rule text share one block.
//
// When the group spans more than one distinct rule set, each block is tagged with
// the files it was resolved for. Bare concatenation cannot express that mapping:
// the model would receive, say, the Go checklist immediately followed by the XML
// one with nothing saying which file each governs — and a group holding exactly
// that mix is what the grouping prompt asks for (interface plus implementation,
// i18n/config variants of one resource). The <rules for="..."> framing matches
// the <review_files>/<file path="..."> convention already used for the diffs.
//
// A group covered by a single rule set — every single-file group, and every group
// whose files share a language — returns that rule text bare, so the rendered
// prompt stays byte-identical to the untagged form.
func (a *Agent) resolveGroupSystemRule(diffs []model.Diff) string {
	if a.args.SystemRule == nil {
		return ""
	}

	// Sorted by path so both block order and the paths inside a block are
	// deterministic. diffs arrives in the grouping LLM's response order, which
	// varies between runs and would otherwise churn the prompt prefix that
	// provider caches reuse. Clone first: the caller's slice is shared state.
	sorted := slices.Clone(diffs)
	slices.SortStableFunc(sorted, func(x, y model.Diff) int {
		return strings.Compare(x.NewPath, y.NewPath)
	})

	type ruleBlock struct {
		rule  string
		paths []string
	}
	var blocks []ruleBlock
	index := make(map[string]int, len(sorted))
	for _, d := range sorted {
		r := a.args.SystemRule.Resolve(d.NewPath)
		if r == "" {
			continue
		}
		if i, ok := index[r]; ok {
			blocks[i].paths = append(blocks[i].paths, d.NewPath)
			continue
		}
		index[r] = len(blocks)
		blocks = append(blocks, ruleBlock{rule: r, paths: []string{d.NewPath}})
	}

	if len(blocks) == 0 {
		return ""
	}
	if len(blocks) == 1 {
		return blocks[0].rule
	}

	var sb strings.Builder
	for i, b := range blocks {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString("<rules for=\"")
		sb.WriteString(strings.Join(b.paths, ", "))
		sb.WriteString("\">\n")
		sb.WriteString(b.rule)
		sb.WriteString("\n</rules>")
	}
	return sb.String()
}

func (a *Agent) buildGroupPlanMessages(prompt groupPrompt) []llm.Message {
	pt := a.args.Template.PlanTask
	return reviewtask.RenderMessages(pt.Messages,
		"{{current_system_date_time}}", a.currentDate,
		"{{system_rule}}", prompt.rule,
		"{{change_files}}", prompt.others,
		"{{related_changes}}", prompt.related,
		"{{diffs}}", prompt.diffs,
		"{{requirement_background}}", a.args.Background,
		"{{plan_tools}}", formatToolDefs(a.args.PlanToolDefs),
	)
}
