// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/config/toolsconfig"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewtask"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

func TestAgent_Getters(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test-model", session.SessionOptions{ReviewMode: "diff"})
	collector := tool.NewCommentCollector()

	a := New(Args{
		LLMClient:        &fakeAgentClient{},
		Model:            "test-model",
		CommentCollector: collector,
		Session:          sess,
		Template: template.Template{
			MaxTokens:           10000,
			MaxToolRequestTimes: 10,
			MainTask: template.LlmConversation{
				Messages: []template.ChatMessage{{Role: "user", Content: "test"}},
			},
		},
	})

	a.diffs = []model.Diff{
		{NewPath: "a.go", Diff: "+code"},
		{NewPath: "b.go", Diff: "+more"},
	}

	if a.Session() != sess {
		t.Error("Session() does not return expected session")
	}
	if a.FilesReviewed() != 2 {
		t.Errorf("FilesReviewed() = %d, want 2", a.FilesReviewed())
	}
	if len(a.Diffs()) != 2 {
		t.Errorf("Diffs() len = %d, want 2", len(a.Diffs()))
	}
	if a.ProjectSummary() != "" {
		t.Errorf("ProjectSummary() = %q, want empty", a.ProjectSummary())
	}
	if a.TotalTokensUsed() != 0 {
		t.Errorf("TotalTokensUsed() = %d, want 0", a.TotalTokensUsed())
	}
	if a.TotalCacheReadTokens() != 0 {
		t.Errorf("TotalCacheReadTokens() = %d, want 0", a.TotalCacheReadTokens())
	}
	if a.TotalCacheWriteTokens() != 0 {
		t.Errorf("TotalCacheWriteTokens() = %d, want 0", a.TotalCacheWriteTokens())
	}
	if len(a.Warnings()) != 0 {
		t.Errorf("Warnings() should be empty initially, got %d", len(a.Warnings()))
	}
	if len(a.ToolCalls()) != 0 {
		t.Errorf("ToolCalls() should be empty initially, got %d", len(a.ToolCalls()))
	}
}

func TestAgentFilesReviewedCountsDispatchableDiffs(t *testing.T) {
	a := New(Args{})
	a.diffs = []model.Diff{
		{NewPath: "kept.go", OldPath: "kept.go", Diff: "+kept"},
		{NewPath: "removed.go", OldPath: "removed.go", Diff: "-removed", IsDeleted: true},
		{NewPath: "also-kept.go", OldPath: "also-kept.go", Diff: "+more"},
	}

	if got := a.FilesReviewed(); got != 2 {
		t.Errorf("FilesReviewed() = %d, want 2", got)
	}
	if got := len(a.Diffs()); got != 3 {
		t.Errorf("Diffs() len = %d, want 3", got)
	}
}

func TestAgent_RecordWarning(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test-model", session.SessionOptions{ReviewMode: "diff"})
	a := New(Args{
		LLMClient: &fakeAgentClient{},
		Model:     "test-model",
		Session:   sess,
		Template:  template.Template{MaxTokens: 10000, MaxToolRequestTimes: 5, MainTask: template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}}},
	})

	a.recordWarning("error", "main.go", "something")
	warnings := a.Warnings()
	if len(warnings) != 1 {
		t.Fatalf("expected 1 warning, got %d", len(warnings))
	}
	if warnings[0].Type != "error" || warnings[0].File != "main.go" {
		t.Errorf("unexpected warning: %+v", warnings[0])
	}
}

func TestNewCommentWorkerPool(t *testing.T) {
	pool := NewCommentWorkerPool(2)
	if pool == nil {
		t.Fatal("NewCommentWorkerPool returned nil")
	}
}

