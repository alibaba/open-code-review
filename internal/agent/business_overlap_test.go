// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/knowledge"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
)

func TestBusinessRepairKeepsTheEvidenceAndTheStrongerAnchor(t *testing.T) {
	g := routingReviewGroup(knowledge.StatusCurrent)
	g.business.rules[0].Origin = "discovery"
	const pair = `{"ids":["c-0","c-1"],"cause":"the same unconditional route","fix":"guard the express call"}`
	const good = `{"repairs":[` + pair + `]}`
	first := model.LlmComment{Path: routingReviewPath, StartLine: 11, Content: "Standard parcels are billed for express.", Severity: "medium", Category: "bug"}
	second := first
	second.Severity, second.Content = "high", "A regular parcel now enters the priority queue."
	for _, tc := range []struct {
		name, response       string
		edit                 func(*model.LlmComment)
		skip, called, merged bool
	}{
		{"one correction", good, nil, false, true, true},
		{"ambiguous", `{"repairs":[` + pair + `,` + pair + `]}`, nil, false, true, false},
		{"missing member", strings.Replace(good, "c-0", "c-2", 1), nil, false, true, false},
		{"no fix", strings.Replace(good, "guard the express call", "", 1), nil, false, true, false},
		{"malformed", "{}", nil, false, true, false},
		{"unrelated", `{"repairs":[]}`, nil, false, true, false},
		{"separate hunk", good, func(c *model.LlmComment) { c.StartLine = 60 }, false, false, false},
		{"code suggestion", good, func(c *model.LlmComment) { c.SuggestionCode = "keep()" }, false, false, false},
		{"different category", good, func(c *model.LlmComment) { c.Category = "security" }, false, false, false},
		{"disabled", good, nil, true, false, false},
		{"long", good, func(c *model.LlmComment) { c.Content = strings.Repeat("x", 2200) }, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeAgentClient{responses: []*llm.ChatResponse{{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &tc.response}}}}}}
			a := New(Args{RepoDir: t.TempDir(), Template: template.Template{MaxTokens: 10000}, LLMClient: client, SkipFilter: tc.skip})
			other := second
			if tc.edit != nil {
				tc.edit(&other)
			}
			want := []model.LlmComment{first, other}
			for _, c := range want {
				a.args.CommentCollector.Add(c)
			}
			a.groupBusinessRepairs(t.Context(), g)
			if tc.merged {
				other.Content += "\n\n" + first.Content
				want = []model.LlmComment{other}
			}
			if got := a.args.CommentCollector.CommentsForPath(first.Path); !slices.Equal(got, want) || (client.calls == 1) != tc.called {
				t.Fatalf("got %+v with %d calls", got, client.calls)
			}
		})
	}
}

