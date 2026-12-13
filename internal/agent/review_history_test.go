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
	"github.com/alibaba/open-code-review/internal/llmloop"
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
	var history reviewHistory
	got, tokens := a.withReviewHistory(original, g.Diffs, &history)
	if tokens != llmloop.CountMessagesTokens(got) || len(history.packet.Facts) != 0 || !history.packet.Limited || len(got) != len(original) || got[0].ExtractText() != original[0].ExtractText() {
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
			var history reviewHistory
			got, tokens := a.withReviewHistory(original, changes, &history)
			if tokens != llmloop.CountMessagesTokens(got) || len(history.packet.Facts) != 1 || len(got) != 2 || !strings.HasPrefix(got[0].ExtractText(), "Use project settings.") ||
				strings.Contains(got[0].ExtractText(), changedHistoryInstruction) != changed || strings.Contains(got[0].ExtractText(), f.Reason) ||
				got[1].Role != "user" || !strings.Contains(got[1].ExtractText(), f.Reason) ||
				strings.Contains(got[1].ExtractText(), "changes_since_reply") != changed || original[0].ExtractText() != "Use project settings." {
				t.Fatalf("wrong role, version, or mutated template: %+v", got)
			}
		}
	}
}

func TestKnowledgeReviewFollowUp(t *testing.T) {
	const path = "orders/draft.json"
	const good = `{"currency":"EUR"}`
	base := model.Diff{OldPath: path, NewPath: path}
	schema, _ := schemaReviewGroup(base)
	satisfied := schema.business.rules
	decision := knowledge.Fact{ID: "queue", Category: knowledge.CategoryDecision, ReviewID: "review", Source: path, Scope: path,
		Finding: "The order needs priority routing.", Reason: "Normal routing is supported."}
	historical := knowledge.ReviewSnapshot([]knowledge.Checked{{Fact: decision, Status: knowledge.StatusHistorical}})
	lead := knowledge.Fact{ID: "routing", Scope: path, Source: path, Authority: knowledge.AuthorityConfirmed, Claim: "Check the queue."}
	current := knowledge.ReviewSnapshot([]knowledge.Checked{{Fact: lead, Status: knowledge.StatusCurrent}})
	for _, tc := range []struct {
		name, doc, action, reason string
		records                   knowledge.Snapshot
		draft                     bool
	}{
		{"satisfied property", good, "skipped", "no_applicable_amendment", satisfied, false},
		{"unlinked decision", good, "skipped", "no_applicable_amendment", historical, false},
		{"all resolved", good, "skipped", "no_applicable_amendment", slices.Concat(satisfied, historical), false},
		{"existing draft", good, "review", "drafts", historical, true},
		{"property missing", `{}`, "review", "unresolved_property", satisfied, false},
		{"property uncertain", `{"currency":"EUR","currency":"JPY"}`, "review", "unresolved_property", satisfied, false},
		{"new violation", `{"currency":"JPY"}`, "review", "unresolved_property", satisfied, false},
		{"mixed with an independent rule", good, "would_skip", "covered_leads", slices.Concat(satisfied, current), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := base
			d.NewFileContent = tc.doc
			d.Diff = "@@ -1 +1 @@\n-{\"currency\":\"EUR\",\"label\":\"prev\"}\n+" + tc.doc
			client := &historyReviewClient{businessJSON: `{"checks":[]}`}
			a := newHistoryReviewAgent(t, client, d, 0)
			a.args.Knowledge = tc.records
			if tc.draft {
				a.args.CommentCollector.Add(model.LlmComment{Path: path, StartLine: 1, EndLine: 1, Content: "Check routing."})
			}
			g := FileGroup{Diffs: a.diffs}
			if done, stop, err := a.executeGroupSubtask(t.Context(), g); !done || stop != nil || err != nil {
				t.Fatalf("done=%v, stop=%+v, err=%v", done, stop, err)
			}
			if err := a.finalizeManifest(); err != nil {
				t.Fatal(err)
			}
			rows := a.RunManifest().KnowledgeReviews
			if len(rows) != 2 || rows[0].Action != "shown" || rows[0].Round != 1 || len(rows[0].RecordIDs) != len(tc.records) ||
				rows[1].Group != path || rows[1].Action != tc.action || rows[1].ReasonCode != tc.reason || len(rows[1].RecordIDs) != len(tc.records) {
				t.Fatalf("wrong evidence or decision: %+v", rows)
			}
			want := 2
			if tc.action == "skipped" {
				want = 1
			}
			if len(client.seen) != want {
				t.Fatalf("got %d requests, want %d", len(client.seen), want)
			}
			if tc.action != "skipped" {
				return
			}
			g.business = a.reviewBusinessContext(tc.records, g.Diffs)
			if len(g.business.patch.parsed) != 0 {
				t.Fatal("rebuilt a previous document for a satisfied property")
			}
			for _, f := range g.business.rules {
				proposal := businessCheck{ID: f.ID, Path: path, Outcome: "violation", Quote: tc.doc, Line: 1, Severity: "medium", Reason: "Invalid currency."}
				add, amend, _ := groundBusinessChecks(businessReply(t, proposal), g, nil)
				if len(add) != 0 || len(amend) != 0 {
					t.Fatalf("a skipped check could have changed the result: %v %v", add, amend)
				}
			}
		})
	}
}

