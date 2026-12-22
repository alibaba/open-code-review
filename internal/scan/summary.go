// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewtask"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/stdout"
)

// maybeRunProjectSummary runs the post-batch PROJECT_SUMMARY_TASK over the
// union of all collected comments. Best-effort: any error / empty input
// / no-template silently leaves projectSummary unset.
func (a *Agent) maybeRunProjectSummary(ctx context.Context, comments []model.LlmComment) {
	if !a.summaryEnabled() {
		return
	}
	pt := a.args.Template.ProjectSummaryTask
	if len(comments) == 0 {
		return
	}

	// Distinct file count for header context.
	fileSet := make(map[string]struct{}, len(comments))
	for _, c := range comments {
		fileSet[c.Path] = struct{}{}
	}
	messages := reviewtask.RenderMessages(pt.Messages,
		"{{comment_count}}", fmt.Sprintf("%d", len(comments)),
		"{{file_count}}", fmt.Sprintf("%d", len(fileSet)),
		"{{all_comments}}", buildSummaryCommentsList(comments),
	)

	const pathKey = "__scan_project_summary__"
	resp, err := a.runner.RunPhase(ctx, pathKey, session.MemoryCompressionTask, messages, nil)
	if err != nil {
		fmt.Fprintf(stdout.Writer(), "[ocr] scan project summary failed: %v\n", err)
		return
	}

	body := strings.TrimSpace(llmloop.StripMarkdownFences(resp.Content()))
	if body == "" {
		return
	}
	a.projectSummary = body
}

// buildSummaryCommentsList renders comments as a compact path-anchored
// markdown list suitable for embedding in the PROJECT_SUMMARY_TASK prompt.
// Format: "- `path/to/file.go`: <one-line content (truncated)>".
// Content is truncated to ~280 chars to bound prompt growth on large scans.
func buildSummaryCommentsList(comments []model.LlmComment) string {
	const maxLine = 280
	var sb strings.Builder
	for _, c := range comments {
		sb.WriteString("- `")
		sb.WriteString(c.Path)
		sb.WriteString("`: ")
		oneLine := strings.ReplaceAll(c.Content, "\n", " ")
		if len(oneLine) > maxLine {
			// Back up to a rune start so a multi-byte character (CJK review
			// comments are common) is not split into invalid UTF-8.
			cut := maxLine
			for cut > 0 && !utf8.RuneStart(oneLine[cut]) {
				cut--
			}
			oneLine = oneLine[:cut] + "..."
		}
		sb.WriteString(oneLine)
		sb.WriteString("\n")
	}
	return sb.String()
}
