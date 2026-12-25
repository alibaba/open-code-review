// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	anthropic "github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/openai/openai-go/v3/responses"
)

func TestNewOpenAIClient_URLNormalization(t *testing.T) {
	tests := []struct {
		name     string
		inputURL string
		wantURL  string
	}{
		{
			name:     "base URL without trailing slash",
			inputURL: "https://api.example.com/v1",
			wantURL:  "https://api.example.com/v1/chat/completions",
		},
		{
			name:     "base URL with trailing slash",
			inputURL: "https://api.example.com/v1/",
			wantURL:  "https://api.example.com/v1/chat/completions",
		},
		{
			name:     "full URL already has chat/completions",
			inputURL: "https://api.example.com/v1/chat/completions",
			wantURL:  "https://api.example.com/v1/chat/completions",
		},
		{
			name:     "full URL with trailing slash",
			inputURL: "https://api.example.com/v1/chat/completions/",
			wantURL:  "https://api.example.com/v1/chat/completions/",
		},
		{
			name:     "bare host",
			inputURL: "https://api.example.com",
			wantURL:  "https://api.example.com/chat/completions",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewOpenAIClient(ClientConfig{URL: tt.inputURL})
			if client.cfg.URL != tt.wantURL {
				t.Errorf("got URL %q, want %q", client.cfg.URL, tt.wantURL)
			}
		})
	}
}

func TestNewAnthropicClient_URLNormalization(t *testing.T) {
	tests := []struct {
		name     string
		inputURL string
		wantURL  string
	}{
		{
			name:     "bare host",
			inputURL: "https://api.anthropic.com",
			wantURL:  "https://api.anthropic.com/v1/messages",
		},
		{
			name:     "bare host with trailing slash",
			inputURL: "https://api.anthropic.com/",
			wantURL:  "https://api.anthropic.com/v1/messages",
		},
		{
			name:     "full URL already has /v1/messages",
			inputURL: "https://api.anthropic.com/v1/messages",
			wantURL:  "https://api.anthropic.com/v1/messages",
		},
		{
			name:     "full URL with trailing slash",
			inputURL: "https://api.anthropic.com/v1/messages/",
			wantURL:  "https://api.anthropic.com/v1/messages/",
		},
		{
			name:     "custom proxy base URL",
			inputURL: "https://proxy.example.com/anthropic",
			wantURL:  "https://proxy.example.com/anthropic/v1/messages",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := NewAnthropicClient(ClientConfig{URL: tt.inputURL})
			if client.cfg.URL != tt.wantURL {
				t.Errorf("got URL %q, want %q", client.cfg.URL, tt.wantURL)
			}
		})
	}
}

func TestBuildAnthropicParams_CacheControl(t *testing.T) {
	client := NewAnthropicClient(ClientConfig{URL: "https://api.anthropic.com"})

	req := ChatRequest{
		Messages: []Message{
			{Role: "system", Content: "You are a code reviewer."},
			{Role: "system", Content: "Be concise."},
			{Role: "user", Content: "Review this code."},
		},
		Tools: []ToolDef{
			{Type: "function", Function: FunctionDef{Name: "tool_a", Description: "first tool", Parameters: map[string]any{"type": "object"}}},
			{Type: "function", Function: FunctionDef{Name: "tool_b", Description: "second tool", Parameters: map[string]any{"type": "object"}}},
		},
	}

	params, err := client.buildAnthropicParams("claude-sonnet-4-20250514", req)
	if err != nil {
		t.Fatalf("buildAnthropicParams: %v", err)
	}

	t.Run("last system block has cache control", func(t *testing.T) {
		if len(params.System) < 2 {
			t.Fatalf("expected at least 2 system blocks, got %d", len(params.System))
		}
		last := params.System[len(params.System)-1]
		if last.CacheControl.Type != "ephemeral" {
			t.Errorf("last system block CacheControl.Type = %q, want %q", last.CacheControl.Type, "ephemeral")
		}
	})

	t.Run("non-last system block has no cache control", func(t *testing.T) {
		first := params.System[0]
		if first.CacheControl.Type != "" {
			t.Errorf("first system block CacheControl.Type = %q, want empty", first.CacheControl.Type)
		}
	})

	t.Run("last tool has cache control", func(t *testing.T) {
		if len(params.Tools) < 2 {
			t.Fatalf("expected at least 2 tools, got %d", len(params.Tools))
		}
		last := params.Tools[len(params.Tools)-1]
		if last.OfTool == nil {
			t.Fatal("last tool OfTool is nil")
		}
		if last.OfTool.CacheControl.Type != "ephemeral" {
			t.Errorf("last tool CacheControl.Type = %q, want %q", last.OfTool.CacheControl.Type, "ephemeral")
		}
	})

	t.Run("non-last tool has no cache control", func(t *testing.T) {
		first := params.Tools[0]
		if first.OfTool == nil {
			t.Fatal("first tool OfTool is nil")
		}
		if first.OfTool.CacheControl.Type != "" {
			t.Errorf("first tool CacheControl.Type = %q, want empty", first.OfTool.CacheControl.Type)
		}
	})

	t.Run("top-level CacheControl is not set", func(t *testing.T) {
		if params.CacheControl.Type != "" {
			t.Errorf("params.CacheControl.Type = %q, want empty", params.CacheControl.Type)
		}
	})
}

func TestBuildAnthropicParams_CacheControl_NoTools(t *testing.T) {
	client := NewAnthropicClient(ClientConfig{URL: "https://api.anthropic.com"})

	req := ChatRequest{
		Messages: []Message{
			{Role: "system", Content: "You are a planner."},
			{Role: "user", Content: "Plan the review."},
		},
	}

	params, err := client.buildAnthropicParams("claude-sonnet-4-20250514", req)
	if err != nil {
		t.Fatalf("buildAnthropicParams: %v", err)
	}

	if len(params.System) == 0 {
		t.Fatal("expected system blocks")
	}
	last := params.System[len(params.System)-1]
	if last.CacheControl.Type != "ephemeral" {
		t.Errorf("system CacheControl.Type = %q, want %q", last.CacheControl.Type, "ephemeral")
	}
	if len(params.Tools) != 0 {
		t.Errorf("expected no tools, got %d", len(params.Tools))
	}
}

func TestBuildAnthropicParams_CacheControl_NoSystem(t *testing.T) {
	client := NewAnthropicClient(ClientConfig{URL: "https://api.anthropic.com"})

	req := ChatRequest{
		Messages: []Message{
			{Role: "user", Content: "Hello"},
		},
		Tools: []ToolDef{
			{Type: "function", Function: FunctionDef{Name: "tool_a", Description: "a tool", Parameters: map[string]any{"type": "object"}}},
		},
	}

	params, err := client.buildAnthropicParams("claude-sonnet-4-20250514", req)
	if err != nil {
		t.Fatalf("buildAnthropicParams: %v", err)
	}

	if len(params.System) != 0 {
		t.Errorf("expected no system blocks, got %d", len(params.System))
	}
	if len(params.Tools) == 0 {
		t.Fatal("expected tools")
	}
	if params.Tools[0].OfTool.CacheControl.Type != "ephemeral" {
		t.Errorf("tool CacheControl.Type = %q, want %q", params.Tools[0].OfTool.CacheControl.Type, "ephemeral")
	}
}

func TestBuildAnthropicParams_DynamicCacheBreakpoint(t *testing.T) {
	client := NewAnthropicClient(ClientConfig{URL: "https://api.anthropic.com"})

	t.Run("conversation ending in tool result", func(t *testing.T) {
		req := ChatRequest{
			Messages: []Message{
				{Role: "system", Content: "You are a code reviewer."},
				{Role: "user", Content: "Review this code."},
				{
					Role:    "assistant",
					Content: "Let me check.",
					ToolCalls: []ToolCall{{
						ID:   "call_1",
						Type: "function",
						Function: FunctionCall{
							Name:      "code_comment",
							Arguments: `{}`,
						},
					}},
				},
				{Role: "tool", ToolCallID: "call_1", Content: "Successfully commented."},
			},
			Tools: []ToolDef{
				{Type: "function", Function: FunctionDef{Name: "code_comment", Description: "comment", Parameters: map[string]any{"type": "object"}}},
			},
		}

		params, err := client.buildAnthropicParams("claude-sonnet-4-20250514", req)
		if err != nil {
			t.Fatalf("buildAnthropicParams: %v", err)
		}

		last := params.Messages[len(params.Messages)-1]
		if len(last.Content) == 0 {
			t.Fatal("last message has no content blocks")
		}
		lastBlock := last.Content[len(last.Content)-1]
		if lastBlock.OfToolResult == nil {
			t.Fatal("last block is not a tool_result block")
		}
		if lastBlock.OfToolResult.CacheControl.Type != "ephemeral" {
			t.Errorf("last tool_result CacheControl.Type = %q, want %q", lastBlock.OfToolResult.CacheControl.Type, "ephemeral")
		}

		// Earlier user message stays unmarked.
		earlier := params.Messages[0]
		if len(earlier.Content) == 0 {
			t.Fatal("earlier user message has no content blocks")
		}
		earlierBlock := earlier.Content[0]
		if earlierBlock.OfText == nil {
			t.Fatal("earlier block is not a text block")
		}
		if earlierBlock.OfText.CacheControl.Type != "" {
			t.Errorf("earlier user text CacheControl.Type = %q, want empty", earlierBlock.OfText.CacheControl.Type)
		}
	})

	t.Run("conversation ending in user text", func(t *testing.T) {
		req := ChatRequest{
			Messages: []Message{
				{Role: "system", Content: "You are a planner."},
				{Role: "user", Content: "Plan the review."},
			},
		}

		params, err := client.buildAnthropicParams("claude-sonnet-4-20250514", req)
		if err != nil {
			t.Fatalf("buildAnthropicParams: %v", err)
		}

		last := params.Messages[len(params.Messages)-1]
		if len(last.Content) == 0 {
			t.Fatal("last message has no content blocks")
		}
		lastBlock := last.Content[len(last.Content)-1]
		if lastBlock.OfText == nil {
			t.Fatal("last block is not a text block")
		}
		if lastBlock.OfText.CacheControl.Type != "ephemeral" {
			t.Errorf("last user text CacheControl.Type = %q, want %q", lastBlock.OfText.CacheControl.Type, "ephemeral")
		}
	})
}

