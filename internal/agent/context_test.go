// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

type contextTestProvider struct {
	kind tool.Tool
}

func (p contextTestProvider) Tool() tool.Tool { return p.kind }

func (p contextTestProvider) Execute(context.Context, map[string]any) (string, error) {
	return "repository content", nil
}

func TestDiffContextRestrictsDefinitionsAndExecution(t *testing.T) {
	registry := tool.NewRegistry()
	for _, kind := range []tool.Tool{tool.FileRead, tool.FileFind, tool.FileReadDiff, tool.CodeSearch, tool.Dynamic("mcp_context")} {
		registry.Register(contextTestProvider{kind: kind})
	}
	registry.Register(&tool.CodeCommentProvider{})
	definitions := make([]llm.ToolDef, 0, 7)
	for _, name := range []string{"task_done", "code_comment", "code_search", "file_read", "file_read_diff", "file_find", "mcp_context"} {
		definitions = append(definitions, llm.ToolDef{Function: llm.FunctionDef{Name: name}})
	}
	sess := session.New(t.TempDir(), "main", "test", session.SessionOptions{Operation: session.OperationReview})
	reviewer := New(Args{
		ContextMode:     session.ContextModeDiff,
		SkipLLMGrouping: true,
		Tools:           registry,
		MainToolDefs:    definitions,
		PlanToolDefs:    definitions,
		Session:         sess,
	})

	for _, name := range []string{"file_read", "file_find", "code_search", "mcp_context"} {
		if _, ok := reviewer.args.Tools.Get(name); ok {
			t.Errorf("diff registry retained %s", name)
		}
	}
	for _, name := range []string{"code_comment", "file_read_diff"} {
		if _, ok := reviewer.args.Tools.Get(name); !ok {
			t.Errorf("diff registry lost %s", name)
		}
	}
	wantDefs := []string{"task_done", "code_comment", "file_read_diff"}
	for _, defs := range [][]llm.ToolDef{reviewer.args.MainToolDefs, reviewer.args.PlanToolDefs} {
		var names []string
		for _, definition := range defs {
			names = append(names, definition.Function.Name)
		}
		if !reflect.DeepEqual(names, wantDefs) {
			t.Errorf("definitions = %v, want %v", names, wantDefs)
		}
	}

	manifest, err := sess.Manifest().Finalize(0)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Execution.ContextMode != session.ContextModeDiff || manifest.Execution.GroupingMode != session.GroupingModePerFile {
		t.Fatalf("execution provenance = %+v", manifest.Execution)
	}
}

func TestDiffContextPromptDoesNotChangeRepoPrompt(t *testing.T) {
	tpl := template.Template{MainTask: template.LlmConversation{Messages: []template.ChatMessage{
		{Role: "system", Content: "Review {{diffs}}"},
		{Role: "user", Content: "Changed files: {{change_files}}"},
	}}}
	newReviewer := func(contextMode string) *Agent {
		return New(Args{
			ContextMode: contextMode,
			Template:    tpl,
			Session:     session.New(t.TempDir(), "main", "test", session.SessionOptions{}),
		})
	}
	defaultMessages := newReviewer("").buildMainTaskMessages("rule", "other.go", "+change", "", "")
	repoMessages := newReviewer(session.ContextModeRepo).buildMainTaskMessages("rule", "other.go", "+change", "", "")
	if !reflect.DeepEqual(defaultMessages, repoMessages) {
		t.Fatal("explicit repo context changed the existing prompt")
	}
	for _, message := range repoMessages {
		if strings.Contains(message.ExtractText(), diffContextPromptInstruction) {
			t.Fatal("repo prompt contains the diff-only instruction")
		}
	}
	diffMessages := newReviewer(session.ContextModeDiff).buildMainTaskMessages("rule", "other.go", "+change", "", "")
	if !strings.Contains(diffMessages[0].ExtractText(), "other changed-file diffs available through file_read_diff") {
		t.Fatalf("diff prompt lacks its context boundary: %q", diffMessages[0].ExtractText())
	}
	if strings.Contains(diffMessages[1].ExtractText(), diffContextPromptInstruction) {
		t.Fatal("diff-only instruction was duplicated into a non-system message")
	}
}

func TestSkipPlanSuppressesReviewPlanRequest(t *testing.T) {
	client := &fakeAgentClient{responses: []*llm.ChatResponse{agentTaskDoneResponse()}}
	sess := session.New(t.TempDir(), "main", "test", session.SessionOptions{Operation: session.OperationReview})
	reviewer := New(Args{
		LLMClient: client,
		Model:     "test",
		SkipPlan:  true,
		Template: template.Template{
			PlanTask:            &template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "plan"}}},
			MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "review"}}},
			MaxTokens:           10000,
			MaxToolRequestTimes: 5,
		},
		MainToolDefs: []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done", Description: "done"}}},
		Session:      sess,
	})
	change := model.Diff{NewPath: "a.go", Diff: "+change", Insertions: 1}
	reviewer.diffs = []model.Diff{change}
	completed, stop, err := reviewer.executeGroupSubtask(context.Background(), FileGroup{Label: "a.go", Diffs: []model.Diff{change}})
	if err != nil || stop != nil || !completed {
		t.Fatalf("executeGroupSubtask = completed %v, stop %v, err %v", completed, stop, err)
	}
	if client.calls != 1 {
		t.Fatalf("LLM calls = %d, want only the main-task call", client.calls)
	}
	manifest, err := sess.Manifest().Finalize(0)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.SchemaVersion != session.ManifestSchemaVersionV2 ||
		manifest.Execution.PlanningMode != session.PlanningModeDisabled {
		t.Fatalf("disabled planning provenance = schema %q, execution %+v", manifest.SchemaVersion, manifest.Execution)
	}
}

func TestDiffContextSkipsFilterToolNamespace(t *testing.T) {
	client := &fakeAgentClient{}
	collector := tool.NewCommentCollector()
	collector.Add(model.LlmComment{Path: "a.go", Content: "finding"})
	reviewer := New(Args{
		ContextMode:      session.ContextModeDiff,
		LLMClient:        client,
		CommentCollector: collector,
		Template: template.Template{ReviewFilterTask: &template.LlmConversation{
			Messages: []template.ChatMessage{{Role: "user", Content: "filter"}},
		}},
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{}),
	})
	reviewer.executeGroupReviewFilter(context.Background(), FileGroup{Diffs: []model.Diff{{NewPath: "a.go", Diff: "+change"}}}, nil)
	if client.calls != 0 {
		t.Fatalf("filter made %d LLM calls in diff mode", client.calls)
	}
}
