// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewtask

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	ocrmcp "github.com/alibaba/open-code-review/internal/mcp"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPToolExecutionResults(t *testing.T) {
	type reply struct {
		text     string
		failed   bool
		protocol bool
		feedback string
	}
	for _, test := range []struct {
		name    string
		replies []reply
	}{
		{"repeated execution errors", []reply{
			{text: "lookup failed", failed: true, feedback: "lookup failed"},
			{text: "lookup failed", failed: true, feedback: "second consecutive failure"},
			{text: "lookup failed", failed: true, feedback: "has failed repeatedly"},
		}},
		{"success resets failures", []reply{
			{text: "lookup failed", failed: true, feedback: "lookup failed"},
			{text: "resolved definition", feedback: "resolved definition"},
			{text: "lookup failed", failed: true, feedback: "lookup failed"},
		}},
		{"ordinary success", []reply{
			{text: "Example: Error executing a command", feedback: "Example: Error executing a command"},
		}},
		{"protocol error remains recoverable", []reply{
			{text: "protocol failure", failed: true, protocol: true, feedback: "protocol failure"},
			{text: "resolved definition", feedback: "resolved definition"},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var calls atomic.Int32
			server := mcp.NewServer(&mcp.Implementation{Name: "lookup-fixture", Version: "1"}, nil)
			server.AddTool(&mcp.Tool{Name: "lookup_symbol", InputSchema: map[string]any{"type": "object"}},
				func(_ context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
					var args struct {
						Step int `json:"step"`
					}
					if err := json.Unmarshal(request.Params.Arguments, &args); err != nil {
						return nil, err
					}
					if args.Step < 0 || args.Step >= len(test.replies) {
						return nil, fmt.Errorf("unexpected step %d", args.Step)
					}
					calls.Add(1)
					response := test.replies[args.Step]
					if response.protocol {
						return nil, fmt.Errorf("%s", response.text)
					}
					return &mcp.CallToolResult{IsError: response.failed, Content: []mcp.Content{
						&mcp.TextContent{Text: response.text},
					}}, nil
				})
			httpServer := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
				return server
			}, nil))
			defer httpServer.Close()
			client, err := ocrmcp.NewRemoteClient(t.Context(), "lookup-fixture", httpServer.URL, nil, "test")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = client.Close() }()
			registry := tool.NewRegistry()
			ocrmcp.RegisterAll(registry, client, nil)
			registry.Freeze()
			definitions := append(ocrmcp.CollectToolDefs([]*ocrmcp.Client{client}, registry), llm.ToolDef{
				Type: "function", Function: llm.FunctionDef{Name: "task_done"},
			})
			model := &fakeClient{}
			for index := range test.replies {
				model.responses = append(model.responses, &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{
					ToolCalls: []llm.ToolCall{{ID: fmt.Sprint(index), Type: "function", Function: llm.FunctionCall{
						Name: "lookup_symbol", Arguments: fmt.Sprintf(`{"step":%d}`, index),
					}}},
				}}}})
			}
			model.responses = append(model.responses, taskDoneResponse())
			history := session.New(t.TempDir(), "main", "fake", session.SessionOptions{})
			defer func() { _ = history.Finalize() }()
			runner := NewRunner(Deps{
				LLMClient: model, Model: "fake", Tools: registry, MainToolDefs: definitions, Session: history,
				Template: template.Template{MaxTokens: 100000, MaxToolRequestTimes: 10},
			})
			completed, stop, err := runner.RunMainTask(t.Context(), []llm.Message{msg("user", "Review the symbol")}, "file.go")
			if err != nil || !completed || stop != StopNone {
				t.Fatalf("tool failures must remain recoverable: completed=%t stop=%v err=%v", completed, stop, err)
			}
			if int(calls.Load()) != len(test.replies) || len(model.requests) != len(test.replies)+1 {
				t.Fatalf("MCP calls=%d LLM requests=%d", calls.Load(), len(model.requests))
			}
			records := history.GetOrCreateFileSession("file.go").TaskRecords[session.MainTask]
			wantFailures := 0
			for index, response := range test.replies {
				if response.failed {
					wantFailures++
				}
				if len(records[index].ToolResults) != 1 {
					t.Fatalf("round %d results: %+v", index, records[index].ToolResults)
				}
				entry := records[index].ToolResults[0]
				if entry.OK == response.failed || !strings.Contains(entry.Result, response.text) {
					t.Errorf("round %d session result: %+v", index, entry)
				}
				messages := model.requests[index+1].Messages
				feedback := messages[len(messages)-1].ExtractText()
				if !strings.Contains(feedback, response.feedback) {
					t.Errorf("round %d model feedback = %q, want %q", index, feedback, response.feedback)
				}
				if test.name == "success resets failures" && strings.Contains(feedback, "consecutive failure") {
					t.Errorf("successful tool call did not reset the retry streak: %s", feedback)
				}
			}
			if got := len(runner.ToolFailures()); got != wantFailures {
				t.Errorf("recorded %d tool failures, want %d", got, wantFailures)
			}
		})
	}
}
