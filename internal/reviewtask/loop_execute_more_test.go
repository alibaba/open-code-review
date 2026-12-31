// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewtask

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

// scriptedLLMClient returns a fixed sequence of responses, one per call,
// letting tests drive the full main loop turn by turn. requests records the
// Messages of every call it received, in order, so a test can inspect what
// history the previous round's response actually produced.
type scriptedLLMClient struct {
	responses []*llm.ChatResponse
	calls     int
	requests  [][]llm.Message
}

func (s *scriptedLLMClient) CompletionsWithCtx(_ context.Context, req llm.ChatRequest) (*llm.ChatResponse, error) {
	s.requests = append(s.requests, req.Messages)
	if s.calls >= len(s.responses) {
		return s.responses[len(s.responses)-1], nil
	}
	resp := s.responses[s.calls]
	s.calls++
	return resp, nil
}

// newThinkingTestRunner builds a Runner wired for a full RunMainTask pass:
// a scripted LLM client, the code_comment tool, and a comment collector.
func newThinkingTestRunner(t *testing.T, client llm.LLMClient) (*Runner, *tool.CommentCollector) {
	t.Helper()
	collector := tool.NewCommentCollector()
	reg := tool.NewRegistry()
	reg.Register(&tool.CodeCommentProvider{Collector: collector})
	reg.Freeze()
	r := NewRunner(Deps{
		LLMClient:        client,
		Model:            "test-model",
		Template:         template.Template{MaxToolRequestTimes: 5, MaxTokens: 1000000},
		Tools:            reg,
		CommentCollector: collector,
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: tool.CodeComment.Name()}},
			{Type: "function", Function: llm.FunctionDef{Name: tool.TaskDone.Name()}},
		},
		Session: session.New(t.TempDir(), "main", "test-model", session.SessionOptions{ReviewMode: "diff"}),
	})
	return r, collector
}

func codeCommentResponse(reasoning, content string) *llm.ChatResponse {
	return &llm.ChatResponse{
		Choices: []llm.Choice{{Message: llm.ResponseMessage{
			Content:          &content,
			ReasoningContent: reasoning,
			ToolCalls: []llm.ToolCall{{
				ID:   "call_comment",
				Type: "function",
				Function: llm.FunctionCall{
					Name:      tool.CodeComment.Name(),
					Arguments: `{"comments":[{"content":"issue","existing_code":"x"}]}`,
				},
			}},
		}}},
	}
}

func TestRunMainTask_FlatCommentsInOneTurn(t *testing.T) {
	for _, mode := range []string{"sync", "async"} {
		t.Run(mode, func(t *testing.T) {
			var calls []llm.ToolCall
			for _, path := range []string{"a.go", "b.go"} {
				for _, code := range []string{"first()", "second()"} {
					id := fmt.Sprintf("issue-%d", len(calls)+1)
					args := fmt.Sprintf(`{"path":%q,"content":%q,"existing_code":%q,"category":"bug","severity":"medium"}`, path, id, code)
					calls = append(calls, llm.ToolCall{ID: id, Type: "function", Function: llm.FunctionCall{
						Name: tool.CodeComment.Name(), Arguments: args,
					}})
				}
			}
			turn := codeCommentResponse("", "")
			turn.Choices[0].Message.ToolCalls = calls
			client := &scriptedLLMClient{responses: []*llm.ChatResponse{turn, taskDoneResponse()}}
			r, _ := newThinkingTestRunner(t, client)
			if mode == "async" {
				r.deps.CommentWorkerPool = NewCommentWorkerPool(2)
			}
			r.deps.DiffLookup = func(path string) *model.Diff {
				return &model.Diff{NewPath: path, NewFileContent: "first()\nsecond()\n"}
			}

			const group = "a.go,b.go"
			ctx := WithReviewTargets(t.Context(), []model.Diff{{NewPath: "a.go"}, {NewPath: "b.go"}})
			ok, _, err := r.RunMainTask(ctx, []llm.Message{msg("user", "review")}, group)
			comments := r.CollectPendingComments()
			if !ok || err != nil || len(client.requests) != 2 || len(r.ToolFailures()) != 0 {
				t.Fatalf("completed = %v, err = %v, requests = %d, failures = %+v", ok, err, len(client.requests), r.ToolFailures())
			}
			for _, message := range client.requests[1] {
				if message.Role == "tool" && message.Content != tool.CommentSucceed {
					t.Errorf("call %s returned %q", message.ToolCallID, message.Content)
				}
			}
			var got []string
			for _, cm := range comments {
				got = append(got, fmt.Sprintf("%s:%d:%s", cm.Path, cm.StartLine, cm.Content))
			}
			slices.Sort(got)
			want := []string{"a.go:1:issue-1", "a.go:2:issue-2", "b.go:1:issue-3", "b.go:2:issue-4"}
			if !slices.Equal(got, want) {
				t.Errorf("collected %v, want %v", got, want)
			}
			warnings := r.Warnings()
			if len(warnings) != len(calls) {
				t.Fatalf("warnings = %+v, want one per call", warnings)
			}
			for _, w := range warnings {
				if w.Type != "comment_args_repaired" || w.File != group || !strings.Contains(w.Message, "single comment") {
					t.Errorf("unexpected warning: %+v", w)
				}
			}
		})
	}
}

