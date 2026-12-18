// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package verifytask

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/codescope"
	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

func readSection[Value any](t *testing.T, text, heading string) Value {
	t.Helper()
	_, section, ok := strings.Cut(text, "# "+heading+"\n\n")
	if !ok {
		t.Fatalf("missing section %q", heading)
	}
	var value Value
	if err := json.NewDecoder(strings.NewReader(section)).Decode(&value); err != nil {
		t.Fatalf("%s: %v", heading, err)
	}
	return value
}

func TestVerifyOpeningRequest(t *testing.T) {
	input := verifyInput(t)
	diffs := []model.Diff{
		{IsNew: true, NewPath: "add.go", Diff: "+added-not-in-opening"},
		{IsDeleted: true, OldPath: "delete.go", Diff: "-deleted-not-in-opening"},
		{OldPath: "modify.go", NewPath: "modify.go", NewFileContent: "modified-not-in-opening"},
		{IsRenamed: true, OldPath: "old.go", NewPath: "new.go"},
	}
	for _, changed := range diffs {
		input.Comparison.Inventory = append(input.Comparison.Inventory, diff.DescribeChange(changed, true, true))
	}
	input.Comparison.Inventory = append(input.Comparison.Inventory, diff.DescribeChange(model.Diff{IsNew: true, NewPath: ".env"}, false, false))
	input.Background = "    The literal {{candidates}} is part of the requirement.\n"
	first := model.LlmComment{
		Path: "old.go", Content: "First claim", ExistingCode: "call()", StartLine: 12, EndLine: 14,
		SuggestionCode: "otherCall()", Category: "bug", Severity: "high", Thinking: "prior-review-reasoning",
	}
	input.Comments = []model.LlmComment{first, {Path: "caller.go", Content: "Check {{comparison_manifest}}"}}
	stop := errors.New("captured opening request")
	calls := 0
	runner, err := NewRunner(Deps{Session: verifySession(t), Model: "replay", LLMClient: replayClient(func(request llm.ChatRequest) (*llm.ChatResponse, error) {
		calls++
		if len(request.Messages) != 2 || request.Messages[0].Role != "system" || request.Messages[1].Role != "user" {
			t.Fatal("expected exactly the system and user opening messages")
		}
		system, user := request.Messages[0].ExtractText(), request.Messages[1].ExtractText()
		if strings.Contains(system, input.Background) || strings.Contains(system, input.Comments[0].Content) {
			t.Fatal("runtime input became a system instruction")
		}
		for _, absent := range []string{"not-in-opening", "prior-review-reasoning"} {
			if strings.Contains(user, absent) {
				t.Errorf("unexpected opening content: %s", absent)
			}
		}
		comparison := readSection[map[string]string](t, user, "Comparison")
		if comparison["old"] != input.Comparison.Resolution.ResolvedBase || comparison["new"] != input.Comparison.Resolution.ResolvedHead {
			t.Errorf("wrong pinned revisions: %v", comparison)
		}
		if got := readSection[string](t, user, "Review background"); got != input.Background {
			t.Errorf("wrong background or recursive template expansion: %+v", got)
		}
		items := readSection[[]map[string]any](t, user, "Candidate comments")
		want := []map[string]any{
			{"id": "c0", "path": first.Path, "content": first.Content, "existing_code": first.ExistingCode, "start_line": 12.0, "end_line": 14.0},
			{"id": "c1", "path": "caller.go", "content": input.Comments[1].Content, "start_line": 0.0, "end_line": 0.0},
		}
		if !reflect.DeepEqual(items, want) {
			t.Errorf("wrong candidates: %+v", items)
		}
		inventory := readSection[changeInventory](t, user, "Changed files")
		expected := []diff.Change{
			{Renamed: true, OldPath: "old.go", NewPath: "new.go"}, {Added: true, OldPath: "add.go", NewPath: "add.go"},
			{Deleted: true, OldPath: "delete.go", NewPath: "delete.go"}, {OldPath: "modify.go", NewPath: "modify.go"},
			{Added: true, OldPath: ".env", NewPath: ".env", ExcludedReason: "path is outside the authorized code scope"},
		}
		if inventory.Total != len(expected) || inventory.Omitted != 0 || !reflect.DeepEqual(inventory.Files, expected) {
			t.Errorf("wrong inventory: %+v", inventory)
		}
		return nil, stop
	})}, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Run(t.Context()); err == nil || strings.Contains(err.Error(), stop.Error()) || calls != 1 {
		t.Fatalf("capture: calls=%d err=%v", calls, err)
	}
	if input.Comments[0] != first {
		t.Fatal("verification modified the original review comment")
	}
}

func TestVerifyOpeningInventoryLimits(t *testing.T) {
	tpl, err := template.LoadVerifyForComparison("range")
	if err != nil {
		t.Fatal(err)
	}
	changes := make([]diff.Change, maxOpeningFiles+12)
	for index := range changes {
		changes[index] = diff.Change{NewPath: fmt.Sprintf("file-%03d.go", index)}
	}
	last := diff.Change{Renamed: true, OldPath: "old.go", NewPath: "new.go"}
	changes[len(changes)-1] = last
	for _, anchor := range []string{last.OldPath, last.NewPath} {
		items := []candidate{{ID: "c0", Path: anchor, Content: "Entire claim"}}
		render := func(limit int) ([]llm.Message, changeInventory) {
			t.Helper()
			messages, err := openingMessages(tpl.MainTask, Comparison{Inventory: changes}, " \t\n", items, limit)
			if err != nil {
				t.Fatal(err)
			}
			text := messages[1].ExtractText()
			if bg := readSection[string](t, text, "Review background"); bg != "" {
				t.Errorf("blank background rendered as %q", bg)
			}
			if got := readSection[[]candidate](t, text, "Candidate comments"); !reflect.DeepEqual(got, items) {
				t.Fatal("candidate list changed as inventory was trimmed")
			}
			return messages, readSection[changeInventory](t, text, "Changed files")
		}
		full, inventory := render(tpl.MaxTokens)
		if inventory.Total != len(changes) || inventory.Omitted != 12 || len(inventory.Files) != maxOpeningFiles || inventory.Files[0] != last {
			t.Fatalf("cap or anchor priority: %+v", inventory)
		}
		limit := llmloop.CountMessagesTokens(full) - 100
		trimmed, inventory := render(limit)
		if llmloop.CountMessagesTokens(trimmed) >= limit || inventory.Omitted <= 12 || inventory.Omitted+len(inventory.Files) != len(changes) || len(inventory.Files) == 0 || inventory.Files[0] != last {
			t.Fatalf("token budget or omission count: %+v", inventory)
		}
		_, inventory = render(1)
		if inventory.Omitted != len(changes) || inventory.Files == nil || len(inventory.Files) != 0 {
			t.Fatalf("minimal inventory: %+v", inventory)
		}
	}
}

type replayClient func(llm.ChatRequest) (*llm.ChatResponse, error)

func (client replayClient) CompletionsWithCtx(_ context.Context, request llm.ChatRequest) (*llm.ChatResponse, error) {
	return client(request)
}

func verifyInput(t *testing.T) Input {
	t.Helper()
	return Input{
		Comparison: Comparison{Mode: tool.ModeRange, tools: &codescope.Tools{}, Resolution: diff.InputResolution{
			ResolvedBase: strings.Repeat("a", 40), ResolvedHead: strings.Repeat("b", 40),
		}}, Comments: []model.LlmComment{{Path: "a", Content: "A"}, {Path: "b", Content: "B"}},
	}
}

func verifySession(t *testing.T) *session.SessionHistory {
	t.Helper()
	t.Setenv("OCR_HOME", t.TempDir())
	history := session.New(t.TempDir(), "", "test", session.SessionOptions{})
	t.Cleanup(func() {
		if err := history.Finalize(); err != nil {
			t.Error(err)
		}
	})
	return history
}

func TestIncompleteVerification(t *testing.T) {
	input := verifyInput(t)
	count := 0
	deps := Deps{Session: verifySession(t), Model: "replay", LLMClient: replayClient(func(req llm.ChatRequest) (*llm.ChatResponse, error) {
		count++
		if count == 2 {
			return nil, errors.New("test provider failure")
		}
		return &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{ToolCalls: []llm.ToolCall{{ID: "submit", Type: "function", Function: llm.FunctionCall{Name: "submit_verdicts", Arguments: `{"verdicts":[{"id":"c0","fact":"uncertain"}]}`}}}}}}}, nil
	})}
	runner, err := NewRunner(deps, input)
	if err != nil {
		t.Fatal(err)
	}
	decisions, err := runner.Run(t.Context())
	if err == nil || len(decisions) != 1 || decisions[0].Fact != "uncertain" {
		t.Fatal(decisions, err)
	}
	if _, err = runner.Run(t.Context()); err == nil {
		t.Fatal("reused runner")
	}
	deps.MaxContextTokens = 1
	runner, err = NewRunner(deps, input)
	if err != nil {
		t.Fatal(err)
	}
	decisions, err = runner.Run(t.Context())
	if err == nil || count != 2 || len(decisions) != 0 {
		t.Fatal(decisions, err)
	}
}