func TestReviewHistoryReselectsOnlyWhenBudgetRequiresIt(t *testing.T) {
	g := routingReviewGroup(knowledge.StatusCurrent)
	f := g.business.rules[0]
	f.Authority = knowledge.AuthorityConfirmed
	a := &Agent{args: Args{Knowledge: knowledge.Snapshot{f}, Template: template.Template{MaxTokens: 100000}}}
	input := []llm.Message{llm.NewTextMessage("user", "Review this change.")}
	var h reviewHistory
	a.withReviewHistory(input, g.Diffs, &h)
	first := h.packet.Facts
	if len(first) != 1 {
		t.Fatalf("missing initial evidence: %+v", first)
	}
	a.withReviewHistory(input, g.Diffs, &h)
	if &h.packet.Facts[0] != &first[0] {
		t.Fatal("rebuilt the identical history")
	}
	a.args.Template.MaxTokens = 64
	if messages, _ := a.withReviewHistory(input, g.Diffs, &h); len(messages) != 1 || !h.packet.Limited || len(h.packet.Facts) != 0 {
		t.Fatal("reused evidence after the available space shrank")
	}
	a.args.Template.MaxTokens = 100000
	if messages, _ := a.withReviewHistory(input, g.Diffs, &h); len(messages) != 2 || h.packet.Limited || len(h.packet.Facts) != 1 {
		t.Fatal("lost evidence after the available space grew")
	}
}

func TestReviewHistoryPartialMain(t *testing.T) {
	g := routingReviewGroup(knowledge.StatusCurrent)
	g.business.rules[0].Authority = knowledge.AuthorityConfirmed
	a := newHistoryReviewAgent(t, &fakeAgentClient{}, g.Diffs[0], 0)
	a.args.Knowledge = g.business.rules
	done, stop, err := a.executeGroupSubtask(t.Context(), g)
	if done || stop == nil || err != nil {
		t.Fatalf("expected an incomplete review, got %v %v %v", done, stop, err)
	}
	if err := a.finalizeManifest(); err != nil {
		t.Fatal(err)
	}
	rows := a.RunManifest().KnowledgeReviews
	if len(rows) != 1 || rows[0].Action != "shown" || !slices.Equal(rows[0].RecordIDs, []string{g.business.rules[0].ID}) {
		t.Fatalf("wrong history for interrupted review: %+v", rows)
	}

	a = newHistoryReviewAgent(t, manifestFlowClient{}, g.Diffs[0], 0)
	a.args.Knowledge = g.business.rules
	a.args.Knowledge[0].Claim = "Inspect bad.go"
	if _, _, err := a.executeGroupSubtask(t.Context(), g); err == nil {
		t.Fatal("expected a rejected first request")
	}
	if err := a.finalizeManifest(); err != nil || len(a.RunManifest().KnowledgeReviews) != 0 {
		t.Fatalf("rejected request counted as shown: %v", err)
	}
}

func TestKnowledgeReviewRetainsUnresolvedEvidence(t *testing.T) {
	rule := routingReviewGroup(knowledge.StatusCurrent).business.rules[0]
	for _, tc := range []struct {
		reason string
		change func(*reviewHistory, *businessContext)
	}{
		{"budget_limited", func(h *reviewHistory, b *businessContext) { h.packet.Limited = true }},
		{"budget_limited", func(h *reviewHistory, b *businessContext) { b.limited = true }},
		{"not_shown", func(h *reviewHistory, b *businessContext) { h.packet.Facts[0].Revision = "another" }},
		{"partial_evidence", func(h *reviewHistory, b *businessContext) { h.packet.PartialIDs = []string{rule.ID} }},
		{"partial_evidence", func(h *reviewHistory, b *businessContext) { b.partialIDs = []string{rule.ID} }},
		{"linked_reply", func(h *reviewHistory, b *businessContext) { b.replies = []reviewReplyTarget{{ID: rule.ID}} }},
		{"caller", func(h *reviewHistory, b *businessContext) { b.rules[0].AcceptedCall = &knowledge.AcceptedCall{} }},
		{"changed_or_unresolved", func(h *reviewHistory, b *businessContext) {
			b.rules = knowledge.ReviewSnapshot([]knowledge.Checked{{Fact: rule, Status: knowledge.StatusConflict}})
			h.packet.Facts = b.rules
		}},
	} {
		h := reviewHistory{packet: knowledge.ReviewPacket{Facts: knowledge.Snapshot{rule}}}
		b := businessContext{rules: knowledge.Snapshot{rule}}
		tc.change(&h, &b)
		if action, reason := h.followUp(b); action != "review" || reason != tc.reason {
			t.Errorf("got %s %s, want review %s", action, reason, tc.reason)
		}
	}
}

func TestKnowledgeReviewSeparatesPromptBudgets(t *testing.T) {
	change := model.Diff{NewPath: "order.json", Diff: "@@ -1 +1 @@\n-{}\n+{\"currency\":\"EUR\"}", NewFileContent: `{"currency":"EUR"}`}
	for _, size := range []int{7000, 34000} {
		client := &historyReviewClient{}
		a := newHistoryReviewAgent(t, client, change, 0)
		g, _ := schemaReviewGroup(change)
		a.args.Knowledge = g.business.rules
		a.args.Knowledge[0].Value = json.RawMessage(`"` + strings.Repeat("x", size) + `"`)
		if done, _, err := a.executeGroupSubtask(t.Context(), FileGroup{Diffs: a.diffs}); !done || err != nil || len(client.seen) != 1 {
			t.Fatalf("unexpected review with oversized evidence: %v %v", done, err)
		}
		if err := a.finalizeManifest(); err != nil {
			t.Fatal(err)
		}
		rows := a.RunManifest().KnowledgeReviews
		fits := size == 7000
		if len(rows) != 2 || rows[0].Limited == fits || (rows[0].Action == "shown") != fits || (len(rows[0].RecordIDs) == 1) != fits ||
			rows[1].Action != "omitted" || !rows[1].Limited || len(rows[1].RecordIDs) != 0 {
			t.Fatalf("size %d: misleading delivery or follow-up: %+v", size, rows)
		}
	}
}
