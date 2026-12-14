// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/config/testconnection"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/spf13/cobra"
)

func TestRunLLMProvidersJSON(t *testing.T) {
	var out bytes.Buffer
	if err := runLLMProvidersTo(&out, true); err != nil {
		t.Fatalf("runLLMProvidersTo: %v", err)
	}

	var got []llmProviderJSON
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("JSON output: %v\n%s", err, out.String())
	}
	providers := llm.ListProviders()
	if len(got) != len(providers) {
		t.Fatalf("provider count = %d, want %d", len(got), len(providers))
	}
	for i, want := range providers {
		if got[i].Name != want.Name || got[i].DisplayName != want.DisplayName || got[i].Protocol != want.Protocol || got[i].BaseURL != want.BaseURL {
			t.Errorf("provider[%d] = %+v, want metadata from %+v", i, got[i], want)
		}
		if len(got[i].Models) != len(want.Models) {
			t.Errorf("provider[%d] models = %d, want %d", i, len(got[i].Models), len(want.Models))
		}
	}
	if strings.Contains(out.String(), "Built-in providers:") {
		t.Error("JSON output contains the human-readable table header")
	}
}

func TestRunLLMProvidersTable(t *testing.T) {
	var out bytes.Buffer
	if err := runLLMProvidersTo(&out, false); err != nil {
		t.Fatalf("runLLMProvidersTo: %v", err)
	}
	for _, want := range []string{"Built-in providers:", "NAME", "PROTOCOL", "BASE URL", "ocr config provider"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("table output missing %q", want)
		}
	}
}

func TestLLMProvidersTableFlushError(t *testing.T) {
	var stderr bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetErr(&stderr)
	cmd.SetOut(bufio.NewWriterSize(&failingWriter{err: io.ErrClosedPipe}, len("\nBuilt-in providers:\n")))
	err := llmProvidersCmd.RunE(cmd, nil)
	if !errors.Is(err, io.ErrClosedPipe) || !strings.Contains(err.Error(), "flush provider table") {
		t.Errorf("expected a contextual table flush error, got %v", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("subcommand wrote %q to stderr instead of leaving the diagnostic to the CLI", stderr.String())
	}
}

func TestLLMTestTimeout(t *testing.T) {
	tests := []struct {
		name            string
		taskSeconds     int
		endpointTimeout time.Duration
		want            time.Duration
	}{
		{name: "keeps thirty second floor", taskSeconds: 5, endpointTimeout: 10 * time.Second, want: 30 * time.Second},
		{name: "uses task timeout", taskSeconds: 120, endpointTimeout: 0, want: 120 * time.Second},
		{name: "raises deadline to endpoint timeout", taskSeconds: 120, endpointTimeout: 5 * time.Minute, want: 5 * time.Minute},
		{name: "does not lower a longer task timeout", taskSeconds: 120, endpointTimeout: time.Minute, want: 120 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := llmTestTimeout(tt.taskSeconds, tt.endpointTimeout); got != tt.want {
				t.Errorf("llmTestTimeout(%d, %s) = %s, want %s", tt.taskSeconds, tt.endpointTimeout, got, tt.want)
			}
		})
	}
}

// TestToolRoundTripNote guards the reporting contract for #1357: a provider that
// never calls the test tool leaves the round trip unproven, and saying so is the
// whole point — a plain success line is what let a broken provider look healthy.
func TestToolRoundTripNote(t *testing.T) {
	tests := []struct {
		name    string
		offered bool
		called  bool
		want    string
	}{
		{name: "no tool offered says nothing", offered: false, called: false, want: ""},
		{name: "tool called reports verified", offered: true, called: true, want: "verified"},
		{name: "tool not called reports unverified", offered: true, called: false, want: "unverified"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := toolRoundTripNote(tc.offered, tc.called)
			if tc.want == "" {
				if got != "" {
					t.Fatalf("note = %q, want empty", got)
				}
				return
			}
			if !strings.Contains(got, tc.want) {
				t.Fatalf("note = %q, want it to contain %q", got, tc.want)
			}
		})
	}
}

// TestToolRoundTripNote_UnverifiedIsNotMistakenForSuccess keeps the two states
// textually distinct, so neither reads as the other.
func TestToolRoundTripNote_UnverifiedIsNotMistakenForSuccess(t *testing.T) {
	unverified := toolRoundTripNote(true, false)
	if strings.Contains(unverified, "✓") {
		t.Errorf("unverified note must not carry a success mark: %q", unverified)
	}
}