func TestRunnerUsesVerifyTemplate(t *testing.T) {
	input := verifyInput(t)
	tpl, err := template.LoadVerifyForComparison("range")
	if err != nil {
		t.Fatal(err)
	}
	tpl.MaxToolRequestTimes, tpl.MaxCompletionTokens = 1, 345
	tpl.MainTask.Tools[0], tpl.MainTask.Tools[4] = tpl.MainTask.Tools[4], tpl.MainTask.Tools[0]
	tpl.MainTask.Messages[0].Content = "verify test system instruction"
	tpl.FinalRound.Messages[0].Content = "verify test final instruction"
	count := 0
	deps := Deps{Session: verifySession(t), Model: "test", LLMClient: replayClient(func(req llm.ChatRequest) (*llm.ChatResponse, error) {
		count++
		if req.MaxTokens != 345 || req.Messages[0].ExtractText() != tpl.MainTask.Messages[0].Content {
			t.Fatalf("unexpected verify request: %+v", req)
		}
		args := `{"verdicts":[{"id":"c0","fact":"uncertain"}]}`
		switch count {
		case 1:
			if len(req.Tools) != 5 || req.Tools[0].Function.Name != "submit_verdicts" || !strings.Contains(req.Messages[1].ExtractText(), `"id":"c0"`) {
				t.Fatal("main round did not use the configured tools or candidate input")
			}
			schema, err := json.Marshal(req.Tools[0].Function.Parameters)
			if err != nil || strings.Contains(string(schema), `"evidence"`) || strings.Contains(string(schema), `"reason"`) {
				t.Fatalf("verdict schema must not request citations or explanations: %s (%v)", schema, err)
			}
		case 2:
			if len(req.Tools) != 1 || req.Tools[0].Function.Name != "submit_verdicts" || req.Messages[len(req.Messages)-1].ExtractText() != tpl.FinalRound.Messages[0].Content {
				t.Fatal("final round did not use the configured instruction and submit-only tool")
			}
			args = `{"verdicts":[{"id":"c1","fact":"uncertain"}]}`
		default:
			t.Fatal("exceeded configured rounds")
		}
		return &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{ToolCalls: []llm.ToolCall{{ID: "submit", Type: "function", Function: llm.FunctionCall{Name: "submit_verdicts", Arguments: args}}}}}}}, nil
	})}
	runner, err := newRunner(deps, input, tpl)
	if err != nil {
		t.Fatal(err)
	}
	decisions, err := runner.Run(t.Context())
	if err != nil || len(decisions) != 2 || decisions[0].ID != "c0" || decisions[1].ID != "c1" || count != 2 {
		t.Fatal(decisions, err)
	}
}

