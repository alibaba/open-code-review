// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/llm/pibridge"
)

// TestPiIntegration exercises the real, pinned Pi SDK. It downloads the SDK, so
// it only runs when OCR_PI_INTEGRATION=1:
//
//	OCR_PI_INTEGRATION=1 go test ./cmd/opencodereview -run TestPiIntegration -v
//
// It covers the API-key path (chat completions) and the subscription path
// (Codex responses) through local loopback servers, then runs a real review and
// scan through the CLI.
func TestPiIntegration(t *testing.T) {
	if os.Getenv("OCR_PI_INTEGRATION") != "1" {
		t.Skip("set OCR_PI_INTEGRATION=1 to install the real Pi SDK and run the integration test")
	}
	for _, binary := range []string{"node", "npm"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s is required: %v", binary, err)
		}
	}

	ctx := context.Background()
	home := t.TempDir()
	agentDir := filepath.Join(home, "agent")
	if err := os.MkdirAll(agentDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OCR_HOME", home)
	t.Setenv("PI_CODING_AGENT_DIR", agentDir)
	t.Setenv("OPENAI_API_KEY", "test-key")
	// Keep every request on the loopback servers: a misconfigured base URL must
	// fail the test instead of reaching a real provider.
	for _, key := range []string{"HTTPS_PROXY", "HTTP_PROXY", "ALL_PROXY"} {
		t.Setenv(key, "")
	}

	var installLog bytes.Buffer
	if err := pibridge.Install(ctx, &installLog); err != nil {
		t.Fatalf("install the Pi SDK: %v", err)
	}
	t.Logf("install: %s", strings.TrimSpace(installLog.String()))

	assertPiProviderCatalog(t, ctx)

	fake := newPiFakeProvider(t)
	defer fake.Close()

	configPath := filepath.Join(home, "config.json")
	writePiJSON(t, filepath.Join(agentDir, "models.json"), map[string]any{
		"providers": map[string]any{
			"openai": map[string]any{
				"baseUrl": fake.URL() + "/v1",
				"models":  []map[string]any{piModelEntry("ocr-model")},
			},
			"openai-codex": map[string]any{
				"baseUrl": fake.URL(),
				"models":  []map[string]any{piModelEntry("gpt-5.4-codex")},
			},
		},
	})

	t.Run("api key", func(t *testing.T) {
		writePiJSON(t, configPath, map[string]any{"provider": "pi:openai", "model": "ocr-model"})
		out := captureStdout(t, func() {
			if err := runLLMTestWithConfigPath(configPath); err != nil {
				t.Fatalf("ocr llm test: %v", err)
			}
		})
		for _, want := range []string{"Source: Pi", "Provider: pi:openai", "Tool-call round trip verified"} {
			if !strings.Contains(out, want) {
				t.Errorf("llm test output missing %q:\n%s", want, out)
			}
		}

		fake.reset()
		repo := piReviewRepo(t)
		writePiJSON(t, configPath, map[string]any{"provider": "pi:openai", "model": "ocr-model"})
		reviewOut := captureStdout(t, func() {
			rootCmd.SetArgs([]string{
				"review", "--repo", repo, "--from", "HEAD~1", "--to", "HEAD",
				"--format", "json", "--audience", "agent",
			})
			if err := rootCmd.Execute(); err != nil {
				t.Fatalf("ocr review: %v", err)
			}
		})
		assertPiReviewOutput(t, reviewOut)

		fake.reset()
		scanOut := captureStdout(t, func() {
			rootCmd.SetArgs([]string{
				"scan", "--repo", repo, "--path", "a.go",
				"--format", "json", "--audience", "agent", "--no-plan",
			})
			if err := rootCmd.Execute(); err != nil {
				t.Fatalf("ocr scan: %v", err)
			}
		})
		assertPiScanOutput(t, scanOut)
	})

	t.Run("subscription oauth", func(t *testing.T) {
		jwt, err := writePiOAuthCredential(agentDir)
		if err != nil {
			t.Fatal(err)
		}
		writePiJSON(t, configPath, map[string]any{"provider": "pi:openai-codex", "model": "gpt-5.4-codex"})

		var statusOut bytes.Buffer
		piStatusCmd.SetOut(&statusOut)
		piStatusCmd.SetErr(io.Discard)
		piStatusCmd.SetContext(ctx)
		if err := piStatusCmd.RunE(piStatusCmd, []string{"openai-codex"}); err != nil {
			t.Fatalf("ocr pi status: %v", err)
		}
		if !strings.Contains(statusOut.String(), `"status":"ready"`) {
			t.Errorf("status output = %q, want a ready credential", statusOut.String())
		}

		out := captureStdout(t, func() {
			if err := runLLMTestWithConfigPath(configPath); err != nil {
				t.Fatalf("ocr llm test (codex): %v", err)
			}
		})
		if !strings.Contains(out, "Tool-call round trip verified") {
			t.Errorf("codex llm test output:\n%s", out)
		}

		request := fake.codexRequest()
		if request == nil {
			t.Fatal("the Codex adapter never reached the loopback server")
		}
		if got, want := request.header.Get("Authorization"), "Bearer "+jwt; got != want {
			t.Errorf("Authorization = %q, want the stored access token", got)
		}
		if got := request.header.Get("ChatGPT-Account-Id"); got != "acct_local" {
			t.Errorf("ChatGPT-Account-Id = %q, want the account claim", got)
		}
		if got := request.header.Get("Content-Encoding"); got != "zstd" {
			t.Errorf("Content-Encoding = %q, want zstd", got)
		}
		if request.bodyLen == 0 {
			t.Error("the Codex request body is empty")
		}
		if request.path != "/codex/responses" {
			t.Errorf("path = %q, want /codex/responses", request.path)
		}

		var logoutOut bytes.Buffer
		piLogoutCmd.SetOut(&logoutOut)
		piLogoutCmd.SetErr(io.Discard)
		piLogoutCmd.SetContext(ctx)
		if err := piLogoutCmd.RunE(piLogoutCmd, []string{"openai-codex"}); err != nil {
			t.Fatalf("ocr pi logout: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(agentDir, "auth.json"))
		switch {
		case os.IsNotExist(err):
		case err != nil:
			t.Fatal(err)
		default:
			var stored map[string]any
			if err := json.Unmarshal(data, &stored); err != nil {
				t.Fatal(err)
			}
			if _, ok := stored["openai-codex"]; ok {
				t.Error("logout left the Codex credential in auth.json")
			}
		}
	})
}

func assertPiProviderCatalog(t *testing.T, ctx context.Context) {
	t.Helper()
	providers, err := pibridge.Call(ctx, pibridge.Request{Op: pibridge.OpProviders})
	if err != nil {
		t.Fatalf("list Pi providers: %v", err)
	}
	if len(providers.Providers) < 40 {
		t.Fatalf("the installed Pi SDK exposes %d providers, want its full catalog", len(providers.Providers))
	}
	byID := make(map[string]pibridge.Provider, len(providers.Providers))
	for _, provider := range providers.Providers {
		byID[provider.ID] = provider
	}
	// google-ai-ultra and radius arrived in later Pi releases than the npm
	// latest dist-tag we found; their absence means the pinned SDK did not move.
	for _, id := range []string{"openai", "anthropic", "google", "amazon-bedrock", "google-ai-ultra", "radius"} {
		if _, ok := byID[id]; !ok {
			t.Errorf("provider %q is missing from the installed SDK", id)
		}
	}
	if provider := byID["google-ai-ultra"]; !provider.OAuth {
		t.Error("google-ai-ultra must support subscription OAuth")
	}
	if provider := byID["openai"]; !provider.APIKey {
		t.Error("openai must support an API key")
	}

	models, err := pibridge.Call(ctx, pibridge.Request{Op: pibridge.OpModels, Provider: "anthropic"})
	if err != nil {
		t.Fatalf("list anthropic models: %v", err)
	}
	if len(models.Models) == 0 {
		t.Fatal("anthropic must expose offline models")
	}
	typesafe, err := pibridge.Call(ctx, pibridge.Request{Op: pibridge.OpModels, Provider: "typesafe"})
	if err != nil {
		t.Fatalf("list typesafe models: %v", err)
	}
	if len(typesafe.Models) != 0 {
		t.Errorf("typesafe is remote-catalogued and must list no offline models, got %d", len(typesafe.Models))
	}
}

func assertPiReviewOutput(t *testing.T, out string) {
	t.Helper()
	var payload struct {
		Status   string `json:"status"`
		Comments []struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		} `json:"comments"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("review output is not JSON: %v\n%s", err, out)
	}
	if payload.Status != "complete" {
		t.Errorf("status = %q, want complete", payload.Status)
	}
	assertPiComment(t, payload.Comments)
}

func assertPiScanOutput(t *testing.T, out string) {
	t.Helper()
	var payload struct {
		Status   string `json:"status"`
		Comments []struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		} `json:"comments"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("scan output is not JSON: %v\n%s", err, out)
	}
	if payload.Status != "success" {
		t.Errorf("status = %q, want success", payload.Status)
	}
	assertPiComment(t, payload.Comments)
}

func assertPiComment(t *testing.T, comments []struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}) {
	t.Helper()
	for _, comment := range comments {
		if comment.Path == "a.go" && comment.Content == "deterministic pi bridge finding" {
			return
		}
	}
	t.Fatalf("comments = %+v, want the deterministic finding", comments)
}