// TestTestToolDef maps the configured tool onto the shape the LLM clients take.
func TestTestToolDef(t *testing.T) {
	spec := &testconnection.ToolSpec{
		Name:        "ocr_selftest",
		Description: "echoes",
		Parameters:  map[string]any{"type": "object"},
	}
	tools := testToolDefs(spec)
	if len(tools) != 1 {
		t.Fatalf("tools = %d, want 1", len(tools))
	}
	if tools[0].Type != "function" {
		t.Errorf("type = %q, want function", tools[0].Type)
	}
	if tools[0].Function.Name != "ocr_selftest" {
		t.Errorf("name = %q", tools[0].Function.Name)
	}
	if tools[0].Function.Parameters["type"] != "object" {
		t.Errorf("parameters not carried through: %v", tools[0].Function.Parameters)
	}
	if got := testToolDefs(nil); got != nil {
		t.Errorf("a task without a tool must offer none, got %v", got)
	}
}

// TestFindTestToolCall picks out the configured tool from a response, ignoring
// anything else the model may have asked for.
func TestFindTestToolCall(t *testing.T) {
	resp := &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{ToolCalls: []llm.ToolCall{
		{ID: "call_other", Function: llm.FunctionCall{Name: "something_else"}},
		{ID: "call_1", Function: llm.FunctionCall{Name: "ocr_selftest"}},
	}}}}}

	tc := findTestToolCall(resp, "ocr_selftest")
	if tc == nil {
		t.Fatal("expected the test tool call to be found")
	}
	if tc.ID != "call_1" {
		t.Errorf("ID = %q, want call_1", tc.ID)
	}
	if findTestToolCall(resp, "absent") != nil {
		t.Error("expected nil when the tool was not called")
	}
	if findTestToolCall(&llm.ChatResponse{}, "ocr_selftest") != nil {
		t.Error("expected nil for a response with no choices")
	}
}

// TestFindTestToolCall_EmptyNameMatchesNothing guards the task-without-a-tool
// path: an empty name must not match a provider's unnamed tool call, or the
// caller would go on to dereference a tool spec that does not exist.
func TestFindTestToolCall_EmptyNameMatchesNothing(t *testing.T) {
	resp := &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{ToolCalls: []llm.ToolCall{
		{ID: "call_unnamed", Function: llm.FunctionCall{Name: ""}},
	}}}}}

	if tc := findTestToolCall(resp, ""); tc != nil {
		t.Fatalf("empty name matched %q; a task with no tool must find nothing", tc.ID)
	}
}

// TestToolResultMessages_AnswersEveryCall guards the protocol rule both
// supported families share: an assistant turn carrying tool calls must be
// followed by a result for each one. Leaving any unanswered makes the next
// request fail for a reason that has nothing to do with the provider's handling
// of tool-call metadata, which is the only thing this test is trying to learn.
func TestToolResultMessages_AnswersEveryCall(t *testing.T) {
	spec := &testconnection.ToolSpec{Name: "ocr_selftest", Result: "ocr_selftest ok"}
	resp := &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{ToolCalls: []llm.ToolCall{
		{ID: "call_1", Function: llm.FunctionCall{Name: "file_read"}},
		{ID: "call_2", Function: llm.FunctionCall{Name: "ocr_selftest"}},
		{ID: "call_3", Function: llm.FunctionCall{Name: "code_search"}},
	}}}}}

	got := toolResultMessages(resp, spec)
	if len(got) != 3 {
		t.Fatalf("produced %d results for 3 tool calls, want 3", len(got))
	}
	for i, want := range []string{"call_1", "call_2", "call_3"} {
		if got[i].ToolCallID != want {
			t.Errorf("result %d answers %q, want %q", i, got[i].ToolCallID, want)
		}
		if got[i].Role != "tool" {
			t.Errorf("result %d role = %q, want tool", i, got[i].Role)
		}
	}
	if got[1].ExtractText() != "ocr_selftest ok" {
		t.Errorf("self-test call got %q, want the configured result", got[1].ExtractText())
	}
	if got[0].ExtractText() == "ocr_selftest ok" {
		t.Error("a tool the test never offered must not receive the self-test result")
	}
	if got[0].ExtractText() == "" {
		t.Error("every result needs content; an empty one is rejected by some providers")
	}
}

// TestToolResultMessages_NoCalls returns nothing when the model called nothing.
func TestToolResultMessages_NoCalls(t *testing.T) {
	if got := toolResultMessages(&llm.ChatResponse{}, nil); len(got) != 0 {
		t.Fatalf("got %d results for a response with no tool calls", len(got))
	}
}

