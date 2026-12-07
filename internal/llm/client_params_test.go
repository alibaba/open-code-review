// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import (
	"encoding/json"
	"testing"
)

// TestBuildOpenAIParams_AllRoles exercises every message-role branch plus the
// tools/max-tokens/temperature options in buildOpenAIParams.
func TestBuildOpenAIParams_AllRoles(t *testing.T) {
	c := &OpenAIClient{}
	temp := 0.5
	req := ChatRequest{
		Messages: []Message{
			{Role: "system", Content: "sys"},
			{Role: "user", Content: "hi"},
			{Role: "tool", Content: "result", ToolCallID: "call-1"},
			{Role: "assistant", Content: "plain"},
			{Role: "assistant", Content: "with tools", ToolCalls: []ToolCall{
				{ID: "call-2", Function: FunctionCall{Name: "f", Arguments: `{"a":1}`}},
			}},
			{Role: "assistant", Content: "", ToolCalls: []ToolCall{
				{ID: "call-3", Function: FunctionCall{Name: "g", Arguments: `{}`}},
			}},
			{Role: "unknown", Content: "fallback"},
		},
		Tools: []ToolDef{
			{Function: FunctionDef{Name: "f", Description: "d", Parameters: map[string]any{"type": "object"}}},
		},
		MaxTokens:   256,
		Temperature: &temp,
	}

	params := c.buildOpenAIParams("gpt-x", req)

	if string(params.Model) != "gpt-x" {
		t.Errorf("model = %q, want gpt-x", params.Model)
	}
	if len(params.Messages) != len(req.Messages) {
		t.Errorf("messages = %d, want %d", len(params.Messages), len(req.Messages))
	}
	if len(params.Tools) != 1 {
		t.Errorf("tools = %d, want 1", len(params.Tools))
	}
	if params.MaxCompletionTokens.Value != 256 {
		t.Errorf("max completion tokens = %d, want 256", params.MaxCompletionTokens.Value)
	}
	if params.Temperature.Value != 0.5 {
		t.Errorf("temperature = %v, want 0.5", params.Temperature.Value)
	}
}

// TestBuildOpenAIParams_Minimal verifies that optional fields stay unset when
// the request omits tools, max tokens, and temperature.
func TestBuildOpenAIParams_Minimal(t *testing.T) {
	c := &OpenAIClient{}
	params := c.buildOpenAIParams("m", ChatRequest{
		Messages: []Message{{Role: "user", Content: "x"}},
	})
	if len(params.Tools) != 0 {
		t.Errorf("tools = %d, want 0", len(params.Tools))
	}
	if params.MaxCompletionTokens.Valid() {
		t.Error("expected max completion tokens unset")
	}
	if params.Temperature.Valid() {
		t.Error("expected temperature unset")
	}
}

func TestBuildOpenAIParams_StepFun(t *testing.T) {
	stepFunFields := map[string]string{
		"max_tokens":            "256",
		"max_completion_tokens": "",
		"reasoning_format":      "\"deepseek-style\"",
	}
	tests := []struct {
		name, url string
		fields    map[string]string
	}{
		{name: "china", url: "https://api.stepfun.com/v1", fields: stepFunFields},
		{name: "global", url: "https://api.stepfun.ai/v1/chat/completions", fields: stepFunFields},
		{
			name: "openai",
			url:  "https://api.openai.com/v1",
			fields: map[string]string{
				"max_tokens":            "",
				"max_completion_tokens": "256",
				"reasoning_format":      "",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewOpenAIClient(ClientConfig{URL: tt.url})
			params := client.buildOpenAIParams("model", ChatRequest{MaxTokens: 256})
			body, err := json.Marshal(params)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(body, &fields); err != nil {
				t.Fatal(err)
			}
			for field, want := range tt.fields {
				if got := string(fields[field]); got != want {
					t.Errorf("%s = %q, want %q", field, got, want)
				}
			}
		})
	}
}