// piFakeProvider answers both OpenAI chat completions and Codex responses from
// loopback, so no request can escape to a real API.
type piFakeProvider struct {
	server *httptest.Server

	mu           sync.Mutex
	codex        *piCodexRequest
	codexStreams atomic.Int64
}

type piCodexRequest struct {
	path    string
	header  http.Header
	bodyLen int
}

func newPiFakeProvider(t *testing.T) *piFakeProvider {
	t.Helper()
	f := &piFakeProvider{}
	f.server = httptest.NewServer(http.HandlerFunc(f.handle))
	return f
}

func (f *piFakeProvider) URL() string { return f.server.URL }
func (f *piFakeProvider) Close()      { f.server.Close() }

func (f *piFakeProvider) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.codex = nil
	f.codexStreams.Store(0)
}

func (f *piFakeProvider) codexRequest() *piCodexRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.codex
}

func (f *piFakeProvider) handle(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/codex/responses") {
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			return
		}
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.codex = &piCodexRequest{
			path:    r.URL.Path,
			header:  r.Header.Clone(),
			bodyLen: len(body),
		}
		first := f.codexStreams.Add(1) == 1
		f.mu.Unlock()
		if first {
			writePiCodexToolCall(w)
		} else {
			writePiCodexText(w, "codex round trip ok")
		}
		return
	}
	if strings.HasSuffix(r.URL.Path, "/responses") {
		f.handleResponses(w, r)
		return
	}

	var request struct {
		Stream   bool   `json:"stream"`
		Model    string `json:"model"`
		Messages []struct {
			Role string `json:"role"`
		} `json:"messages"`
		Tools []struct {
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tools"`
	}
	body, _ := io.ReadAll(r.Body)
	if err := json.Unmarshal(body, &request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	toolNames := make(map[string]bool, len(request.Tools))
	for _, tool := range request.Tools {
		toolNames[tool.Function.Name] = true
	}
	hasToolResult := false
	for _, message := range request.Messages {
		if message.Role == "tool" {
			hasToolResult = true
			break
		}
	}

	var toolName, toolArgs, text string
	switch {
	case toolNames["code_comment"] && !hasToolResult:
		toolName = "code_comment"
		toolArgs = `{"comments":[{"path":"a.go","line":2,"content":"deterministic pi bridge finding","category":"bug","severity":"high"}]}`
	case toolNames["code_comment"]:
		toolName = "task_done"
		toolArgs = `{"state":"DONE"}`
	case len(request.Tools) > 0 && !hasToolResult:
		toolName = request.Tools[0].Function.Name
		toolArgs = `{"note":"hi"}`
	case len(request.Tools) == 0:
		text = "plan: inspect the diff and report findings"
	default:
		text = "Pi bridge OK"
	}
	if toolName != "" {
		if request.Stream {
			writePiChatToolCall(w, toolName, toolArgs)
		} else {
			writePiChatToolCallJSON(w, request.Model, toolName, toolArgs)
		}
		return
	}
	if request.Stream {
		writePiChatText(w, text)
	} else {
		writePiChatTextJSON(w, request.Model, text)
	}
}

// handleResponses answers the OpenAI Responses API, which Pi selects by
// default for the openai provider. Its input uses typed items rather than
// chat roles, and tool results arrive as function_call_output items.
func (f *piFakeProvider) handleResponses(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var request struct {
		Stream bool   `json:"stream"`
		Model  string `json:"model"`
		Input  []struct {
			Type   string `json:"type"`
			Role   string `json:"role"`
			CallID string `json:"call_id"`
		} `json:"input"`
		Tools []struct {
			Type string `json:"type"`
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	toolNames := make(map[string]bool, len(request.Tools))
	for _, tool := range request.Tools {
		toolNames[tool.Name] = true
	}
	hasToolResult := false
	for _, item := range request.Input {
		if item.Type == "function_call_output" || item.Role == "tool" {
			hasToolResult = true
			break
		}
	}
	var toolName, toolArgs, text string
	switch {
	case toolNames["code_comment"] && !hasToolResult:
		toolName = "code_comment"
		toolArgs = `{"comments":[{"path":"a.go","line":2,"content":"deterministic pi bridge finding","category":"bug","severity":"high"}]}`
	case toolNames["code_comment"]:
		toolName = "task_done"
		toolArgs = `{"state":"DONE"}`
	case len(request.Tools) > 0 && !hasToolResult:
		toolName = request.Tools[0].Name
		toolArgs = `{"note":"hi"}`
	case len(request.Tools) == 0:
		text = "plan: inspect the diff and report findings"
	default:
		text = "Pi bridge OK"
	}
	if toolName != "" {
		if request.Stream {
			writePiResponsesToolCall(w, "resp_tool", request.Model, toolName, toolArgs)
		} else {
			writePiResponsesJSON(w, request.Model, "function_call", toolName, toolArgs)
		}
		return
	}
	if request.Stream {
		writePiResponsesText(w, "resp_text", request.Model, text)
	} else {
		writePiResponsesJSON(w, request.Model, "message", text, "")
	}
}

func writePiResponsesJSON(w http.ResponseWriter, model, kind, nameOrText, arguments string) {
	w.Header().Set("Content-Type", "application/json")
	output := map[string]any{"type": "message", "id": "msg_1", "role": "assistant", "status": "completed",
		"content": []any{map[string]any{"type": "output_text", "text": nameOrText, "annotations": []any{}}}}
	if kind == "function_call" {
		output = map[string]any{"type": "function_call", "id": "fc_1", "call_id": "call_1", "name": nameOrText,
			"arguments": arguments, "status": "completed"}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id": "resp_1", "object": "response", "created_at": 0, "status": "completed", "model": model,
		"output": []any{output},
		"usage":  map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15},
	})
}

func writePiResponsesToolCall(w http.ResponseWriter, id, model, name, arguments string) {
	events := []string{
		`event: response.output_item.added` + "\n" + `data: {"type":"response.output_item.added","sequence_number":0,"output_index":0,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":` + mustJSONString(name) + `,"arguments":"","status":"in_progress"}}`,
		`event: response.function_call_arguments.delta` + "\n" + `data: {"type":"response.function_call_arguments.delta","sequence_number":1,"item_id":"fc_1","output_index":0,"delta":` + mustJSONString(arguments) + `}`,
		`event: response.function_call_arguments.done` + "\n" + `data: {"type":"response.function_call_arguments.done","sequence_number":2,"item_id":"fc_1","output_index":0,"arguments":` + mustJSONString(arguments) + `}`,
		`event: response.output_item.done` + "\n" + `data: {"type":"response.output_item.done","sequence_number":3,"output_index":0,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":` + mustJSONString(name) + `,"arguments":` + mustJSONString(arguments) + `,"status":"completed"}}`,
		`event: response.completed` + "\n" + `data: {"type":"response.completed","sequence_number":4,"response":{"id":` + mustJSONString(id) + `,"object":"response","created_at":0,"status":"completed","model":` + mustJSONString(model) + `,"output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":` + mustJSONString(name) + `,"arguments":` + mustJSONString(arguments) + `,"status":"completed"}],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}}`,
	}
	writePiSSE(w, events, nil)
}

func writePiResponsesText(w http.ResponseWriter, id, model, text string) {
	events := []string{
		`event: response.output_item.added` + "\n" + `data: {"type":"response.output_item.added","sequence_number":0,"output_index":0,"item":{"type":"message","id":"msg_1","role":"assistant","content":[]}}`,
		`event: response.output_text.delta` + "\n" + `data: {"type":"response.output_text.delta","sequence_number":1,"item_id":"msg_1","content_index":0,"delta":` + mustJSONString(text) + `}`,
		`event: response.output_item.done` + "\n" + `data: {"type":"response.output_item.done","sequence_number":2,"output_index":0,"item":{"type":"message","id":"msg_1","role":"assistant","content":[{"type":"output_text","text":` + mustJSONString(text) + `}]}}`,
		`event: response.completed` + "\n" + `data: {"type":"response.completed","sequence_number":3,"response":{"id":` + mustJSONString(id) + `,"object":"response","created_at":0,"status":"completed","model":` + mustJSONString(model) + `,"output":[{"type":"message","id":"msg_1","role":"assistant","content":[{"type":"output_text","text":` + mustJSONString(text) + `}]}],"usage":{"input_tokens":10,"output_tokens":3,"total_tokens":13}}}`,
	}
	writePiSSE(w, events, nil)
}

func writePiChatToolCallJSON(w http.ResponseWriter, model, name, arguments string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id": "chatcmpl-tool", "object": "chat.completion", "created": 1, "model": model,
		"choices": []any{map[string]any{"index": 0, "finish_reason": "tool_calls",
			"message": map[string]any{"role": "assistant", "content": nil,
				"tool_calls": []any{map[string]any{"id": "call_1", "type": "function",
					"function": map[string]any{"name": name, "arguments": arguments}}}}}},
		"usage": map[string]any{"prompt_tokens": 9, "completion_tokens": 5, "total_tokens": 14},
	})
}