func TestBusinessOverlapDropsOnlyAnAlreadyDiagnosedAddition(t *testing.T) {
	g := routingReviewGroup(knowledge.StatusCurrent)
	group := fileGroupKey(g.Diffs)
	const diagnosed = "Ordinary orders now enter the rush queue instead of the regular queue."
	const additional = "The unconditional call sends a standard order into the express queue."
	check := businessCheck{ID: "express-policy", Path: routingReviewPath, Outcome: "violation", Line: 11, Quote: dispatchQuote,
		SourcePath: routingPolicy, SourceQuote: routingSource, Severity: "high", Reason: additional}
	first := businessReply(t, check)
	proof := map[string]string{
		"pair": "p-0", "existing_trigger": "Ordinary orders", "existing_effect": "enter the rush queue instead of the regular queue",
		"additional_trigger": "a standard order", "additional_effect": "into the express queue",
		"reason": "Both state that the same non-priority order is routed to expedited processing.",
	}
	asJSON := func(rows ...map[string]string) string {
		t.Helper()
		b, err := json.Marshal(map[string]any{"duplicates": rows})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	invalid := map[string]string{}
	for k, v := range proof {
		invalid[k] = v
	}
	invalid["additional_effect"] = "the queue discards the order"
	unknown := asJSON(proof)
	unknown = strings.Replace(unknown, `"pair":"p-0"`, `"pair":"p-1"`, 1)
	for _, tc := range []struct {
		name, draft, reply string
		skip               bool
		want               int
	}{
		{"established same consequence", diagnosed, asJSON(proof), false, 1},
		{"unresolved applicability", "Does this path ever receive an ordinary order? Verify the configured route.", `{"duplicates":[]}`, false, 2},
		{"different failure at same call", "A retry after a disconnect publishes the same rush order twice.", `{"duplicates":[]}`, false, 2},
		{"proof belongs to another original", "Will the caller use this queue when the feature is enabled?", asJSON(proof), false, 2},
		{"invented effect", diagnosed, asJSON(invalid), false, 2},
		{"unknown pair", diagnosed, unknown, false, 2},
		{"inconsistent pair repetitions", diagnosed, asJSON(proof, proof), false, 2},
		{"malformed judgment", diagnosed, "not a judgment", false, 2},
		{"user disables filtering", diagnosed, asJSON(proof), true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeAgentClient{responses: []*llm.ChatResponse{
				{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &first}}}},
				{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &tc.reply}}}},
			}}
			a := New(Args{RepoDir: t.TempDir(), Template: template.Template{MaxTokens: 10000}, LLMClient: client, SkipFilter: tc.skip})
			original := model.LlmComment{Path: routingReviewPath, StartLine: 10, EndLine: 12, ExistingCode: dispatchQuote, Content: tc.draft, Severity: "high", Category: "bug"}
			a.args.CommentCollector.Add(original)
			a.verifyBusinessFindings(t.Context(), g, "Check dispatch behavior.", g.Diffs[0].Diff)
			got := a.args.CommentCollector.CommentsForPath(routingReviewPath)
			if len(got) != tc.want || got[0] != original || len(got) == 2 && !strings.Contains(got[1].Content, additional) {
				t.Fatalf("altered original or incorrectly filtered a new finding: %+v", got)
			}
			records := a.session.GetOrCreateFileSession(group).TaskRecords[session.BusinessOverlapTask]
			if tc.skip {
				if len(records) != 0 || client.calls != 1 {
					t.Fatalf("comparison ran with filtering disabled: %d calls", client.calls)
				}
				return
			}
			if len(records) != 1 || client.calls != 2 {
				t.Fatalf("expected one independent comparison: %d records, %d total requests", len(records), client.calls)
			}
			msgs := records[0].RequestMessages
			if len(msgs) != 2 || msgs[0].Role != "system" || !strings.HasPrefix(msgs[0].ExtractText(), "Compare an additional code-review finding with an existing one") ||
				msgs[1].Role != "user" || !strings.Contains(msgs[1].ExtractText(), original.Content) || !strings.Contains(msgs[1].ExtractText(), additional) ||
				strings.Contains(msgs[0].ExtractText(), tc.draft) || strings.Contains(msgs[1].ExtractText(), g.Diffs[0].Diff) {
				t.Fatalf("comparison did not independently receive the two complete findings: %+v", msgs)
			}
		})
	}
}

func TestBusinessOverlapKeepsEveryUncomparedAddition(t *testing.T) {
	newFinding := model.LlmComment{Path: "log.py", StartLine: 4, EndLine: 4, Content: "Publishing an empty batch loses its receipt."}
	original := model.LlmComment{Path: "log.py", StartLine: 4, Content: "An empty publish no longer returns the receipt."}
	for _, tc := range []struct {
		name         string
		scope        string
		line, end    int
		remove       bool
		budget       int64
		contextLimit int
		wantCalls    int
	}{
		{"ordinary was independently withdrawn", "log.py", 4, 0, true, 0, 10000, 0},
		{"other path", "other.py", 4, 4, false, 0, 10000, 0},
		{"adjacent ranges", "log.py", 5, 7, false, 0, 10000, 0},
		{"missing location", "log.py", 0, 7, false, 0, 10000, 0},
		{"invalid range", "log.py", 4, 3, false, 0, 10000, 0},
		{"aggregate budget exhausted", "log.py", 4, 0, false, 1, 10000, 0},
		{"insufficient context", "log.py", 4, 0, false, 0, 10, 0},
		{"independent provider fails", "log.py", 4, 0, false, 0, 10000, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeAgentClient{responses: []*llm.ChatResponse{nil}}
			a := New(Args{RepoDir: t.TempDir(), Template: template.Template{MaxTokens: tc.contextLimit}, LLMClient: client, MaxTokensBudget: tc.budget})
			draft := original
			draft.Path, draft.StartLine, draft.EndLine = tc.scope, tc.line, tc.end
			drafts := []model.LlmComment{draft}
			additions := []businessAddition{{LlmComment: newFinding}}
			amendments := map[int]model.LlmComment{}
			if tc.remove {
				amendments[0] = model.LlmComment{}
			}
			got := a.uniqueBusinessAdditions(t.Context(), "log.py", additions, drafts, amendments)
			if len(got) != 1 || got[0].LlmComment != newFinding || drafts[0] != draft || client.calls != tc.wantCalls {
				t.Fatalf("calls=%d additions=%+v drafts=%+v", client.calls, got, drafts)
			}
		})
	}
}

