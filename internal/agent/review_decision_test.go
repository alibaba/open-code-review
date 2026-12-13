// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/knowledge"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
)

func decisionTestAgent(t *testing.T, client *fakeAgentClient, tpl template.Template) *Agent {
	t.Helper()
	repo := t.TempDir()
	history := session.NewAnalysisTrace("", t.TempDir(), repo, "test", session.SessionOptions{Operation: session.OperationReview})
	t.Cleanup(func() {
		if err := history.Finalize(); err != nil {
			t.Error(err)
		}
	})
	return New(Args{RepoDir: repo, Session: history, LLMClient: client, Template: tpl})
}

func decisionTestResult(t *testing.T, a *Agent) []session.ReviewDecision {
	t.Helper()
	if err := a.finalizeManifest(); err != nil {
		t.Fatal(err)
	}
	return a.RunManifest().ReviewDecisions
}

func TestReviewDecisionReportsActualFilterRemoval(t *testing.T) {
	const file = "settings.go"
	for _, tc := range []struct{ name, arguments, source, reason string }{
		{"with attributed reason", `{"analysis":["c-0: No corresponding change exists.","c-1: Retain the separate finding."],"comment_ids":["c-0"]}`,
			"model", "No corresponding change exists."},
		{"legacy tool response", `{"comment_ids":["c-0"]}`, "unavailable", "without supplying an attributable"},
		{"legacy text response", "", "unavailable", "without supplying an attributable"},
		{"analysis belonging to another comment", `{"analysis":["c-1: Unchanged code."],"comment_ids":["c-0"]}`, "unavailable", "without supplying an attributable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg := llm.ResponseMessage{}
			if tc.arguments == "" {
				content := `["c-0"]`
				msg.Content = &content
			} else {
				msg.ToolCalls = []llm.ToolCall{{Function: llm.FunctionCall{Name: "report_incorrect_comments", Arguments: tc.arguments}}}
			}
			client := &fakeAgentClient{responses: []*llm.ChatResponse{{Choices: []llm.Choice{{Message: msg}}}}}
			a := decisionTestAgent(t, client, template.Template{MaxTokens: 10000,
				ReviewFilterTask: &template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "{{comments}}"}}}})
			for i, body := range []string{"Earlier finding.", "Remove this finding.", "Keep this finding."} {
				a.args.CommentCollector.Add(model.LlmComment{Path: file, StartLine: i + 3, EndLine: i + 3, Content: body})
			}
			a.executeGroupReviewFilter(t.Context(), FileGroup{Diffs: []model.Diff{{NewPath: file}}}, map[string]int{file: 1})
			comments := a.args.CommentCollector.Comments()
			if len(comments) != 2 || comments[0].Content != "Earlier finding." || comments[1].Content != "Keep this finding." || client.calls != 1 {
				t.Fatalf("unexpected comments or calls: %+v, %d", comments, client.calls)
			}
			got := decisionTestResult(t, a)
			if len(got) != 1 || got[0].Stage != string(session.ReviewFilterTask) || got[0].Outcome != "removed" ||
				got[0].Path != file || got[0].StartLine != 4 || got[0].EndLine != 4 || got[0].CandidateID != "c-0" ||
				got[0].Request != 1 || got[0].ReasonSource != tc.source || !strings.Contains(got[0].Reason, tc.reason) {
				t.Fatalf("review decisions: %+v", got)
			}
		})
	}
}

func TestFilterDoesNotAttributeConflictingReasonsToOneComment(t *testing.T) {
	call := func(name, args string) llm.ToolCall {
		return llm.ToolCall{Function: llm.FunctionCall{Name: name, Arguments: args}}
	}
	got := filterRemovalReasons([]llm.ToolCall{
		call("approve_all_comments", "{}"),
		call("report_incorrect_comments", "{"),
		call("report_incorrect_comments", `{"analysis":["c-0: The setting was removed.","c-0: The setting still exists.","c-1: A matching line was removed."],"comment_ids":["c-0","c-1"]}`),
	})
	if got["c-0"] != "" || got["c-1"] != "A matching line was removed." {
		t.Fatalf("conflicting or unrelated justifications were used: %+v", got)
	}
}