func TestInjectDiffMap(t *testing.T) {
	reg := tool.NewRegistry()
	emptyDM := tool.NewDiffMap(nil)
	frd := tool.NewFileReadDiff(emptyDM)
	reg.Register(frd)

	a := New(Args{
		LLMClient: &fakeAgentClient{},
		Tools:     reg,
		Template:  template.Template{MaxTokens: 10000, MaxToolRequestTimes: 5, MainTask: template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}}},
	})
	a.diffs = []model.Diff{
		{NewPath: "main.go", OldPath: "main.go", Diff: "+new code"},
		{NewPath: "/dev/null", OldPath: "deleted.go", Diff: "-deleted", IsDeleted: true},
		{NewPath: "renamed.go", OldPath: "old_name.go", Diff: "+renamed", IsRenamed: true},
	}

	a.injectDiffMap()

	result, err := frd.Execute(context.Background(), map[string]any{
		"path_array": []any{"main.go"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "+new code") {
		t.Errorf("DiffMap did not contain main.go diff, got: %q", result)
	}

	result2, _ := frd.Execute(context.Background(), map[string]any{
		"path_array": []any{"deleted.go"},
	})
	if !strings.Contains(result2, "-deleted") {
		t.Errorf("DiffMap did not contain deleted.go diff, got: %q", result2)
	}

	result3, _ := frd.Execute(context.Background(), map[string]any{
		"path_array": []any{"renamed.go"},
	})
	if !strings.Contains(result3, "+renamed") {
		t.Errorf("DiffMap did not contain renamed.go diff, got: %q", result3)
	}
}

func TestSelectFilesDropsFilteredPaths(t *testing.T) {
	a := New(Args{
		FileFilter: &rules.FileFilter{
			Exclude: []string{"vendor/**"},
		},
	})
	a.diffs = []model.Diff{
		{NewPath: "main.go"},
		{NewPath: "vendor/dep.go"},
		{NewPath: "image.png", IsBinary: true},
		{NewPath: "handler.go"},
	}

	kept, _ := summarizeSelection(a.selectFiles(a.diffs))

	names := make(map[string]bool)
	for _, d := range kept {
		names[d.NewPath] = true
	}
	if names["vendor/dep.go"] {
		t.Error("vendor file should be filtered")
	}
	if names["image.png"] {
		t.Error("binary file should be filtered")
	}
	if !names["main.go"] || !names["handler.go"] {
		t.Error("valid files should be kept")
	}
}

func TestFindDiff(t *testing.T) {
	a := New(Args{})
	a.diffs = []model.Diff{
		{NewPath: "a.go", OldPath: "a.go", Diff: "+a"},
		{NewPath: "b.go", OldPath: "old_b.go", Diff: "+b"},
	}

	if d := a.findDiff("a.go"); d == nil || d.NewPath != "a.go" {
		t.Error("findDiff should find by NewPath")
	}
	if d := a.findDiff("old_b.go"); d == nil || d.NewPath != "b.go" {
		t.Error("findDiff should find by OldPath")
	}
	if d := a.findDiff("nonexist.go"); d != nil {
		t.Error("findDiff should return nil for missing path")
	}
	a.diffs = append(a.diffs, model.Diff{NewPath: "old_b.go", IsNew: true})
	if d := a.findDiff("old_b.go"); d == nil || !d.IsNew {
		t.Error("rename alias shadowed a current review target")
	}
}

func TestExecuteReviewFilter_NoFilterTask(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})
	client := &fakeAgentClient{}
	a := New(Args{
		LLMClient: client,
		Model:     "test",
		Session:   sess,
		Template: template.Template{
			ReviewFilterTask:    nil,
			MaxTokens:           10000,
			MaxToolRequestTimes: 5,
			MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}},
		},
	})

	a.executeGroupReviewFilter(context.Background(), FileGroup{Label: "a.go", Diffs: []model.Diff{{NewPath: "a.go"}}}, nil)
	if client.calls != 0 {
		t.Errorf("no LLM calls expected when ReviewFilterTask is nil, got %d", client.calls)
	}
}

func TestExecuteReviewFilter_NoComments(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})
	client := &fakeAgentClient{}
	a := New(Args{
		LLMClient: client,
		Model:     "test",
		Session:   sess,
		Template: template.Template{
			ReviewFilterTask: &template.LlmConversation{
				Messages: []template.ChatMessage{{Role: "user", Content: "Filter {{comments}} for {{path}} in {{diff}}"}},
			},
			MaxTokens:           10000,
			MaxToolRequestTimes: 5,
			MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}},
		},
	})

	a.executeGroupReviewFilter(context.Background(), FileGroup{Label: "a.go", Diffs: []model.Diff{{NewPath: "a.go", Diff: "+x"}}}, nil)
	if client.calls != 0 {
		t.Errorf("no LLM calls expected when no comments exist, got %d", client.calls)
	}
}

type filterRequestCaptureClient struct {
	response *llm.ChatResponse
	request  llm.ChatRequest
	calls    int
}

func (c *filterRequestCaptureClient) CompletionsWithCtx(_ context.Context, req llm.ChatRequest) (*llm.ChatResponse, error) {
	c.request = req
	c.calls++
	if c.response != nil {
		return c.response, nil
	}
	content := "I approve all comments."
	return &llm.ChatResponse{
		Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &content}}},
		Model:   "fake",
	}, nil
}

func TestGroupPlanAndFilterPreserveDiffLiterals(test *testing.T) {
	group := FileGroup{Label: "a.go", Diffs: []model.Diff{{
		NewPath: "a.go",
		Diff:    `+const text = "{{requirement_background}}|{{plan_tools}}|{{comments}}"`,
	}}}
	diffs := buildConcatenatedDiffs(group.Diffs)
	comment := model.LlmComment{Path: "a.go", Content: "review note"}
	collector := tool.NewCommentCollector()
	collector.Add(comment)
	client := &filterRequestCaptureClient{}
	reviewer := New(Args{
		LLMClient:        client,
		Session:          session.New(test.TempDir(), "main", "test", session.SessionOptions{ReviewMode: "diff"}),
		CommentCollector: collector,
		Background:       "context",
		Template: template.Template{
			PlanTask: &template.LlmConversation{
				Messages: []template.ChatMessage{{Role: "user", Content: "{{diffs}}\n{{requirement_background}}"}},
			},
			ReviewFilterTask: &template.LlmConversation{
				Messages: []template.ChatMessage{{Role: "user", Content: "{{diff}}\n{{comments}}"}},
			},
		},
	})
	if _, err := reviewer.executeGroupPlanPhase(context.Background(), group, groupPrompt{diffs: diffs}); err != nil {
		test.Fatal(err)
	}
	if got, want := client.request.Messages[0].ExtractText(), diffs+"\ncontext"; got != want {
		test.Errorf("plan message = %q, want %q", got, want)
	}
	approved := "[]"
	client.response = &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &approved}}}}
	reviewer.executeGroupReviewFilter(context.Background(), group, nil)
	want := diffs + "\n" + reviewtask.CommentsJSON([]model.LlmComment{comment})
	if got := client.request.Messages[0].ExtractText(); got != want {
		test.Errorf("filter message = %q, want %q", got, want)
	}
}

