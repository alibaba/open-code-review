// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/chatgptauth"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/responses"
)

func fixtureChatGPTClient(t *testing.T, handler http.HandlerFunc) *OpenAIResponsesClient {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	target, _ := url.Parse(server.URL)
	c := NewOpenAIResponsesClient(ClientConfig{URL: chatgptauth.Resource, ChatGPTPlan: true, RequiresStreaming: true})
	c.chatGPTToken = func(context.Context) (string, error) { return "access-fixture", nil }
	c.sdk = openai.NewClient(option.WithBaseURL(chatgptauth.Resource), option.WithMaxRetries(0), option.WithHTTPClient(&http.Client{Transport: resolverRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		r := req.Clone(req.Context())
		u := *req.URL
		u.Scheme = target.Scheme
		u.Host = target.Host
		r.URL = &u
		return http.DefaultTransport.RoundTrip(r)
	})}))
	return c
}

func TestChatGPTPlanResponsesDoesNotRetry(t *testing.T) {
	clearAllEnv(t)
	old := chatGPTCredentials
	defer func() { chatGPTCredentials = old }()
	chatGPTCredentials = func(context.Context, string) (*chatgptauth.Auth, error) {
		return &chatgptauth.Auth{AccessToken: "fixture", ClientID: "test-account"}, nil
	}
	for _, tc := range []struct {
		name  string
		limit *int
	}{
		{"omitted", nil}, {"zero", new(0)}, {"one", new(1)}, {"upper bound", new(10)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, _ := writeResolverConfig(t, configFile{
				Provider:  "chatgpt",
				Providers: map[string]providerEntryConfig{"chatgpt": {Model: "gpt-6-luna", MaxRetries: tc.limit}},
			})
			ep, err := ResolveEndpoint(path)
			if err != nil || !ep.ChatGPTPlan || !reflect.DeepEqual(ep.MaxRetries, tc.limit) {
				t.Fatalf("ChatGPT plan or retry setting lost during resolution: %v", err)
			}
			var attempts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts.Add(1)
				w.Header().Set("Retry-After-Ms", "0")
				http.Error(w, "busy", http.StatusServiceUnavailable)
			}))
			defer server.Close()
			client := NewLLMClient(ep, nil, nil).(*OpenAIResponsesClient)
			client.sdk.Responses.Options = append(client.sdk.Responses.Options, option.WithBaseURL(server.URL))
			if _, err := ping(t.Context(), client); err == nil || attempts.Load() != 1 {
				t.Fatalf("expected one failed request, got %d attempts, err = %v", attempts.Load(), err)
			}
		})
	}
}

