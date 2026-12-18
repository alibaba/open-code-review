// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
)

func TestMainTaskConfirmedFindings(t *testing.T) {
	tpl, err := template.LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	review := &Agent{args: Args{Template: *tpl}}
	const heading = "### Previously Confirmed Findings"
	const prior = heading + "\nThe following issues were already identified and confirmed in a prior review pass. " +
		"Do not repeat them. Continue reviewing all files in <review_files> and report any other real issues you find.\n\n" +
		"<confirmed_findings>\n1. sample.go\n   code: run()\n   issue: missing check\n</confirmed_findings>"
	for _, comments := range [][]model.LlmComment{nil, {{Path: "sample.go", ExistingCode: "run()", Content: "missing check"}}} {
		messages := review.buildMainTaskMessages("", "", "", "", buildConfirmedCommentsBlock(comments))
		user := messages[len(messages)-1].ExtractText()
		if strings.Contains(user, "{{confirmed_comments}}") || strings.Contains(user, heading) != (len(comments) > 0) ||
			(len(comments) > 0 && !strings.Contains(user, prior)) {
			t.Fatalf("unexpected findings section for %v: %s", comments, user)
		}
	}
}

func TestStripEmptyPlanBlock(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "review plan wrapper is removed",
			input: "header\n### Review Plan\n{{plan_guidance}}\n\ntail",
			want:  "header\ntail",
		},
		{
			name:  "english template wrapper without trailing blank line is removed",
			input: "header\n### Review Plan (Optional)\n{{plan_guidance}}\ntail",
			want:  "header\ntail",
		},
		{
			name:  "no wrapper present is a no-op",
			input: "no plan block here\njust text",
			want:  "no plan block here\njust text",
		},
		{
			name:  "multiple wrappers all removed",
			input: "### Review Plan (Optional)\n{{plan_guidance}}\n\nmiddle\n### Review Plan\n{{plan_guidance}}\n\nend",
			want:  "middle\nend",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stripEmptyPlanBlock(tt.input)
			if got != tt.want {
				t.Errorf("stripEmptyPlanBlock() = %q, want %q", got, tt.want)
			}
			if strings.Contains(got, "{{plan_guidance}}") {
				t.Errorf("stripEmptyPlanBlock() left literal {{plan_guidance}} in output: %q", got)
			}
		})
	}
}

func TestBuildMainTaskMessagesPreservesLiterals(test *testing.T) {
	const sections = "### Review Plan\n{{plan_guidance}}\n\n### Previously Confirmed Findings\n{{confirmed_comments}}\n\n"
	const diff = `+const text = "{{requirement_background}}|{{plan_guidance}}|{{confirmed_comments}}"`
	const background = "literal {{plan_guidance}}\n" + sections
	reviewer := &Agent{args: Args{Background: background}}
	reviewer.args.Template.MainTask.Messages = []template.ChatMessage{{
		Role:    "user",
		Content: "{{diffs}}\n{{requirement_background}}\n" + sections + "{{diffs}}",
	}}
	for _, scenario := range []struct {
		name, plan, confirmed, wantSections string
	}{
		{"empty", "", "", ""},
		{"first round", "check changes", "", "### Review Plan\ncheck changes\n\n"},
		{"later round", "", "already reported", "### Previously Confirmed Findings\nalready reported\n\n"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			messages := reviewer.buildMainTaskMessages("", "", diff, scenario.plan, scenario.confirmed)
			want := diff + "\n" + background + "\n" + scenario.wantSections + diff
			if got := messages[0].ExtractText(); got != want {
				test.Errorf("main message = %q, want %q", got, want)
			}
		})
	}
}

func TestBuildMessageXML(t *testing.T) {
	msgs := []llm.Message{
		llm.NewTextMessage("user", "hello"),
		llm.NewTextMessage("assistant", "world"),
	}

	got := buildMessageXML(msgs)

	if !strings.Contains(got, `<message id="0" role="user">`) {
		t.Errorf("missing user message tag in output:\n%s", got)
	}
	if !strings.Contains(got, `<message id="1" role="assistant">`) {
		t.Errorf("missing assistant message tag in output:\n%s", got)
	}
	if !strings.Contains(got, "hello") || !strings.Contains(got, "world") {
		t.Errorf("missing message content in output:\n%s", got)
	}
}

func TestCopyMessages(t *testing.T) {
	orig := []llm.Message{
		llm.NewTextMessage("user", "a"),
		llm.NewTextMessage("assistant", "b"),
	}

	cp := copyMessages(orig)

	if len(cp) != len(orig) {
		t.Fatalf("copyMessages length = %d, want %d", len(cp), len(orig))
	}

	cp = append(cp, llm.NewTextMessage("user", "c"))
	if len(cp) != len(orig)+1 {
		t.Errorf("appended copy length = %d, want %d", len(cp), len(orig)+1)
	}
	if len(orig) != 2 {
		t.Error("copyMessages: appending to copy modified original slice")
	}
}

func TestCountMessagesTokens(t *testing.T) {
	msgs := []llm.Message{
		llm.NewTextMessage("user", "hello world"),
	}

	count := countMessagesTokens(msgs)
	if count <= 0 {
		t.Errorf("countMessagesTokens() = %d, want > 0", count)
	}

	empty := countMessagesTokens(nil)
	if empty != 0 {
		t.Errorf("countMessagesTokens(nil) = %d, want 0", empty)
	}
}

func TestReviewModeString(t *testing.T) {
	tests := []struct {
		from, to, commit string
		want             string
	}{
		{"", "", "abc123", session.ReviewModeCommit},
		{"main", "feature", "", session.ReviewModeRange},
		{"", "", "", session.ReviewModeWorkspace},
		{"main", "feature", "abc123", session.ReviewModeCommit},
	}

	for _, tt := range tests {
		got := reviewModeString(tt.from, tt.to, tt.commit)
		if got != tt.want {
			t.Errorf("reviewModeString(%q, %q, %q) = %q, want %q", tt.from, tt.to, tt.commit, got, tt.want)
		}
	}
}