func TestExecuteReviewFilter_OmitsToolChoiceAndFailsOpenWithoutToolCall(t *testing.T) {
	sess := session.New(t.TempDir(), "main", "test", session.SessionOptions{ReviewMode: "diff"})
	client := &filterRequestCaptureClient{}
	collector := tool.NewCommentCollector()
	collector.Add(model.LlmComment{Path: "a.go", Content: "keep this"})

	a := New(Args{
		LLMClient:        client,
		Model:            "test",
		Session:          sess,
		CommentCollector: collector,
		Template: template.Template{
			ReviewFilterTask: &template.LlmConversation{
				Messages: []template.ChatMessage{{Role: "user", Content: "Filter: {{comments}}"}},
			},
			MaxTokens:           10000,
			MaxToolRequestTimes: 5,
			MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}},
		},
	})

	a.executeGroupReviewFilter(context.Background(), FileGroup{Label: "a.go", Diffs: []model.Diff{{NewPath: "a.go", Diff: "+x"}}}, nil)

	if client.calls != 1 {
		t.Fatalf("LLM calls = %d, want 1", client.calls)
	}
	if client.request.ToolChoice != "" {
		t.Errorf("ToolChoice = %q, want provider default", client.request.ToolChoice)
	}
	if len(client.request.Tools) != len(filterTools) {
		t.Errorf("tools = %d, want %d", len(client.request.Tools), len(filterTools))
	}
	if got := len(collector.CommentsForPath("a.go")); got != 1 {
		t.Errorf("comments = %d, want 1 after text-only response", got)
	}
}

func TestExecuteReviewFilter_RemovesComments(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})

	client := &fakeAgentClient{
		responses: []*llm.ChatResponse{{
			Choices: []llm.Choice{{
				Message: llm.ResponseMessage{
					ToolCalls: []llm.ToolCall{{
						ID:   "call_1",
						Type: "function",
						Function: llm.FunctionCall{
							Name:      "report_incorrect_comments",
							Arguments: `{"comment_ids":["c-1"]}`,
						},
					}},
				},
			}},
			Usage: &llm.UsageInfo{PromptTokens: 10, CompletionTokens: 5},
		}},
	}

	collector := tool.NewCommentCollector()
	collector.Add(model.LlmComment{Path: "a.go", Content: "keep this"})
	collector.Add(model.LlmComment{Path: "a.go", Content: "remove this"})
	collector.Add(model.LlmComment{Path: "a.go", Content: "also keep"})

	a := New(Args{
		LLMClient:        client,
		Model:            "test",
		Session:          sess,
		CommentCollector: collector,
		Template: template.Template{
			ReviewFilterTask: &template.LlmConversation{
				Messages: []template.ChatMessage{{Role: "user", Content: "Filter: {{comments}} path={{path}} diff={{diff}}"}},
			},
			MaxTokens:           10000,
			MaxToolRequestTimes: 5,
			MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}},
		},
	})

	a.executeGroupReviewFilter(context.Background(), FileGroup{Label: "a.go", Diffs: []model.Diff{{NewPath: "a.go", Diff: "+code"}}}, nil)

	comments := collector.CommentsForPath("a.go")
	if len(comments) != 2 {
		t.Fatalf("expected 2 comments after filter, got %d", len(comments))
	}
	for _, c := range comments {
		if c.Content == "remove this" {
			t.Error("filtered comment should have been removed")
		}
	}
}

func TestExecuteReviewFilter_LLMError(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})

	client := &fakeAgentClient{
		responses: nil,
	}

	collector := tool.NewCommentCollector()
	collector.Add(model.LlmComment{Path: "a.go", Content: "comment"})

	a := New(Args{
		LLMClient:        client,
		Model:            "test",
		Session:          sess,
		CommentCollector: collector,
		Template: template.Template{
			ReviewFilterTask: &template.LlmConversation{
				Messages: []template.ChatMessage{{Role: "user", Content: "{{comments}} {{path}} {{diff}}"}},
			},
			MaxTokens:           10000,
			MaxToolRequestTimes: 5,
			MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}},
		},
	})

	a.executeGroupReviewFilter(context.Background(), FileGroup{Label: "a.go", Diffs: []model.Diff{{NewPath: "a.go", Diff: "+x"}}}, nil)

	comments := collector.CommentsForPath("a.go")
	if len(comments) != 1 {
		t.Errorf("comments should be unchanged on LLM error, got %d", len(comments))
	}
}