func TestVerifyRoundAndTokenLimits(t *testing.T) {
	for _, scenario := range []struct {
		name                        string
		rounds                      int
		budget                      int64
		largeHistory                bool
		wantCalls, wantCompressions int
	}{
		{"token limit before next round", 3, 10, false, 1, 0},
		{"round and token limits together", 1, 10, false, 1, 0},
		{"in-flight overshoot", 1, 9, false, 1, 0},
		{"no compression after token limit", 2, 10, true, 1, 0},
		{"compression consumes remaining budget", 1, 11, true, 1, 1},
		{"compressed final submission", 1, 12, true, 2, 1},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			tpl, err := template.LoadVerifyForComparison("range")
			if err != nil {
				t.Fatal(err)
			}
			tpl.MaxToolRequestTimes = scenario.rounds
			var calls, compressions int
			const summary = "c1 was refuted; c0 is still pending."
			client := replayClient(func(req llm.ChatRequest) (*llm.ChatResponse, error) {
				if len(req.Tools) == 0 {
					compressions++
					history := req.Messages[1].ExtractText()
					if !strings.Contains(history, `"id":"c1"`) || !strings.Contains(history, `"fact":"refuted"`) || !strings.Contains(history, "1/2 IDs submitted") {
						t.Errorf("compression lost the submitted verdict or its acknowledgement")
					}
					text := summary
					return &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &text}}}, Usage: &llm.UsageInfo{PromptTokens: 1}}, nil
				}
				calls++
				args := `{"verdicts":[{"id":"c1","fact":"refuted"}]}`
				var text string
				if calls == 1 && scenario.largeHistory {
					text = strings.Repeat("old history ", 3500)
				} else if calls > 1 {
					if len(req.Tools) != 1 || req.Tools[0].Function.Name != "submit_verdicts" || !strings.Contains(req.Messages[1].ExtractText(), summary) || !strings.Contains(req.Messages[1].ExtractText(), `"id":"c0"`) {
						t.Errorf("expected a submit-only request with the candidates and summary")
					}
					args = `{"verdicts":[{"id":"c0","fact":"uncertain"}]}`
				}
				return &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &text, ToolCalls: []llm.ToolCall{{ID: "submit", Type: "function", Function: llm.FunctionCall{Name: "submit_verdicts", Arguments: args}}}}}}, Usage: &llm.UsageInfo{PromptTokens: 10}}, nil
			})
			runner, err := newRunner(Deps{Session: verifySession(t), Model: "test", LLMClient: client, MaxTokensBudget: scenario.budget, MaxContextTokens: 4000}, verifyInput(t), tpl)
			if err != nil {
				t.Fatal(err)
			}
			decisions, err := runner.Run(t.Context())
			if calls != scenario.wantCalls || compressions != scenario.wantCompressions || len(decisions) != calls || decisions[1].Action != "reject" || (calls == 1 && (err == nil || !strings.Contains(err.Error(), "token budget"))) || (calls == 2 && (err != nil || decisions[0].Action != "keep")) {
				t.Fatalf("calls=%d compressions=%d decisions=%v err=%v", calls, compressions, decisions, err)
			}
		})
	}
}