func TestChatGPTNativeToolHTTPRoundTrip(t *testing.T) {
	turns := 0
	c := fixtureChatGPTClient(t, func(w http.ResponseWriter, r *http.Request) {
		var raw json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			t.Error(err)
		}
		var body map[string]any
		json.Unmarshal(raw, &body)
		for _, key := range []string{"background", "conversation", "max_output_tokens", "max_tool_calls", "metadata", "moderation", "multi_agent", "prompt", "prompt_cache_retention", "safety_identifier", "temperature", "top_logprobs", "top_p", "truncation", "user", "previous_response_id"} {
			if _, ok := body[key]; ok {
				t.Error("unsupported field", key)
			}
		}
		if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer access-fixture" {
			t.Error(r.URL, r.Header)
		}
		if body["tools"].([]any)[0].(map[string]any)["type"] != "namespace" {
			t.Error(string(raw))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		turns++
		if turns == 1 {
			fmt.Fprint(w, "event: response.output_item.done\ndata: {\"type\":\"response.output_item.done\",\"output_index\":0,\"item\":{\"type\":\"reasoning\",\"id\":\"rs\",\"summary\":[],\"encrypted_content\":\"ciphertext\"}}\n\n")
			fmt.Fprint(w, "event: response.output_item.done\ndata: {\"type\":\"response.output_item.done\",\"output_index\":1,\"item\":{\"type\":\"function_call\",\"namespace\":\"ocr\",\"name\":\"file_read\",\"call_id\":\"call\",\"id\":\"fc\",\"arguments\":\"{\\\"path\\\":\\\"main.go\\\"}\",\"status\":\"completed\"}}\n\n")
			fmt.Fprint(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"r\",\"status\":\"completed\",\"model\":\"gpt-6-luna\",\"output\":[],\"usage\":{\"input_tokens\":11,\"output_tokens\":12,\"total_tokens\":23,\"output_tokens_details\":{\"reasoning_tokens\":7}}}}\n\n")
		} else {
			if !strings.Contains(string(raw), `"namespace":"ocr"`) || !strings.Contains(string(raw), `"encrypted_content":"ciphertext"`) || !strings.Contains(string(raw), `"type":"function_call_output"`) || !strings.Contains(string(raw), "package main") {
				t.Error("replay lost", string(raw))
			}
			fmt.Fprint(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"r2\",\"status\":\"completed\",\"model\":\"gpt-6-luna\",\"output\":[{\"type\":\"message\",\"id\":\"m\",\"role\":\"assistant\",\"status\":\"completed\",\"content\":[{\"type\":\"output_text\",\"text\":\"Reviewed\",\"annotations\":[]}]}],\"usage\":{\"input_tokens\":14,\"output_tokens\":3,\"total_tokens\":17}}}\n\n")
		}
	})
	messages := []Message{NewTextMessage("system", "review policy"), NewTextMessage("developer", "local tools only"), NewTextMessage("user", "review main.go")}
	tools := []ToolDef{{Type: "function", Function: FunctionDef{Name: "file_read", Parameters: map[string]any{"type": "object", "properties": map[string]any{"path": map[string]any{"type": "string"}}}}}}
	req := ChatRequest{Model: "gpt-6-luna", Messages: messages, Tools: tools}
	first, err := c.CompletionsWithCtx(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	calls := first.ToolCalls()
	if len(calls) != 1 || calls[0].Function.Name != "file_read" || calls[0].ID != "call" {
		t.Fatal(calls)
	}
	if !strings.Contains(string(first.RawUsage), `"reasoning_tokens":7`) {
		t.Fatal(string(first.RawUsage))
	}
	req.Messages = append(req.Messages, NewToolCallMessage(first.VisibleContent(), calls, first.Native(), first.ReasoningContent()), NewToolResultMessage("call", "package main"))
	final, err := c.CompletionsWithCtx(context.Background(), req)
	if err != nil || final.Content() != "Reviewed" || turns != 2 {
		t.Fatal(final, err, turns)
	}
}
func TestChatGPTLateFailureAndWrongNamespace(t *testing.T) {
	for _, scenario := range []string{"late-failure", "wrong-status", "namespace", "incomplete-param"} {
		t.Run(scenario, func(t *testing.T) {
			c := fixtureChatGPTClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				switch scenario {
				case "late-failure":
					fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[]}}\n\n")
					fmt.Fprint(w, "data: {\"type\":\"response.failed\",\"response\":{\"status\":\"failed\",\"error\":{\"code\":\"subscription_sharing_usage_unavailable\",\"message\":\"unavailable\",\"param\":\"usage\"}}}\n\n")
				case "wrong-status":
					fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"incomplete\",\"output\":[]}}\n\n")
				case "namespace":
					fmt.Fprint(w, "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[{\"type\":\"function_call\",\"name\":\"file_read\",\"namespace\":\"unknown\",\"call_id\":\"call\",\"arguments\":\"{}\"}]}}\n\n")
				case "incomplete-param":
					fmt.Fprint(w, "data: {\"type\":\"response.incomplete\",\"response\":{\"status\":\"incomplete\",\"incomplete_details\":{\"reason\":\"content_filter\"}}}\n\n")
				}
			})
			_, err := c.CompletionsWithCtx(context.Background(), ChatRequest{Model: "gpt-6-luna", Messages: []Message{NewTextMessage("user", "test")}})
			if err == nil {
				t.Fatal("failed stream accepted")
			}
			if scenario == "late-failure" && (!strings.Contains(err.Error(), "subscription_sharing_usage_unavailable") || !strings.Contains(err.Error(), "param=usage")) {
				t.Fatal(err)
			}
			if scenario == "incomplete-param" && !strings.Contains(err.Error(), "content_filter") {
				t.Fatal(err)
			}
		})
	}
}
func TestChatGPTFallbackCallAndCredentialFailure(t *testing.T) {
	c := NewOpenAIResponsesClient(ClientConfig{URL: chatgptauth.Resource, ChatGPTPlan: true, RequiresStreaming: true})
	c.chatGPTToken = func(context.Context) (string, error) { return "", errors.New("signed out") }
	if _, err := c.CompletionsWithCtx(context.Background(), ChatRequest{}); err == nil {
		t.Fatal("credential failure swallowed")
	}
	p := c.buildResponsesParams("gpt-6-luna", ChatRequest{Messages: []Message{NewToolCallMessage("", []ToolCall{{ID: "call", Function: FunctionCall{Name: "file_read", Arguments: "{}"}}}, NativeTurn{}, "")}})
	b, _ := json.Marshal(p)
	if !strings.Contains(string(b), `"namespace":"ocr"`) {
		t.Fatal(string(b))
	}
	old, oldModels := chatGPTCredentials, chatGPTModels
	defer func() { chatGPTCredentials, chatGPTModels = old, oldModels }()
	chatGPTCredentials = func(context.Context, string) (*chatgptauth.Auth, error) {
		return &chatgptauth.Auth{ClientID: "fixture"}, nil
	}
	chatGPTModels = func(context.Context, *chatgptauth.Auth) ([]chatgptauth.Model, error) {
		return []chatgptauth.Model{{Slug: "gpt-6-luna", DisplayName: "Luna"}}, nil
	}
	if m, err := ChatGPTModels(context.Background()); err != nil || len(m) != 1 {
		t.Fatal(m, err)
	}
	chatGPTCredentials = func(context.Context, string) (*chatgptauth.Auth, error) { return nil, errors.New("fixture") }
	if _, err := ChatGPTModels(context.Background()); err == nil {
		t.Fatal("model credential failure")
	}
}
func TestChatGPTCapabilityStatus(t *testing.T) {
	var response responses.Response
	if err := response.UnmarshalJSON([]byte(`{"status":"incomplete"}`)); err != nil {
		t.Fatal(err)
	}
	if err := checkResponseStatus(&response); err != nil {
		t.Fatal("ordinary Responses incomplete behavior changed")
	}
}