func TestExecuteReviewFilter_SkipFilter(t *testing.T) {
	t.Run("AC-1: SkipFilter disables the filter", func(t *testing.T) {
		tmpDir := t.TempDir()
		sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})
		client := &fakeAgentClient{}
		collector := tool.NewCommentCollector()
		collector.Add(model.LlmComment{Path: "a.go", Content: "comment"})

		a := New(Args{
			LLMClient:        client,
			Model:            "test",
			Session:          sess,
			SkipFilter:       true,
			CommentCollector: collector,
			Template: template.Template{
				ReviewFilterTask: &template.LlmConversation{
					Messages: []template.ChatMessage{{Role: "user", Content: "Filter: {{comments}}"}},
				},
				MaxTokens:           10000,
				MaxToolRequestTimes: 5,
				MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}},
			},
		})

		a.executeGroupReviewFilter(context.Background(), FileGroup{Label: "a.go", Diffs: []model.Diff{{NewPath: "a.go", Diff: "+code"}}}, nil)

		if client.calls != 0 {
			t.Errorf("no LLM calls expected when SkipFilter is true, got %d", client.calls)
		}
		comments := collector.CommentsForPath("a.go")
		if len(comments) != 1 {
			t.Errorf("comments should be unchanged when filter is skipped, got %d", len(comments))
		}
	})

	t.Run("AC-2: All comments preserved when skipped", func(t *testing.T) {
		tmpDir := t.TempDir()
		sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})
		client := &fakeAgentClient{}
		collector := tool.NewCommentCollector()
		collector.Add(model.LlmComment{Path: "a.go", Content: "comment 1"})
		collector.Add(model.LlmComment{Path: "a.go", Content: "comment 2"})
		collector.Add(model.LlmComment{Path: "a.go", Content: "comment 3"})

		a := New(Args{
			LLMClient:        client,
			Model:            "test",
			Session:          sess,
			SkipFilter:       true,
			CommentCollector: collector,
			Template: template.Template{
				ReviewFilterTask: &template.LlmConversation{
					Messages: []template.ChatMessage{{Role: "user", Content: "Filter: {{comments}}"}},
				},
				MaxTokens:           10000,
				MaxToolRequestTimes: 5,
				MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}},
			},
		})

		a.executeGroupReviewFilter(context.Background(), FileGroup{Label: "a.go", Diffs: []model.Diff{{NewPath: "a.go", Diff: "+code"}}}, nil)

		comments := collector.CommentsForPath("a.go")
		if len(comments) != 3 {
			t.Fatalf("expected 3 comments when filter is skipped, got %d", len(comments))
		}
	})

	t.Run("AC-3: Default (no SkipFilter) still runs filter", func(t *testing.T) {
		tmpDir := t.TempDir()
		sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})

		client := &fakeAgentClient{
			responses: []*llm.ChatResponse{{
				Choices: []llm.Choice{{
					Message: llm.ResponseMessage{
						ToolCalls: []llm.ToolCall{{
							ID:   "call_1",
							Type: "function",
							Function: llm.FunctionCall{
								Name:      "report_incorrect_comments",
								Arguments: `{"comment_ids":["c-1"]}`,
							},
						}},
					},
				}},
				Usage: &llm.UsageInfo{PromptTokens: 10, CompletionTokens: 5},
			}},
		}

		collector := tool.NewCommentCollector()
		collector.Add(model.LlmComment{Path: "a.go", Content: "keep this"})
		collector.Add(model.LlmComment{Path: "a.go", Content: "remove this"})

		a := New(Args{
			LLMClient:        client,
			Model:            "test",
			Session:          sess,
			CommentCollector: collector,
			Template: template.Template{
				ReviewFilterTask: &template.LlmConversation{
					Messages: []template.ChatMessage{{Role: "user", Content: "Filter: {{comments}} path={{path}} diff={{diff}}"}},
				},
				MaxTokens:           10000,
				MaxToolRequestTimes: 5,
				MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}},
			},
		})

		a.executeGroupReviewFilter(context.Background(), FileGroup{Label: "a.go", Diffs: []model.Diff{{NewPath: "a.go", Diff: "+code"}}}, nil)

		if client.calls == 0 {
			t.Error("LLM client should have been called when SkipFilter is false (default)")
		}
		comments := collector.CommentsForPath("a.go")
		if len(comments) != 1 {
			t.Errorf("expected 1 comment after filter, got %d", len(comments))
		}
	})

	t.Run("AC-4: SkipFilter is reached when ReviewFilterTask is non-nil", func(t *testing.T) {
		// After the nil-template guard, SkipFilter is the next early-return.
		// With a non-nil ReviewFilterTask + zero comments, the function would
		// normally fall through to the LLM call; SkipFilter must short-circuit it.
		tmpDir := t.TempDir()
		sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})
		client := &fakeAgentClient{}
		collector := tool.NewCommentCollector()
		collector.Add(model.LlmComment{Path: "a.go", Content: "comment"})

		a := New(Args{
			LLMClient:        client,
			Model:            "test",
			Session:          sess,
			SkipFilter:       true,
			CommentCollector: collector,
			Template: template.Template{
				ReviewFilterTask: &template.LlmConversation{
					Messages: []template.ChatMessage{{Role: "user", Content: "Filter: {{comments}}"}},
				},
				MaxTokens:           10000,
				MaxToolRequestTimes: 5,
				MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}},
			},
		})

		a.executeGroupReviewFilter(context.Background(), FileGroup{Label: "a.go", Diffs: []model.Diff{{NewPath: "a.go", Diff: "+x"}}}, nil)

		if client.calls != 0 {
			t.Errorf("no LLM calls expected when SkipFilter is true, got %d", client.calls)
		}
		if len(collector.CommentsForPath("a.go")) != 1 {
			t.Errorf("comments should be unchanged when filter is skipped")
		}
	})

	t.Run("AC-5: Skip takes priority over no comments", func(t *testing.T) {
		tmpDir := t.TempDir()
		sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})
		client := &fakeAgentClient{}

		a := New(Args{
			LLMClient:  client,
			Model:      "test",
			Session:    sess,
			SkipFilter: true,
			Template: template.Template{
				ReviewFilterTask: &template.LlmConversation{
					Messages: []template.ChatMessage{{Role: "user", Content: "Filter: {{comments}}"}},
				},
				MaxTokens:           10000,
				MaxToolRequestTimes: 5,
				MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}},
			},
		})

		a.executeGroupReviewFilter(context.Background(), FileGroup{Label: "a.go", Diffs: []model.Diff{{NewPath: "a.go", Diff: "+x"}}}, nil)

		if client.calls != 0 {
			t.Errorf("no LLM calls expected when SkipFilter is true, got %d", client.calls)
		}
	})
}