func TestExecuteToolCall_FlatCommentRequiresOneWholeObject(t *testing.T) {
	const flat = `{"path":"a.go","content":"issue","existing_code":"foo()","category":"bug","severity":"low"}`
	r, collector := newThinkingTestRunner(t, nil)
	rec := &session.TaskRecord{}
	call := func(raw string) string {
		return r.executeToolCall(t.Context(), "a.go", llm.ToolCall{Function: llm.FunctionCall{
			Name: tool.CodeComment.Name(), Arguments: raw,
		}}, rec, "").Data
	}
	first := call(flat + flat)
	if !strings.HasPrefix(first, "Error:") || len(r.Warnings()) != 0 || len(collector.Comments()) != 0 {
		t.Fatalf("concatenated objects: %q, warnings = %+v, comments = %+v", first, r.Warnings(), collector.Comments())
	}
	if got := call(flat); got != tool.CommentSucceed || len(rec.ToolResults) != 2 || rec.ToolResults[1].Arguments != flat {
		t.Fatalf("single object: %q, results = %+v", got, rec.ToolResults)
	}
	if got := call(flat + flat); got != first || len(r.Warnings()) != 1 || len(collector.Comments()) != 1 {
		t.Fatalf("expected a fresh failure after recovery, got %q, warnings = %+v, comments = %+v", got, r.Warnings(), collector.Comments())
	}
}

func TestExecuteToolCall_FlatCommentRejectsAmbiguousJSON(t *testing.T) {
	const fields = `"path":"a.go","content":"issue","existing_code":"foo()","category":"bug","severity":"low"`
	for name, raw := range map[string]string{
		"two findings":       `{"path":"b.go","content":"other","existing_code":"bar()",` + fields + `}`,
		"duplicate content":  `{"content":"other",` + fields + `}`,
		"overwritten number": `{"content":42,` + fields + `}`,
		"escaped key":        `{"\u0063ontent":"other",` + fields + `}`,
		"optional key":       `{` + fields + `,"suggestion_code":"x","suggestion_code":"y"}`,
		"leading prose":      `comment: {` + fields + `}`,
		"trailing prose":     `{` + fields + `} done`,
	} {
		t.Run(name, func(t *testing.T) {
			r, collector := newThinkingTestRunner(t, nil)
			call := llm.ToolCall{Function: llm.FunctionCall{Name: tool.CodeComment.Name(), Arguments: raw}}
			cp := r.executeToolCall(t.Context(), "a.go,b.go", call, nil, "")
			if !strings.HasPrefix(cp.Data, "Error:") || len(r.ToolFailures()) != 1 {
				t.Errorf("result = %q, failures = %+v", cp.Data, r.ToolFailures())
			}
			if len(collector.Comments()) != 0 || len(r.Warnings()) != 0 {
				t.Errorf("unexpected recovery: comments = %+v, warnings = %+v", collector.Comments(), r.Warnings())
			}
		})
	}
}

