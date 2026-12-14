// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

// capturingLLMClient records every request so tests can inspect rendered
// prompt messages without a live provider.
type capturingLLMClient struct {
	requests []llm.ChatRequest
}

func (c *capturingLLMClient) CompletionsWithCtx(_ context.Context, req llm.ChatRequest) (*llm.ChatResponse, error) {
	c.requests = append(c.requests, req)
	content := ""
	return &llm.ChatResponse{
		Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &content}}},
	}, nil
}

func newLiteralTestAgent(t *testing.T, tpl template.Template, client llm.LLMClient) *Agent {
	t.Helper()
	return New(Args{
		Template:         tpl,
		LLMClient:        client,
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		Session:          session.New(t.TempDir(), "main", "test-model", session.SessionOptions{}),
	})
}

// literalMainUserTemplate mirrors the production MAIN_TASK shape: optional
// plan and confirmed-findings sections wrapping their placeholders, then the
// diff block.
const literalMainUserTemplate = "bg={{requirement_background}}\n" +
	"### Review Plan (Optional)\n{{plan_guidance}}\n\n" +
	"### Previously Confirmed Findings\n{{confirmed_comments}}\n\n" +
	"<review_files>\n{{diffs}}\n</review_files>"

func literalMainTemplate() template.Template {
	return template.Template{
		MaxTokens: 10000,
		MainTask: template.LlmConversation{
			Messages: []template.ChatMessage{
				{Role: "system", Content: "date={{current_system_date_time}} rule={{system_rule}}"},
				{Role: "user", Content: literalMainUserTemplate},
			},
		},
	}
}

// TestBuildMainTaskMessages_LiteralPlaceholdersInDiffsSurvive reproduces the
// upstream report: a diff line carrying the template's own placeholder
// literals must render byte-for-byte, not be expanded.
func TestBuildMainTaskMessages_LiteralPlaceholdersInDiffsSurvive(t *testing.T) {
	a := newLiteralTestAgent(t, literalMainTemplate(), nil)
	a.currentDate = "2026-12-14 08:00:00"
	a.args.Background = "BG"

	const literalLine = `+const prompt = "{{requirement_background}}|{{plan_guidance}}|{{confirmed_comments}}"`
	diffs := "diff --git a/prompts.go b/prompts.go\n" + literalLine + "\n"

	msgs := a.buildMainTaskMessages("rule-text", "a.go b.go", diffs, "", "")
	if len(msgs) != 2 {
		t.Fatalf("got %d messages, want 2", len(msgs))
	}
	if got, want := msgs[0].ExtractText(), "date=2026-12-14 08:00:00 rule=rule-text"; got != want {
		t.Errorf("system = %q, want %q", got, want)
	}
	// Both optional sections are stripped from the template; the diff is
	// untouched.
	want := "bg=BG\n<review_files>\n" + diffs + "\n</review_files>"
	if got := msgs[1].ExtractText(); got != want {
		t.Errorf("user = %q, want %q", got, want)
	}
}

// TestBuildMainTaskMessages_PopulatedSectionsRender covers round 2+: a
// populated plan and confirmed findings still land in their template slots.
func TestBuildMainTaskMessages_PopulatedSectionsRender(t *testing.T) {
	a := newLiteralTestAgent(t, literalMainTemplate(), nil)
	a.currentDate = "2026-12-14 08:00:00"
	a.args.Background = "BG"

	diffs := "diff --git a/prompts.go b/prompts.go\n+const prompt = 1\n"
	msgs := a.buildMainTaskMessages("rule-text", "a.go", diffs, "PLAN-1", "1. c1")

	want := "bg=BG\n" +
		"### Review Plan (Optional)\nPLAN-1\n\n" +
		"### Previously Confirmed Findings\n1. c1\n\n" +
		"<review_files>\n" + diffs + "\n</review_files>"
	if got := msgs[1].ExtractText(); got != want {
		t.Errorf("user = %q, want %q", got, want)
	}
}

// TestBuildMainTaskMessages_BackgroundPlaceholdersStayLiteral covers a
// non-code value: background text containing {{plan_guidance}} must reach the
// prompt unexpanded.
func TestBuildMainTaskMessages_BackgroundPlaceholdersStayLiteral(t *testing.T) {
	a := newLiteralTestAgent(t, literalMainTemplate(), nil)
	a.currentDate = "2026-12-14 08:00:00"
	a.args.Background = "BG {{plan_guidance}} tail"

	msgs := a.buildMainTaskMessages("rule-text", "a.go", "+x := 1\n", "PLAN-1", "")
	want := "bg=BG {{plan_guidance}} tail\n" +
		"### Review Plan (Optional)\nPLAN-1\n\n" +
		"<review_files>\n+x := 1\n\n</review_files>"
	if got := msgs[1].ExtractText(); got != want {
		t.Errorf("user = %q, want %q", got, want)
	}
}