func TestChatGPTPromptCacheAffinityHeaders(t *testing.T) {
	newRoutedClient := func(t *testing.T, cfg ClientConfig, handler http.HandlerFunc) *OpenAIResponsesClient {
		t.Helper()
		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)
		target, _ := url.Parse(server.URL)
		c := NewOpenAIResponsesClient(cfg)
		c.chatGPTToken = func(context.Context) (string, error) { return "access-fixture", nil }
		c.sdk = openai.NewClient(option.WithBaseURL(cfg.URL), option.WithMaxRetries(0), option.WithHTTPClient(&http.Client{Transport: resolverRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			r := req.Clone(req.Context())
			u := *req.URL
			u.Scheme = target.Scheme
			u.Host = target.Host
			r.URL = &u
			return http.DefaultTransport.RoundTrip(r)
		})}))
		return c
	}

	okSSE := func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"r\",\"status\":\"completed\",\"model\":\"gpt-6-luna\",\"output\":[{\"type\":\"message\",\"id\":\"m\",\"role\":\"assistant\",\"status\":\"completed\",\"content\":[{\"type\":\"output_text\",\"text\":\"ok\",\"annotations\":[]}]}],\"usage\":{\"input_tokens\":5,\"output_tokens\":1,\"total_tokens\":6}}}\n\n")
	}

	t.Run("context session key populates routing headers across rounds", func(t *testing.T) {
		type headerTurn struct {
			hasUnderscore bool
			hyphen        string
		}
		var seen []headerTurn
		var gotBody map[string]any
		c := newRoutedClient(t, ClientConfig{
			URL:               chatgptauth.Resource,
			ChatGPTPlan:       true,
			RequiresStreaming: true,
			SessionKey:        "fallback-client-key",
		}, func(w http.ResponseWriter, r *http.Request) {
			_, hasUnderscore := r.Header[http.CanonicalHeaderKey("session_id")]
			seen = append(seen, headerTurn{
				hasUnderscore: hasUnderscore,
				hyphen:        r.Header.Get("session-id"),
			})
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			okSSE(w)
		})

		ctx := ContextWithSessionKey(context.Background(), "task-affinity-key")
		for range 2 {
			if _, err := c.CompletionsWithCtx(ctx, ChatRequest{
				Model:     "gpt-6-luna",
				Messages:  []Message{NewTextMessage("user", "ping")},
				SessionID: "subtask-uuid-1",
			}); err != nil {
				t.Fatalf("CompletionsWithCtx: %v", err)
			}
		}
		if len(seen) != 2 {
			t.Fatalf("requests = %d, want 2", len(seen))
		}
		for i, turn := range seen {
			if turn.hasUnderscore {
				t.Errorf("turn %d unexpectedly sent session_id header", i+1)
			}
			if turn.hyphen != "task-affinity-key" {
				t.Errorf("turn %d session-id = %q, want %q", i+1, turn.hyphen, "task-affinity-key")
			}
		}
		if got := gotBody["prompt_cache_key"]; got != "subtask-uuid-1" {
			t.Errorf("prompt_cache_key = %v, want %q", got, "subtask-uuid-1")
		}
	})

	t.Run("context key populates prompt_cache_key when request SessionID is empty", func(t *testing.T) {
		var gotBody map[string]any
		c := newRoutedClient(t, ClientConfig{
			URL:               chatgptauth.Resource,
			ChatGPTPlan:       true,
			RequiresStreaming: true,
		}, func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			okSSE(w)
		})

		ctx := ContextWithSessionKey(context.Background(), "plan-affinity-key")
		if _, err := c.CompletionsWithCtx(ctx, ChatRequest{
			Model:    "gpt-6-luna",
			Messages: []Message{NewTextMessage("user", "ping")},
		}); err != nil {
			t.Fatalf("CompletionsWithCtx: %v", err)
		}
		if got := gotBody["prompt_cache_key"]; got != "plan-affinity-key" {
			t.Errorf("prompt_cache_key = %v, want %q", got, "plan-affinity-key")
		}
	})

	t.Run("request SessionID is used when context carries no key", func(t *testing.T) {
		var hasUnderscore bool
		var gotHyphen string
		c := newRoutedClient(t, ClientConfig{
			URL:               chatgptauth.Resource,
			ChatGPTPlan:       true,
			RequiresStreaming: true,
			SessionKey:        "fallback-client-key",
		}, func(w http.ResponseWriter, r *http.Request) {
			_, hasUnderscore = r.Header[http.CanonicalHeaderKey("session_id")]
			gotHyphen = r.Header.Get("session-id")
			okSSE(w)
		})

		if _, err := c.CompletionsWithCtx(context.Background(), ChatRequest{
			Model:     "gpt-6-luna",
			Messages:  []Message{NewTextMessage("user", "ping")},
			SessionID: "conv-only-id",
		}); err != nil {
			t.Fatalf("CompletionsWithCtx: %v", err)
		}
		if hasUnderscore {
			t.Errorf("unexpected automatic session_id header")
		}
		if gotHyphen != "conv-only-id" {
			t.Errorf("session-id = %q, want %q", gotHyphen, "conv-only-id")
		}
	})

	t.Run("client SessionKey serves as fallback when both context and request keys are empty", func(t *testing.T) {
		var hasUnderscore bool
		var gotHyphen string
		c := newRoutedClient(t, ClientConfig{
			URL:               chatgptauth.Resource,
			ChatGPTPlan:       true,
			RequiresStreaming: true,
			SessionKey:        "fallback-client-key",
		}, func(w http.ResponseWriter, r *http.Request) {
			_, hasUnderscore = r.Header[http.CanonicalHeaderKey("session_id")]
			gotHyphen = r.Header.Get("session-id")
			okSSE(w)
		})

		if _, err := c.CompletionsWithCtx(context.Background(), ChatRequest{
			Model:    "gpt-6-luna",
			Messages: []Message{NewTextMessage("user", "ping")},
		}); err != nil {
			t.Fatalf("CompletionsWithCtx: %v", err)
		}
		if hasUnderscore {
			t.Errorf("unexpected automatic session_id header")
		}
		if gotHyphen != "fallback-client-key" {
			t.Errorf("session-id = %q, want %q", gotHyphen, "fallback-client-key")
		}
	})

	t.Run("explicit ExtraHeaders override default affinity headers", func(t *testing.T) {
		var gotUnderscore, gotHyphen string
		c := newRoutedClient(t, ClientConfig{
			URL:               chatgptauth.Resource,
			ChatGPTPlan:       true,
			RequiresStreaming: true,
			ExtraHeaders: map[string]string{
				"session_id": "{ocr_session_key}-custom",
				"session-id": "explicit-hyphen",
			},
		}, func(w http.ResponseWriter, r *http.Request) {
			gotUnderscore = r.Header.Get("session_id")
			gotHyphen = r.Header.Get("session-id")
			okSSE(w)
		})

		ctx := ContextWithSessionKey(context.Background(), "ctx-key")
		if _, err := c.CompletionsWithCtx(ctx, ChatRequest{
			Model:    "gpt-6-luna",
			Messages: []Message{NewTextMessage("user", "ping")},
		}); err != nil {
			t.Fatalf("CompletionsWithCtx: %v", err)
		}
		if gotUnderscore != "ctx-key-custom" || gotHyphen != "explicit-hyphen" {
			t.Errorf("headers = (%q, %q), want (ctx-key-custom, explicit-hyphen)", gotUnderscore, gotHyphen)
		}
	})

	t.Run("non-ChatGPTPlan requests do not add session affinity headers automatically", func(t *testing.T) {
		var hasUnderscore, hasHyphen bool
		c := newRoutedClient(t, ClientConfig{
			URL:        "https://api.openai.com/v1",
			APIKey:     "sk-test",
			SessionKey: "fallback-client-key",
		}, func(w http.ResponseWriter, r *http.Request) {
			_, hasUnderscore = r.Header[http.CanonicalHeaderKey("session_id")]
			_, hasHyphen = r.Header[http.CanonicalHeaderKey("session-id")]
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"resp_1","status":"completed","model":"gpt-5.4","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}]}`))
		})

		ctx := ContextWithSessionKey(context.Background(), "task-key")
		if _, err := c.CompletionsWithCtx(ctx, ChatRequest{
			Model:     "gpt-5.4",
			Messages:  []Message{NewTextMessage("user", "ping")},
			SessionID: "req-id",
		}); err != nil {
			t.Fatalf("CompletionsWithCtx: %v", err)
		}
		if hasUnderscore || hasHyphen {
			t.Errorf("unexpected automatic headers on standard OpenAI client: session_id=%v session-id=%v", hasUnderscore, hasHyphen)
		}
	})
}