// TestRunMainTask_BackfillsThinkingFromReasoningContent verifies the full
// wiring: the model's native reasoning_content on a tool-calling turn is
// backfilled into the comment's thinking, while the turn's assistant
// content is ignored.
func TestRunMainTask_BackfillsThinkingFromReasoningContent(t *testing.T) {
	client := &scriptedLLMClient{responses: []*llm.ChatResponse{
		codeCommentResponse("native reasoning", "I'll now leave a comment on this file"),
		taskDoneResponse(),
	}}
	r, collector := newThinkingTestRunner(t, client)

	ok, _, err := r.RunMainTask(context.Background(), []llm.Message{msg("user", "review")}, "file.go")
	if err != nil || !ok {
		t.Fatalf("RunMainTask = (%v, err %v), want completed", ok, err)
	}

	comments := collector.Comments()
	if len(comments) != 1 {
		t.Fatalf("collected %d comments, want 1", len(comments))
	}
	if comments[0].Thinking != "native reasoning" {
		t.Errorf("comment Thinking = %q, want native reasoning_content", comments[0].Thinking)
	}
}

// TestRunMainTask_NoFallbackToContent is a regression test: when a turn has
// assistant content but no reasoning_content, the comment thinking must stay
// empty. It fails if the removed `thinking = content` fallback returns.
func TestRunMainTask_NoFallbackToContent(t *testing.T) {
	client := &scriptedLLMClient{responses: []*llm.ChatResponse{
		codeCommentResponse("", "I'll now leave a comment on this file"),
		taskDoneResponse(),
	}}
	r, collector := newThinkingTestRunner(t, client)

	ok, _, err := r.RunMainTask(context.Background(), []llm.Message{msg("user", "review")}, "file.go")
	if err != nil || !ok {
		t.Fatalf("RunMainTask = (%v, err %v), want completed", ok, err)
	}

	comments := collector.Comments()
	if len(comments) != 1 {
		t.Fatalf("collected %d comments, want 1", len(comments))
	}
	if comments[0].Thinking != "" {
		t.Errorf("comment Thinking = %q, want empty (no content fallback)", comments[0].Thinking)
	}
}

// Content() falls back to reasoning on textless tool turns. Using it for
// history would replay the reasoning both as visible text and native metadata.
func TestRunMainTask_DoesNotDuplicateReasoningIntoVisibleContent(t *testing.T) {
	emptyContent := ""
	reasoning := "private reasoning that must not be duplicated"
	reasoningResp := &llm.ChatResponse{
		Choices: []llm.Choice{{Message: llm.ResponseMessage{
			Content:          &emptyContent,
			ReasoningContent: reasoning,
			Native:           llm.NativeTurn{Family: "openai-chat-completions", Payload: llm.ReasoningPayload(reasoning)},
			ToolCalls: []llm.ToolCall{{
				ID:   "call_comment",
				Type: "function",
				Function: llm.FunctionCall{
					Name:      tool.CodeComment.Name(),
					Arguments: `{"comments":[{"content":"issue","existing_code":"x"}]}`,
				},
			}},
		}}},
	}
	client := &scriptedLLMClient{responses: []*llm.ChatResponse{reasoningResp, taskDoneResponse()}}
	r, _ := newThinkingTestRunner(t, client)

	ok, _, err := r.RunMainTask(context.Background(), []llm.Message{msg("user", "review")}, "file.go")
	if err != nil || !ok {
		t.Fatalf("RunMainTask = (%v, err %v), want completed", ok, err)
	}

	// requests[1] is the second call: its Messages carry the history built
	// from reasoningResp. The assistant message in it must have empty
	// visible Content — the reasoning text belongs solely to Native.
	if len(r.deps.LLMClient.(*scriptedLLMClient).requests) < 2 {
		t.Fatalf("expected at least 2 requests, got %d", len(r.deps.LLMClient.(*scriptedLLMClient).requests))
	}
	secondReq := r.deps.LLMClient.(*scriptedLLMClient).requests[1]
	var assistantMsg *llm.Message
	for i := range secondReq {
		if secondReq[i].Role == "assistant" {
			assistantMsg = &secondReq[i]
		}
	}
	if assistantMsg == nil {
		t.Fatal("no assistant message found in the replayed history")
	}
	if assistantMsg.Content != "" {
		t.Errorf("assistant Content = %q, want empty — reasoning must not be duplicated into visible content", assistantMsg.Content)
	}
	if reasoning, ok := assistantMsg.Native.Payload.(llm.ReasoningPayload); !ok || string(reasoning) != "private reasoning that must not be duplicated" {
		t.Errorf("assistant Native.Payload = %#v, want the reasoning text preserved for replay", assistantMsg.Native.Payload)
	}
}

