// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llmloop

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/session"
)

// emptyRoundGuard mirrors maxConsecutiveEmptyRounds in loop.go, which is a
// function-local constant and therefore not visible to tests.
const emptyRoundGuard = 3

func newEmptyRoundsRunner(t *testing.T, task Task, client llm.LLMClient) *Runner {
	t.Helper()
	return NewRunner(Deps{
		LLMClient: client,
		Session:   session.New(t.TempDir(), "main", "fake", session.SessionOptions{}),
	}, task)
}

func TestZeroToolCallRoundsHitEmptyRoundGuard(t *testing.T) {
	task := testTask()
	var requests atomic.Int64
	client := taskClient(func(_ context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
		requests.Add(1)
		// Reasoning text, no tool calls: the shape that used to skip the counter.
		content := "thinking about the task"
		return &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &content}}}}, nil
	})
	runner := newEmptyRoundsRunner(t, task, client)
	result, err := runner.Run(context.Background(), []llm.Message{msg("user", "go")}, "task")
	runner.WaitBackground()
	if err != nil {
		t.Fatalf("Run returned an error: %v", err)
	}
	if result.Completed {
		t.Fatalf("result.Completed = true; a model that never calls a tool cannot complete the task")
	}
	if result.StopReason != StopEmptyRounds {
		t.Errorf("StopReason = %v, want %v; the zero-tool-call path must feed the empty-round guard",
			result.StopReason, StopEmptyRounds)
	}
	// Exactly maxConsecutiveEmptyRounds requests, one per tolerated round. A
	// looser bound would also pass if the loop started stopping one round late.
	if got := requests.Load(); got != int64(emptyRoundGuard) {
		t.Errorf("%d model requests were made, want exactly %d", got, emptyRoundGuard)
	}
}

// The guard must not fire while the model is still producing usable tool
// results: a zero-tool-call round resets the streak only when a later round
// makes progress, so the counter has to be shared between both paths.
func TestZeroToolCallRoundResetsAfterProgress(t *testing.T) {
	task := testTask()
	var requests atomic.Int64
	client := taskClient(func(_ context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
		n := requests.Add(1)
		if n == 2 {
			// One productive round in the middle of the empty streak.
			return testTaskResponse("read_test_data", `{}`), nil
		}
		content := "no tool call this round"
		return &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &content}}}}, nil
	})
	runner := newEmptyRoundsRunner(t, task, client)
	result, err := runner.Run(context.Background(), []llm.Message{msg("user", "go")}, "task")
	runner.WaitBackground()
	if err != nil {
		t.Fatalf("Run returned an error: %v", err)
	}
	// 1 empty, 1 productive (resets), then the guard needs another full streak.
	if result.StopReason != StopEmptyRounds {
		t.Errorf("StopReason = %v, want %v", result.StopReason, StopEmptyRounds)
	}
	// One productive request plus two full streaks of empty rounds.
	if want := int64(emptyRoundGuard) + 2; requests.Load() != want {
		t.Errorf("%d requests were made, want exactly %d; the productive round should have reset the streak",
			requests.Load(), want)
	}
}

func TestFollowUpWithNoMessageResetsEmptyRounds(t *testing.T) {
	task := testTask()
	task.ExecuteTool = func(_ context.Context, _ string, call llm.ToolCall, _ *session.TaskRecord, _ string) ToolOutcome {
		if call.Function.Name == "read_test_data" {
			return ToolOutcome{Action: RequireFollowUp}
		}
		return ToolOutcome{Action: Complete, Content: "Result accepted."}
	}
	requests := 0
	client := taskClient(func(_ context.Context, req llm.ChatRequest) (*llm.ChatResponse, error) {
		requests++
		if requests < emptyRoundGuard {
			return emptyResponse(), nil
		}
		if requests == emptyRoundGuard {
			response := testTaskResponse("submit_test_result", "{}")
			message := &response.Choices[0].Message
			message.ToolCalls = append(message.ToolCalls, testTaskResponse("read_test_data", "{}").ToolCalls()...)
			return response, nil
		}
		done := req.Messages[len(req.Messages)-2]
		if done.ToolCallID != "submit_test_result" || !strings.Contains(done.ExtractText(), "deferred") {
			t.Errorf("completion was not deferred: %+v", done)
		}
		last := req.Messages[len(req.Messages)-1]
		if last.ToolCallID != "read_test_data" || !strings.Contains(last.ExtractText(), "try again") {
			t.Errorf("missing retry feedback: %+v", last)
		}
		return testTaskResponse("submit_test_result", "{}"), nil
	})
	runner := newEmptyRoundsRunner(t, task, client)
	result, err := runner.Run(t.Context(), []llm.Message{msg("user", "go")}, "task")
	runner.WaitBackground()
	if err != nil || !result.Completed || requests != emptyRoundGuard+1 {
		t.Fatalf("result=%+v, err=%v, requests=%d", result, err, requests)
	}
}