func TestExecuteGroupPlanPhase(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})

	planText := "review plan output"
	client := &fakeAgentClient{
		responses: []*llm.ChatResponse{{
			Choices: []llm.Choice{{
				Message: llm.ResponseMessage{Content: &planText},
			}},
			Usage: &llm.UsageInfo{PromptTokens: 20, CompletionTokens: 10},
		}},
	}

	a := New(Args{
		LLMClient:  client,
		Model:      "test",
		Session:    sess,
		Background: "test background",
		Template: template.Template{
			PlanTask: &template.LlmConversation{
				Messages: []template.ChatMessage{
					{Role: "system", Content: "You are a planner. Date: {{current_system_date_time}}"},
					// {{diffs}} (plural), not {{diff}}: the group plan phase renders every
					// member's diff into one block and no longer substitutes the
					// single-file {{current_file_path}}/{{diff}} pair.
					{Role: "user", Content: "Plan review. Rule: {{system_rule}}. Changes: {{change_files}}. Diffs: {{diffs}}. Background: {{requirement_background}}. Tools: {{plan_tools}}"},
				},
			},
			MaxTokens:           10000,
			MaxToolRequestTimes: 5,
			MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}},
		},
	})
	a.currentDate = "2025-06-26 10:00"

	g := FileGroup{
		Label: "core",
		Diffs: []model.Diff{
			{NewPath: "main.go", Diff: "+new code"},
			{NewPath: "helper.go", Diff: "+helper code"},
		},
	}
	result, err := a.executeGroupPlanPhase(context.Background(), g,
		groupPrompt{diffs: buildConcatenatedDiffs(g.Diffs), others: "other.go", rule: "check for bugs"})
	if err != nil {
		t.Fatalf("executeGroupPlanPhase: %v", err)
	}
	if result != "review plan output" {
		t.Errorf("result = %q", result)
	}
	if a.TotalInputTokens() != 20 {
		t.Errorf("TotalInputTokens = %d, want 20", a.TotalInputTokens())
	}
	// The plan record is filed under the group key, not any single member, so the
	// retry report and the resume checkpoint join on the same string.
	if recs := sess.GetOrCreateFileSession("helper.go,main.go").TaskRecords[session.PlanTask]; len(recs) != 1 {
		t.Errorf("group file session holds %d plan records, want 1", len(recs))
	}
}

type planReferenceProvider struct{ calls int }

func (p *planReferenceProvider) Tool() tool.Tool { return tool.FileRead }
func (p *planReferenceProvider) Execute(context.Context, map[string]any) (string, error) {
	p.calls++
	return "unexpected read", nil
}

