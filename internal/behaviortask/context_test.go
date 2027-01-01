// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package behaviortask

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
)

func TestBackgroundPaginationAndObservationReplay(test *testing.T) {
	input := fixture(test)
	runner := newTestRunner(test, input, nil, nil)
	observePair(test, runner)
	outcome, err := runner.dispatch(context.Background(), "context_read", `{"kind":"background","id":"goal","max_bytes":8}`)
	if err != nil {
		test.Fatal(err)
	}
	var observation Observation
	if err := json.Unmarshal([]byte(outcome.Content), &observation); err != nil {
		test.Fatal(err)
	}
	background := input.Contexts[0]
	if observation.Context == nil || observation.Context.ContentHash != contentHash(background.Content) || observation.Context.ID != background.ID || observation.Context.Source != background.Source || strings.Contains(outcome.Content, `"version":`) {
		test.Fatalf("background metadata: %s", outcome.Content)
	}
	if !observation.Truncated || observation.Continuation != "8" || observation.ReturnedContent != background.Content[:8] {
		test.Fatalf("context: %+v", observation)
	}
	analysis := validAnalysis(input)
	analysis.Markdown += "\nSupplied background [[" + observation.ID + "]]."
	if err := runner.validateAnalysis(analysis); err != nil {
		test.Fatal(err)
	}
	count := len(runner.store.items)
	replay, err := runner.dispatch(context.Background(), "context_read", `{"kind":"observation","id":"obs-000001"}`)
	if err != nil || len(runner.store.items) != count || !strings.Contains(replay.Content, "old value") {
		test.Fatalf("observation replay: %s, %v", replay.Content, err)
	}
	if err := runner.validateAnalysis(analysis); err != nil {
		test.Fatal("replay changed evidence identity")
	}
	for _, args := range []string{`{"kind":"observation","id":"missing"}`, `{"kind":"background","id":"missing"}`} {
		result, err := runner.dispatch(context.Background(), "context_read", args)
		if err != nil || !strings.Contains(result.Content, "unavailable") {
			test.Fatalf("missing context: %s, %v", result.Content, err)
		}
	}
	for _, kind := range []string{"issue", "constraint", "verification", "dependency", "shell"} {
		if _, err := runner.dispatch(test.Context(), "context_read", `{"kind":"`+kind+`","id":"missing"}`); err == nil {
			test.Errorf("accepted unsupported context_read kind %q", kind)
		}
	}
	if _, err := runner.dispatch(context.Background(), "context_read", `{"kind":"background","id":"goal","max_bytes":1}`); err == nil {
		test.Fatal("invalid byte limit")
	}
	for _, observation := range runner.store.items {
		if observation.ErrorClass != "" && runner.validateAnalysis(Analysis{Markdown: "[[" + observation.ID + "]]"}) == nil {
			test.Fatal("failed observation accepted as evidence")
		}
	}
}

func TestCompactCodeObservationReplaysFullRecord(test *testing.T) {
	input := fixture(test)
	for i := range input.Diffs {
		if input.Diffs[i].NewPath == "main.go" {
			input.Diffs[i].Diff = "@@ -1 +1 @@\n-old\n+\"</content>\" & " + strings.Repeat("\u2192", 50)
		}
	}
	runner := newTestRunner(test, input, nil, nil)
	observePair(test, runner)
	result, err := runner.dispatch(test.Context(), "file_read_diff", `{"path_array":["main.go"]}`)
	if err != nil {
		test.Fatal(err)
	}
	saved := checkCodeObservation(test, runner, result.Content)
	if strings.Contains(result.Content, "</content>") || !strings.Contains(saved.ReturnedContent, `"</content>"`) {
		test.Fatal("expected JSON-escaped evidence in the model message")
	}
	if metadata, ok := runner.store.get(saved.ID); !ok || metadata.ReturnedContent != "" {
		test.Fatal("expected metadata only in the observation index")
	}
	var replay strings.Builder
	for {
		args := marshal(test, map[string]any{"kind": "observation", "id": saved.ID, "cursor": replay.Len(), "max_bytes": 64})
		outcome, err := runner.dispatch(test.Context(), "context_read", args)
		if err != nil {
			test.Fatal(err)
		}
		var page Observation
		if err := json.Unmarshal([]byte(outcome.Content), &page); err != nil {
			test.Fatal(err)
		}
		replay.WriteString(page.ReturnedContent)
		if !page.Truncated {
			break
		}
		if page.ReturnedContent == "" || page.Continuation != strconv.Itoa(replay.Len()) {
			test.Fatalf("invalid replay continuation: %+v", page)
		}
	}
	if replay.String() != marshal(test, saved) || len(runner.store.items) != 3 {
		test.Fatal("paged replay changed the original evidence or created a new observation")
	}
}

