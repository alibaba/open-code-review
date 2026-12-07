// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

func TestDiffContextFakeModelCannotReadRepository(t *testing.T) {
	freshOCRHome(t)
	repo := initTestGitRepo(t)
	commitFile(t, repo, "secret.go", "package example\nconst Secret = \"REPOSITORY_ONLY_SECRET\"\n", "secret")
	commitFile(t, repo, "changed.go", "package example\nconst Changed = 1\n", "old")
	base := revParse(t, repo, "HEAD")
	commitFile(t, repo, "changed.go", "package example\nconst Changed = 2\n", "new")

	var mutex sync.Mutex
	mainRequests := 0
	unexpectedRequests := 0
	promptSeen := false
	toolResults := make(map[string]string)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Tools    []llm.ToolDef `json:"tools"`
			Messages []llm.Message `json:"messages"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Error(err)
			http.Error(writer, "bad request", http.StatusBadRequest)
			return
		}
		mutex.Lock()
		defer mutex.Unlock()
		for _, message := range body.Messages {
			if strings.Contains(message.ExtractText(), "REPOSITORY_ONLY_SECRET") && message.Role != "assistant" {
				t.Errorf("repository-only content reached the model in a %s message", message.Role)
			}
			if message.Role == "system" && strings.Contains(message.ExtractText(), "other changed-file diffs available through file_read_diff") {
				promptSeen = true
			}
			if message.Role == "tool" {
				toolResults[message.ToolCallID] = message.ExtractText()
			}
		}

		var calls []llm.ToolCall
		if len(body.Tools) == 0 {
			unexpectedRequests++
		} else {
			mainRequests++
			var names []string
			for _, definition := range body.Tools {
				names = append(names, definition.Function.Name)
			}
			want := []string{"task_done", "code_comment", "file_read_diff"}
			if !reflect.DeepEqual(names, want) {
				t.Errorf("model-visible tools = %v, want %v", names, want)
			}
			if mainRequests == 1 {
				calls = []llm.ToolCall{
					{ID: "read-secret", Type: "function", Function: llm.FunctionCall{Name: "file_read", Arguments: `{"file_path":"secret.go"}`}},
					{ID: "find-secret", Type: "function", Function: llm.FunctionCall{Name: "file_find", Arguments: `{"query_name":"secret.go"}`}},
					{ID: "search-secret", Type: "function", Function: llm.FunctionCall{Name: "code_search", Arguments: `{"search_text":"REPOSITORY_ONLY_SECRET"}`}},
					{ID: "mcp-context", Type: "function", Function: llm.FunctionCall{Name: "mcp_repository_context", Arguments: `{}`}},
					{ID: "read-diff", Type: "function", Function: llm.FunctionCall{Name: "file_read_diff", Arguments: `{"path_array":["changed.go"]}`}},
				}
			} else {
				calls = []llm.ToolCall{{ID: "done", Type: "function", Function: llm.FunctionCall{Name: "task_done", Arguments: `{"state":"DONE"}`}}}
			}
		}
		message := map[string]any{"role": "assistant", "content": "unexpected non-main request"}
		finishReason := "stop"
		if len(calls) > 0 {
			message["content"] = ""
			message["tool_calls"] = calls
			finishReason = "tool_calls"
		}
		writer.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(writer).Encode(map[string]any{
			"id": "diff-context", "object": "chat.completion", "model": "test-model",
			"choices": []any{map[string]any{"index": 0, "finish_reason": finishReason, "message": message}},
			"usage":   map[string]int{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
		}); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	t.Setenv("OCR_LLM_URL", server.URL+"/v1/chat/completions")
	t.Setenv("OCR_LLM_TOKEN", "test-token")
	t.Setenv("OCR_LLM_MODEL", "test-model")
	t.Setenv("OCR_LLM_PROTOCOL", "openai")
	t.Setenv("OCR_USE_ANTHROPIC", "false")
	output := filepath.Join(t.TempDir(), "result.json")
	opts, err := parseReviewFlags([]string{
		"--repo", repo, "--from", base, "--to", "HEAD", "--context", "diff",
		"--no-plan", "--no-llm-grouping", "--format", "json", "--audience", "agent", "--output", output,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := executeReview(opts); err != nil {
		t.Fatal(err)
	}

	mutex.Lock()
	defer mutex.Unlock()
	if mainRequests != 2 || unexpectedRequests != 0 {
		t.Fatalf("requests = %d main, %d unexpected; want 2 main, 0 unexpected", mainRequests, unexpectedRequests)
	}
	if !promptSeen {
		t.Fatal("diff-mode prompt instruction was not sent")
	}
	for _, id := range []string{"read-secret", "find-secret", "search-secret", "mcp-context"} {
		if got := toolResults[id]; got != tool.NotAvailableMsg {
			t.Errorf("%s result = %q, want tool-not-available", id, got)
		}
	}
	if got := toolResults["read-diff"]; !strings.Contains(got, "Changed = 2") {
		t.Errorf("allowed diff result = %q, want the changed-file diff", got)
	}
	for id, result := range toolResults {
		if strings.Contains(result, "REPOSITORY_ONLY_SECRET") {
			t.Errorf("%s returned repository-only content: %q", id, result)
		}
	}

	raw, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var result jsonOutput
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if result.Manifest == nil || result.Manifest.SchemaVersion != session.ManifestSchemaVersionV2 ||
		result.Manifest.Execution.ContextMode != session.ContextModeDiff ||
		result.Manifest.Execution.GroupingMode != session.GroupingModePerFile ||
		result.Manifest.Execution.PlanningMode != session.PlanningModeDisabled {
		t.Fatalf("manifest execution provenance = %+v", result.Manifest)
	}
	resolvedRepo, err := resolveRepoDir(repo)
	if err != nil {
		t.Fatal(err)
	}
	sessionPath, err := session.SessionFilePath(resolvedRepo, result.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	persisted, err := os.ReadFile(sessionPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"contextMode":"diff"`, `"groupingMode":"per_file"`, `"planningMode":"disabled"`, `"context_mode":"diff"`, `"grouping_mode":"per_file"`, `"planning_mode":"disabled"`} {
		if !strings.Contains(string(persisted), want) {
			t.Errorf("session provenance missing %s", want)
		}
	}
}
