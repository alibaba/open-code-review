// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/llm/pibridge"
)

func TestPiRequestMessages(t *testing.T) {
	native := json.RawMessage(`{"role":"assistant","content":[{"type":"thinking","thinking":"plan"}]}`)
	messages, err := piRequestMessages([]Message{
		{Role: "system", Content: "rules"},
		{
			Role:    "assistant",
			Content: "visible",
			ToolCalls: []ToolCall{{
				ID:       "call-1",
				Function: FunctionCall{Name: "file_read", Arguments: `{"path":"a.go"}`},
			}},
			Native: NativeTurn{Family: "pi", Payload: piTurn{Message: native}},
		},
		{Role: "tool", ToolCallID: "call-1", Content: "ok"},
	})
	if err != nil {
		t.Fatalf("piRequestMessages: %v", err)
	}
	if messages[0].Text != "rules" {
		t.Errorf("system text = %q", messages[0].Text)
	}
	assistant := messages[1]
	if assistant.Text != "visible" {
		t.Errorf("assistant text = %q", assistant.Text)
	}
	if string(assistant.Native) != string(native) {
		t.Errorf("native = %s, want %s", assistant.Native, native)
	}
	if len(assistant.ToolCalls) != 1 || assistant.ToolCalls[0].ID != "call-1" || assistant.ToolCalls[0].Arguments != `{"path":"a.go"}` {
		t.Errorf("tool calls = %+v", assistant.ToolCalls)
	}
	if messages[2].ToolCallID != "call-1" {
		t.Errorf("tool result id = %q", messages[2].ToolCallID)
	}
}

func TestPiRequestMessagesDropsForeignNativeTurns(t *testing.T) {
	// A turn produced by another adapter must fall back to its text and tool
	// calls, never be replayed as Pi content.
	messages, err := piRequestMessages([]Message{{
		Role:    "assistant",
		Content: "plain",
		Native:  NativeTurn{Family: "openai-chat-completions", Payload: ReasoningPayload(`{"secret":true}`)},
	}})
	if err != nil {
		t.Fatalf("piRequestMessages: %v", err)
	}
	if len(messages[0].Native) != 0 {
		t.Errorf("native = %s, want none", messages[0].Native)
	}
}

func TestPiRequestMessagesRejectsUnknownRoles(t *testing.T) {
	_, err := piRequestMessages([]Message{{Role: "developer", Content: "x"}})
	if err == nil || !strings.Contains(err.Error(), "developer") {
		t.Fatalf("error = %v, want the unsupported role named", err)
	}
}

func TestPiChatResponseProjectsToolCallTurn(t *testing.T) {
	native := json.RawMessage("{\"role\":\"assistant\",\"content\":[{\"type\":\"thinking\",\"thinking\":\"01234567\",\"thinkingSignature\":\"sig\"},{\"type\":\"toolCall\",\"id\":\"c1\",\"name\":\"file_read\",\"arguments\":{\"path\":\"a.go\"}}]}")
	response, err := piChatResponse(piCompletion("tool_calls", "", native))
	if err != nil {
		t.Fatalf("piChatResponse: %v", err)
	}
	if got := response.VisibleContent(); got != "" {
		t.Errorf("VisibleContent = %q, want empty", got)
	}
	calls := response.ToolCalls()
	if len(calls) != 1 || calls[0].Function.Name != "file_read" || calls[0].Function.Arguments != `{"path":"a.go"}` || calls[0].Type != "function" {
		t.Fatalf("tool calls = %+v", calls)
	}
	turn := response.Native()
	if turn.Family != "pi" {
		t.Errorf("native family = %q", turn.Family)
	}
	turnValue, ok := turn.Payload.(piTurn)
	if !ok || string(turnValue.Message) != string(native) {
		t.Fatalf("native payload = %#v", turn.Payload)
	}
	// Extra tokens cover thinking + signature only: tool arguments are already
	// counted by ToolCall.EstimatedTokens.
	if want := (len("01234567") + len("sig")) / 4; turnValue.ExtraTokens != want || turn.EstimatedTokens() != want {
		t.Errorf("extra tokens = %d/%d, want %d", turnValue.ExtraTokens, turn.EstimatedTokens(), want)
	}
	if response.Usage == nil ||
		response.Usage.PromptTokens != 11 || response.Usage.CompletionTokens != 3 ||
		response.Usage.TotalTokens != 14 || response.Usage.CacheReadTokens != 2 || response.Usage.CacheWriteTokens != 1 {
		t.Errorf("usage = %+v", response.Usage)
	}
}

