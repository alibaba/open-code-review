// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAnthropicThinkingUsesEffectiveMaxTokens(t *testing.T) {
	cases := []struct {
		name         string
		requestMax   int
		override     any
		budget       int
		wantMax      int
		wantThinking bool
		forcedTool   bool
	}{
		{"default", 0, nil, 4096, 8192, true, false},
		{"request", 16000, nil, 10000, 16000, true, false},
		{"lower_override", 16000, float64(4096), 10000, 4096, false, false},
		{"higher_override", 4096, float64(16000), 10000, 16000, true, false},
		{"equal_override", 16000, float64(10000), 10000, 10000, false, false},
		{"override_default", 0, float64(16000), 10000, 16000, true, false},
		{"forced_tool", 16000, float64(32000), 10000, 32000, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			type requestBody struct {
				MaxTokens int `json:"max_tokens"`
				Thinking  *struct {
					Budget int `json:"budget_tokens"`
				} `json:"thinking"`
			}
			captured := make(chan requestBody, 6)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body requestBody
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode request: %v", err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				captured <- body
				w.Header().Set("Content-Type", "application/json")
				if body.Thinking != nil && body.Thinking.Budget >= body.MaxTokens {
					w.WriteHeader(http.StatusBadRequest)
					fmt.Fprint(w, `{"type":"error","error":{"type":"invalid_request_error","message":"max_tokens must be greater than thinking.budget_tokens"}}`)
					return
				}
				fmt.Fprint(w, `{"id":"msg_thinking_limit","type":"message","role":"assistant","model":"claude-test","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
			}))
			defer server.Close()
			extra := map[string]any{"thinking": map[string]any{"type": "enabled", "budget_tokens": float64(tc.budget)}}
			if tc.override != nil {
				extra["max_tokens"] = tc.override
			}
			client := NewAnthropicClient(ClientConfig{URL: server.URL, APIKey: "test-key", Model: "claude-test", ExtraBody: extra})
			request := ChatRequest{Messages: []Message{NewTextMessage("user", "Review this change.")}, MaxTokens: tc.requestMax}
			if tc.forcedTool {
				request.ToolChoice = "required"
				request.Tools = []ToolDef{{Type: "function", Function: FunctionDef{Name: "task_done", Parameters: map[string]any{"type": "object"}}}}
			}
			if _, err := client.CompletionsWithCtx(t.Context(), request); err != nil {
				t.Fatalf("CompletionsWithCtx: %v", err)
			}
			body := <-captured
			if body.MaxTokens != tc.wantMax || (body.Thinking != nil) != tc.wantThinking {
				t.Errorf("max_tokens = %d, thinking present = %t; want %d, %t", body.MaxTokens, body.Thinking != nil, tc.wantMax, tc.wantThinking)
			}
		})
	}
}