// TestSecondTurnPairsEveryToolCall is the regression test for the review on
// #1394: the second request replays the whole assistant turn, so every tool
// call in it must be answered exactly once. An unanswered call makes a working
// provider reject the request, which is indistinguishable from the provider
// rejection this command exists to detect.
func TestSecondTurnPairsEveryToolCall(t *testing.T) {
	type probeRequest struct {
		Messages []struct {
			Role       string `json:"role"`
			Content    any    `json:"content"`
			ToolCallID string `json:"tool_call_id"`
			ToolCalls  []struct {
				llm.ToolCall
				Extra map[string]map[string]string `json:"extra_content"`
			} `json:"tool_calls"`
		} `json:"messages"`
	}
	const firstReply = `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[
		{"id":"call_1","type":"function","function":{"name":"ocr_selftest","arguments":"{}"},"extra_content":{"google":{"thought_signature":"probe"}}},
		{"id":"call_2","type":"function","function":{"name":"file_read","arguments":"{}"}},
		{"id":"call_3","type":"function","function":{"name":"ocr_selftest","arguments":"{}"}}
	]}}]}`
	for _, status := range []int{http.StatusOK, http.StatusBadRequest} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			requests := make(chan probeRequest, 2)
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				var body probeRequest
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					t.Error(err)
					http.Error(writer, "invalid request", http.StatusBadRequest)
					return
				}
				select {
				case requests <- body:
				default:
					t.Error("unexpected third request")
					http.Error(writer, "extra request", http.StatusBadRequest)
					return
				}
				writer.Header().Set("Content-Type", "application/json")
				if len(requests) == 1 {
					io.WriteString(writer, firstReply)
				} else if status == http.StatusOK {
					io.WriteString(writer, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"done"}}]}`)
				} else {
					http.Error(writer, `{"error":{"message":"invalid replay"}}`, status)
				}
			}))
			defer server.Close()
			t.Setenv("OCR_LLM_URL", server.URL+"/v1/chat/completions")
			t.Setenv("OCR_LLM_TOKEN", "test-token")
			t.Setenv("OCR_LLM_MODEL", "test-model")
			t.Setenv("OCR_LLM_PROTOCOL", "openai")
			t.Setenv("OCR_LLM_AUTH_HEADER", "")
			t.Setenv("OCR_LLM_EXTRA_HEADERS", "")
			t.Setenv("OCR_LLM_TIMEOUT", "5")
			err := runLLMTestWithConfigPath(filepath.Join(t.TempDir(), "config.json"))
			if status == http.StatusOK && err != nil {
				t.Fatal(err)
			}
			if status != http.StatusOK && (err == nil || !strings.Contains(err.Error(), "llm request after tool call failed")) {
				t.Fatalf("expected second request failure, got %v", err)
			}
			if len(requests) != 2 {
				t.Fatalf("got %d requests, want 2", len(requests))
			}
			first, second := <-requests, <-requests
			if len(second.Messages) != len(first.Messages)+4 {
				t.Fatalf("want one assistant message and three tool results, got %d new messages", len(second.Messages)-len(first.Messages))
			}
			turn := second.Messages[len(first.Messages):]
			if turn[0].Role != "assistant" || len(turn[0].ToolCalls) != 3 || turn[0].ToolCalls[0].Extra["google"]["thought_signature"] != "probe" {
				t.Fatalf("missing assistant calls or signature: %+v", turn[0])
			}
			for index, id := range []string{"call_1", "call_2", "call_3"} {
				wantName, wantResult := "ocr_selftest", "ocr_selftest ok"
				if id == "call_2" {
					wantName, wantResult = "file_read", unofferedToolResult
				}
				call, result := turn[0].ToolCalls[index], turn[index+1]
				if call.ID != id || call.Function.Name != wantName || result.Role != "tool" || result.ToolCallID != id || result.Content != wantResult {
					t.Errorf("bad replay for %s: call=%+v result=%+v", id, call, result)
				}
			}
		})
	}
}

func TestLLMTestCommand_UsesDefaultConfigPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	original := runLLMTestPath
	t.Cleanup(func() { runLLMTestPath = original })
	var gotPath string
	runLLMTestPath = func(configPath string) error {
		gotPath = configPath
		return nil
	}

	if err := llmTestCmd.RunE(llmTestCmd, nil); err != nil {
		t.Fatalf("llm test: %v", err)
	}
	if want := filepath.Join(home, ".opencodereview", "config.json"); gotPath != want {
		t.Fatalf("config path = %q, want %q", gotPath, want)
	}
}