func TestEffectRejectionsKeepTheirOwnCandidateAndReason(t *testing.T) {
	const file = "billing.go"
	const line = "return total + cost"
	const source = "package billing\nfunc sum(total, cost int) int {\n    " + line + "\n}\nfunc capCharge(sum int) int {\n    return min(sum, 100)\n}\n"
	changes := []model.Diff{{NewPath: file, NewFileContent: source, Diff: "@@ -3 +3 @@\n-    return total\n+    " + line}}
	proposal := businessAddition{LlmComment: model.LlmComment{Path: file, StartLine: 3, Content: "The total exceeds the cap."},
		check: businessCheck{ID: "charge-cap", diagnosticID: "b-3", Path: file, Line: 3, Quote: line, SourcePath: file, SourceQuote: "return min(sum, 100)", Reason: "The total exceeds the cap."}}
	for _, tc := range []struct {
		name, response, code string
		contextSize          int
	}{
		{"no room for the verification", "", "effect_prompt_budget", 8},
		{"malformed reply", "{}", "effect_response_invalid", 10000},
		{"reply addresses a different candidate", `{"checks":[{"id":"e-8","verdict":"refuted","reason":"A separate order is free."}]}`, "effect_confirmation_not_returned", 10000},
		{"two opposing answers", `{"checks":[{"id":"e-0","verdict":"refuted","reason":"The cap holds."},{"id":"e-0","verdict":"unknown"}]}`, "effect_confirmation_ambiguous", 10000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeAgentClient{responses: []*llm.ChatResponse{{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &tc.response}}}}}}
			a := decisionTestAgent(t, client, template.Template{MaxTokens: tc.contextSize})
			if kept := a.verifyBusinessEffects(t.Context(), file, changes, []businessAddition{proposal}); len(kept) != 0 {
				t.Fatalf("the unsupported outcome was published: %+v", kept)
			}
			d := decisionTestResult(t, a)
			if len(d) != 1 || d[0].CandidateID != "b-3" || d[0].RecordID != "charge-cap" || d[0].ReasonCode != tc.code || d[0].Reason == "" {
				t.Fatalf("wrong attribution for rejected outcome: %+v", d)
			}
		})
	}
}

func TestReviewDecisionReportsGroundingRejectionAtCandidateLocation(t *testing.T) {
	for _, tc := range []struct {
		name, code     string
		line, proposed int
		edit           func(*businessCheck, *knowledge.Checked)
	}{
		{"record unavailable", "unknown_record", 11, 0, func(c *businessCheck, _ *knowledge.Checked) { c.ID = "unsupplied" }},
		{"wrong line", "review_line_unverified", 0, 42, func(c *businessCheck, _ *knowledge.Checked) { c.Line = 42 }},
		{"mismatched scope", "outside_rule_scope", 11, 0, func(_ *businessCheck, f *knowledge.Checked) { f.Scope = "another-file.go" }},
		{"unverified witness", "current_premise_unverified", 11, 0, func(c *businessCheck, _ *knowledge.Checked) { c.SourceQuote = "return invented" }},
		{"known conflict", "record_conflict", 11, 0, func(_ *businessCheck, f *knowledge.Checked) { f.Status = knowledge.StatusConflict }},
		{"no description", "candidate_description_invalid", 11, 0, func(c *businessCheck, _ *knowledge.Checked) { c.Reason = "  " }},
		{"unsupported severity", "violation_fields_invalid", 11, 0, func(c *businessCheck, _ *knowledge.Checked) { c.Severity = "none" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := routingReviewGroup(knowledge.StatusCandidate)
			rule := knowledge.Checked{Fact: g.business.rules[0], Status: knowledge.StatusCandidate}
			c := businessCheck{ID: rule.ID, Outcome: "violation", Path: routingReviewPath, Line: 11, Quote: dispatchQuote,
				SourcePath: routingPolicy, SourceQuote: routingSource, Reason: "A standard order now enters the express queue.", Severity: "medium"}
			tc.edit(&c, &rule)
			g.business.rules = knowledge.ReviewSnapshot([]knowledge.Checked{rule})
			var got []session.ReviewDecision
			g.business.report = func(c businessCheck, stage string, r reviewRejection) {
				got = append(got, c.decision("group", stage, "rejected", r))
			}
			raw, err := json.Marshal(map[string]any{"checks": []businessCheck{c}})
			if err != nil {
				t.Fatal(err)
			}
			if add, _, err := groundBusinessChecks(string(raw), g, nil); len(add) != 0 || err == nil {
				t.Fatalf("unexpected grounded candidate: %+v, %v", add, err)
			}
			if len(got) != 1 || got[0].ReasonCode != tc.code || got[0].ReasonSource != "engine" || got[0].Reason == "" ||
				got[0].CandidateID != "b-0" || got[0].Stage != "business_grounding" || got[0].Path != routingReviewPath ||
				got[0].RecordID != c.ID || got[0].StartLine != tc.line || got[0].ProposedLine != tc.proposed {
				t.Fatalf("review decisions: %+v", got)
			}
		})
	}
}