func TestPlanToolReferencesRemainReferenceOnly(test *testing.T) {
	tpl, err := template.LoadDefault()
	if err != nil {
		test.Fatal(err)
	}
	entries, err := toolsconfig.LoadDefault()
	if err != nil {
		test.Fatal(err)
	}
	references, err := toolsconfig.Resolve(entries, tpl.PlanTask.ToolReferences)
	if err != nil {
		test.Fatal(err)
	}
	response := agentTaskDoneResponse()
	response.Choices[0].Message.ToolCalls[0].Function.Name = "file_read"
	client := &filterRequestCaptureClient{response: response}
	provider := &planReferenceProvider{}
	registry := tool.NewRegistry()
	registry.Register(provider)
	tpl.MaxToolRequestTimes = 1
	reviewer := New(Args{
		Template:     *tpl,
		Tools:        registry,
		PlanToolDefs: references,
		LLMClient:    client,
		Model:        "test-model",
		Session:      session.New(test.TempDir(), "main", "test-model", session.SessionOptions{}),
	})
	group := FileGroup{Label: "sample", Diffs: []model.Diff{{NewPath: "sample.go", Diff: "+package sample"}}}
	if _, err := reviewer.executeGroupPlanPhase(context.Background(), group, groupPrompt{diffs: "+package sample"}); err != nil {
		test.Fatal(err)
	}
	if client.calls != 1 || len(client.request.Tools) != 0 {
		test.Fatalf("plan must remain a single request without callable tools: %+v", client.request)
	}
	content := client.request.Messages[0].ExtractText()
	if !strings.Contains(content, formatToolDefs(references)) || strings.Contains(content, "{{plan_tools}}") {
		test.Fatal("plan tool references were not rendered into the system prompt")
	}
	for _, name := range []string{"code_search", "file_read", "file_read_diff", "file_find"} {
		if !strings.Contains(content, "- **"+name+"**:") {
			test.Errorf("missing plan reference %s", name)
		}
	}
	for _, name := range []string{"task_done", "code_comment"} {
		if strings.Contains(content, "- **"+name+"**:") {
			test.Errorf("unexpected plan reference %s", name)
		}
	}

	if provider.calls != 0 {
		test.Fatal("plan executed a reference-only tool")
	}
	completed, _, err := reviewer.runner.RunMainTask(context.Background(), []llm.Message{llm.NewTextMessage("user", "review")}, "sample.go")
	if err != nil || completed || provider.calls != 0 {
		test.Fatalf("tool references granted main execution: completed=%v, calls=%d, err=%v", completed, provider.calls, err)
	}
}

func TestExecuteGroupPlanPhase_LLMError(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})

	client := &fakeAgentClient{responses: nil}

	a := New(Args{
		LLMClient: client,
		Model:     "test",
		Session:   sess,
		Template: template.Template{
			PlanTask: &template.LlmConversation{
				Messages: []template.ChatMessage{{Role: "user", Content: "{{diffs}}"}},
			},
			MaxTokens:           10000,
			MaxToolRequestTimes: 5,
			MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}},
		},
	})

	g := FileGroup{Label: "single", Diffs: []model.Diff{{NewPath: "a.go", Diff: "+x"}}}
	_, err := a.executeGroupPlanPhase(context.Background(), g, groupPrompt{diffs: buildConcatenatedDiffs(g.Diffs)})
	if err != nil {
		t.Logf("expected no-error from empty response, got: %v", err)
	}
}

func TestExecuteSubtask_EmptyMainTask(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})

	a := New(Args{
		LLMClient: &fakeAgentClient{},
		Model:     "test",
		Session:   sess,
		Template: template.Template{
			MaxTokens:           10000,
			MaxToolRequestTimes: 5,
			MainTask:            template.LlmConversation{Messages: nil},
		},
	})
	a.currentDate = "2025-06-26 10:00"

	completed, stop, err := a.executeGroupSubtask(context.Background(), FileGroup{Label: "a.go", Diffs: []model.Diff{{NewPath: "a.go", Diff: "+x", Insertions: 1}}})
	if err == nil {
		t.Fatal("expected error for empty main_task messages")
	}
	if completed {
		t.Fatal("empty main_task should not complete review")
	}
	if stop != nil {
		t.Fatalf("stop = %+v, want nil on error", stop)
	}
	if !errors.Is(err, errMainTaskEmpty) {
		t.Errorf("expected errMainTaskEmpty sentinel via errors.Is, got: %v", err)
	}
}