func TestChatGPTRegistrationBinding(t *testing.T) {
	clearAllEnv(t)
	t.Setenv("OCR_HOME", t.TempDir())
	store, err := chatgptauth.DefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	a := chatgptauth.Auth{Issuer: chatgptauth.Issuer, ClientID: "client-a", Subject: "same-user",
		AccessToken: "first", ExpiresAt: time.Now().Add(time.Hour), Scopes: strings.Fields(chatgptauth.Scope)}
	b := a
	b.ClientID, b.AccessToken = "client-b", "other"
	db := chatgptauth.Database{Accounts: []chatgptauth.Auth{a, b}, Active: a.ClientID}
	save := func() {
		if err := os.MkdirAll(store.Dir, 0700); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(db)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(store.Dir, "accounts.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	save()
	ctx := t.Context()
	binding, err := store.ActiveBinding(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const provider = " ChatGPT "
	other, _ := writeResolverConfig(t, configFile{Provider: "openai", Providers: map[string]providerEntryConfig{provider: {Model: "fixture"}}, ExpectedChatGPTRegistration: chatGPTRegistration(binding)})
	for _, name := range []string{provider, "chatgpt"} {
		if ep, err := ResolveEndpointWithOptions(other, ResolveOptions{Provider: name}); err != nil || ep.ChatGPTRegistration != binding || ep.Model != "fixture" {
			t.Fatal("could not select the configured ChatGPT entry", err)
		}
	}
	ambiguous, _ := writeResolverConfig(t, configFile{Provider: "chatgpt", Providers: map[string]providerEntryConfig{provider: {}, "ChatGPT": {}}, ExpectedChatGPTRegistration: chatGPTRegistration(binding)})
	if _, err := ResolveEndpoint(ambiguous); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatal("expected ambiguous provider rejection", err)
	}
	entries := map[string]providerEntryConfig{
		"chatgpt": {Model: "fixture"},
		"ChatGPT": {Model: "other-model", ExtraBody: map[string]any{"prompt_cache_key": "other"}},
	}
	entries[provider] = providerEntryConfig{Model: "padded"}
	active, _ := writeResolverConfig(t, configFile{Provider: "chatgpt", Providers: entries, ExpectedChatGPTRegistration: chatGPTRegistration(binding)})
	delete(entries, provider)
	for _, opts := range []ResolveOptions{
		{Provider: "ChatGPT"},
		{Provider: " ChatGPT "},
		{Provider: "ChatGPT", ResumeModel: "other-model"},
		{Provider: "ChatGPT", ResumeModel: "fixture", Model: "other-model"},
	} {
		selected, err := ResolveEndpointWithOptions(active, opts)
		if err != nil || selected.Model != "other-model" || selected.ExtraBody["prompt_cache_key"] != "other" || selected.ChatGPTRegistration != binding {
			t.Fatalf("ignored exact provider override for %+v: %v", opts, err)
		}
	}
	t.Run("provider spelling preserves the only entry's global model", func(t *testing.T) {
		old := chatGPTModels
		t.Cleanup(func() { chatGPTModels = old })
		chatGPTModels = func(context.Context, *chatgptauth.Auth) ([]chatgptauth.Model, error) {
			t.Fatal("unexpected catalog lookup")
			return nil, nil
		}
		path, _ := writeResolverConfig(t, configFile{
			Provider: "ChatGPT", Model: "fixture", ExpectedChatGPTRegistration: chatGPTRegistration(binding),
			Providers: map[string]providerEntryConfig{"chatgpt": {}},
		})
		ep, err := ResolveEndpointWithOptions(path, ResolveOptions{Provider: "chatgpt"})
		if err != nil || ep.Model != "fixture" {
			t.Fatalf("provider override selected %q: %v", ep.Model, err)
		}
	})
	t.Run("resume keeps the catalog model", func(t *testing.T) {
		old := chatGPTModels
		t.Cleanup(func() { chatGPTModels = old })
		chatGPTModels = func(context.Context, *chatgptauth.Auth) ([]chatgptauth.Model, error) {
			return []chatgptauth.Model{{Slug: "catalog-model"}}, nil
		}
		path, _ := writeResolverConfig(t, configFile{
			Provider: "chatgpt", ExpectedChatGPTRegistration: chatGPTRegistration(binding),
			Providers: map[string]providerEntryConfig{"chatgpt": {}, "ChatGPT": {Model: "other-model"}},
		})
		ep, err := ResolveEndpointWithOptions(path, ResolveOptions{Provider: "ChatGPT", ResumeModel: "catalog-model"})
		if err != nil || ep.Model != "catalog-model" {
			t.Fatalf("resume selected %q: %v", ep.Model, err)
		}
		path, _ = writeResolverConfig(t, configFile{
			Provider: "chatgpt", ExpectedChatGPTRegistration: chatGPTRegistration(binding),
			Providers: map[string]providerEntryConfig{
				"chatgpt": {Model: "catalog-model"},
				"ChatGPT": {ExtraBody: map[string]any{"prompt_cache_key": "selected"}},
			},
		})
		for _, parent := range []string{"", "catalog-model"} {
			ep, err := ResolveEndpointWithOptions(path, ResolveOptions{Provider: "ChatGPT", ResumeModel: parent})
			if err != nil || ep.Model != "catalog-model" || ep.ExtraBody["prompt_cache_key"] != "selected" {
				t.Fatalf("lost catalog entry settings with parent model %q: %v", parent, err)
			}
		}
	})
	switched, _ := writeResolverConfig(t, configFile{Provider: "openai", Providers: entries, ExpectedChatGPTRegistration: chatGPTRegistration(binding)})
	for name, entry := range entries {
		ep, err := ResolveEndpointWithOptions(switched, ResolveOptions{Provider: name})
		if err != nil || ep.Model != entry.Model || ep.ChatGPTRegistration != binding {
			t.Fatalf("switch to %q: got model %q, want %q with the original binding: %v", name, ep.Model, entry.Model, err)
		}
	}
	if _, err := ResolveEndpointWithOptions(switched, ResolveOptions{Provider: "CHATGPT"}); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatal("expected ambiguous provider rejection without an exact match")
	}
	path, _ := writeResolverConfig(t, configFile{Provider: provider, Providers: map[string]providerEntryConfig{provider: {Model: "fixture"}}, ExpectedChatGPTRegistration: chatGPTRegistration(binding)})
	ep, err := ResolveEndpoint(path)
	if err != nil {
		t.Fatal(err)
	}
	client := NewLLMClient(ep, nil, nil).(*OpenAIResponsesClient)
	var tokens []string
	client.sdk.Responses.Options = append(client.sdk.Responses.Options, option.WithHTTPClient(&http.Client{Transport: resolverRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		tokens = append(tokens, r.Header.Get("Authorization"))
		return nil, errors.New("stop at transport")
	})}))
	_, _ = ping(ctx, client)
	if err := store.Select(ctx, b.ClientID); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveEndpoint(path); err == nil || !strings.Contains(err.Error(), "binding mismatch") {
		t.Fatal("new run accepted the wrong registration", err)
	}
	db.Active = b.ClientID
	db.Accounts[0].AccessToken = "rotated"
	save()
	_, _ = ping(ctx, client)
	if err := store.Select(ctx, a.ClientID); err != nil {
		t.Fatal(err)
	}
	_, _ = ping(ctx, client)
	db.Active = a.ClientID
	db.Accounts[0].Subject = "changed"
	save()
	if _, err := ping(ctx, client); err == nil || !strings.Contains(err.Error(), "binding mismatch") {
		t.Fatal("replaced registration accepted", err)
	}
	if !reflect.DeepEqual(tokens, []string{"Bearer first", "Bearer rotated", "Bearer rotated"}) {
		t.Fatalf("unexpected request sequence %v", tokens)
	}
}