// TestExecuteToolCall_TaskDone covers every branch of the task_done handling:
// argument parse error, missing state (implicit completion), non-string state,
// explicit DONE / FAILED, and an unrecognized state value.
func TestExecuteToolCall_TaskDone(t *testing.T) {
	newRunner := func() *Runner {
		reg := tool.NewRegistry()
		reg.Freeze()
		return NewRunner(Deps{Tools: reg, CommentCollector: tool.NewCommentCollector()})
	}

	call := func(args string) tool.TaskCheckpoint {
		return newRunner().executeToolCall(context.Background(), "file.go", llm.ToolCall{
			Function: llm.FunctionCall{Name: tool.TaskDone.Name(), Arguments: args},
		}, nil, "")
	}

	t.Run("parse error", func(t *testing.T) {
		cp := call(`{bad`)
		if !strings.Contains(cp.Data, "Error parsing tool arguments") {
			t.Errorf("cp.Data = %q, want parse-error message", cp.Data)
		}
	})

	t.Run("missing state completes", func(t *testing.T) {
		cp := call(`{}`)
		if !cp.Completed || cp.Failed {
			t.Errorf("cp = %+v, want Completed", cp)
		}
	})

	t.Run("non-string state", func(t *testing.T) {
		cp := call(`{"state":123}`)
		if !strings.Contains(cp.Data, "must be DONE or FAILED") {
			t.Errorf("cp.Data = %q, want non-string state message", cp.Data)
		}
	})

	t.Run("DONE completes", func(t *testing.T) {
		cp := call(`{"state":"DONE"}`)
		if !cp.Completed || cp.Failed {
			t.Errorf("cp = %+v, want Completed", cp)
		}
	})

	t.Run("FAILED fails", func(t *testing.T) {
		cp := call(`{"state":"FAILED"}`)
		if !cp.Failed {
			t.Errorf("cp = %+v, want Failed", cp)
		}
	})

	t.Run("invalid state", func(t *testing.T) {
		cp := call(`{"state":"MAYBE"}`)
		if !strings.Contains(cp.Data, "invalid task_done state") {
			t.Errorf("cp.Data = %q, want invalid-state message", cp.Data)
		}
	})
}

// TestExecuteToolCall_CodeCommentAsyncPool covers the async dispatch path where a
// CommentWorkerPool is present: the call returns immediately with a success
// checkpoint, records "(async)" on the task record, and the comment lands in the
// collector once the pool drains.
func TestExecuteToolCall_CodeCommentAsyncPool(t *testing.T) {
	collector := tool.NewCommentCollector()
	pool := NewCommentWorkerPool(2)
	reg := tool.NewRegistry()
	reg.Register(&tool.CodeCommentProvider{Collector: collector})
	reg.Freeze()

	r := NewRunner(Deps{
		Tools:             reg,
		CommentCollector:  collector,
		CommentWorkerPool: pool,
		DiffLookup: func(string) *model.Diff {
			<-time.After(15 * time.Millisecond)
			return nil
		},
	})

	rec := &session.TaskRecord{}
	var comments []model.LlmComment
	synctest.Test(t, func(t *testing.T) {
		cp := r.executeToolCall(t.Context(), "async.go", llm.ToolCall{
			Function: llm.FunctionCall{
				Name:      tool.CodeComment.Name(),
				Arguments: `{"comments":[{"content":"issue","existing_code":"foo","path":"async.go"}]}`,
			},
		}, rec, "")

		if cp.Data != tool.CommentSucceed {
			t.Fatalf("cp.Data = %q, want CommentSucceed", cp.Data)
		}
		if len(rec.ToolResults) != 1 || rec.ToolResults[0].Result != "(async)" ||
			!rec.ToolResults[0].OK || rec.ToolResults[0].Duration != 0 {
			t.Fatalf("recorded results = %+v, want one successful zero-duration async entry", rec.ToolResults)
		}

		comments = r.CollectPendingComments()
		if len(rec.ToolResults) != 1 || rec.ToolResults[0].Duration != 0 {
			t.Errorf("recorded results after draining = %+v, want unchanged async entry", rec.ToolResults)
		}
	})
	if len(comments) != 1 {
		t.Fatalf("collected %d comments, want 1", len(comments))
	}
	if comments[0].Path != "async.go" {
		t.Errorf("comment path = %q, want async.go", comments[0].Path)
	}
}

