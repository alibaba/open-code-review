// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestResolveEndpoint_AnthropicV1URLNormalized(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "bare /v1", in: "https://api.example.com/v1", want: "https://api.example.com/v1/messages"},
		{name: "trailing slash after /v1", in: "https://api.example.com/v1/", want: "https://api.example.com/v1/messages"},
		{name: "bare host", in: "https://api.example.com", want: "https://api.example.com/v1/messages"},
		{name: "already messages", in: "https://api.example.com/v1/messages", want: "https://api.example.com/v1/messages"},
		{name: "messages with trailing slash", in: "https://api.example.com/v1/messages/", want: "https://api.example.com/v1/messages/"},
	}
	for _, tc := range cases {
		t.Run("OCR environment "+tc.name, func(t *testing.T) {
			clearAllEnv(t)
			t.Setenv("OCR_LLM_TIMEOUT", "")
			t.Setenv("OCR_LLM_EXTRA_HEADERS", "")
			t.Setenv("OCR_LLM_URL", tc.in)
			t.Setenv("OCR_LLM_TOKEN", "env-token")
			t.Setenv("OCR_LLM_MODEL", "claude-test")

			ep, err := ResolveEndpoint(filepath.Join(t.TempDir(), "nonexistent.json"))
			if err != nil {
				t.Fatalf("ResolveEndpoint: %v", err)
			}
			if ep.URL != tc.want {
				t.Errorf("URL = %q, want %q", ep.URL, tc.want)
			}
		})
		t.Run("legacy llm config "+tc.name, func(t *testing.T) {
			clearAllEnv(t)
			t.Setenv("OCR_LLM_TIMEOUT", "")
			t.Setenv("OCR_LLM_EXTRA_HEADERS", "")
			path, _ := writeResolverConfig(t, configFile{
				Llm: llmFileConfig{URL: tc.in, AuthToken: "config-token", Model: "claude-test"},
			})

			ep, err := ResolveEndpoint(path)
			if err != nil {
				t.Fatalf("ResolveEndpoint: %v", err)
			}
			if ep.URL != tc.want {
				t.Errorf("URL = %q, want %q", ep.URL, tc.want)
			}
		})
	}
}

func TestResolveEndpoint_OpenAIURLKeepsVersionPath(t *testing.T) {
	clearAllEnv(t)
	t.Setenv("OCR_LLM_TIMEOUT", "")
	t.Setenv("OCR_LLM_EXTRA_HEADERS", "")
	t.Setenv("OCR_LLM_URL", "https://api.openai.com/v1")
	t.Setenv("OCR_LLM_TOKEN", "openai-token")
	t.Setenv("OCR_LLM_MODEL", "gpt-4")
	t.Setenv("OCR_USE_ANTHROPIC", "false")

	ep, err := ResolveEndpoint(filepath.Join(t.TempDir(), "nonexistent.json"))
	if err != nil {
		t.Fatalf("ResolveEndpoint: %v", err)
	}
	if ep.URL != "https://api.openai.com/v1" {
		t.Errorf("URL = %q, want it unchanged", ep.URL)
	}
}

func TestResolveEndpoint_OCREnvAnthropicV1ReachesMessagesPath(t *testing.T) {
	clearAllEnv(t)
	t.Setenv("OCR_LLM_TIMEOUT", "")
	t.Setenv("OCR_LLM_EXTRA_HEADERS", "")

	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.URL.Path != "/v1/messages" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"not_found_error","message":"not found"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"msg_test","type":"message","role":"assistant","model":"claude-test","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`))
	}))
	defer server.Close()

	t.Setenv("OCR_LLM_URL", server.URL+"/v1")
	t.Setenv("OCR_LLM_TOKEN", "env-token")
	t.Setenv("OCR_LLM_MODEL", "claude-test")

	ep, err := ResolveEndpoint(filepath.Join(t.TempDir(), "nonexistent.json"))
	if err != nil {
		t.Fatalf("ResolveEndpoint: %v", err)
	}
	client := NewLLMClient(ep, nil, nil)
	if _, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages:  []Message{{Role: "user", Content: "ping"}},
		MaxTokens: 64,
	}); err != nil {
		t.Fatalf("CompletionsWithCtx: %v (request path %q)", err, gotPath)
	}
	if gotPath != "/v1/messages" {
		t.Errorf("request path = %q, want %q", gotPath, "/v1/messages")
	}
}