func TestBuildAnthropicParams_NullToolCallArguments(t *testing.T) {
	// Unmarshaling null resets even a preallocated map to nil.
	client := NewAnthropicClient(ClientConfig{URL: "https://api.anthropic.com"})

	tests := []struct {
		name      string
		arguments string
	}{
		{name: "null arguments", arguments: `null`},
		{name: "empty arguments", arguments: ``},
		{name: "empty object", arguments: `{}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := ChatRequest{
				Messages: []Message{
					{Role: "user", Content: "Hello"},
					{
						Role: "assistant",
						ToolCalls: []ToolCall{{
							ID:   "call_1",
							Type: "function",
							Function: FunctionCall{
								Name:      "code_comment",
								Arguments: tt.arguments,
							},
						}},
					},
				},
			}

			params, err := client.buildAnthropicParams("claude-sonnet-4-20250514", req)
			if err != nil {
				t.Fatalf("buildAnthropicParams: %v", err)
			}

			var found bool
			for _, m := range params.Messages {
				for _, b := range m.Content {
					if b.OfToolUse == nil {
						continue
					}
					found = true
					input, ok := b.OfToolUse.Input.(map[string]any)
					if !ok {
						t.Fatalf("tool_use input type = %T, want map[string]any", b.OfToolUse.Input)
					}
					if input == nil {
						t.Error("tool_use input is a nil map; API requires an object")
					}
				}
			}
			if !found {
				t.Fatal("no tool_use block found in built params")
			}
		})
	}
}

func TestAnthropicClient_UsesConfiguredXAPIKeyHeader(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "env-oauth-token")

	var gotXAPIKey string
	var gotAuthorization string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotXAPIKey = r.Header.Get("X-Api-Key")
		gotAuthorization = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id":"msg_test",
			"type":"message",
			"role":"assistant",
			"model":"claude-test",
			"content":[{"type":"text","text":"ok"}],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":1,"output_tokens":1}
		}`))
	}))
	defer server.Close()

	client := NewAnthropicClient(ClientConfig{
		URL:        server.URL + "/v1/messages",
		APIKey:     "sk-ant-api03-test",
		Model:      "claude-test",
		AuthHeader: "x-api-key",
	})

	_, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if gotXAPIKey != "sk-ant-api03-test" {
		t.Errorf("X-Api-Key = %q, want %q", gotXAPIKey, "sk-ant-api03-test")
	}
	if gotAuthorization != "" {
		t.Errorf("Authorization = %q, want empty", gotAuthorization)
	}
}

func TestAnthropicClient_UsesConfiguredAuthorizationHeader(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "env-api-key")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "")

	var gotXAPIKey string
	var gotAuthorization string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotXAPIKey = r.Header.Get("X-Api-Key")
		gotAuthorization = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id":"msg_test",
			"type":"message",
			"role":"assistant",
			"model":"claude-test",
			"content":[{"type":"text","text":"ok"}],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":1,"output_tokens":1}
		}`))
	}))
	defer server.Close()

	client := NewAnthropicClient(ClientConfig{
		URL:        server.URL + "/v1/messages",
		APIKey:     "oauth-token",
		Model:      "claude-test",
		AuthHeader: "authorization",
	})

	_, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if gotAuthorization != "Bearer oauth-token" {
		t.Errorf("Authorization = %q, want %q", gotAuthorization, "Bearer oauth-token")
	}
	if gotXAPIKey != "" {
		t.Errorf("X-Api-Key = %q, want empty", gotXAPIKey)
	}
}

func TestAnthropicClient_DefaultsToAuthorizationHeader(t *testing.T) {
	var gotXAPIKey string
	var gotAuthorization string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotXAPIKey = r.Header.Get("X-Api-Key")
		gotAuthorization = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id":"msg_test",
			"type":"message",
			"role":"assistant",
			"model":"claude-test",
			"content":[{"type":"text","text":"ok"}],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":1,"output_tokens":1}
		}`))
	}))
	defer server.Close()

	client := NewAnthropicClient(ClientConfig{
		URL:    server.URL + "/v1/messages",
		APIKey: "oauth-token",
		Model:  "claude-test",
	})

	_, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if gotAuthorization != "Bearer oauth-token" {
		t.Errorf("Authorization = %q, want %q", gotAuthorization, "Bearer oauth-token")
	}
	if gotXAPIKey != "" {
		t.Errorf("X-Api-Key = %q, want empty", gotXAPIKey)
	}
}

func TestAnthropicClient_ExtraHeadersSent(t *testing.T) {
	var gotCustomHeader string
	var gotOrgID string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCustomHeader = r.Header.Get("X-Custom-Header")
		gotOrgID = r.Header.Get("X-Org-ID")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id":"msg_test",
			"type":"message",
			"role":"assistant",
			"model":"claude-test",
			"content":[{"type":"text","text":"ok"}],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":1,"output_tokens":1}
		}`))
	}))
	defer server.Close()

	client := NewAnthropicClient(ClientConfig{
		URL:    server.URL + "/v1/messages",
		APIKey: "test-key",
		Model:  "claude-test",
		ExtraHeaders: map[string]string{
			"X-Custom-Header": "custom-val",
			"X-Org-ID":        "org-abc",
		},
	})

	_, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if gotCustomHeader != "custom-val" {
		t.Errorf("X-Custom-Header = %q, want %q", gotCustomHeader, "custom-val")
	}
	if gotOrgID != "org-abc" {
		t.Errorf("X-Org-ID = %q, want %q", gotOrgID, "org-abc")
	}
}

func TestOpenAIClient_ExtraHeadersSent(t *testing.T) {
	var gotCustomHeader string
	var gotOrgID string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCustomHeader = r.Header.Get("X-Custom-Header")
		gotOrgID = r.Header.Get("X-Org-ID")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id":"chatcmpl-test",
			"object":"chat.completion",
			"model":"gpt-test",
			"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}
		}`))
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:    server.URL + "/v1",
		APIKey: "test-key",
		Model:  "gpt-test",
		ExtraHeaders: map[string]string{
			"X-Custom-Header": "custom-val",
			"X-Org-ID":        "org-abc",
		},
	})

	_, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if gotCustomHeader != "custom-val" {
		t.Errorf("X-Custom-Header = %q, want %q", gotCustomHeader, "custom-val")
	}
	if gotOrgID != "org-abc" {
		t.Errorf("X-Org-ID = %q, want %q", gotOrgID, "org-abc")
	}
}

func TestOpenAIClient_RetriesTruncatedResponse(t *testing.T) {
	const responseBody = `{
		"id":"chatcmpl-retry",
		"object":"chat.completion",
		"model":"gpt-retry",
		"choices":[{"index":0,"message":{"role":"assistant","content":"recovered"},"finish_reason":"stop"}]
	}`

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if request == 1 {
			w.Header().Set("Content-Length", fmt.Sprint(len(responseBody)))
			_, _ = fmt.Fprint(w, responseBody[:len(responseBody)/2])
			return
		}
		_, _ = fmt.Fprint(w, responseBody)
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:    server.URL + "/v1",
		APIKey: "test-key",
		Model:  "gpt-retry",
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2", got)
	}
	if got := resp.Content(); got != "recovered" {
		t.Errorf("Content() = %q, want %q", got, "recovered")
	}
}

func TestOpenAIClient_StopsAfterSecondTruncatedResponse(t *testing.T) {
	const responseBody = `{
		"id":"chatcmpl-truncated",
		"object":"chat.completion",
		"model":"gpt-retry",
		"choices":[{"index":0,"message":{"role":"assistant","content":"incomplete"},"finish_reason":"stop"}]
	}`

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", fmt.Sprint(len(responseBody)))
		_, _ = fmt.Fprint(w, responseBody[:len(responseBody)/2])
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:    server.URL + "/v1",
		APIKey: "test-key",
		Model:  "gpt-retry",
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if resp != nil {
		t.Fatalf("response = %#v, want nil", resp)
	}
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("error = %v, want io.ErrUnexpectedEOF", err)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2", got)
	}
}