// TestBuildOpenAIParams_ToolChoice locks the explicit tool_choice mapping for
// callers that request it. openai.ChatCompletionToolChoiceOptionUnionParam
// serializes OfAuto inline as a bare string, so this is the field that must carry
// "required" onto the wire — and only when tools are actually attached.
func TestBuildOpenAIParams_ToolChoice(t *testing.T) {
	tool := ToolDef{Function: FunctionDef{Name: "f", Description: "d", Parameters: map[string]any{"type": "object"}}}
	c := &OpenAIClient{}

	tests := []struct {
		name       string
		tools      []ToolDef
		toolChoice string
		wantSet    bool
		wantValue  string
	}{
		{name: "required with tools", tools: []ToolDef{tool}, toolChoice: "required", wantSet: true, wantValue: "required"},
		{name: "auto with tools", tools: []ToolDef{tool}, toolChoice: "auto", wantSet: true, wantValue: "auto"},
		{name: "empty with tools leaves provider default", tools: []ToolDef{tool}, toolChoice: "", wantSet: false},
		{name: "required without tools is dropped", tools: nil, toolChoice: "required", wantSet: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params := c.buildOpenAIParams("gpt-x", ChatRequest{
				Messages:   []Message{{Role: "user", Content: "hi"}},
				Tools:      tt.tools,
				ToolChoice: tt.toolChoice,
			})
			if got := params.ToolChoice.OfAuto.Valid(); got != tt.wantSet {
				t.Fatalf("tool_choice set = %v, want %v", got, tt.wantSet)
			}
			if tt.wantSet && params.ToolChoice.OfAuto.Value != tt.wantValue {
				t.Errorf("tool_choice = %q, want %q", params.ToolChoice.OfAuto.Value, tt.wantValue)
			}
		})
	}
}

// TestBuildAnthropicParams_AllRoles exercises every message-role branch (system,
// tool-result flushing, assistant with/without tool calls, user string and
// content-block content) plus tools/system cache-control and temperature.
func TestBuildAnthropicParams_AllRoles(t *testing.T) {
	c := &AnthropicClient{}
	temp := 0.3
	req := ChatRequest{
		Messages: []Message{
			{Role: "system", Content: "sys"},
			{Role: "tool", Content: "tool-result", ToolCallID: "call-1"},
			{Role: "assistant", Content: "with tools", ToolCalls: []ToolCall{
				{ID: "call-2", Function: FunctionCall{Name: "f", Arguments: `{"a":1}`}},
			}},
			{Role: "assistant", Content: "plain-no-tools"},
			{Role: "user", Content: "hi"},
			{Role: "user", Content: []ContentBlock{
				{Type: "text", Text: "block-text"},
				{Type: "tool_result", ToolUseID: "call-3", Text: "tr"},
			}},
		},
		Tools: []ToolDef{
			{Function: FunctionDef{Name: "f", Description: "d", Parameters: map[string]any{"type": "object"}}},
		},
		MaxTokens:   512,
		Temperature: &temp,
	}

	params, err := c.buildAnthropicParams("claude-x", req)
	if err != nil {
		t.Fatalf("buildAnthropicParams returned error: %v", err)
	}
	if string(params.Model) != "claude-x" {
		t.Errorf("model = %q, want claude-x", params.Model)
	}
	if params.MaxTokens != 512 {
		t.Errorf("max tokens = %d, want 512", params.MaxTokens)
	}
	if len(params.System) == 0 {
		t.Error("expected system blocks to be set")
	}
	if len(params.Tools) != 1 {
		t.Errorf("tools = %d, want 1", len(params.Tools))
	}
	if !params.Temperature.Valid() || params.Temperature.Value != 0.3 {
		t.Errorf("temperature = %v, want 0.3", params.Temperature)
	}
	if len(params.Messages) == 0 {
		t.Error("expected messages to be built")
	}
}

// TestBuildAnthropicParams_InvalidToolArgs covers the error branch where an
// assistant tool call carries malformed JSON arguments.
func TestBuildAnthropicParams_InvalidToolArgs(t *testing.T) {
	c := &AnthropicClient{}
	_, err := c.buildAnthropicParams("claude-x", ChatRequest{
		Messages: []Message{
			{Role: "assistant", ToolCalls: []ToolCall{
				{ID: "call-1", Function: FunctionCall{Name: "bad", Arguments: `{not-json`}},
			}},
		},
	})
	if err == nil {
		t.Fatal("expected error for invalid tool call arguments")
	}
}