func TestExecuteSubtask_TokenThresholdExceeded(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})

	a := New(Args{
		LLMClient: &fakeAgentClient{},
		Model:     "test",
		Session:   sess,
		Template: template.Template{
			MaxTokens:           10,
			MaxToolRequestTimes: 5,
			MainTask: template.LlmConversation{
				Messages: []template.ChatMessage{
					{Role: "user", Content: "Review: {{diffs}}"},
				},
			},
		},
	})
	a.currentDate = "2025-06-26 10:00"
	a.diffs = []model.Diff{{NewPath: "a.go", Diff: strings.Repeat("code ", 200), Insertions: 100}}

	completed, stop, err := a.executeGroupSubtask(context.Background(), FileGroup{Label: a.diffs[0].NewPath, Diffs: []model.Diff{a.diffs[0]}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if completed {
		t.Fatal("token-threshold skip should not complete review")
	}
	if stop == nil {
		t.Fatal("expected structured stop for token-threshold skip")
	}
	if stop.class != session.FailureBudget {
		t.Errorf("stop.class = %q, want %q", stop.class, session.FailureBudget)
	}
	if stop.checkpoint == "" {
		t.Error("expected checkpoint text for token-threshold skip")
	}

	warnings := a.Warnings()
	found := false
	for _, w := range warnings {
		if w.Type == "token_threshold_exceeded" {
			found = true
		}
	}
	if !found {
		t.Error("expected token_threshold_exceeded warning")
	}
}

func TestExecuteSubtask_WithPlanPhase(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})

	planText := "my plan"
	doneContent := ""
	client := &fakeAgentClient{
		responses: []*llm.ChatResponse{
			{
				Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &planText}}},
				Usage:   &llm.UsageInfo{PromptTokens: 5, CompletionTokens: 3},
			},
			{
				Choices: []llm.Choice{{
					Message: llm.ResponseMessage{
						Content: &doneContent,
						ToolCalls: []llm.ToolCall{{
							ID: "c1", Type: "function",
							Function: llm.FunctionCall{Name: "task_done", Arguments: "{}"},
						}},
					},
				}},
				Usage: &llm.UsageInfo{PromptTokens: 10, CompletionTokens: 5},
			},
		},
	}

	reg := tool.NewRegistry()
	a := New(Args{
		LLMClient: client,
		Model:     "test",
		Session:   sess,
		Tools:     reg,
		Template: template.Template{
			MaxTokens:             100000,
			MaxToolRequestTimes:   10,
			PlanModeLineThreshold: 0,
			PlanTask: &template.LlmConversation{
				Messages: []template.ChatMessage{
					{Role: "user", Content: "Plan for: {{diffs}}"},
				},
			},
			MainTask: template.LlmConversation{
				Messages: []template.ChatMessage{
					{Role: "user", Content: "Review with plan {{plan_guidance}}: {{diffs}}"},
				},
			},
		},
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "task_done", Description: "done"}},
		},
	})
	a.currentDate = "2025-06-26 10:00"
	a.diffs = []model.Diff{{NewPath: "main.go", OldPath: "main.go", Diff: "+new code", Insertions: 5}}

	completed, stop, err := a.executeGroupSubtask(context.Background(), FileGroup{Label: a.diffs[0].NewPath, Diffs: []model.Diff{a.diffs[0]}})
	if err != nil {
		t.Fatalf("executeGroupSubtask: %v", err)
	}
	if !completed {
		t.Fatal("expected completed review")
	}
	if stop != nil {
		t.Fatalf("stop = %+v, want nil on completed review", stop)
	}
}

func TestExecuteSubtask_ContextCancelled(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})

	a := New(Args{
		LLMClient: &fakeAgentClient{},
		Model:     "test",
		Session:   sess,
		Template: template.Template{
			MaxTokens:           10000,
			MaxToolRequestTimes: 5,
			MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "{{diffs}}"}}},
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	completed, stop, err := a.executeGroupSubtask(ctx, FileGroup{Label: "a.go", Diffs: []model.Diff{{NewPath: "a.go", Diff: "+x", Insertions: 1}}})
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
	if completed {
		t.Fatal("cancelled context should not complete review")
	}
	if stop != nil {
		t.Fatalf("stop = %+v, want nil on error", stop)
	}
}

func TestExecuteReviewFilter_WithTimeout(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})

	client := &fakeAgentClient{
		responses: []*llm.ChatResponse{{
			Choices: []llm.Choice{{
				Message: llm.ResponseMessage{
					ToolCalls: []llm.ToolCall{{
						ID:   "call_1",
						Type: "function",
						Function: llm.FunctionCall{
							Name:      "approve_all_comments",
							Arguments: `{}`,
						},
					}},
				},
			}},
			Usage: &llm.UsageInfo{PromptTokens: 5, CompletionTokens: 2},
		}},
	}

	collector := tool.NewCommentCollector()
	collector.Add(model.LlmComment{Path: "a.go", Content: "comment"})

	a := New(Args{
		LLMClient:        client,
		Model:            "test",
		Session:          sess,
		CommentCollector: collector,
		Template: template.Template{
			ReviewFilterTask: &template.LlmConversation{
				Messages: []template.ChatMessage{{Role: "user", Content: "{{comments}} {{path}} {{diff}}"}},
			},
			MaxTokens:           10000,
			MaxToolRequestTimes: 5,
			MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "t"}}},
		},
	})

	a.executeGroupReviewFilter(context.Background(), FileGroup{Label: "a.go", Diffs: []model.Diff{{NewPath: "a.go", Diff: "+x"}}}, nil)

	comments := collector.CommentsForPath("a.go")
	if len(comments) != 1 {
		t.Errorf("expected 1 comment unchanged, got %d", len(comments))
	}
}