func writePiChatTextJSON(w http.ResponseWriter, model, text string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id": "chatcmpl-text", "object": "chat.completion", "created": 1, "model": model,
		"choices": []any{map[string]any{"index": 0, "finish_reason": "stop",
			"message": map[string]any{"role": "assistant", "content": text}}},
		"usage": map[string]any{"prompt_tokens": 5, "completion_tokens": 5, "total_tokens": 10},
	})
}

func writePiChatToolCall(w http.ResponseWriter, name, arguments string) {
	writePiSSE(w, nil, []any{
		map[string]any{"id": "chatcmpl-tool", "object": "chat.completion.chunk", "created": 1, "model": "ocr-model",
			"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"role": "assistant",
				"tool_calls": []any{map[string]any{"index": 0, "id": "call_1", "type": "function",
					"function": map[string]any{"name": name, "arguments": arguments}}}}}}},
		map[string]any{"id": "chatcmpl-tool", "object": "chat.completion.chunk", "created": 1, "model": "ocr-model",
			"choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": "tool_calls"}},
			"usage":   map[string]any{"prompt_tokens": 9, "completion_tokens": 5, "total_tokens": 14}},
	})
}

func writePiChatText(w http.ResponseWriter, text string) {
	writePiSSE(w, nil, []any{
		map[string]any{"id": "chatcmpl-text", "object": "chat.completion.chunk", "created": 1, "model": "ocr-model",
			"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"role": "assistant", "content": text}}}},
		map[string]any{"id": "chatcmpl-text", "object": "chat.completion.chunk", "created": 1, "model": "ocr-model",
			"choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}},
			"usage":   map[string]any{"prompt_tokens": 5, "completion_tokens": 5, "total_tokens": 10}},
	})
}

// writePiSSE emits chunks as SSE data frames and finishes the stream.
func writePiSSE(w http.ResponseWriter, events []string, chunks []any) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	for _, event := range events {
		fmt.Fprintf(w, "%s\n\n", event)
	}
	for _, chunk := range chunks {
		data, _ := json.Marshal(chunk)
		fmt.Fprintf(w, "data: %s\n\n", data)
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

func writePiCodexToolCall(w http.ResponseWriter) {
	events := []string{
		`event: response.output_item.added` + "\n" + `data: {"type":"response.output_item.added","sequence_number":0,"output_index":0,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"ocr_selftest","arguments":"","status":"in_progress"}}`,
		`event: response.function_call_arguments.delta` + "\n" + `data: {"type":"response.function_call_arguments.delta","sequence_number":1,"item_id":"fc_1","output_index":0,"delta":"{\"note\":\"hi\"}"}`,
		`event: response.function_call_arguments.done` + "\n" + `data: {"type":"response.function_call_arguments.done","sequence_number":2,"item_id":"fc_1","output_index":0,"arguments":"{\"note\":\"hi\"}"}`,
		`event: response.output_item.done` + "\n" + `data: {"type":"response.output_item.done","sequence_number":3,"output_index":0,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"ocr_selftest","arguments":"{\"note\":\"hi\"}","status":"completed"}}`,
		`event: response.completed` + "\n" + `data: {"type":"response.completed","sequence_number":4,"response":{"id":"resp_1","object":"response","created_at":0,"status":"completed","model":"gpt-5.4-codex","output":[{"type":"function_call","id":"fc_1","call_id":"call_1","name":"ocr_selftest","arguments":"{\"note\":\"hi\"}","status":"completed"}],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}}`,
	}
	writePiSSE(w, events, nil)
}

func writePiCodexText(w http.ResponseWriter, text string) {
	events := []string{
		`event: response.output_item.added` + "\n" + `data: {"type":"response.output_item.added","sequence_number":0,"output_index":0,"item":{"type":"message","id":"msg_1","role":"assistant","content":[]}}`,
		`event: response.output_text.delta` + "\n" + `data: {"type":"response.output_text.delta","sequence_number":1,"item_id":"msg_1","content_index":0,"delta":` + mustJSONString(text) + `}`,
		`event: response.output_item.done` + "\n" + `data: {"type":"response.output_item.done","sequence_number":2,"output_index":0,"item":{"type":"message","id":"msg_1","role":"assistant","content":[{"type":"output_text","text":` + mustJSONString(text) + `}]}}`,
		`event: response.completed` + "\n" + `data: {"type":"response.completed","sequence_number":3,"response":{"id":"resp_2","object":"response","created_at":0,"status":"completed","model":"gpt-5.4-codex","output":[{"type":"message","id":"msg_1","role":"assistant","content":[{"type":"output_text","text":` + mustJSONString(text) + `}]}],"usage":{"input_tokens":10,"output_tokens":3,"total_tokens":13}}}`,
	}
	writePiSSE(w, events, nil)
}

func mustJSONString(value string) string {
	data, _ := json.Marshal(value)
	return string(data)
}

func piModelEntry(id string) map[string]any {
	return map[string]any{
		"id":            id,
		"name":          id,
		"reasoning":     false,
		"input":         []string{"text"},
		"cost":          map[string]any{"input": 0, "output": 0, "cacheRead": 0, "cacheWrite": 0},
		"contextWindow": 100000,
		"maxTokens":     1000,
	}
}

func writePiJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readPiJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, value); err != nil {
		t.Fatal(err)
	}
}