func TestOpenAIClient_DoesNotRetryNonRetryableError(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprint(w, `{"error":{"message":"invalid request","type":"invalid_request_error"}}`)
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:    server.URL + "/v1",
		APIKey: "test-key",
		Model:  "gpt-test",
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if resp != nil {
		t.Fatalf("response = %#v, want nil", resp)
	}
	if err == nil {
		t.Fatal("error = nil, want API error")
	}
	if !strings.Contains(err.Error(), "invalid request") {
		t.Fatalf("error = %v, want error containing %q", err, "invalid request")
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
}

func TestOpenAIClient_DoesNotRetryTruncatedResponseAfterCancellation(t *testing.T) {
	const responseBody = `{
		"id":"chatcmpl-canceled",
		"object":"chat.completion",
		"model":"gpt-retry",
		"choices":[{"index":0,"message":{"role":"assistant","content":"incomplete"},"finish_reason":"stop"}]
	}`

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", fmt.Sprint(len(responseBody)))
		_, _ = fmt.Fprint(w, responseBody[:len(responseBody)/2])
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		cancel()
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:    server.URL + "/v1",
		APIKey: "test-key",
		Model:  "gpt-retry",
	})

	resp, err := client.CompletionsWithCtx(ctx, ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if resp != nil {
		t.Fatalf("response = %#v, want nil", resp)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
}

func writeOpenAISSE(t *testing.T, w http.ResponseWriter, events ...string) {
	t.Helper()

	w.Header().Set("Content-Type", "text/event-stream")
	flusher, ok := w.(http.Flusher)
	if !ok {
		t.Error("response writer does not support flushing")
		return
	}

	for _, event := range events {
		if _, err := fmt.Fprintf(w, "data: %s\n\n", event); err != nil {
			t.Errorf("write SSE event: %v", err)
			return
		}
		flusher.Flush()
	}

	if _, err := fmt.Fprint(w, "data: [DONE]\n\n"); err != nil {
		t.Errorf("write SSE done event: %v", err)
		return
	}
	flusher.Flush()
}

func TestOpenAIClient_StreamOnlyGateway(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request body: %v", err)
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}

		stream, ok := body["stream"].(bool)
		if !ok || !stream {
			t.Errorf("stream = %#v, want boolean true", body["stream"])
			http.Error(w, "streaming required", http.StatusBadRequest)
			return
		}
		if body["vendor_flag"] != "keep-me" {
			t.Errorf("vendor_flag = %#v, want %q", body["vendor_flag"], "keep-me")
			http.Error(w, "vendor flag required", http.StatusBadRequest)
			return
		}
		if got := r.Header.Get("X-Test-Header"); got != "streaming" {
			t.Errorf("X-Test-Header = %q, want %q", got, "streaming")
			http.Error(w, "test header required", http.StatusBadRequest)
			return
		}

		writeOpenAISSE(t, w,
			`{"id":"chatcmpl-stream","object":"chat.completion.chunk","created":1,"model":"gpt-stream","choices":[{"index":0,"delta":{"role":"assistant","content":"hel"},"finish_reason":null}]}`,
			`{"id":"chatcmpl-stream","object":"chat.completion.chunk","created":1,"model":"gpt-stream","choices":[{"index":0,"delta":{"content":"lo"},"finish_reason":null}]}`,
			`{"id":"chatcmpl-stream","object":"chat.completion.chunk","created":1,"model":"gpt-stream","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		)
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:    server.URL + "/v1",
		APIKey: "test-key",
		Model:  "gpt-stream",
		ExtraBody: map[string]any{
			"stream":      true,
			"vendor_flag": "keep-me",
		},
		ExtraHeaders: map[string]string{
			"X-Test-Header": "streaming",
		},
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if resp.ID != "chatcmpl-stream" {
		t.Errorf("ID = %q, want %q", resp.ID, "chatcmpl-stream")
	}
	if resp.Model != "gpt-stream" {
		t.Errorf("Model = %q, want %q", resp.Model, "gpt-stream")
	}
	if len(resp.Choices) != 1 {
		t.Fatalf("Choices length = %d, want 1", len(resp.Choices))
	}
	if resp.Choices[0].Message.Content == nil || *resp.Choices[0].Message.Content != "hello" {
		t.Errorf("content = %#v, want %q", resp.Choices[0].Message.Content, "hello")
	}
	if resp.Choices[0].FinishReason != "stop" {
		t.Errorf("finish reason = %q, want %q", resp.Choices[0].FinishReason, "stop")
	}
}

// TestOpenAIClient_StreamingRequestsUsageByDefault verifies that streaming
// requests ask for the final usage chunk via stream_options.include_usage
// when the provider config does not set stream_options itself.
// OpenAI-compatible servers omit usage from streams unless asked, silently
// losing token accounting for every streamed request.
func TestOpenAIClient_StreamingRequestsUsageByDefault(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request body: %v", err)
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}

		streamOptions, ok := body["stream_options"].(map[string]any)
		if !ok || streamOptions["include_usage"] != true {
			t.Errorf("stream_options = %#v, want include_usage true", body["stream_options"])
			http.Error(w, "usage request required", http.StatusBadRequest)
			return
		}

		writeOpenAISSE(t, w,
			`{"id":"chatcmpl-usage","object":"chat.completion.chunk","created":1,"model":"gpt-stream","choices":[{"index":0,"delta":{"role":"assistant","content":"hi"},"finish_reason":null}]}`,
			`{"id":"chatcmpl-usage","object":"chat.completion.chunk","created":1,"model":"gpt-stream","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
			`{"id":"chatcmpl-usage","object":"chat.completion.chunk","created":1,"model":"gpt-stream","choices":[],"usage":{"prompt_tokens":12,"completion_tokens":3,"total_tokens":15}}`,
		)
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:       server.URL + "/v1",
		APIKey:    "test-key",
		Model:     "gpt-stream",
		ExtraBody: map[string]any{"stream": true},
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if resp.Usage == nil {
		t.Fatal("Usage = nil, want usage from the final stream chunk")
	}
	if resp.Usage.PromptTokens != 12 || resp.Usage.CompletionTokens != 3 || resp.Usage.TotalTokens != 15 {
		t.Errorf("Usage = %+v, want prompt 12 / completion 3 / total 15", resp.Usage)
	}
}

// TestOpenAIClient_StreamOptionsConfigOverrides verifies the
// extra_body.stream_options states: an explicit include_usage value is
// respected, an object configuring only unrelated options keeps the usage
// default merged in, an explicit null suppresses the field entirely (for
// gateways that reject stream_options), and non-streaming requests never
// carry the field regardless of config.
func TestOpenAIClient_StreamOptionsConfigOverrides(t *testing.T) {
	tests := []struct {
		name       string
		extraBody  map[string]any
		want       any
		wantAbsent bool
	}{
		{
			name:      "explicit include_usage false is respected",
			extraBody: map[string]any{"stream": true, "stream_options": map[string]any{"include_usage": false}},
			want:      map[string]any{"include_usage": false},
		},
		{
			name:      "unrelated option keeps the usage default",
			extraBody: map[string]any{"stream": true, "stream_options": map[string]any{"continuous_usage_stats": true}},
			want:      map[string]any{"continuous_usage_stats": true, "include_usage": true},
		},
		{
			name:       "explicit null suppresses field",
			extraBody:  map[string]any{"stream": true, "stream_options": nil},
			wantAbsent: true,
		},
		{
			name:       "non-streaming never sends stream_options",
			extraBody:  map[string]any{"stream_options": map[string]any{"include_usage": true}},
			wantAbsent: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			streaming, _ := tt.extraBody["stream"].(bool)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode request body: %v", err)
					http.Error(w, "invalid request body", http.StatusBadRequest)
					return
				}

				value, present := body["stream_options"]
				if tt.wantAbsent {
					if present {
						t.Errorf("stream_options = %#v, want absent", value)
					}
				} else if !reflect.DeepEqual(value, tt.want) {
					t.Errorf("stream_options = %#v, want %#v", value, tt.want)
				}

				if streaming {
					writeOpenAISSE(t, w,
						`{"id":"chatcmpl-s","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"role":"assistant","content":"ok"},"finish_reason":null}]}`,
						`{"id":"chatcmpl-s","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
					)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"id":"chatcmpl-n","object":"chat.completion","created":1,"model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
			}))
			defer server.Close()

			client := NewOpenAIClient(ClientConfig{
				URL:       server.URL + "/v1",
				APIKey:    "test-key",
				Model:     "m",
				ExtraBody: tt.extraBody,
			})

			if _, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
				Messages: []Message{{Role: "user", Content: "ping"}},
			}); err != nil {
				t.Fatalf("CompletionsWithCtx: %v", err)
			}
		})
	}
}

// Chat.Completions.New expects JSON, not SSE. Gateways that stream by
// default need an explicit false; non-boolean stream values are unsafe.
func TestOpenAIClient_NonStreamingRequestDropsStreamField(t *testing.T) {
	tests := []struct {
		name       string
		value      any
		wantStream bool
	}{
		{name: "missing"},
		{name: "boolean false", value: false, wantStream: true},
		{name: "string true", value: "true"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode request body: %v", err)
					http.Error(w, "invalid request body", http.StatusBadRequest)
					return
				}

				stream, present := body["stream"]
				if tt.wantStream {
					if !present || stream != false {
						t.Errorf("stream = %v (present %v), want false", stream, present)
					}
				} else if present {
					t.Errorf("stream field should NOT be present in non-streaming request body, got %v", stream)
				}

				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprint(w, `{
					"id":"chatcmpl-json",
					"object":"chat.completion",
					"model":"gpt-json",
					"choices":[{"index":0,"message":{"role":"assistant","content":"json"},"finish_reason":"stop"}]
				}`)
			}))
			defer server.Close()

			var extraBody map[string]any
			if tt.value != nil {
				extraBody = map[string]any{"stream": tt.value}
			}
			client := NewOpenAIClient(ClientConfig{
				URL:       server.URL + "/v1",
				APIKey:    "test-key",
				Model:     "gpt-json",
				ExtraBody: extraBody,
			})

			resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
				Messages: []Message{{Role: "user", Content: "ping"}},
			})
			if err != nil {
				t.Fatalf("CompletionsWithCtx: %v", err)
			}
			if got := resp.Content(); got != "json" {
				t.Errorf("content = %q, want %q", got, "json")
			}
		})
	}
}

func TestOpenAIClient_StreamingToolCall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeOpenAISSE(t, w,
			`{"id":"chatcmpl-tools","object":"chat.completion.chunk","created":1,"model":"gpt-tools","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_weather","type":"function","function":{"name":"get_","arguments":"{\"city\":"}}]},"finish_reason":null}]}`,
			`{"id":"chatcmpl-tools","object":"chat.completion.chunk","created":1,"model":"gpt-tools","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"name":"weather","arguments":"\"Paris\"}"}}]},"finish_reason":null}]}`,
			`{"id":"chatcmpl-tools","object":"chat.completion.chunk","created":1,"model":"gpt-tools","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
		)
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:       server.URL + "/v1",
		APIKey:    "test-key",
		Model:     "gpt-tools",
		ExtraBody: map[string]any{"stream": true},
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "weather"}},
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	toolCalls := resp.ToolCalls()
	if len(toolCalls) != 1 {
		t.Fatalf("ToolCalls length = %d, want 1", len(toolCalls))
	}
	toolCall := toolCalls[0]
	if toolCall.ID != "call_weather" {
		t.Errorf("ToolCall ID = %q, want %q", toolCall.ID, "call_weather")
	}
	if toolCall.Type != "function" {
		t.Errorf("ToolCall type = %q, want %q", toolCall.Type, "function")
	}
	if toolCall.Function.Name != "get_weather" {
		t.Errorf("ToolCall function name = %q, want %q", toolCall.Function.Name, "get_weather")
	}
	if toolCall.Function.Arguments != `{"city":"Paris"}` {
		t.Errorf("ToolCall arguments = %q, want %q", toolCall.Function.Arguments, `{"city":"Paris"}`)
	}
	if len(resp.Choices) != 1 {
		t.Fatalf("Choices length = %d, want 1", len(resp.Choices))
	}
	if resp.Choices[0].FinishReason != "tool_calls" {
		t.Errorf("finish reason = %q, want %q", resp.Choices[0].FinishReason, "tool_calls")
	}
}