func TestDispatchSubtasks_AllFilteredBySize(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})

	a := New(Args{
		LLMClient: &fakeAgentClient{},
		Model:     "test",
		Session:   sess,
		Template: template.Template{
			MaxTokens:           10,
			MaxToolRequestTimes: 5,
			MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "{{diffs}}"}}},
		},
	})
	a.diffs = []model.Diff{
		{NewPath: "big.go", Diff: strings.Repeat("word ", 500), Insertions: 100},
	}

	// All diffs oversized ⇒ nothing selected ⇒ skipped run, not a hard error.
	comments, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Errorf("all-filtered-by-size should be a skipped run (nil error), got: %v", err)
	}
	if len(comments) != 0 {
		t.Errorf("expected no comments for a skipped run, got %d", len(comments))
	}
}

func TestDispatchSubtasks_AllFailed(t *testing.T) {
	tmpDir := t.TempDir()
	sess := session.New(tmpDir, "main", "test", session.SessionOptions{ReviewMode: "diff"})

	a := New(Args{
		LLMClient: &fakeAgentClient{},
		Model:     "test",
		Session:   sess,
		Template: template.Template{
			MaxTokens:           100000,
			MaxToolRequestTimes: 5,
			MainTask:            template.LlmConversation{Messages: nil},
		},
	})
	a.diffs = []model.Diff{
		{NewPath: "a.go", Diff: "+x", Insertions: 1},
	}
	a.currentDate = "2025-06-26"

	_, err := a.dispatchSubtasks(context.Background())
	if err == nil || !strings.Contains(err.Error(), "failed") {
		t.Errorf("expected failure error, got: %v", err)
	}
}

// classifyItemError maps a per-file review error to a coverage FailureClass and a
// static, leak-free reason. The mapping must recognize the sentinels through
// wrapping (errors.Is), and the reason must never echo the raw error text.
func TestClassifyItemError(t *testing.T) {
	const secret = "token=sk-LEAKED-SECRET absolute /home/alice/x"
	for _, tc := range []struct {
		name      string
		err       error
		wantClass session.FailureClass
	}{
		{"deadline", context.DeadlineExceeded, session.FailureTimeout},
		{"deadline_wrapped", fmt.Errorf("review %s: %w", secret, context.DeadlineExceeded), session.FailureTimeout},
		{"request_timeout", fmt.Errorf("%w: %w", llm.ErrRequestTimeout, context.DeadlineExceeded), session.FailureTimeout},
		{"cancelled", context.Canceled, session.FailureCancelled},
		{"cancelled_wrapped", fmt.Errorf("aborted %s: %w", secret, context.Canceled), session.FailureCancelled},
		{"main_task_empty", errMainTaskEmpty, session.FailureConfiguration},
		{"main_task_empty_wrapped", fmt.Errorf("subtask %s: %w", secret, errMainTaskEmpty), session.FailureConfiguration},
		{"default_provider", errors.New(secret), session.FailureProvider},
	} {
		t.Run(tc.name, func(t *testing.T) {
			class, reason := classifyItemError(tc.err)
			if class != tc.wantClass {
				t.Errorf("class = %q, want %q", class, tc.wantClass)
			}
			if reason == "" {
				t.Error("reason is empty; a static safe reason is required")
			}
			if errors.Is(tc.err, llm.ErrRequestTimeout) && !strings.Contains(reason, "OCR_LLM_TIMEOUT") {
				t.Errorf("request timeout reason = %q", reason)
			}
			if errors.Is(tc.err, context.DeadlineExceeded) && !errors.Is(tc.err, llm.ErrRequestTimeout) && !strings.Contains(reason, "--timeout") {
				t.Errorf("task deadline reason = %q", reason)
			}
			if strings.Contains(reason, "sk-LEAKED-SECRET") || strings.Contains(reason, "/home/alice") {
				t.Errorf("reason leaked raw error text: %q", reason)
			}
		})
	}
}

// classifyMainLoopStop keeps the unknown class for the empty-round and
// compression exits, but each reason must name its trigger: in --format json
// runs the manifest reason is the only stop diagnostic that leaves the runner,
// so the three non-budget stops must not collapse into one string.
func TestClassifyMainLoopStop(t *testing.T) {
	reasons := make(map[string]llmloop.MainLoopStop)
	for _, tc := range []struct {
		name       string
		stop       llmloop.MainLoopStop
		wantClass  session.FailureClass
		wantReason string
	}{
		{"max_rounds", llmloop.StopMaxRounds, session.FailureBudget, "reached the maximum tool-request rounds without finishing"},
		{"empty_rounds", llmloop.StopEmptyRounds, session.FailureUnknown, "stopped after repeated rounds without a usable tool result"},
		{"compression", llmloop.StopCompression, session.FailureUnknown, "stopped because context compression exceeded its threshold"},
		{"none", llmloop.StopNone, session.FailureUnknown, "main task stopped before completing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			class, reason := classifyMainLoopStop(tc.stop)
			if class != tc.wantClass {
				t.Errorf("class = %q, want %q", class, tc.wantClass)
			}
			if reason != tc.wantReason {
				t.Errorf("reason = %q, want %q", reason, tc.wantReason)
			}
			if prev, dup := reasons[reason]; dup {
				t.Errorf("reason %q is shared by %v and %v; stops must stay distinguishable", reason, prev, tc.stop)
			}
			reasons[reason] = tc.stop
		})
	}
}