// TestBuildMainTaskMessages_SectionTextInDiffsSurvivesStripping pins the
// ordering: empty-section stripping runs on the template before any dynamic
// value is inserted, so a diff carrying the exact wrapper text survives even
// when the template's own wrapper is stripped.
func TestBuildMainTaskMessages_SectionTextInDiffsSurvivesStripping(t *testing.T) {
	a := newLiteralTestAgent(t, literalMainTemplate(), nil)
	a.currentDate = "2026-12-14 08:00:00"
	a.args.Background = "BG"

	diffs := "intro\n" +
		"### Review Plan (Optional)\n{{plan_guidance}}\n\n" +
		"### Previously Confirmed Findings\n{{confirmed_comments}}\n\n" +
		"outro"
	msgs := a.buildMainTaskMessages("rule-text", "a.go", diffs, "", "")

	want := "bg=BG\n<review_files>\n" + diffs + "\n</review_files>"
	if got := msgs[1].ExtractText(); got != want {
		t.Errorf("user = %q, want %q", got, want)
	}
}

// TestExecuteGroupPlanPhase_LiteralPlaceholdersSurvive checks the plan-phase
// renderer: placeholders inside the concatenated diffs and inside the
// background must survive.
func TestExecuteGroupPlanPhase_LiteralPlaceholdersSurvive(t *testing.T) {
	tpl := template.Template{MaxTokens: 10000}
	tpl.PlanTask = &template.LlmConversation{
		Messages: []template.ChatMessage{
			{Role: "user", Content: "tools=[{{plan_tools}}]\nbg={{requirement_background}}\n<diffs>\n{{diffs}}\n</diffs>"},
		},
	}
	client := &capturingLLMClient{}
	a := newLiteralTestAgent(t, tpl, client)
	a.currentDate = "2026-12-14 08:00:00"
	a.args.Background = "BG {{plan_tools}} tail"

	const diffBody = `+x := "{{requirement_background}}" // {{plan_tools}}`
	g := FileGroup{Label: "g", Diffs: []model.Diff{{NewPath: "a.go", Diff: diffBody}}}
	if _, err := a.executeGroupPlanPhase(context.Background(), g, diffBody, "a.go", "rule-text"); err != nil {
		t.Fatalf("executeGroupPlanPhase: %v", err)
	}
	if len(client.requests) != 1 {
		t.Fatalf("got %d requests, want 1", len(client.requests))
	}

	var user string
	for _, m := range client.requests[0].Messages {
		if m.Role == "user" {
			user = m.ExtractText()
		}
	}
	want := "tools=[" + formatToolDefs(a.args.PlanToolDefs) + "]\n" +
		"bg=BG {{plan_tools}} tail\n<diffs>\n" + diffBody + "\n</diffs>"
	if user != want {
		t.Errorf("user = %q, want %q", user, want)
	}
}

// TestExecuteGroupReviewFilter_LiteralPlaceholdersSurvive checks the filter
// renderer: a `{{comments}}` literal inside the diff must not pull the whole
// candidate list into the rendered prompt, and comment content containing a
// `{{comments}}` literal must not re-trigger expansion either.
func TestExecuteGroupReviewFilter_LiteralPlaceholdersSurvive(t *testing.T) {
	tpl := template.Template{MaxTokens: 10000}
	tpl.ReviewFilterTask = &template.LlmConversation{
		Messages: []template.ChatMessage{
			{Role: "user", Content: "path={{path}}\n<diff>\n{{diff}}\n</diff>\ncomments:\n{{comments}}"},
		},
	}
	client := &capturingLLMClient{}
	a := newLiteralTestAgent(t, tpl, client)

	const diffBody = `+x := "{{comments}}" // {{path}}`
	a.args.CommentCollector.Add(model.LlmComment{
		Path:         "a.go",
		Content:      `keep "{{comments}}" literal`,
		ExistingCode: "code {diff}",
	})
	g := FileGroup{Label: "g", Diffs: []model.Diff{{NewPath: "a.go", Diff: diffBody}}}
	a.executeGroupReviewFilter(context.Background(), g, nil)
	if len(client.requests) != 1 {
		t.Fatalf("got %d requests, want 1", len(client.requests))
	}

	var user string
	for _, m := range client.requests[0].Messages {
		if m.Role == "user" {
			user = m.ExtractText()
		}
	}
	want := "path=a.go\n<diff>\n" +
		buildConcatenatedDiffs([]model.Diff{{NewPath: "a.go", Diff: diffBody}}) +
		"\n</diff>\ncomments:\n" +
		buildGroupFilterCommentsJSON(a.args.CommentCollector.CommentsForPath("a.go"))
	if user != want {
		t.Errorf("user = %q, want %q", user, want)
	}
	if strings.Count(user, "keep") != 1 {
		t.Errorf("comment body should appear exactly once: %q", user)
	}
}