func TestPiChatResponseKeepsTextAndReasoning(t *testing.T) {
	completion := piCompletion("stop", "answer", json.RawMessage(`{"role":"assistant","content":[{"type":"text","text":"answer"}]}`))
	completion.ToolCalls = nil
	response, err := piChatResponse(completion)
	if err != nil {
		t.Fatalf("piChatResponse: %v", err)
	}
	if response.Content() != "answer" || response.ReasoningContent() != "why" {
		t.Errorf("content = %q, reasoning = %q", response.Content(), response.ReasoningContent())
	}
	if calls := response.ToolCalls(); len(calls) != 0 {
		t.Errorf("tool calls = %+v, want none", calls)
	}
}

func TestPiChatResponseDerivesTotalTokens(t *testing.T) {
	completion := piCompletion("stop", "ok", nil)
	completion.ToolCalls = nil
	completion.Usage = &pibridge.Usage{Input: 11, Output: 3, CacheRead: 2, CacheWrite: 1}
	response, err := piChatResponse(completion)
	if err != nil {
		t.Fatalf("piChatResponse: %v", err)
	}
	if response.Usage == nil || response.Usage.TotalTokens != 17 {
		t.Fatalf("usage = %+v, want the derived total 17", response.Usage)
	}
}

func TestPiChatResponseRejectsUnsuccessfulStops(t *testing.T) {
	for _, stop := range []string{"", "error", "aborted"} {
		if _, err := piChatResponse(piCompletion(stop, "", nil)); err == nil {
			t.Errorf("stop reason %q must fail", stop)
		}
	}
	for _, stop := range []string{"stop", "tool_calls", "length"} {
		if _, err := piChatResponse(piCompletion(stop, "ok", nil)); err != nil {
			t.Errorf("stop reason %q must succeed: %v", stop, err)
		}
	}
}

func TestNewLLMClientDispatchesPi(t *testing.T) {
	client := NewLLMClient(ResolvedEndpoint{Provider: "pi:openai", Protocol: pibridge.Protocol, Model: "m"}, nil, nil)
	if _, ok := client.(*piClient); !ok {
		t.Fatalf("client = %T, want *piClient", client)
	}
}

func TestPiRequestRejectsUnsupportedToolChoice(t *testing.T) {
	client := newPiClient(ResolvedEndpoint{Provider: "pi:openai", Model: "m", Protocol: pibridge.Protocol})
	_, err := client.CompletionsWithCtx(context.Background(), ChatRequest{ToolChoice: "required"})
	if err == nil || !strings.Contains(err.Error(), "not supported by the Pi backend") {
		t.Fatalf("error = %v", err)
	}
}

func TestPiRequestRequiresAModel(t *testing.T) {
	client := newPiClient(ResolvedEndpoint{Provider: "pi:openai"})
	_, err := client.CompletionsWithCtx(context.Background(), ChatRequest{})
	if err == nil || !strings.Contains(err.Error(), "requires a model") {
		t.Fatalf("error = %v", err)
	}
}

func TestPiNativeExtraTokensIgnoresMalformedAndTextBlocks(t *testing.T) {
	if got := piNativeExtraTokens("not json"); got != 0 {
		t.Errorf("malformed = %d", got)
	}
	if got := piNativeExtraTokens(`{"content":[{"type":"text","text":"a very long answer"}]}`); got != 0 {
		t.Errorf("text blocks = %d", got)
	}
	if got := piNativeExtraTokens(`{"content":[{"type":"thinking","thinking":"12345678"}]}`); got != 2 {
		t.Errorf("thinking = %d, want 2", got)
	}
}

func TestPiRequestContextPrefersTheSoonerDeadline(t *testing.T) {
	client := &piClient{timeout: time.Minute}
	parent, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	ctx, stop := client.requestContext(parent)
	defer stop()
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > time.Millisecond {
		t.Fatalf("deadline = %v, %t; want the parent's", deadline, ok)
	}
}

func piCompletion(stop, text string, native json.RawMessage) pibridge.Completion {
	return pibridge.Completion{
		ID:         "resp-1",
		Model:      "m",
		Text:       text,
		Reasoning:  "why",
		StopReason: stop,
		ToolCalls: []pibridge.ToolCall{{
			ID:        "c1",
			Name:      "file_read",
			Arguments: `{"path":"a.go"}`,
		}},
		Usage:  &pibridge.Usage{Input: 11, Output: 3, TotalTokens: 14, CacheRead: 2, CacheWrite: 1},
		Native: native,
	}
}
