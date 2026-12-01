// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// TestCompletionsWithCtx_InjectsTraceContext proves every protocol client puts
// the span carried by the request context on the wire as a W3C traceparent, so
// an OTel-aware LLM gateway continues the review's trace instead of rooting a
// new one.
func TestCompletionsWithCtx_InjectsTraceContext(t *testing.T) {
	prev := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{}))
	t.Cleanup(func() { otel.SetTextMapPropagator(prev) })

	tp := sdktrace.NewTracerProvider()
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	ctx, span := tp.Tracer("test").Start(context.Background(), "llm.request")
	defer span.End()
	wantTraceID := span.SpanContext().TraceID().String()

	tests := []struct {
		name   string
		body   string
		client func(baseURL string) LLMClient
	}{
		{
			name: "openai chat completions",
			body: `{"id":"chatcmpl-test","object":"chat.completion","created":0,"model":"test-model",` +
				`"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],` +
				`"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`,
			client: func(baseURL string) LLMClient {
				return NewOpenAIClient(ClientConfig{
					URL:    baseURL + "/v1/chat/completions",
					APIKey: "test",
					Model:  "test-model",
				})
			},
		},
		{
			name: "openai responses",
			body: `{"id":"resp_test","object":"response","created_at":0,"status":"completed","model":"test-model",` +
				`"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],` +
				`"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`,
			client: func(baseURL string) LLMClient {
				return NewOpenAIResponsesClient(ClientConfig{
					URL:    baseURL + "/v1/responses",
					APIKey: "test",
					Model:  "test-model",
				})
			},
		},
		{
			name: "anthropic messages",
			body: `{"id":"msg_test","type":"message","role":"assistant","model":"test-model",` +
				`"content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn",` +
				`"usage":{"input_tokens":1,"output_tokens":1}}`,
			client: func(baseURL string) LLMClient {
				return NewAnthropicClient(ClientConfig{
					URL:        baseURL + "/v1/messages",
					APIKey:     "sk-ant-api03-test",
					Model:      "test-model",
					AuthHeader: "x-api-key",
				})
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotTraceparent string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotTraceparent = r.Header.Get("traceparent")
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			if _, err := tt.client(server.URL).CompletionsWithCtx(ctx, ChatRequest{
				Model:     "test-model",
				Messages:  []Message{{Role: "user", Content: "ping"}},
				MaxTokens: 16,
			}); err != nil {
				t.Fatalf("CompletionsWithCtx: %v", err)
			}

			if gotTraceparent == "" {
				t.Fatal("request carried no traceparent header")
			}
			extracted := propagation.TraceContext{}.Extract(context.Background(),
				propagation.MapCarrier{"traceparent": gotTraceparent})
			if got := trace.SpanContextFromContext(extracted).TraceID().String(); got != wantTraceID {
				t.Errorf("traceparent TraceID = %q, want %q", got, wantTraceID)
			}
		})
	}
}