func TestReviewDecisionReportsWithoutSecondAmendmentCall(t *testing.T) {
	for _, tc := range []struct{ response, code, source string }{
		{`{"checks":[]}`, "confirmation_not_returned", "unavailable"},
		{`{"checks":[{"candidate":"c-0","outcome":"keep","reason":"The original issue still occurs."}]}`, "refutation_not_confirmed", "model"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			g := routingReviewGroup(knowledge.StatusCurrent)
			client := &fakeAgentClient{responses: []*llm.ChatResponse{{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &tc.response}}}}}}
			a := decisionTestAgent(t, client, template.Template{MaxTokens: 20000})
			draft := model.LlmComment{Path: routingReviewPath, StartLine: 11, EndLine: 11, Content: "The changed path still produces the wrong outcome."}
			nomination := businessCheck{ID: g.business.rules[0].ID, Candidate: "c-0", Path: draft.Path, Line: 11, diagnosticID: "b-0"}
			if got := a.confirmBusinessRefutations(t.Context(), g, "", g.Diffs[0].Diff, []model.LlmComment{draft}, map[int]businessCheck{0: nomination}); len(got) != 0 || client.calls != 1 {
				t.Fatalf("amendments=%+v, requests=%d", got, client.calls)
			}
			got := decisionTestResult(t, a)
			if len(got) != 1 || got[0].Stage != "business_refutation" || got[0].ReasonCode != tc.code ||
				got[0].CandidateID != "b-0" || got[0].TargetID != "c-0" || got[0].ReasonSource != tc.source ||
				got[0].StartLine != 11 || got[0].Path != draft.Path {
				t.Fatalf("review decisions: %+v", got)
			}
		})
	}
}