func TestUTF8PageAndContextValidation(test *testing.T) {
	content := "a\u2192b"
	page, next, err := readPage(content, 0, 4)
	if err != nil || page != "a\u2192" || next != "4" {
		test.Fatalf("page: %q %q %v", page, next, err)
	}
	for _, values := range [][2]int{{-1, 4}, {2, 4}, {10, 4}, {0, 3}, {0, 70000}} {
		if _, _, err := readPage(content, values[0], values[1]); err == nil {
			test.Fatalf("accepted %v", values)
		}
	}
	if page, next, err := readPage("ab\u2192z", 0, 4); err != nil || page != "ab" || next != "2" {
		test.Fatalf("split rune: %q %s %v", page, next, err)
	}
	for _, values := range [][]Context{
		{{Kind: "background", Source: "user"}},
		{{ID: "x", Kind: "background"}},
		{{ID: "x", Kind: "background", Source: "user", Content: string([]byte{255})}},
		{{ID: "x", Kind: "background", Source: "user"}, {ID: "x", Kind: "background", Source: "user"}},
	} {
		if validateContexts(values) == nil {
			test.Fatal("accepted invalid context")
		}
	}
	for _, kind := range []string{"issue", "constraint", "verification", "dependency", "inventory", "observation", "shell"} {
		if validateContexts([]Context{{ID: "x", Kind: kind, Source: "user"}}) == nil {
			test.Errorf("accepted captured context of kind %q", kind)
		}
	}
}

func TestLargeInventoryIsPagedBeforeFirstRequest(test *testing.T) {
	runner := newTestRunner(test, fixture(test), nil, nil)
	runner.deps.Template.MaxTokens = 16000
	for range 2000 {
		runner.code.scope = append(runner.code.scope, Change{NewPath: "package/component.go"})
	}
	messages, err := runner.messages()
	if err != nil {
		test.Fatal(err)
	}
	if llmloop.CountMessagesTokens(messages)+runner.toolTokens >= llmloop.PromptTokenLimit(16000) {
		test.Fatal("oversized first request")
	}
	result, err := runner.dispatch(test.Context(), "context_read", `{"kind":"inventory","id":"changes","max_bytes":64}`)
	if err != nil || !strings.Contains(result.Content, `"continuation":"64"`) {
		test.Fatalf("inventory page: %s %v", result.Content, err)
	}
	runner.deps.Template.MaxTokens = 1
	if _, err := runner.messages(); err != ErrInitialPromptTooLarge {
		test.Fatalf("expected local prompt limit, got %v", err)
	}
}

func TestPreparationAndArtifactFailures(test *testing.T) {
	input := fixture(test)
	client := fakeClient(func(context.Context, llm.ChatRequest) (*llm.ChatResponse, error) {
		test.Fatal("unexpected model call")
		return nil, nil
	})
	for _, configure := range []func(*Deps){
		func(deps *Deps) { deps.LLMClient = nil },
		func(deps *Deps) { deps.Model = "" },
		func(deps *Deps) { deps.ArtifactDir = "" },
		func(deps *Deps) { deps.MaxTokensBudget = -1 },
		func(deps *Deps) { deps.ArtifactDir = filepath.Join(input.RepoDir, "artifacts") },
		func(deps *Deps) { deps.ArtifactDir = test.TempDir() },
		func(deps *Deps) { deps.ArtifactDir = filepath.Join(test.TempDir(), "missing", "artifacts") },
		func(deps *Deps) { deps.Template = &template.BehaviorTemplate{} },
	} {
		deps := Deps{LLMClient: client, Model: "fake", ArtifactDir: filepath.Join(test.TempDir(), "artifacts")}
		configure(&deps)
		if _, err := NewRunner(context.Background(), deps, input); err == nil {
			test.Fatal("accepted invalid preparation")
		}
	}
	runner := newTestRunner(test, input, client, func(deps *Deps) { deps.Template.MainTask.Messages[0].Content += "{{unknown}}" })
	result, err := runner.Run(context.Background())
	if err == nil || result.Completed || len(result.Errors) == 0 {
		test.Fatalf("unresolved template: %+v, %v", result, err)
	}
	second := newTestRunner(test, input, client, nil)
	if runner.history.SessionID == second.history.SessionID {
		test.Fatal("shared session")
	}
	if err := os.Remove(second.store.path); err != nil {
		test.Fatal(err)
	}
	outcome, err := second.dispatch(context.Background(), "file_read", `{"file_path":"main.go"}`)
	if err == nil || outcome.Action != llmloop.Fail || len(second.store.items) != 0 {
		test.Fatalf("persistence failure: %+v, %v", outcome, err)
	}
	store, err := newObservationStore(test.TempDir(), "comparison")
	if err != nil {
		test.Fatal(err)
	}
	if _, err := newObservationStore(filepath.Dir(store.path), "comparison"); err == nil {
		test.Fatal("observation file overwritten")
	}
	if _, err := store.append(Observation{Arguments: map[string]any{"invalid": make(chan int)}}); err == nil {
		test.Fatal("invalid observation persisted")
	}
}