func writePiOAuthCredential(agentDir string) (string, error) {
	b64 := func(value any) string {
		data, _ := json.Marshal(value)
		return base64.RawURLEncoding.EncodeToString(data)
	}
	jwt := b64(map[string]any{"alg": "none", "typ": "JWT"}) + "." +
		b64(map[string]any{"https://api.openai.com/auth": map[string]any{"chatgpt_account_id": "acct_local"}}) + ".sig"
	auth := map[string]any{
		"openai-codex": map[string]any{
			"type":    "oauth",
			"access":  jwt,
			"refresh": "refresh-test",
			"expires": time.Now().Add(24 * time.Hour).UnixMilli(),
		},
	}
	data, err := json.Marshal(auth)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(agentDir, "auth.json"), data, 0o600); err != nil {
		return "", err
	}
	return jwt, nil
}

// piReviewRepo creates a one-file repository with a single reviewable range.
func piReviewRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=ocr", "GIT_AUTHOR_EMAIL=ocr@example.test", "GIT_COMMITTER_NAME=ocr", "GIT_COMMITTER_EMAIL=ocr@example.test")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	run("init", "-q")
	run("config", "commit.gpgsign", "false")
	writeFile := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, "a.go"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("package a\n")
	run("add", "a.go")
	run("commit", "-q", "-m", "one")
	writeFile("package a\n\nfunc A() {}\n")
	run("add", "a.go")
	run("commit", "-q", "-m", "two")
	return repo
}
