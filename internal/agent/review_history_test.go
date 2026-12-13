// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/knowledge"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

type historyReviewClient struct {
	seen         []llm.ChatRequest
	mainFinding  bool
	businessJSON string
}

func (c *historyReviewClient) CompletionsWithCtx(_ context.Context, req llm.ChatRequest) (*llm.ChatResponse, error) {
	c.seen = append(c.seen, req)
	if len(req.Tools) == 0 {
		return &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &c.businessJSON}}}}, nil
	}
	if c.mainFinding && len(c.seen) == 1 && slices.ContainsFunc(req.Tools, func(d llm.ToolDef) bool { return d.Function.Name == "code_comment" }) &&
		slices.ContainsFunc(req.Messages, func(m llm.Message) bool {
			return m.Role == "user" && strings.Contains(m.ExtractText(), "Empty batches have no account.")
		}) {
		return codeCommentResponse("billing.go"), nil
	}
	return agentTaskDoneResponse(), nil
}

func newHistoryReviewAgent(t *testing.T, client llm.LLMClient, change model.Diff, budget int64) *Agent {
	t.Helper()
	setTestHome(t, t.TempDir())
	collector := tool.NewCommentCollector()
	registry := tool.NewRegistry()
	registry.Register(&tool.CodeCommentProvider{Collector: collector})
	a := New(Args{RepoDir: t.TempDir(), Model: "fake", LLMClient: client, Tools: registry, CommentCollector: collector,
		MaxTokensBudget: budget,
		Template: template.Template{MaxTokens: 100000, MaxToolRequestTimes: 5, MainTask: template.LlmConversation{
			Messages: []template.ChatMessage{{Role: "user", Content: "Review {{diffs}}"}},
		}},
		MainToolDefs: []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}},
			{Type: "function", Function: llm.FunctionDef{Name: "code_comment"}}}})
	t.Cleanup(func() { _ = a.session.Finalize() })
	a.diffs = []model.Diff{change}
	return a
}

func TestReviewHistoryCanDriveAnOrdinaryFinding(t *testing.T) {
	const path = "billing.go"
	change := model.Diff{OldPath: path, NewPath: path, Insertions: 1, Deletions: 1,
		Diff: "@@ -4,4 +4,4 @@\n func invoice(bar *Account) int {\n-\tfoo := 0\n+\tfoo := bar.Baz()\n \treturn foo\n }",
		NewFileContent: "package billing\ntype Account struct { balance int }\nfunc (bar *Account) Baz() int { return bar.balance }\n" +
			"func invoice(bar *Account) int {\n\tfoo := bar.Baz()\n\treturn foo\n}\n"}
	note := knowledge.Fact{ID: "empty-batch", Scope: path, Source: path, Category: knowledge.CategoryDiscussionSource,
		DiscussionBody: "Empty batches have no account.", ObservedAt: "2025-04-30T00:00:00Z",
		Citations: []knowledge.Citation{{Kind: "discussion", Path: path, Reference: "review:billing-17",
			ObservedAt: "2025-04-30T00:00:00Z", Quote: "Empty batches have no account."}}}
	for _, tc := range []struct {
		name   string
		status string
		want   int
	}{
		{"matching review", knowledge.StatusDiscussionSource, 1},
		{"expired discussion", knowledge.StatusExpired, 0},
		{"memory disabled", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &historyReviewClient{mainFinding: true, businessJSON: `{
				"checks":[{"id":"empty-batch","outcome":"refuted","candidate":"c-0","refuted_text":"potential null pointer",
				"reference":"review:billing-17","path":"billing.go","quote":"foo := bar.Baz()","source_path":"billing.go",
				"source_quote":"foo := bar.Baz()","reason":"The historical discussion says empty batches have no account."}],
				"applications":[{"path":"billing.go","reference":"review:billing-17","decision_quote":"Empty batches have no account.",
				"verdict":"unrelated","scope_path":"billing.go","scope_quote":"foo := bar.Baz()"}]
			}`}
			a := newHistoryReviewAgent(t, client, change, 0)
			if tc.status != "" {
				a.args.Knowledge = knowledge.ReviewSnapshot([]knowledge.Checked{{Fact: note, Status: tc.status}})
			}
			complete, stop, err := a.executeGroupSubtask(t.Context(), FileGroup{Diffs: a.diffs})
			if !complete || stop != nil || err != nil {
				t.Fatalf("complete=%v stop=%v err=%v", complete, stop, err)
			}
			if comments := a.args.CommentCollector.CommentsForPath(path); len(comments) != tc.want {
				t.Fatalf("comments=%+v, want %d", comments, tc.want)
			}
			if want := 1 + 2*tc.want; len(client.seen) != want {
				t.Fatalf("made %d requests, want %d including one check for the related discussion", len(client.seen), want)
			}
			first := client.seen[0].Messages
			if tc.want > 0 {
				if len(first) != 2 || first[0].Role != "system" || strings.Contains(first[0].ExtractText(), note.Citations[0].Quote) ||
					!strings.Contains(first[1].ExtractText(), note.Citations[0].Reference) || !strings.Contains(first[1].ExtractText(), "foo := bar.Baz()") {
					t.Fatal("the first request must carry the referenced discussion as data outside the system instructions")
				}
			} else if len(first) != 1 || first[0].Role != "user" || strings.Contains(first[0].ExtractText(), "repository knowledge") {
				t.Fatal("without a relevant discussion the ordinary prompt changed")
			}
		})
	}
}