func TestOpenAIClient_StreamingError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeOpenAISSE(t, w, `{"error":{"message":"upstream stream failed","type":"server_error"}}`)
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:       server.URL + "/v1",
		APIKey:    "test-key",
		Model:     "gpt-stream",
		ExtraBody: map[string]any{"stream": true},
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if resp != nil {
		t.Fatalf("response = %#v, want nil", resp)
	}
	if err == nil || !strings.Contains(err.Error(), "upstream stream failed") {
		t.Fatalf("error = %v, want error containing %q", err, "upstream stream failed")
	}
}

func TestOpenAIClient_StreamingCancellation(t *testing.T) {
	chunkWritten := make(chan struct{}, 1)
	handlerErr := make(chan error, 1)
	reportHandlerError := func(err error) {
		select {
		case handlerErr <- err:
		default:
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			reportHandlerError(errors.New("response writer does not support flushing"))
			return
		}
		if _, err := fmt.Fprint(w, `data: {"id":"chatcmpl-cancel","object":"chat.completion.chunk","created":1,"model":"gpt-stream","choices":[{"index":0,"delta":{"role":"assistant","content":"partial"},"finish_reason":null}]}

`); err != nil {
			reportHandlerError(fmt.Errorf("write SSE event: %w", err))
			return
		}
		flusher.Flush()
		select {
		case chunkWritten <- struct{}{}:
		default:
		}
		<-r.Context().Done()
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:       server.URL + "/v1",
		APIKey:    "test-key",
		Model:     "gpt-stream",
		ExtraBody: map[string]any{"stream": true},
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	type result struct {
		resp *ChatResponse
		err  error
	}
	resultCh := make(chan result, 1)
	go func() {
		resp, err := client.CompletionsWithCtx(ctx, ChatRequest{
			Messages: []Message{{Role: "user", Content: "ping"}},
		})
		resultCh <- result{resp: resp, err: err}
	}()

	select {
	case <-chunkWritten:
		cancel()
	case err := <-handlerErr:
		cancel()
		t.Fatalf("stream handler: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for streamed chunk")
	}

	select {
	case got := <-resultCh:
		if got.resp != nil {
			t.Fatalf("response = %#v, want nil", got.resp)
		}
		if !errors.Is(got.err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", got.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("streaming cancellation deadlocked")
	}
}

func TestOpenAIClient_StreamingInconsistentChunks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeOpenAISSE(t, w,
			`{"id":"chatcmpl-one","object":"chat.completion.chunk","created":1,"model":"gpt-stream","choices":[{"index":0,"delta":{"role":"assistant","content":"one"},"finish_reason":null}]}`,
			`{"id":"chatcmpl-two","object":"chat.completion.chunk","created":1,"model":"gpt-stream","choices":[{"index":0,"delta":{"content":"two"},"finish_reason":"stop"}]}`,
		)
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:       server.URL + "/v1",
		APIKey:    "test-key",
		Model:     "gpt-stream",
		ExtraBody: map[string]any{"stream": true},
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if resp != nil {
		t.Fatalf("response = %#v, want nil", resp)
	}
	if err == nil || !strings.Contains(err.Error(), "inconsistent chunks") {
		t.Fatalf("error = %v, want error containing %q", err, "inconsistent chunks")
	}
}

func TestOpenAIClient_StreamingUsage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request body: %v", err)
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}

		streamOptions, ok := body["stream_options"].(map[string]any)
		if !ok {
			t.Errorf("stream_options = %#v, want object", body["stream_options"])
			http.Error(w, "stream options required", http.StatusBadRequest)
			return
		}
		includeUsage, ok := streamOptions["include_usage"].(bool)
		if !ok || !includeUsage {
			t.Errorf("stream_options.include_usage = %#v, want boolean true", streamOptions["include_usage"])
			http.Error(w, "streaming usage required", http.StatusBadRequest)
			return
		}

		writeOpenAISSE(t, w,
			`{"id":"chatcmpl-usage","object":"chat.completion.chunk","created":1,"model":"gpt-usage","choices":[{"index":0,"delta":{"role":"assistant","content":"ok"},"finish_reason":null}],"usage":null}`,
			`{"id":"chatcmpl-usage","object":"chat.completion.chunk","created":1,"model":"gpt-usage","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":null}`,
			`{"id":"chatcmpl-usage","object":"chat.completion.chunk","created":1,"model":"gpt-usage","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":3,"total_tokens":13,"prompt_tokens_details":{"cached_tokens":4}}}`,
		)
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:    server.URL + "/v1",
		APIKey: "test-key",
		Model:  "gpt-usage",
		ExtraBody: map[string]any{
			"stream": true,
			"stream_options": map[string]any{
				"include_usage": true,
			},
		},
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if resp.Usage == nil {
		t.Fatal("Usage = nil, want token usage")
	}
	if resp.Usage.PromptTokens != 10 {
		t.Errorf("PromptTokens = %d, want 10", resp.Usage.PromptTokens)
	}
	if resp.Usage.CompletionTokens != 3 {
		t.Errorf("CompletionTokens = %d, want 3", resp.Usage.CompletionTokens)
	}
	if resp.Usage.TotalTokens != 13 {
		t.Errorf("TotalTokens = %d, want 13", resp.Usage.TotalTokens)
	}
	if resp.Usage.CacheReadTokens != 4 {
		t.Errorf("CacheReadTokens = %d, want 4", resp.Usage.CacheReadTokens)
	}
}

func TestOpenAIClient_StreamingReasoningContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeOpenAISSE(t, w,
			`{"id":"chatcmpl-reasoning","object":"chat.completion.chunk","created":1,"model":"gpt-reasoning","choices":[{"index":0,"delta":{"role":"assistant","reasoning_content":"first "},"finish_reason":null}]}`,
			`{"id":"chatcmpl-reasoning","object":"chat.completion.chunk","created":1,"model":"gpt-reasoning","choices":[{"index":0,"delta":{"reasoning_content":"second","content":"answer"},"finish_reason":null}]}`,
			`{"id":"chatcmpl-reasoning","object":"chat.completion.chunk","created":1,"model":"gpt-reasoning","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		)
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:       server.URL + "/v1",
		APIKey:    "test-key",
		Model:     "gpt-reasoning",
		ExtraBody: map[string]any{"stream": true},
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if len(resp.Choices) != 1 {
		t.Fatalf("Choices length = %d, want 1", len(resp.Choices))
	}
	if got := resp.Choices[0].Message.ReasoningContent; got != "first second" {
		t.Errorf("ReasoningContent = %q, want %q", got, "first second")
	}
	if resp.Choices[0].Message.Content == nil || *resp.Choices[0].Message.Content != "answer" {
		t.Errorf("Content = %#v, want %q", resp.Choices[0].Message.Content, "answer")
	}
}

func TestOpenAIClient_StreamingIncomplete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeOpenAISSE(t, w,
			`{"id":"chatcmpl-incomplete","object":"chat.completion.chunk","created":1,"model":"gpt-stream","choices":[{"index":0,"delta":{"role":"assistant","content":"partial"},"finish_reason":null}]}`,
		)
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:       server.URL + "/v1",
		APIKey:    "test-key",
		Model:     "gpt-stream",
		ExtraBody: map[string]any{"stream": true},
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if resp != nil {
		t.Fatalf("response = %#v, want nil", resp)
	}
	if err == nil || !strings.Contains(err.Error(), "ended before choice 0 finished") {
		t.Fatalf("error = %v, want error containing %q", err, "ended before choice 0 finished")
	}
}

func TestOpenAIClient_StreamingNoChoices(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeOpenAISSE(t, w,
			`{"id":"chatcmpl-empty","object":"chat.completion.chunk","created":1,"model":"gpt-stream","choices":[],"usage":{"prompt_tokens":1,"completion_tokens":0,"total_tokens":1}}`,
		)
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:       server.URL + "/v1",
		APIKey:    "test-key",
		Model:     "gpt-stream",
		ExtraBody: map[string]any{"stream": true},
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if resp != nil {
		t.Fatalf("response = %#v, want nil", resp)
	}
	if err == nil || !strings.Contains(err.Error(), "contained no choices") {
		t.Fatalf("error = %v, want error containing %q", err, "contained no choices")
	}
}

func TestAnthropicClient_NoExtraHeadersWhenEmpty(t *testing.T) {
	var customHeaders http.Header

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		customHeaders = r.Header.Clone()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id":"msg_test",
			"type":"message",
			"role":"assistant",
			"model":"claude-test",
			"content":[{"type":"text","text":"ok"}],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":1,"output_tokens":1}
		}`))
	}))
	defer server.Close()

	client := NewAnthropicClient(ClientConfig{
		URL:    server.URL + "/v1/messages",
		APIKey: "test-key",
		Model:  "claude-test",
	})

	_, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	for k := range customHeaders {
		if k == "X-Custom-Header" || k == "X-Org-Id" {
			t.Errorf("unexpected custom header %q sent", k)
		}
	}
}