// TestExecuteToolCall_CodeCommentDiffResolved covers the synchronous code_comment
// path where DiffLookup returns a diff and ResolveComment resolves the line
// numbers from file content (so the re-location LLM branch is skipped), with a
// non-nil task record so AddToolResult runs.
func TestExecuteToolCall_CodeCommentDiffResolved(t *testing.T) {
	collector := tool.NewCommentCollector()
	reg := tool.NewRegistry()
	reg.Register(&tool.CodeCommentProvider{Collector: collector})
	reg.Freeze()

	diffLookup := func(path string) *model.Diff {
		<-time.After(15 * time.Millisecond)
		return &model.Diff{
			NewPath:        path,
			NewFileContent: "line one\nfoo bar\nline three\n",
		}
	}

	r := NewRunner(Deps{
		Tools:            reg,
		CommentCollector: collector,
		DiffLookup:       diffLookup,
	})

	rec := &session.TaskRecord{}
	var cp tool.TaskCheckpoint
	synctest.Test(t, func(t *testing.T) {
		cp = r.executeToolCall(t.Context(), "resolved.go", llm.ToolCall{
			Function: llm.FunctionCall{
				Name:      tool.CodeComment.Name(),
				Arguments: `{"comments":[{"content":"issue","existing_code":"foo bar","path":"resolved.go"}]}`,
			},
		}, rec, "")
	})

	if cp.Data != tool.CommentSucceed {
		t.Fatalf("cp.Data = %q, want CommentSucceed", cp.Data)
	}
	if len(rec.ToolResults) != 1 || rec.ToolResults[0].Result != tool.CommentSucceed ||
		!rec.ToolResults[0].OK || rec.ToolResults[0].Duration != 15*time.Millisecond {
		t.Errorf("recorded results = %+v, want one success entry taking 15ms", rec.ToolResults)
	}

	comments := collector.Comments()
	if len(comments) != 1 {
		t.Fatalf("collected %d comments, want 1", len(comments))
	}
	// ResolveComment should have located "foo bar" on line 2 of NewFileContent.
	if comments[0].StartLine != 2 {
		t.Errorf("comment StartLine = %d, want 2 (resolved from file content)", comments[0].StartLine)
	}
}

// TestExecuteToolCall_CodeCommentThinkingBackfill covers the thinking backfill:
// when the current turn carries reasoning content, comments without an explicit
// thinking get the turn reasoning; explicit thinking wins.
func TestExecuteToolCall_CodeCommentThinkingBackfill(t *testing.T) {
	collector := tool.NewCommentCollector()
	reg := tool.NewRegistry()
	reg.Register(&tool.CodeCommentProvider{Collector: collector})
	reg.Freeze()

	r := NewRunner(Deps{Tools: reg, CommentCollector: collector})

	cp := r.executeToolCall(context.Background(), "file.go", llm.ToolCall{
		Function: llm.FunctionCall{
			Name: tool.CodeComment.Name(),
			Arguments: `{"comments":[` +
				`{"content":"a","existing_code":"x"},` +
				`{"content":"b","existing_code":"y","thinking":"explicit"}]}`,
		},
	}, nil, "turn reasoning")

	if cp.Data != tool.CommentSucceed {
		t.Fatalf("cp.Data = %q, want CommentSucceed", cp.Data)
	}
	comments := collector.Comments()
	if len(comments) != 2 {
		t.Fatalf("collected %d comments, want 2", len(comments))
	}
	if comments[0].Thinking != "turn reasoning" {
		t.Errorf("comments[0].Thinking = %q, want backfilled turn reasoning", comments[0].Thinking)
	}
	if comments[1].Thinking != "explicit" {
		t.Errorf("comments[1].Thinking = %q, want explicit thinking preserved", comments[1].Thinking)
	}
}