func TestCallerReviewExplainsRejectionAndLeavesAnIndependentFindingAlone(t *testing.T) {
	caller := knowledge.Citation{Path: "billing.py", StartLine: 1, EndLine: 3, Quote: "def invoice(order):\n    value = calculate(order)\n    return save(value)"}
	callee := knowledge.Citation{Path: "amount.py", StartLine: 1, EndLine: 2, Quote: "def calculate(order):\n    return order.total"}
	base := knowledge.CallerRevision{Revision: "base", Caller: caller, Callee: callee, CallLine: 2, ResultLine: 3}
	head := base
	head.Revision = "head"
	head.Caller.Quote = strings.Replace(caller.Quote, "calculate(order)", "calculate(convert(order))", 1)
	head.Callee.Quote = strings.Replace(callee.Quote, "order.total", "order.fee", 1)
	proposal := businessAddition{check: businessCheck{ID: "invoice-total", diagnosticID: "b-9", Path: callee.Path, Line: 2,
		caller: &knowledge.ReviewedCall{Rule: "Save the invoice total.", Base: base, Head: head}}}
	independent := businessAddition{LlmComment: model.LlmComment{Path: "docs.md", Content: "The example references an unavailable setting."}}
	for _, tc := range []struct {
		name, response, code, source string
		budget, calls                int
	}{
		{"insufficient context", "", "caller_prompt_budget", "engine", 8, 0},
		{"invalid response", "{}", "caller_response_invalid", "engine", 16000, 1},
		{"different candidate", `{"checks":[{"id":"3","verdict":"refuted","reason":"A different item uses the previous setting."}]}`, "caller_confirmation_not_returned", "unavailable", 16000, 1},
		{"inconsistent response", `{"checks":[{"id":"1","verdict":"unknown"},{"id":"1","verdict":"confirmed"}]}`, "caller_confirmation_ambiguous", "engine", 16000, 1},
		{"explicit decision", `{"checks":[{"id":"1","verdict":"refuted","reason":"The caller saves the converted value."}]}`, "caller_effect_not_confirmed", "model", 16000, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeAgentClient{responses: []*llm.ChatResponse{{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &tc.response}}}}}}
			a := decisionTestAgent(t, client, template.Template{MaxTokens: tc.budget})
			kept := a.verifyCallerEffects(t.Context(), "invoice", []businessAddition{independent, proposal}, nil)
			if len(kept) != 1 || kept[0].Content != independent.Content || client.calls != tc.calls {
				t.Fatalf("retained findings=%+v, requests=%d", kept, client.calls)
			}
			got := decisionTestResult(t, a)
			if len(got) != 1 || got[0].Stage != "business_caller_effect" || got[0].CandidateID != "b-9" || got[0].RecordID != "invoice-total" ||
				got[0].Path != callee.Path || got[0].StartLine != 2 || got[0].ReasonCode != tc.code || got[0].ReasonSource != tc.source ||
				got[0].Reason == "" || tc.source == "model" && got[0].Reason != "The caller saves the converted value." {
				t.Fatalf("incorrect explanation: %+v", got)
			}
		})
	}
}

func TestOrdinaryObservationAcceptsRepeatedHeadExcerptWithoutRuleAuthority(t *testing.T) {
	const file = "number.cpp"
	const head = "double decode(double n) {\n  return static_cast<float>(n);\n}\nvoid first() {\n  decode(amount);\n}\nvoid second() {\n  decode(amount);\n}\n"
	patch := "@@ -1,3 +1,3 @@\n double decode(double n) {\n-  return n;\n+  return static_cast<float>(n);\n }"
	g := FileGroup{Diffs: []model.Diff{{NewPath: file, NewFileContent: head, Diff: patch}}}
	note := knowledge.Citation{Kind: "discussion", Path: file, Reference: "review-123", Quote: "The narrow conversion would lose decimal precision.", ObservedAt: "2025-04-08T09:00:00Z"}
	rule := knowledge.Checked{Fact: knowledge.Fact{ID: "record", Category: knowledge.CategoryDiscussionSource, Scope: file, Source: file,
		Citations: []knowledge.Citation{note}}, Status: knowledge.StatusDiscussionSource}
	g.business = selectBusinessContext(knowledge.ReviewSnapshot([]knowledge.Checked{rule}), g.Diffs)
	c := businessCheck{ID: rule.ID, Outcome: "violation", Path: file, Quote: "return static_cast<float>(n);",
		SourcePath: file, SourceQuote: "decode(amount);", Severity: "medium", Reason: "This conversion loses double precision."}
	for _, tc := range []struct {
		check businessCheck
		want  bool
	}{
		{c, true},
		{func() businessCheck { check := c; check.SourceQuote = note.Quote; return check }(), false},
	} {
		raw, err := json.Marshal(map[string]any{"checks": []businessCheck{tc.check}, "applications": []discussionAssessment{
			{Reference: note.Reference, Path: file, DecisionQuote: note.Quote, Verdict: "unknown"},
		}})
		if err != nil {
			t.Fatal(err)
		}
		got, _, _ := groundBusinessChecks(string(raw), g, nil)
		if (len(got) == 1) != tc.want {
			t.Fatalf("excerpt %q, grounded additions: %+v", tc.check.SourceQuote, got)
		}
		if tc.want && (got[0].Content != c.Reason || got[0].StartLine != 2 || !got[0].check.observedOnHead) {
			t.Fatalf("observable regression did not follow the ordinary standard: %+v", got[0])
		}
	}
}