// True and non-boolean stream values must not request SSE while Messages.New
// expects JSON. Other extra_body keys must still be forwarded.
func TestAnthropicClient_ExtraBodyStreamDropped(t *testing.T) {
	testCases := []struct {
		name  string
		value any
	}{
		{name: "boolean true", value: true},
		{name: "string true", value: "true"},
		{name: "string false", value: "false"},
		{name: "null", value: nil},
		{name: "number", value: 1},
		{name: "object", value: map[string]any{}},
		{name: "array", value: []any{}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(test *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					test.Errorf("decode request body: %v", err)
					http.Error(writer, "invalid request body", http.StatusBadRequest)
					return
				}
				if value, present := body["stream"]; present {
					test.Errorf("request body should NOT contain a stream field, got %v", value)
				}
				if body["keep_me"] != "yes" {
					test.Errorf("other extra_body keys must still be forwarded; keep_me = %v", body["keep_me"])
				}

				writer.Header().Set("Content-Type", "application/json")
				_, _ = writer.Write([]byte(`{
					"id":"msg_stream_test",
					"type":"message",
					"role":"assistant",
					"model":"claude-test",
					"content":[{"type":"text","text":"ok"}],
					"stop_reason":"end_turn",
					"usage":{"input_tokens":1,"output_tokens":1}
				}`))
			}))
			defer server.Close()

			client := NewAnthropicClient(ClientConfig{
				URL:    server.URL + "/v1/messages",
				APIKey: "test-key",
				Model:  "claude-test",
				ExtraBody: map[string]any{
					"stream":               testCase.value,
					"keep_me":              "yes",
					"temperature_override": 0.1,
				},
			})

			resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
				Messages:  []Message{{Role: "user", Content: "hi"}},
				MaxTokens: 64,
			})
			if err != nil {
				test.Fatalf("CompletionsWithCtx: %v", err)
			}
			if resp.Content() != "ok" {
				test.Errorf("Content() = %q, want %q", resp.Content(), "ok")
			}
		})
	}
}

func TestAnthropicClient_ExtraBodyStreamFalseForwarded(t *testing.T) {
	var gotBody map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"msg_stream_false_test",
			"type":"message",
			"role":"assistant",
			"model":"claude-test",
			"content":[{"type":"text","text":"ok"}],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":1,"output_tokens":1}
		}`))
	}))
	defer server.Close()

	client := NewAnthropicClient(ClientConfig{
		URL:    server.URL + "/v1/messages",
		APIKey: "test-key",
		Model:  "claude-test",
		ExtraBody: map[string]any{
			"stream": false,
		},
	})

	if _, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "hi"}},
		MaxTokens: 64,
	}); err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}

	if got, present := gotBody["stream"]; !present || got != false {
		t.Errorf("stream = %v (present %v), want false", got, present)
	}
}

// TestAnthropicClient_ExtraBodyThinkingDroppedWithForcedToolChoice verifies
// that extra_body.thinking — the supported way to turn on extended thinking
// today, see the CompletionsWithCtx comment — is dropped for a request whose
// ToolChoice is "required". The Anthropic API rejects extended thinking
// together with a forced tool_choice, and ExtraBody is a client-wide setting
// forwarded to every request regardless of task, so a provider config that
// enables thinking for the main review loop (ToolChoice "auto") must not
// break ReviewFilterTask's forced single-shot tool call. Other requests
// (ToolChoice "auto" or unset) must still get it forwarded.
func TestAnthropicClient_ExtraBodyThinkingDroppedWithForcedToolChoice(t *testing.T) {
	var gotBody map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"msg_thinking_test",
			"type":"message",
			"role":"assistant",
			"model":"claude-test",
			"content":[{"type":"text","text":"ok"}],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":1,"output_tokens":1}
		}`))
	}))
	defer server.Close()

	client := NewAnthropicClient(ClientConfig{
		URL:    server.URL + "/v1/messages",
		APIKey: "test-key",
		Model:  "claude-test",
		ExtraBody: map[string]any{
			"thinking": map[string]any{"type": "enabled", "budget_tokens": 10000},
		},
	})

	if _, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:   []Message{{Role: "user", Content: "hi"}},
		MaxTokens:  64,
		ToolChoice: "required",
	}); err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if _, present := gotBody["thinking"]; present {
		t.Errorf("thinking must be dropped for a forced tool_choice request, got %v", gotBody["thinking"])
	}

	gotBody = nil
	if _, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:   []Message{{Role: "user", Content: "hi"}},
		MaxTokens:  20000, // > budget_tokens (10000), so only ToolChoice is under test here
		ToolChoice: "auto",
	}); err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if gotBody["thinking"] == nil {
		t.Error("thinking must still be forwarded for a non-forced tool_choice request")
	}
}

// TestAnthropicClient_ExtraBodyThinkingDroppedWhenBudgetExceedsMaxTokens
// guards the real failure this reproduces: a provider config's
// extra_body.thinking.budget_tokens is a single client-wide value, but
// MaxTokens varies per call (see internal/agent/grouping.go's grouping call,
// which had a hardcoded MaxTokens: 4096 well under a typical thinking
// budget). The API rejects the request outright when budget_tokens isn't
// strictly less than max_tokens ("max_tokens must be greater than
// thinking.budget_tokens") — dropping thinking for that one call is safer
// than letting an unrelated small-output task fail.
func TestAnthropicClient_ExtraBodyThinkingDroppedWhenBudgetExceedsMaxTokens(t *testing.T) {
	var gotBody map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"msg_thinking_budget_test",
			"type":"message",
			"role":"assistant",
			"model":"claude-test",
			"content":[{"type":"text","text":"ok"}],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":1,"output_tokens":1}
		}`))
	}))
	defer server.Close()

	client := NewAnthropicClient(ClientConfig{
		URL:    server.URL + "/v1/messages",
		APIKey: "test-key",
		Model:  "claude-test",
		ExtraBody: map[string]any{
			"thinking": map[string]any{"type": "enabled", "budget_tokens": float64(10000)},
		},
	})

	// budget_tokens (10000) >= MaxTokens (4096): must be dropped.
	if _, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "hi"}},
		MaxTokens: 4096,
	}); err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if _, present := gotBody["thinking"]; present {
		t.Errorf("thinking must be dropped when budget_tokens >= MaxTokens, got %v", gotBody["thinking"])
	}

	// budget_tokens (10000) < MaxTokens (32000): must be forwarded.
	gotBody = nil
	if _, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "hi"}},
		MaxTokens: 32000,
	}); err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if gotBody["thinking"] == nil {
		t.Error("thinking must still be forwarded when budget_tokens < MaxTokens")
	}
}

// newOpenAITestServer returns an httptest server that captures each request's headers
// and JSON body and responds with a minimal valid chat completion.
func newOpenAITestServer(gotHeaders *http.Header, gotBody *map[string]any) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gotHeaders != nil {
			*gotHeaders = r.Header.Clone()
		}
		if gotBody != nil {
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, gotBody)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id":"chatcmpl-test",
			"object":"chat.completion",
			"model":"gpt-test",
			"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}
		}`))
	}))
}

func TestOpenAIClient_SessionKeyExpandedInExtraHeaders(t *testing.T) {
	var gotHeaders http.Header
	server := newOpenAITestServer(&gotHeaders, nil)
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:        server.URL + "/v1",
		APIKey:     "test-key",
		Model:      "gpt-test",
		SessionKey: "sess-abc",
		ExtraHeaders: map[string]string{
			"x-session-affinity": "{ocr_session_key}",
		},
	})

	_, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if got := gotHeaders.Get("X-Session-Affinity"); got != "sess-abc" {
		t.Errorf("x-session-affinity = %q, want %q", got, "sess-abc")
	}
}

func TestOpenAIClient_SessionKeyExpandedInExtraBody(t *testing.T) {
	var gotBody map[string]any
	server := newOpenAITestServer(nil, &gotBody)
	defer server.Close()

	// The documented recipe for OpenAI prompt caching: route the session key into prompt_cache_key via extra_body.
	client := NewOpenAIClient(ClientConfig{
		URL:        server.URL + "/v1",
		APIKey:     "test-key",
		Model:      "gpt-test",
		SessionKey: "sess-abc",
		ExtraBody:  map[string]any{"prompt_cache_key": "{ocr_session_key}"},
	})

	_, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if got := gotBody["prompt_cache_key"]; got != "sess-abc" {
		t.Errorf("prompt_cache_key = %v, want %q", got, "sess-abc")
	}
}