// TestExecuteToolCall_CodeCommentNoReasoning verifies comments keep an empty
// thinking when the turn has no reasoning content.
func TestExecuteToolCall_CodeCommentNoReasoning(t *testing.T) {
	collector := tool.NewCommentCollector()
	reg := tool.NewRegistry()
	reg.Register(&tool.CodeCommentProvider{Collector: collector})
	reg.Freeze()

	r := NewRunner(Deps{Tools: reg, CommentCollector: collector})

	cp := r.executeToolCall(context.Background(), "file.go", llm.ToolCall{
		Function: llm.FunctionCall{
			Name:      tool.CodeComment.Name(),
			Arguments: `{"comments":[{"content":"a","existing_code":"x"}]}`,
		},
	}, nil, "")

	if cp.Data != tool.CommentSucceed {
		t.Fatalf("cp.Data = %q, want CommentSucceed", cp.Data)
	}
	comments := collector.Comments()
	if len(comments) != 1 {
		t.Fatalf("collected %d comments, want 1", len(comments))
	}
	if comments[0].Thinking != "" {
		t.Errorf("comments[0].Thinking = %q, want empty", comments[0].Thinking)
	}
}

func TestReviewTargetsConstrainCommentCollection(t *testing.T) {
	for _, async := range []bool{false, true} {
		collector := tool.NewCommentCollector()
		reg := tool.NewRegistry()
		reg.Register(&tool.CodeCommentProvider{Collector: collector})
		group := []model.Diff{{NewPath: "owned.go"}, {NewPath: "with,comma.go", NewFileContent: "real target"}}
		deps := Deps{Tools: reg, CommentCollector: collector}
		if async {
			deps.CommentWorkerPool = NewCommentWorkerPool(2)
		}
		r := NewRunner(deps)
		ctx := WithReviewTargets(t.Context(), group)
		submit := func(data string) string {
			return r.executeToolCall(ctx, "owned.go,with,comma.go", llm.ToolCall{Function: llm.FunctionCall{Name: "code_comment", Arguments: data}}, &session.TaskRecord{}, "").Data
		}
		if msg := submit(`{"comments":[{"path":"context.go","content":"bad"}]}`); !strings.Contains(msg, "Error:") {
			t.Fatalf("context accepted: %s", msg)
		}
		if msg := submit(`{"comments":[{"path":"owned.go,with,comma.go","content":"bad","existing_code":"real target"}]}`); !strings.Contains(msg, "Error:") {
			t.Fatalf("explicit path matching the group key was treated as omitted: %s", msg)
		}
		if msg := submit(`{"comments":[{"path":"owned.go","content":"good","existing_code":"real target"},{"path":"comma.go","content":"bad"}]}`); !strings.Contains(msg, "not saved") {
			t.Fatalf("mixed batch: %s", msg)
		}
		if msg := submit(`{"comments":[{"path":"with,comma.go","content":"valid"},{"path":"","content":"bad","existing_code":"real target"}]}`); !strings.Contains(msg, "not saved") {
			t.Fatalf("invalid explicit path was silently dropped: %s", msg)
		}
		if msg := submit(`{"comments":[{"content":"omitted path","existing_code":"real target"}]}`); msg != tool.CommentSucceed {
			t.Fatalf("lost unique owner: %s", msg)
		}
		got := r.CollectPendingComments()
		if len(got) != 3 {
			t.Fatalf("unexpected comments: %+v", got)
		}
		for _, comment := range got {
			if comment.Path != "with,comma.go" || comment.Content == "bad" {
				t.Fatalf("collection or relocation escaped the owner group: %+v", got)
			}
		}
	}
}

func TestOwnedCommentsRenameAndMissingPath(t *testing.T) {
	owned := model.Diff{OldPath: "old.go", NewPath: "new.go", IsRenamed: true}
	other := model.Diff{OldPath: "external.go", NewPath: "context.go", IsRenamed: true}
	r := NewRunner(Deps{DiffLookup: func(path string) *model.Diff {
		if path == owned.OldPath {
			return &owned
		}
		return &other
	}})
	batch := []model.LlmComment{{Path: owned.OldPath}, {Path: other.OldPath}, {Path: "group"}}
	got := r.ownedComments(batch, []model.Diff{owned})
	if len(got) != 1 || got[0].Path != owned.NewPath {
		t.Fatalf("incorrectly applied ownership to rename: %+v", got)
	}
}
