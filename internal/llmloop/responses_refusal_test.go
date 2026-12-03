// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llmloop

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/session"
)

func TestResponsesRefusalStopsTaskWithoutEmptyResponseRetries(t *testing.T) {
	const refusalText = "I cannot provide a review of this input."
	refusal := `{"type":"message","id":"msg_refusal","role":"assistant","status":"completed","content":[{"type":"refusal","refusal":"` + refusalText + `"}]}`
	submission := `{"type":"function_call","id":"fc_submit","call_id":"call_submit","name":"submit_test_result","arguments":"{\"value\":42}","status":"completed"}`
	text := `{"type":"message","id":"msg_text","role":"assistant","status":"completed","content":[{"type":"output_text","text":"Reviewing the refusal-handling code."}]}`
	cases := []struct {
		name    string
		items   []string
		refused bool
	}{
		{"refusal", []string{refusal}, true},
		{"tool", []string{submission}, false},
		{"text_and_tool", []string{text, submission}, false},
		{"tool_and_refusal", []string{submission, refusal}, true},
	}
	for _, streaming := range []bool{false, true} {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("streaming=%t/%s", streaming, tc.name), func(t *testing.T) {
				t.Setenv("OCR_HOME", t.TempDir())
				body := `{"id":"resp_fixture","object":"response","model":"gpt-test","status":"completed","output":[` + strings.Join(tc.items, ",") + `],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}`
				var requests atomic.Int32
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					requests.Add(1)
					if streaming {
						w.Header().Set("Content-Type", "text/event-stream")
						for index, item := range tc.items {
							fmt.Fprintf(w, "event: response.output_item.done\ndata: {\"type\":\"response.output_item.done\",\"output_index\":%d,\"sequence_number\":%d,\"item\":%s}\n\n", index, index+1, item)
						}
						fmt.Fprintf(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"sequence_number\":%d,\"response\":%s}\n\n", len(tc.items)+1, body)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprint(w, body)
				}))
				defer server.Close()

				client := llm.NewOpenAIResponsesClient(llm.ClientConfig{
					URL: server.URL + "/v1", APIKey: "test-key", Model: "gpt-test", RequiresStreaming: streaming,
				})
				history := session.New(t.TempDir(), "main", "gpt-test", session.SessionOptions{})
				t.Cleanup(func() { _ = history.Finalize() })
				task := testTask()
				task.MaxRounds = 2
				toolExecutions := 0
				execute := task.ExecuteTool
				task.ExecuteTool = func(ctx context.Context, key string, call llm.ToolCall, rec *session.TaskRecord, thinking string) ToolOutcome {
					toolExecutions++
					return execute(ctx, key, call, rec, thinking)
				}
				runner := NewRunner(Deps{LLMClient: client, Session: history}, task)
				result, err := runner.Run(t.Context(), taskMessages(), "data")

				if got := requests.Load(); got != 1 {
					t.Errorf("HTTP requests = %d, want 1", got)
				}
				if tc.refused {
					if err == nil || !strings.Contains(err.Error(), "refused") {
						t.Fatalf("Run = %+v, %v; want an explicit refusal error", result, err)
					}
					if result.Completed || history.LLMFailures() != 1 || toolExecutions != 0 {
						t.Errorf("completed = %t, LLM failures = %d, tool executions = %d; want false, 1, 0", result.Completed, history.LLMFailures(), toolExecutions)
					}
					if !strings.Contains(err.Error(), refusalText) {
						t.Errorf("error lost the provider's refusal explanation: %v", err)
					}
				} else if err != nil || !result.Completed || history.LLMFailures() != 0 || toolExecutions != 1 {
					t.Errorf("normal submission = %+v, %v; LLM failures = %d", result, err, history.LLMFailures())
				}
			})
		}
	}
}