func TestOpenAIClient_NoInjectionWithoutPlaceholder(t *testing.T) {
	var gotBody map[string]any
	server := newOpenAITestServer(nil, &gotBody)
	defer server.Close()

	// Without an {ocr_session_key} placeholder anywhere,
	// OCR must not add any session-related field to the request.
	client := NewOpenAIClient(ClientConfig{
		URL:    server.URL + "/v1",
		APIKey: "test-key",
		Model:  "gpt-test",
	})

	_, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if _, ok := gotBody["prompt_cache_key"]; ok {
		t.Errorf("prompt_cache_key = %v, want absent without explicit configuration", gotBody["prompt_cache_key"])
	}
}

func TestOpenAIClient_SessionKeyGeneratedWhenEmpty(t *testing.T) {
	var gotHeaders http.Header
	server := newOpenAITestServer(&gotHeaders, nil)
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:    server.URL + "/v1",
		APIKey: "test-key",
		Model:  "gpt-test",
		ExtraHeaders: map[string]string{
			"x-session-affinity": "{ocr_session_key}",
		},
	})

	_, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	got := gotHeaders.Get("X-Session-Affinity")
	if got == "" || got == "{ocr_session_key}" {
		t.Errorf("x-session-affinity = %q, want an auto-generated session key", got)
	}
}

func TestAnthropicClient_SessionKeyExpandedInExtraHeadersAndBody(t *testing.T) {
	var gotAffinity string
	var gotBody map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAffinity = r.Header.Get("x-session-affinity")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id":"msg_test",
			"type":"message",
			"role":"assistant",
			"model":"claude-test",
			"content":[{"type":"text","text":"ok"}],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":1,"output_tokens":1}
		}`))
	}))
	defer server.Close()

	client := NewAnthropicClient(ClientConfig{
		URL:        server.URL + "/v1/messages",
		APIKey:     "test-key",
		Model:      "claude-test",
		SessionKey: "sess-xyz",
		ExtraHeaders: map[string]string{
			"x-session-affinity": "{ocr_session_key}",
		},
		ExtraBody: map[string]any{"cache_key": "{ocr_session_key}"},
	})

	_, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if gotAffinity != "sess-xyz" {
		t.Errorf("x-session-affinity = %q, want %q", gotAffinity, "sess-xyz")
	}
	if got := gotBody["cache_key"]; got != "sess-xyz" {
		t.Errorf("cache_key = %v, want %q", got, "sess-xyz")
	}
}

func TestNewLLMClient_ExpandsSessionKeyInExtraBody(t *testing.T) {
	var gotBody map[string]any
	server := newOpenAITestServer(nil, &gotBody)
	defer server.Close()

	client := NewLLMClient(ResolvedEndpoint{
		URL:       server.URL + "/v1",
		Token:     "test-key",
		Model:     "gpt-test",
		Protocol:  "openai",
		ExtraBody: map[string]any{"prompt_cache_key": "{ocr_session_key}"},
	}, nil, nil)

	ctx := ContextWithSessionKey(context.Background(), "sess-from-run")
	_, err := client.CompletionsWithCtx(ctx, ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if got := gotBody["prompt_cache_key"]; got != "sess-from-run" {
		t.Errorf("prompt_cache_key = %v, want %q", got, "sess-from-run")
	}
}

func TestOpenAIClient_ContextSessionKeyOverridesFallback(t *testing.T) {
	var gotHeaders http.Header
	var gotBody map[string]any
	server := newOpenAITestServer(&gotHeaders, &gotBody)
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:        server.URL + "/v1",
		APIKey:     "test-key",
		Model:      "gpt-test",
		SessionKey: "fallback-key",
		ExtraBody:  map[string]any{"prompt_cache_key": "{ocr_session_key}"},
		ExtraHeaders: map[string]string{
			"x-session-affinity": "{ocr_session_key}",
		},
	})

	// A context-carried session key (the real OCR session's ID) must win
	// over the client's construction-time fallback.
	ctx := ContextWithSessionKey(context.Background(), "real-session-id")
	_, err := client.CompletionsWithCtx(ctx, ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if got := gotHeaders.Get("X-Session-Affinity"); got != "real-session-id" {
		t.Errorf("x-session-affinity = %q, want %q", got, "real-session-id")
	}
	if got := gotBody["prompt_cache_key"]; got != "real-session-id" {
		t.Errorf("prompt_cache_key = %v, want %q", got, "real-session-id")
	}

	// Without a context key the fallback applies.
	_, err = client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if got := gotHeaders.Get("X-Session-Affinity"); got != "fallback-key" {
		t.Errorf("x-session-affinity = %q, want %q", got, "fallback-key")
	}
}

func TestAnthropicClient_ContextSessionKeyOverridesFallback(t *testing.T) {
	var gotAffinity string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAffinity = r.Header.Get("x-session-affinity")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id":"msg_test",
			"type":"message",
			"role":"assistant",
			"model":"claude-test",
			"content":[{"type":"text","text":"ok"}],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":1,"output_tokens":1}
		}`))
	}))
	defer server.Close()

	client := NewAnthropicClient(ClientConfig{
		URL:        server.URL + "/v1/messages",
		APIKey:     "test-key",
		Model:      "claude-test",
		SessionKey: "fallback-key",
		ExtraHeaders: map[string]string{
			"x-session-affinity": "{ocr_session_key}",
		},
	})

	ctx := ContextWithSessionKey(context.Background(), "real-session-id")
	_, err := client.CompletionsWithCtx(ctx, ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if gotAffinity != "real-session-id" {
		t.Errorf("x-session-affinity = %q, want %q", gotAffinity, "real-session-id")
	}
}

// Verify the SDK constant is accessible (compile-time check).
var _ anthropic.CacheControlEphemeralParam = anthropic.NewCacheControlEphemeralParam()

func TestCountTokens(t *testing.T) {
	tests := []struct {
		name string
		text string
		want int
	}{
		{"empty", "", 0},
		{"single word", "hello", 1},
		{"sentence", "The quick brown fox jumps over the lazy dog.", 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CountTokens(tt.text)
			if tt.want == 0 && got != 0 {
				t.Errorf("CountTokens(%q) = %d, want 0", tt.text, got)
			}
			if tt.want > 0 && got == 0 {
				t.Errorf("CountTokens(%q) = 0, expected > 0", tt.text)
			}
		})
	}
}

func TestCountTokensForModel(t *testing.T) {
	text := "Hello, world! This is a test."
	base := CountTokensForModel(text, "gpt-4")
	o1 := CountTokensForModel(text, "o1-mini")

	if base == 0 {
		t.Error("cl100k_base should produce non-zero tokens")
	}
	if o1 == 0 {
		t.Error("o200k_base should produce non-zero tokens")
	}

	if CountTokensForModel("", "gpt-4") != 0 {
		t.Error("empty text should return 0")
	}
}

func TestEncodingForModel(t *testing.T) {
	tests := []struct {
		model string
		want  string
	}{
		{"gpt-4", "cl100k_base"},
		{"claude-3-opus", "cl100k_base"},
		{"", "cl100k_base"},
		{"o1-preview", "o200k_base"},
		{"o3-mini", "o200k_base"},
		{"o4-mini", "o200k_base"},
		{"GPT-O1", "o200k_base"},
	}
	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			got := encodingForModel(tt.model)
			if got != tt.want {
				t.Errorf("encodingForModel(%q) = %q, want %q", tt.model, got, tt.want)
			}
		})
	}
}

func TestNewLLMClient_Dispatch(t *testing.T) {
	tests := []struct {
		name     string
		protocol string
		want     string
	}{
		{"anthropic -> AnthropicClient", ProtocolAnthropic, "*llm.AnthropicClient"},
		{"openai -> OpenAIClient", ProtocolOpenAIChatCompletions, "*llm.OpenAIClient"},
		{"openai-responses -> OpenAIResponsesClient", ProtocolOpenAIResponses, "*llm.OpenAIResponsesClient"},
		// Defensive default: an unnormalized/unknown protocol falls through to
		// OpenAIClient (preserves the pre-refactor behavior where any
		// non-anthropic protocol meant OpenAI).
		{"empty protocol -> OpenAIClient (defensive default)", "", "*llm.OpenAIClient"},
		{"unknown protocol -> OpenAIClient (defensive default)", "something-weird", "*llm.OpenAIClient"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ep := ResolvedEndpoint{
				URL:      "https://api.example.com/v1",
				Token:    "test-token",
				Model:    "test-model",
				Protocol: tt.protocol,
			}
			client := NewLLMClient(ep, nil, nil)
			got := typeName(client)
			if got != tt.want {
				t.Errorf("NewLLMClient(protocol=%q) = %s, want %s", tt.protocol, got, tt.want)
			}
		})
	}
}

// TestNewLLMClient_OpenAIAliasDispatchesToOpenAIClient verifies that the
// "openai" alias, once normalized by the resolver, lands on the OpenAI Chat
// Completions client (not Responses).
func TestNewLLMClient_OpenAIAliasDispatchesToOpenAIClient(t *testing.T) {
	ep := ResolvedEndpoint{
		URL:      "https://api.example.com/v1",
		Token:    "test-token",
		Model:    "test-model",
		Protocol: NormalizeProtocol("openai"),
	}
	client := NewLLMClient(ep, nil, nil)
	if got := typeName(client); got != "*llm.OpenAIClient" {
		t.Errorf("NormalizeProtocol(\"openai\") dispatched to %s, want *llm.OpenAIClient", got)
	}
}

func typeName(v any) string {
	return fmt.Sprintf("%T", v)
}

