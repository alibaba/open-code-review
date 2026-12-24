// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewtask

import (
	"context"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

// TestReLocation_TaskModelOverrideReachesWire pins that the re_location_task
// override applies to the actual re-location request, not only the main loop.
func TestReLocation_TaskModelOverrideReachesWire(t *testing.T) {
	collector := tool.NewCommentCollector()
	reg := tool.NewRegistry()
	reg.Register(&tool.CodeCommentProvider{Collector: collector})
	reg.Freeze()

	sess := session.New(t.TempDir(), "main", "fake", session.SessionOptions{ReviewMode: "diff"})
	reply := "cannot find it"
	client := &metaCaptureClient{respond: func(int) *llm.ChatResponse {
		return &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &reply}}}}
	}}

	r := NewRunner(Deps{
		LLMClient:  client,
		Model:      "run-model",
		TaskModels: llm.TaskModels{"re_location_task": "cheap-relocate"},
		Template: template.Template{
			MaxTokens: 10000,
			ReLocationTask: &template.LlmConversation{
				Messages: []template.ChatMessage{{Role: "user", Content: "relocate {suggestion_content} in {diff} near {existing_code}"}},
			},
		},
		Tools:            reg,
		CommentCollector: collector,
		Session:          sess,
		DiffLookup: func(path string) *model.Diff {
			return &model.Diff{NewPath: path, NewFileContent: "line one\nline two\n"}
		},
		NewRequestMeta: metaFactory("openai", "run-model"),
	})

	r.executeToolCall(context.Background(), "", llm.ToolCall{
		Function: llm.FunctionCall{
			Name:      tool.CodeComment.Name(),
			Arguments: `{"comments":[{"path":"other.go","content":"issue","existing_code":"no such code"}]}`,
		},
	}, nil, "")

	reqs := client.requests()
	if len(reqs) != 1 {
		t.Fatalf("got %d re-location requests, want 1", len(reqs))
	}
	if reqs[0].model != "cheap-relocate" {
		t.Fatalf("re-location request Model = %q, want override %q", reqs[0].model, "cheap-relocate")
	}
}
