// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCommandsNoSelectedInput(t *testing.T) {
	for _, command := range []string{"review", "scan"} {
		for _, scenario := range []string{"unsupported", "excluded", "empty", "mixed", "ignored"} {
			if command == "review" && scenario == "ignored" {
				continue
			}
			t.Run(command+"/"+scenario, func(t *testing.T) {
				freshOCRHome(t)
				repo := initTestGitRepo(t)
				var requests atomic.Int64
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					requests.Add(1)
					var body struct {
						Tools []json.RawMessage `json:"tools"`
					}
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
						http.Error(w, "invalid request", http.StatusBadRequest)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					response := `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"done","type":"function","function":{"name":"task_done","arguments":"{\"state\":\"DONE\"}"}}]},"finish_reason":"tool_calls"}]}`
					if len(body.Tools) == 0 {
						response = `{"choices":[{"message":{"role":"assistant","content":"Inspect the changed file."},"finish_reason":"stop"}]}`
					}
					if _, err := w.Write([]byte(response)); err != nil {
						t.Error(err)
					}
				}))
				defer server.Close()
				for name, value := range map[string]string{
					"OCR_LLM_URL": server.URL + "/v1/chat/completions", "OCR_LLM_TOKEN": "test-token",
					"OCR_LLM_MODEL": "test-model", "OCR_LLM_PROTOCOL": "openai", "OCR_USE_ANTHROPIC": "false",
				} {
					t.Setenv(name, value)
				}
				write := func(name, content string) {
					t.Helper()
					if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				args := []string{"--repo", repo, "--format", "json", "--audience", "agent", "--concurrency", "1"}
				switch scenario {
				case "unsupported":
					write("README.md", "changed documentation\n")
				case "excluded":
					write("main.go", "package example\n")
					args = append(args, "--exclude", "main.go")
				case "mixed":
					write("main.go", "package example\n")
					write("README.md", "changed documentation\n")
				case "empty":
					if command == "scan" {
						if err := os.Mkdir(filepath.Join(repo, "empty"), 0o700); err != nil {
							t.Fatal(err)
						}
						args = append(args, "--path", "empty")
					}
				case "ignored":
					gitCommitFile(t, repo, ".gitignore", "ignored.go\n", "ignore fixture")
					write("ignored.go", "package example\n")
					args = append(args, "--path", "ignored.go")
				}
				var runErr error
				captureStdout(t, func() {
					if command == "review" {
						opts, err := parseReviewFlags(args)
						if err != nil {
							t.Fatal(err)
						}
						runErr = executeReviewContext(t.Context(), opts)
					} else {
						args = append(args, "--no-plan", "--no-dedup", "--no-summary")
						opts, err := parseScanFlags(args)
						if err != nil {
							t.Fatal(err)
						}
						runErr = executeScanContext(t.Context(), opts)
					}
				})
				if scenario == "unsupported" || scenario == "excluded" {
					if runErr == nil || !strings.Contains(runErr.Error(), "no files were selected for "+command) {
						t.Fatalf("expected no-selected-input error, got %v", runErr)
					}
				} else if runErr != nil {
					t.Fatalf("expected successful %s control, got %v", scenario, runErr)
				}
				if got := requests.Load(); (scenario == "mixed") != (got > 0) {
					t.Fatalf("LLM requests = %d for %s", got, scenario)
				}
			})
		}
	}
}