func TestStripThinkTags(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"no tags", "hello world", "hello world"},
		{"open only", "<think>partial", "partial"},
		{"close only", "partial</think>", "partial"},
		{"both tags", "<think>reasoning here</think>answer", "reasoning hereanswer"},
		{"multiple tags", "<think>a</think>b<think>c</think>d", "abcd"},
		{"empty", "", ""},
		{"tags only", "<think></think>", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stripThinkTags(tt.input)
			if got != tt.want {
				t.Errorf("stripThinkTags(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestRetryCodesMiddleware_Nil(t *testing.T) {
	mw := retryCodesMiddleware(nil)
	if mw != nil {
		t.Fatal("expected nil middleware for empty codes")
	}
	mw = retryCodesMiddleware([]int{})
	if mw != nil {
		t.Fatal("expected nil middleware for zero-length codes")
	}
}

func TestRetryCodesMiddleware_SetsHeader(t *testing.T) {
	mw := retryCodesMiddleware([]int{403, 400})

	resp := &http.Response{
		StatusCode: 403,
		Header:     http.Header{},
	}
	next := func(req *http.Request) (*http.Response, error) {
		return resp, nil
	}

	got, err := mw(nil, next)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Header.Get("x-should-retry") != "true" {
		t.Error("expected x-should-retry: true for status 403")
	}
}

func TestRetryCodesMiddleware_NoHeaderForNonMatchingCode(t *testing.T) {
	mw := retryCodesMiddleware([]int{403})

	resp := &http.Response{
		StatusCode: 401,
		Header:     http.Header{},
	}
	next := func(req *http.Request) (*http.Response, error) {
		return resp, nil
	}

	got, err := mw(nil, next)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Header.Get("x-should-retry") != "" {
		t.Errorf("unexpected x-should-retry header for status 401: %q", got.Header.Get("x-should-retry"))
	}
}

func TestRetryCodesMiddleware_PassthroughError(t *testing.T) {
	mw := retryCodesMiddleware([]int{403})

	wantErr := errors.New("connection refused")
	next := func(req *http.Request) (*http.Response, error) {
		return nil, wantErr
	}

	resp, err := mw(nil, next)
	if err != wantErr {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
	if resp != nil {
		t.Fatal("expected nil response on error")
	}
}

func TestOpenAIClient_RetryCodesTriggersRetry(t *testing.T) {
	const responseBody = `{
		"id":"chatcmpl-retry",
		"object":"chat.completion",
		"model":"gpt-test",
		"choices":[{"index":0,"message":{"role":"assistant","content":"success"},"finish_reason":"stop"}],
		"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}
	}`

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if n <= 2 {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"message":"rate limited","type":"rate_limit"}}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(responseBody))
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:        server.URL + "/v1",
		APIKey:     "test-key",
		Model:      "gpt-test",
		RetryCodes: []int{403},
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if got := requests.Load(); got < 3 {
		t.Fatalf("requests = %d, want >= 3 (should retry on 403)", got)
	}
	if got := resp.Content(); got != "success" {
		t.Errorf("Content() = %q, want %q", got, "success")
	}
}

// Use the on-disk keys rather than marshaling the current config structs so
// older configurations really omit the new setting, even if its JSON tag changes.
func retryClientConfig(protocol, url string, codes []int, limit *int) map[string]any {
	entry := map[string]any{"model": "test-model"}
	if codes != nil {
		entry["retry_codes"] = codes
	}
	if limit != nil {
		entry["max_retries"] = *limit
	}
	// Bedrock uses the AWS credential chain and cannot use the legacy llm block.
	if protocol == ProtocolAnthropicBedrock {
		entry["aws_region"] = "us-east-1"
		return map[string]any{"provider": "bedrock", "providers": map[string]any{"bedrock": entry}}
	}
	entry["url"] = url + "/v1"
	entry["protocol"] = protocol
	entry["auth_token"] = "test-key"
	return map[string]any{"llm": entry}
}

func TestClientsHonorConfiguredMaxRetries(t *testing.T) {
	clearAllEnv(t)
	t.Setenv(envOCRLLMTimeout, "")
	t.Setenv(envOCRLLMExtraHeaders, "")
	setupBedrockTestEnv(t)
	for _, protocol := range []string{ProtocolOpenAIChatCompletions, ProtocolOpenAIResponses, ProtocolAnthropic, ProtocolAnthropicBedrock} {
		for _, tc := range []struct {
			name         string
			status       int
			retryCodes   []int
			limit        *int
			wantAttempts int32
		}{
			{"no retry settings", 500, nil, nil, 6},
			{"retry_codes only", 403, []int{403}, nil, 6},
			{"unlisted 403", 403, nil, nil, 1},
			{"zero", 500, nil, new(0), 1},
			{"one", 500, nil, new(1), 2},
			{"upper bound", 500, nil, new(10), 11},
			{"permanent", 403, nil, new(1), 1},
			{"extra code disabled", 403, []int{403}, new(0), 1},
			{"extra code enabled", 403, []int{403}, new(1), 2},
		} {
			t.Run(protocol+"/"+tc.name, func(t *testing.T) {
				var attempts atomic.Int32
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					attempts.Add(1)
					w.Header().Set("Retry-After-Ms", "0")
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(tc.status)
					fmt.Fprint(w, `{"type":"error","error":{"type":"api_error","message":"busy"}}`)
				}))
				defer server.Close()
				path := writeConfig(t, retryClientConfig(protocol, server.URL, tc.retryCodes, tc.limit))
				ep, err := ResolveEndpoint(path)
				if err != nil {
					t.Fatalf("ResolveEndpoint: %v", err)
				}
				if ep.Protocol != protocol {
					t.Fatalf("resolved protocol = %q, want %q", ep.Protocol, protocol)
				}
				client := NewLLMClient(ep, nil, nil)
				if protocol == ProtocolAnthropicBedrock {
					bedrock := client.(*AnthropicClient)
					bedrock.sdk.Messages.Options = append(bedrock.sdk.Messages.Options, option.WithBaseURL(server.URL))
				}
				if _, err := ping(t.Context(), client); err == nil || attempts.Load() != tc.wantAttempts {
					t.Fatalf("got %d attempts, err = %v; want %d attempts and a provider error", attempts.Load(), err, tc.wantAttempts)
				}
			})
		}
	}
}