// TestBuildAnthropicParams_DefaultMaxTokens verifies the fallback to 8192 when
// the request omits MaxTokens, and that optional fields stay unset.
func TestBuildAnthropicParams_DefaultMaxTokens(t *testing.T) {
	c := &AnthropicClient{}
	params, err := c.buildAnthropicParams("m", ChatRequest{
		Messages: []Message{{Role: "user", Content: "x"}},
	})
	if err != nil {
		t.Fatalf("buildAnthropicParams returned error: %v", err)
	}
	if params.MaxTokens != 8192 {
		t.Errorf("max tokens = %d, want default 8192", params.MaxTokens)
	}
	if len(params.Tools) != 0 {
		t.Errorf("tools = %d, want 0", len(params.Tools))
	}
	if len(params.System) != 0 {
		t.Errorf("system = %d, want 0", len(params.System))
	}
	if params.Temperature.Valid() {
		t.Error("expected temperature unset")
	}
}

// TestBuildAnthropicParams_ToolChoice locks the explicit tool_choice mapping.
// Anthropic has no bare "required" mode — the client must translate
// ChatRequest.ToolChoice="required" into
// ToolChoiceAnyParam ({"type":"any"}), and only when tools are attached.
// Any other value (including "auto") is intentionally left untranslated,
// since Anthropic's own default already behaves like "auto".
func TestBuildAnthropicParams_ToolChoice(t *testing.T) {
	tool := ToolDef{Function: FunctionDef{Name: "f", Description: "d", Parameters: map[string]any{"type": "object"}}}
	c := &AnthropicClient{}

	tests := []struct {
		name       string
		tools      []ToolDef
		toolChoice string
		wantAny    bool
	}{
		{name: "required with tools maps to any", tools: []ToolDef{tool}, toolChoice: "required", wantAny: true},
		{name: "auto with tools is not translated", tools: []ToolDef{tool}, toolChoice: "auto", wantAny: false},
		{name: "empty with tools leaves provider default", tools: []ToolDef{tool}, toolChoice: "", wantAny: false},
		{name: "required without tools is dropped", tools: nil, toolChoice: "required", wantAny: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			params, err := c.buildAnthropicParams("claude-x", ChatRequest{
				Messages:   []Message{{Role: "user", Content: "hi"}},
				Tools:      tt.tools,
				ToolChoice: tt.toolChoice,
			})
			if err != nil {
				t.Fatalf("buildAnthropicParams returned error: %v", err)
			}
			if got := params.ToolChoice.OfAny != nil; got != tt.wantAny {
				t.Fatalf("tool_choice.OfAny set = %v, want %v", got, tt.wantAny)
			}
		})
	}
}

// TestBuildToolInputSchema covers properties, required filtering (non-string
// entries dropped), and extra-field passthrough.
func TestBuildToolInputSchema(t *testing.T) {
	props := map[string]any{"a": map[string]any{"type": "string"}}
	schema := buildToolInputSchema(map[string]any{
		"type":                 "object",
		"properties":           props,
		"required":             []any{"a", 42},
		"additionalProperties": false,
	})

	if schema.Properties == nil {
		t.Error("properties not set")
	}
	if len(schema.Required) != 1 || schema.Required[0] != "a" {
		t.Errorf("required = %v, want [a] (non-string dropped)", schema.Required)
	}
	if schema.ExtraFields == nil || schema.ExtraFields["additionalProperties"] != false {
		t.Errorf("extra field additionalProperties not preserved: %v", schema.ExtraFields)
	}
	if _, ok := schema.ExtraFields["type"]; ok {
		t.Error("reserved key 'type' should not appear in ExtraFields")
	}
}

// TestBuildToolInputSchema_Empty ensures a bare schema stays empty.
func TestBuildToolInputSchema_Empty(t *testing.T) {
	schema := buildToolInputSchema(map[string]any{})
	if schema.Properties != nil || len(schema.Required) != 0 || schema.ExtraFields != nil {
		t.Errorf("empty input produced non-empty schema: %+v", schema)
	}
}