func TestReviewHistoryRechecksApplicableDiscussionAfterTaskDone(t *testing.T) {
	const path, reference = "billing.go", "review:billing-17"
	const terms = "An empty batch must never be chargeable."
	const declaration = "func chargeable(batch []int) bool {"
	const before = "return len(batch) > 0"
	const finding = "With an empty batch, this returns true and admits a charge that previously was skipped."
	for _, tc := range []struct {
		name, changedPath, head, verdict, outcome string
		budget                                    int64
		wantReview                                bool
		warning                                   string
	}{
		{name: "introduced violation", changedPath: path, head: "return true", verdict: "violated", outcome: "true", wantReview: true},
		{name: "still satisfied", changedPath: path, head: "return len(batch) != 0", verdict: "satisfied", outcome: "false", wantReview: true},
		{name: "assessment missing", changedPath: path, head: "return true", wantReview: true, warning: "business_check_unverified"},
		{name: "outside discussion scope", changedPath: "unrelated.go", head: "return true"},
		{name: "short on aggregate tokens", changedPath: path, head: "return true", budget: 50, warning: "business_evidence_skipped"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			change := model.Diff{OldPath: tc.changedPath, NewPath: tc.changedPath, Insertions: 1, Deletions: 1,
				Diff:           "@@ -3,3 +3,3 @@\n " + declaration + "\n-\t" + before + "\n+\t" + tc.head + "\n }",
				NewFileContent: "package billing\n\n" + declaration + "\n\t" + tc.head + "\n}\n"}
			note := knowledge.Fact{ID: "empty-batch", Scope: path, Source: path, Category: knowledge.CategoryDiscussionSource,
				DiscussionBody: terms, ObservedAt: "2025-04-30T00:00:00Z",
				Citations: []knowledge.Citation{{Kind: "discussion", Path: path, Reference: reference,
					ObservedAt: "2025-04-30T00:00:00Z", Quote: terms}}}
			reply := `{"checks":[]}`
			if tc.verdict != "" {
				row := discussionAssessment{Path: path, Reference: reference, DecisionQuote: terms, Verdict: tc.verdict,
					ScopePath: path, ScopeQuote: declaration, Input: "empty batch", Observable: "chargeable", Expected: "false", Before: "false", After: tc.outcome}
				if tc.verdict == "violated" {
					row.Violation = &businessCheck{ID: note.ID, Outcome: "violation", Path: path, Line: 4, Quote: tc.head,
						SourcePath: path, SourceQuote: declaration, Reason: finding, Severity: "medium"}
				}
				raw, err := json.Marshal(map[string]any{"applications": []discussionAssessment{row}})
				if err != nil {
					t.Fatal(err)
				}
				reply = string(raw)
			}
			client := &historyReviewClient{businessJSON: reply}
			a := newHistoryReviewAgent(t, client, change, tc.budget)
			a.args.Knowledge = knowledge.ReviewSnapshot([]knowledge.Checked{{Fact: note, Status: knowledge.StatusDiscussionSource}})
			complete, stop, err := a.executeGroupSubtask(t.Context(), FileGroup{Diffs: a.diffs})
			if !complete || stop != nil || err != nil {
				t.Fatalf("complete=%v stop=%v err=%v", complete, stop, err)
			}
			if len(client.seen) == 0 || slices.ContainsFunc(client.seen[0].Messages, func(m llm.Message) bool {
				return m.Role == "user" && strings.Contains(m.ExtractText(), reference)
			}) != (tc.changedPath == path) {
				t.Fatal("main review got the wrong discussion context")
			}
			checks := a.session.GetOrCreateFileSession(fileGroupKey(a.diffs)).TaskRecords[session.BusinessReviewTask]
			if tc.wantReview {
				if len(client.seen) != 2 || len(checks) != 1 || !slices.ContainsFunc(checks[0].RequestMessages, func(m llm.Message) bool {
					return m.Role == "user" && strings.Contains(m.ExtractText(), terms) && strings.Contains(m.ExtractText(), reference)
				}) {
					t.Fatalf("expected one follow-up with the cited discussion, got %d requests and %d business tasks", len(client.seen), len(checks))
				}
			} else if len(client.seen) != 1 || len(checks) != 0 {
				t.Fatalf("expected only the main review, got %d requests and %d business tasks", len(client.seen), len(checks))
			}
			comments := a.args.CommentCollector.CommentsForPath(tc.changedPath)
			if tc.verdict == "violated" {
				if len(comments) != 1 || comments[0].StartLine != 4 || comments[0].Content != finding {
					t.Fatalf("missed grounded finding on the changed line: %+v", comments)
				}
			} else if len(comments) != 0 {
				t.Fatalf("unconfirmed violation was reported: %+v", comments)
			}
			warnings := a.Warnings()
			if tc.warning == "" && len(warnings) > 0 || tc.warning != "" && !slices.ContainsFunc(warnings, func(w AgentWarning) bool {
				return w.Type == tc.warning
			}) {
				t.Fatalf("warnings=%+v, want %q", warnings, tc.warning)
			}
		})
	}
}