func TestBusinessOverlapBindsEachProofToItsPair(t *testing.T) {
	const reply = `{"duplicates":[{"pair":"p-0","existing_trigger":"empty batch","existing_effect":"loses the receipt","additional_trigger":"zero items","additional_effect":"drops the confirmation","reason":"Both confirm the identical missing receipt for empty input."},{"pair":"p-1","existing_trigger":"empty batch","existing_effect":"loses the receipt","additional_trigger":"zero items","additional_effect":"drops the confirmation","reason":"Copied from the other pair."}]}`
	answer := reply
	client := &fakeAgentClient{responses: []*llm.ChatResponse{{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &answer}}}}}}
	a := decisionTestAgent(t, client, template.Template{MaxTokens: 10000})
	cm := func(body string) model.LlmComment {
		return model.LlmComment{Path: "queue.py", StartLine: 8, Content: body}
	}
	ordinary := []model.LlmComment{cm("This original was withdrawn."), cm("An empty batch loses the receipt.")}
	unique := cm("For retries the unconditional enqueue can create two shipments.")
	added := []businessAddition{{LlmComment: cm("Publishing zero items drops the confirmation.")}, {LlmComment: unique}}
	added[0].check = businessCheck{diagnosticID: "b-7", ID: "receipts", Path: "queue.py", Line: 8}
	added[1].check = businessCheck{diagnosticID: "b-9", ID: "retries", Path: "queue.py", Line: 8}
	got := a.uniqueBusinessAdditions(t.Context(), "queue.py", added, ordinary, map[int]model.LlmComment{0: {}})
	rs := a.session.GetOrCreateFileSession("queue.py").TaskRecords[session.BusinessOverlapTask]
	if len(rs) != 1 || len(got) != 1 || got[0].LlmComment != unique || strings.Contains(rs[0].RequestMessages[1].ExtractText(), ordinary[0].Content) {
		t.Fatalf("proof removed another addition or compared a withdrawn original: %+v", got)
	}
	decisions := decisionTestResult(t, a)
	if got[0].check.diagnosticID != "b-9" || len(decisions) != 1 || decisions[0].CandidateID != "b-7" ||
		decisions[0].RecordID != "receipts" || decisions[0].ReasonCode != "overlap_covered_by_existing" || decisions[0].Outcome != "merged" {
		t.Fatalf("lost the evidence for a retained or merged finding: %+v, %+v", got, decisions)
	}
}

func TestBusinessOverlapKeepsAllFindingsBeyondBriefComparison(t *testing.T) {
	a := New(Args{RepoDir: t.TempDir(), Template: template.Template{MaxTokens: 10000}, LLMClient: &fakeAgentClient{}})
	cm := model.LlmComment{Path: "dispatch.py", StartLine: 18, Content: "An empty queue loses its pending receipt."}
	drafts := slices.Repeat([]model.LlmComment{cm}, 13)
	added := model.LlmComment{Path: cm.Path, StartLine: cm.StartLine, Content: "Closing the empty queue discards the acknowledgement."}
	got := a.uniqueBusinessAdditions(t.Context(), cm.Path, []businessAddition{{LlmComment: added}}, drafts, nil)
	tasks := a.session.GetOrCreateFileSession(cm.Path).TaskRecords
	if len(got) != 1 || got[0].LlmComment != added || len(tasks[session.BusinessOverlapTask]) != 0 || len(a.Warnings()) == 0 {
		t.Fatalf("oversized comparison was treated as a confirmed duplicate: %+v", got)
	}
}
