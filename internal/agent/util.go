// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
)

// planBlockPattern matches the "Review Plan" section in a MAIN_TASK
// template user message: a header line beginning with "### " whose text
// contains "Review Plan" (with an optional "(Optional)" suffix), the
// {{plan_guidance}} placeholder on its own line, and one trailing blank line.
var planBlockPattern = regexp.MustCompile(
	`(?m)^### [^\n]*Review Plan[^\n]*\n\{\{plan_guidance\}\}\n\n?`)

// stripEmptyPlanBlock removes the "### Review Directive\n{{plan_guidance}}\n\n"
// wrapper from a MAIN_TASK user message when the plan phase produced no
// guidance. Strip is a no-op when the wrapper is absent.
func stripEmptyPlanBlock(content string) string {
	return planBlockPattern.ReplaceAllString(content, "")
}

var reportedBlockPattern = regexp.MustCompile(
	`(?m)^### Previously Reported Findings\n\{\{reported_comments\}\}\n\n?`)

func stripEmptyReportedBlock(content string) string {
	return reportedBlockPattern.ReplaceAllString(content, "")
}

const (
	reportedMaxExistingCode = 200
	reportedMaxContent      = 300
	reportedCap             = 30
)

// buildReportedCommentsBlock renders reported findings from prior rounds into
// a compact text block for injection into the next round's prompt. Returns ""
// for an empty slice, which triggers stripEmptyReportedBlock.
func buildReportedCommentsBlock(comments []model.LlmComment) string {
	if len(comments) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("The following findings were already reported in a prior review pass. " +
		"Do not repeat them. " +
		"Do not assume their conclusions are complete or that related code is correct. " +
		"Distinct problems may affect the same file, function, or snippet.\n\n" +
		"Take a fresh look at interactions with callers and consumers, boundary inputs, error recovery, " +
		"state transitions, or compatibility with previous behavior. Follow the risks relevant to this " +
		"change rather than mechanically checking every category. " +
		"Continue reviewing all files in <review_files> and report any other real issues you find.\n\n")
	sb.WriteString("<reported_findings>\n")
	for i, cm := range comments {
		sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, cm.Path))
		if cm.ExistingCode != "" {
			code := flattenOneLine(cm.ExistingCode)
			if runes := []rune(code); len(runes) > reportedMaxExistingCode {
				code = string(runes[:reportedMaxExistingCode]) + "..."
			}
			sb.WriteString(fmt.Sprintf("   code: %s\n", code))
		}
		content := flattenOneLine(cm.Content)
		if runes := []rune(content); len(runes) > reportedMaxContent {
			content = string(runes[:reportedMaxContent]) + "..."
		}
		sb.WriteString(fmt.Sprintf("   issue: %s\n", content))
	}
	sb.WriteString("</reported_findings>")
	return sb.String()
}

// flattenOneLine collapses a multi-line string into a single line.
func flattenOneLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return strings.TrimSpace(s)
}

// stripMarkdownFences removes ```json and ``` wrappers that some models
// add around structured outputs.
func stripMarkdownFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:]
		} else {
			s = strings.TrimPrefix(s, "```json")
			s = strings.TrimPrefix(s, "```")
		}
	}
	s = strings.TrimSpace(s)
	if before, ok := strings.CutSuffix(s, "```"); ok {
		s = strings.TrimSpace(before)
	}
	return s
}

func buildMessageXML(msgs []llm.Message) string {
	var sb strings.Builder
	for i, m := range msgs {
		sb.WriteString(fmt.Sprintf("<message id=\"%d\" role=\"%s\">\n", i, m.Role))
		sb.WriteString("    <content>\n")
		sb.WriteString(fmt.Sprintf("      %s\n", m.ExtractText()))
		sb.WriteString("    </content>\n")
		sb.WriteString("</message>")
		if i < len(msgs)-1 {
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

func copyMessages(msgs []llm.Message) []llm.Message {
	out := make([]llm.Message, len(msgs))
	for i, m := range msgs {
		out[i] = llm.Message{
			Role:       m.Role,
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
			ToolCalls:  append([]llm.ToolCall(nil), m.ToolCalls...),
		}
	}
	return out
}

func countMessagesTokens(msgs []llm.Message) int {
	var total int
	for _, m := range msgs {
		total += llm.CountTokens(m.ExtractText()) + m.EstimatedTokens()
	}
	return total
}

func reviewModeString(from, to, commit string) string {
	if commit != "" {
		return session.ReviewModeCommit
	}
	if from != "" && to != "" {
		return session.ReviewModeRange
	}
	return session.ReviewModeWorkspace
}

// detectGitBranch returns the current git branch name for the given repo, or empty string on failure.
func detectGitBranch(ctx context.Context, repoDir string) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", repoDir, "rev-parse", "--abbrev-ref", "HEAD")
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return ""
	}
	return strings.TrimSpace(string(out))
}