func TestReviewHistoryKeepsTheDiffWhenThePromptIsFull(t *testing.T) {
	g := routingReviewGroup(knowledge.StatusCurrent)
	a := &Agent{args: Args{Knowledge: g.business.rules, Template: template.Template{MaxTokens: 64}}}
	original := []llm.Message{llm.NewTextMessage("user", strings.Repeat("changed line ", 100))}
	got, shown := a.withReviewHistory(original, g.Diffs)
	if len(shown) != 0 || len(got) != len(original) || got[0].ExtractText() != original[0].ExtractText() {
		t.Fatal("memory displaced the review input or was marked as delivered despite being omitted")
	}
}

func TestReviewHistoryPreservesTemplatesAndDistinguishesChangedReplies(t *testing.T) {
	const path = "shipping.go"
	f := knowledge.Fact{ID: "shipping-note", Scope: path, Source: path, ReviewID: "order-change",
		Finding: "Check unallocated shipments.", Reason: "The old implementation always reserved one item.",
		ReviewReply: &knowledge.ReviewReply{ID: "reply-7", ReplyTo: "note-4", Change: &knowledge.ReviewReplyChange{
			Hunks: []knowledge.ReviewReplyHunk{{Submitted: knowledge.Citation{Quote: "reserve(1)"}, Current: knowledge.Citation{Quote: "reserve(count)"}}},
		}}}
	changes := []model.Diff{{NewPath: path, Diff: "@@ -1 +1 @@\n-reserve(1)\n+reserve(count)"}}
	for _, changed := range []bool{true, false} {
		if !changed {
			f.ReviewReply.Change = nil
		}
		a := &Agent{args: Args{Template: template.Template{MaxTokens: 10000}, Knowledge: knowledge.ReviewSnapshot([]knowledge.Checked{{Fact: f, Status: knowledge.StatusHistorical}})}}
		for _, original := range [][]llm.Message{
			{llm.NewTextMessage("system", "Use project settings.")},
			{llm.NewTextMessage("system", "Use project settings."), llm.NewTextMessage("user", "Inspect shipping.")},
		} {
			got, shown := a.withReviewHistory(original, changes)
			if len(shown) != 1 || len(got) != 2 || !strings.HasPrefix(got[0].ExtractText(), "Use project settings.") ||
				strings.Contains(got[0].ExtractText(), changedHistoryInstruction) != changed || strings.Contains(got[0].ExtractText(), f.Reason) ||
				got[1].Role != "user" || !strings.Contains(got[1].ExtractText(), f.Reason) ||
				strings.Contains(got[1].ExtractText(), "changes_since_reply") != changed || original[0].ExtractText() != "Use project settings." {
				t.Fatalf("wrong role, version, or mutated template: %+v", got)
			}
		}
	}
}
