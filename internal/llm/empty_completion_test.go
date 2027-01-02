// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// nullCompletionServer answers every request with HTTP 200 and a JSON null
// body: decoding null into the SDK result pointer succeeds and leaves it nil
// with no error, so the client receives (nil, nil).
func nullCompletionServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`null`))
	}))
}

func TestOpenAIClient_NullCompletionBodyBecomesError(t *testing.T) {
	server := nullCompletionServer()
	defer server.Close()

	client := NewOpenAIClient(ClientConfig{
		URL:    server.URL + "/v1",
		APIKey: "test-key",
		Model:  "gpt-test",
	})

	resp, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if !errors.Is(err, errEmptyCompletionResponse) {
		t.Fatalf("error = %v, want errEmptyCompletionResponse (resp=%v)", err, resp)
	}
}

func TestOpenAIClient_EOFRetryNullCompletionBodyBecomesError(t *testing.T) {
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
			// Truncated body: the client observes io.ErrUnexpectedEOF and
			// retries once.
			w.Header().Set("Content-Length", fmt.Sprint(len(responseBody)))
			_, _ = fmt.Fprint(w, responseBody[:len(responseBody)/2])
			return
		}
		// The retry then comes back as JSON null: (nil, nil) from the SDK.
		_, _ = w.Write([]byte(`null`))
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
	if got := requests.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2", got)
	}
	if !errors.Is(err, errEmptyCompletionResponse) {
		t.Fatalf("error = %v, want errEmptyCompletionResponse (resp=%v)", err, resp)
	}
}

func TestAnthropicClient_NullMessageBodyBecomesError(t *testing.T) {
	server := nullCompletionServer()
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
	if !errors.Is(err, errEmptyCompletionResponse) {
		t.Fatalf("error = %v, want errEmptyCompletionResponse", err)
	}
}

func TestOpenAIResponsesClient_NullResponseBodyBecomesError(t *testing.T) {
	server := nullCompletionServer()
	defer server.Close()

	client := NewOpenAIResponsesClient(ClientConfig{
		URL:    server.URL + "/v1",
		APIKey: "test-key",
		Model:  "gpt-test",
	})

	_, err := client.CompletionsWithCtx(context.Background(), ChatRequest{
		Messages: []Message{{Role: "user", Content: "ping"}},
	})
	if !errors.Is(err, errEmptyCompletionResponse) {
		t.Fatalf("error = %v, want errEmptyCompletionResponse", err)
	}
}

func TestClassifyBoundaryError_EmptyCompletionResponse(t *testing.T) {
	class, phase, recognized := classifyBoundaryError(errEmptyCompletionResponse)
	if !recognized {
		t.Fatal("recognized = false, want true")
	}
	if class != ErrorClassProvider || phase != FailurePhaseResponseDecode {
		t.Errorf("class=%q phase=%q, want provider/response_decode", class, phase)
	}
}