// Both reply shapes feed one counter, so a streak that alternates them still
// stops after maxConsecutiveEmptyRounds rounds. Separate counters would spend
// the budget twice.
func TestEmptyRoundsShareOneCounter(t *testing.T) {
	task := testTask()
	// Every tool call comes back with no usable result: the second empty
	// shape, a round that made calls but produced nothing.
	task.ExecuteTool = func(_ context.Context, _ string, _ llm.ToolCall, _ *session.TaskRecord, _ string) ToolOutcome {
		return ToolOutcome{Content: ""}
	}
	var requests atomic.Int64
	client := taskClient(func(_ context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
		n := requests.Add(1)
		if n == 2 {
			// A tool call that yields an empty result: still an empty round.
			return testTaskResponse("read_test_data", `{}`), nil
		}
		content := "no tool call this round"
		return &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &content}}}}, nil
	})
	runner := newEmptyRoundsRunner(t, task, client)
	result, err := runner.Run(context.Background(), []llm.Message{msg("user", "go")}, "task")
	runner.WaitBackground()
	if err != nil {
		t.Fatalf("Run returned an error: %v", err)
	}
	if result.StopReason != StopEmptyRounds {
		t.Errorf("StopReason = %v, want %v", result.StopReason, StopEmptyRounds)
	}
	// no tool call, empty tool result, no tool call: three requests and no fourth.
	if got := requests.Load(); got != int64(emptyRoundGuard) {
		t.Errorf("%d requests were made, want exactly %d; both empty-round paths must share one counter",
			got, emptyRoundGuard)
	}
}

// A zero-tool-call round must still put the model's reasoning back into the
// history so the next request can build on it. The visible content stays empty
// and both reasoning channels survive the round trip.
func TestZeroToolCallRoundKeepsReasoningInHistory(t *testing.T) {
	task := testTask()
	var requests atomic.Int64
	const marker = "REASONING_MARKER"
	const nativeMarker = "native-replay-payload"
	var sawReasoning atomic.Bool
	client := taskClient(func(_ context.Context, request llm.ChatRequest) (*llm.ChatResponse, error) {
		n := requests.Add(1)
		if n > 1 {
			for i, message := range request.Messages {
				if message.Role != "assistant" || message.ReasoningContent != marker {
					continue
				}
				if got := strings.TrimSpace(message.ExtractText()); got != "" {
					t.Errorf("assistant message has visible content %q, want it empty", got)
				}
				if message.Native.Family != "openai-chat-completions" || message.Native.Payload != llm.ReasoningPayload(nativeMarker) {
					t.Errorf("assistant message native turn = %+v, want family openai-chat-completions and the original payload",
						message.Native)
				}
				if next := i + 1; next < len(request.Messages) && request.Messages[next].Role == "user" &&
					strings.Contains(request.Messages[next].ExtractText(), task.EmptyResponseMessage) {
					sawReasoning.Store(true)
				}
			}
			return testTaskResponse("submit_test_result", `{"value":42}`), nil
		}
		empty := ""
		return &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{
			Content:          &empty,
			ReasoningContent: marker,
			Native: llm.NativeTurn{
				Family:  "openai-chat-completions",
				Payload: llm.ReasoningPayload(nativeMarker),
			},
		}}}}, nil
	})
	runner := newEmptyRoundsRunner(t, task, client)
	result, err := runner.Run(context.Background(), []llm.Message{msg("user", "go")}, "task")
	runner.WaitBackground()
	if err != nil || !result.Completed {
		t.Fatalf("Run did not complete: result=%+v err=%v", result, err)
	}
	if !sawReasoning.Load() {
		t.Error("the reasoning from the zero-tool-call round was dropped from the conversation history")
	}
}