func TestAnthropicClient_RetryCodesTriggersRetry(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if n <= 2 {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"rate_limit_error","message":"rate limited"}}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"id":"msg-test",
			"type":"message",
			"role":"assistant",
			"model":"claude-test",
			"content":[{"type":"text","text":"success"}],
			"stop_reason":"end_turn",
			"usage":{"input_tokens":1,"output_tokens":1}
		}`))
	}))
	defer server.Close()

	client := NewAnthropicClient(ClientConfig{
		URL:        server.URL + "/v1/messages",
		APIKey:     "test-key",
		Model:      "claude-test",
		AuthHeader: "x-api-key",
		RetryCodes: []int{403},
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}
	if got := requests.Load(); got < 3 {
		t.Fatalf("requests = %d, want >= 3 (should retry on 403)", got)
	}
	if got := resp.Content(); got != "success" {
		t.Errorf("Content() = %q, want %q", got, "success")
	}
}

func TestToolCall_EstimatedTokens(t *testing.T) {
	tests := []struct {
		name string
		tc   ToolCall
		want int
	}{
		{
			name: "empty tool call",
			tc:   ToolCall{},
			want: 0,
		},
		{
			name: "short tool call",
			tc: ToolCall{
				ID: "call_1",
				Function: FunctionCall{
					Name:      "read",
					Arguments: "{}",
				},
			},
			want: (len("call_1") + len("read") + len("{}")) / 4,
		},
		{
			name: "large tool call arguments",
			tc: ToolCall{
				ID: "call_large",
				Function: FunctionCall{
					Name:      "file_write",
					Arguments: strings.Repeat("x", 400),
				},
			},
			want: (len("call_large") + len("file_write") + 400) / 4,
		},
		{
			name: "tool call with extra content",
			tc: ToolCall{
				ID: "call_extra",
				Function: FunctionCall{
					Name:      "read_file",
					Arguments: `{"path":"main.go"}`,
				},
				ExtraContent: json.RawMessage(`{"google":{"thought_signature":"sig-abc-123"}}`),
			},
			want: (len("call_extra") + len("read_file") + len(`{"path":"main.go"}`) + len(`{"google":{"thought_signature":"sig-abc-123"}}`)) / 4,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.tc.EstimatedTokens()
			if got != tt.want {
				t.Errorf("ToolCall.EstimatedTokens() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestMessage_EstimatedTokens(t *testing.T) {
	t.Run("text only message", func(t *testing.T) {
		m := Message{Role: "user", Content: "hello world"}
		if got := m.EstimatedTokens(); got != 0 {
			t.Errorf("EstimatedTokens() = %d, want 0 for text-only message", got)
		}
	})

	t.Run("message with tool calls", func(t *testing.T) {
		m := Message{
			Role: "assistant",
			ToolCalls: []ToolCall{
				{
					ID: "call_1",
					Function: FunctionCall{
						Name:      "file_read",
						Arguments: `{"path":"main.go"}`,
					},
				},
			},
		}
		expected := m.ToolCalls[0].EstimatedTokens()
		if got := m.EstimatedTokens(); got != expected || got == 0 {
			t.Errorf("EstimatedTokens() = %d, want %d", got, expected)
		}
	})

	t.Run("message with reasoning payload and tool calls", func(t *testing.T) {
		reasoning := ReasoningPayload(strings.Repeat("thinking ", 50))
		m := Message{
			Role: "assistant",
			Native: NativeTurn{
				Family:  "openai-chat-completions",
				Payload: reasoning,
			},
			ToolCalls: []ToolCall{
				{
					ID: "call_1",
					Function: FunctionCall{
						Name:      "code_search",
						Arguments: `{"query":"func Test"}`,
					},
				},
			},
		}
		expected := m.Native.EstimatedTokens() + m.ToolCalls[0].EstimatedTokens()
		if got := m.EstimatedTokens(); got != expected {
			t.Errorf("EstimatedTokens() = %d, want %d", got, expected)
		}
	})

	t.Run("anthropic message param with tool use does not double count", func(t *testing.T) {
		toolUseParam := anthropic.ToolUseBlockParam{
			ID:    "tool_1",
			Name:  "file_read",
			Input: map[string]any{"path": "foo.go"},
		}
		p := anthropic.MessageParam{
			Role: anthropic.MessageParamRoleAssistant,
			Content: []anthropic.ContentBlockParamUnion{
				{OfToolUse: &toolUseParam},
			},
		}
		m := Message{
			Role: "assistant",
			Native: NativeTurn{
				Family:  "anthropic-messages",
				Payload: p,
			},
			ToolCalls: []ToolCall{
				{
					ID: "tool_1",
					Function: FunctionCall{
						Name:      "file_read",
						Arguments: `{"path":"foo.go"}`,
					},
				},
			},
		}
		expected := m.Native.EstimatedTokens()
		if got := m.EstimatedTokens(); got != expected {
			t.Errorf("EstimatedTokens() = %d, want %d (should not double-count)", got, expected)
		}
	})

	t.Run("empty anthropic message param falls back to tool calls", func(t *testing.T) {
		m := Message{
			Role: "assistant",
			Native: NativeTurn{
				Family:  "anthropic-messages",
				Payload: anthropic.MessageParam{},
			},
			ToolCalls: []ToolCall{
				{
					ID: "tool_1",
					Function: FunctionCall{
						Name:      "file_read",
						Arguments: `{"path":"foo.go"}`,
					},
				},
			},
		}
		expected := m.ToolCalls[0].EstimatedTokens()
		if got := m.EstimatedTokens(); got != expected || got == 0 {
			t.Errorf("EstimatedTokens() = %d, want %d", got, expected)
		}
	})

	t.Run("empty responses items param falls back to tool calls", func(t *testing.T) {
		m := Message{
			Role: "assistant",
			Native: NativeTurn{
				Family:  "openai-responses",
				Payload: []responses.ResponseInputItemUnionParam{},
			},
			ToolCalls: []ToolCall{
				{
					ID: "call_1",
					Function: FunctionCall{
						Name:      "file_read",
						Arguments: `{"path":"foo.go"}`,
					},
				},
			},
		}
		expected := m.ToolCalls[0].EstimatedTokens()
		if got := m.EstimatedTokens(); got != expected || got == 0 {
			t.Errorf("EstimatedTokens() = %d, want %d", got, expected)
		}
	})

	t.Run("responses item param with function call does not double count", func(t *testing.T) {
		p := []responses.ResponseInputItemUnionParam{
			responses.ResponseInputItemParamOfFunctionCall(`{"path":"foo.go"}`, "call_1", "file_read"),
		}
		m := Message{
			Role: "assistant",
			Native: NativeTurn{
				Family:  "openai-responses",
				Payload: p,
			},
			ToolCalls: []ToolCall{
				{
					ID: "call_1",
					Function: FunctionCall{
						Name:      "file_read",
						Arguments: `{"path":"foo.go"}`,
					},
				},
			},
		}
		expected := m.Native.EstimatedTokens()
		if got := m.EstimatedTokens(); got != expected || got == 0 {
			t.Errorf("EstimatedTokens() = %d, want %d (should not double-count)", got, expected)
		}
	})
}

func TestOpenAIChatCompletions_FoldsToolCallsFromExtraChoices(t *testing.T) {
	body := `{
		"id":"chatcmpl_split",
		"object":"chat.completion",
		"model":"claude-opus-5.5",
		"choices":[
			{"index":0,"message":{"role":"assistant","content":"Reviewing the diff."},"finish_reason":"stop"},
			{"index":1,"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call_comment","type":"function","function":{"name":"code_comment","arguments":"{\"line\":3}"}}]},"finish_reason":"tool_calls"},
			{"index":2,"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call_done","type":"function","function":{"name":"task_done","arguments":"{}"}}]},"finish_reason":"tool_calls"}
		]
	}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, body); err != nil {
			t.Errorf("write body: %v", err)
		}
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{URL: server.URL + "/v1", APIKey: "test-key", Model: "claude-opus-5.5"})
	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}

	var names []string
	for _, tc := range resp.ToolCalls() {
		names = append(names, tc.Function.Name)
	}
	if want := []string{"code_comment", "task_done"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("tool calls = %v, want %v", names, want)
	}
	if got := resp.Content(); got != "Reviewing the diff." {
		t.Fatalf("content = %q, want the text from the first choice", got)
	}
	if len(resp.Choices) != 1 {
		t.Fatalf("choices = %d, want the extra choices folded into the first", len(resp.Choices))
	}
}

func TestOpenAIChatCompletions_FoldsStreamedToolCallsFromExtraChoices(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeOpenAISSE(t, w,
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"claude-opus-5.5","choices":[{"index":0,"delta":{"role":"assistant","content":"Reviewing the diff."},"finish_reason":null}]}`,
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"claude-opus-5.5","choices":[{"index":1,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_comment","type":"function","function":{"name":"code_comment","arguments":"{}"}}]},"finish_reason":null}]}`,
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"claude-opus-5.5","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"claude-opus-5.5","choices":[{"index":1,"delta":{},"finish_reason":"tool_calls"}]}`,
		)
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:       server.URL + "/v1",
		APIKey:    "test-key",
		Model:     "claude-opus-5.5",
		ExtraBody: map[string]any{"stream": true},
	})
	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}

	calls := resp.ToolCalls()
	if len(calls) != 1 || calls[0].Function.Name != "code_comment" {
		t.Fatalf("tool calls = %+v, want the one code_comment call from the second choice", calls)
	}
	if got := resp.Content(); got != "Reviewing the diff." {
		t.Fatalf("content = %q, want the text from the first choice", got)
	}
}

func TestOpenAIChatCompletions_KeepsFirstChoiceOnlyWhenMultipleRequested(t *testing.T) {
	body := `{
		"id":"chatcmpl_n2",
		"object":"chat.completion",
		"model":"claude-opus-5.5",
		"choices":[
			{"index":0,"message":{"role":"assistant","content":"First.","tool_calls":[{"id":"call_a","type":"function","function":{"name":"code_comment","arguments":"{\"line\":1}"}}]},"finish_reason":"tool_calls"},
			{"index":1,"message":{"role":"assistant","content":"Second.","tool_calls":[{"id":"call_b","type":"function","function":{"name":"code_comment","arguments":"{\"line\":2}"}}]},"finish_reason":"tool_calls"}
		]
	}`
	var sentN any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var sent map[string]any
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			t.Errorf("decode request: %v", err)
		}
		sentN = sent["n"]
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, body); err != nil {
			t.Errorf("write body: %v", err)
		}
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:       server.URL + "/v1",
		APIKey:    "test-key",
		Model:     "claude-opus-5.5",
		ExtraBody: map[string]any{"n": 2},
	})
	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}

	if sentN != float64(2) {
		t.Fatalf("request n = %v, want 2", sentN)
	}
	calls := resp.ToolCalls()
	if len(calls) != 1 || calls[0].ID != "call_a" {
		t.Fatalf("tool calls = %+v, want only the first candidate's call_a", calls)
	}
}

func TestOpenAIChatCompletions_KeepsFirstStreamedChoiceOnlyWhenMultipleRequested(t *testing.T) {
	var sentN any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var sent map[string]any
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			t.Errorf("decode request: %v", err)
		}
		sentN = sent["n"]
		writeOpenAISSE(t, w,
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"claude-opus-5.5","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_a","type":"function","function":{"name":"code_comment","arguments":"{}"}}]},"finish_reason":null}]}`,
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"claude-opus-5.5","choices":[{"index":1,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_b","type":"function","function":{"name":"code_comment","arguments":"{}"}}]},"finish_reason":null}]}`,
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"claude-opus-5.5","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
			`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"claude-opus-5.5","choices":[{"index":1,"delta":{},"finish_reason":"tool_calls"}]}`,
		)
	}))
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:       server.URL + "/v1",
		APIKey:    "test-key",
		Model:     "claude-opus-5.5",
		ExtraBody: map[string]any{"stream": true, "n": 2},
	})
	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if err != nil {
		t.Fatalf("CompletionsWithCtx: %v", err)
	}

	if sentN != float64(2) {
		t.Fatalf("request n = %v, want 2", sentN)
	}
	calls := resp.ToolCalls()
	if len(calls) != 1 || calls[0].ID != "call_a" {
		t.Fatalf("tool calls = %+v, want only the first candidate's call_a", calls)
	}
}

func TestRequestsMultipleChoices(t *testing.T) {
	cases := []struct {
		name string
		body map[string]any
		want bool
	}{
		{"absent", nil, false},
		{"one", map[string]any{"n": 1}, false},
		{"int", map[string]any{"n": 2}, true},
		{"int64", map[string]any{"n": int64(3)}, true},
		{"float", map[string]any{"n": 2.0}, true},
		{"json number", map[string]any{"n": json.Number("2")}, true},
		{"bad json number", map[string]any{"n": json.Number("x")}, false},
		{"string", map[string]any{"n": "2"}, false},
	}
	for _, tc := range cases {
		if got := requestsMultipleChoices(tc.body); got != tc.want {
			t.Errorf("%s: requestsMultipleChoices = %v, want %v", tc.name, got, tc.want)
		}
	}
}
