// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/alibaba/open-code-review/internal/behaviortask"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
)

func startWorkspaceToolModel(test *testing.T, respond func(http.ResponseWriter, llm.ChatRequest)) {
	test.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body llm.ChatRequest
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			test.Error(err)
			http.Error(writer, "invalid request", http.StatusBadRequest)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		respond(writer, body)
	}))
	test.Cleanup(server.Close)
	test.Setenv("OCR_LLM_URL", server.URL+"/v1/chat/completions")
	test.Setenv("OCR_LLM_TOKEN", "test-token")
	test.Setenv("OCR_LLM_MODEL", "test-model")
	test.Setenv("OCR_LLM_PROTOCOL", "openai")
	test.Setenv("OCR_USE_ANTHROPIC", "false")
}

func workspaceToolCall(id, name, args string) llm.ToolCall {
	return llm.ToolCall{ID: id, Type: "function", Function: llm.FunctionCall{Name: name, Arguments: args}}
}

func sendWorkspaceToolCalls(test *testing.T, writer http.ResponseWriter, calls ...llm.ToolCall) {
	test.Helper()
	choice := llm.Choice{FinishReason: "tool_calls", Message: llm.ResponseMessage{Role: "assistant", ToolCalls: calls}}
	if err := json.NewEncoder(writer).Encode(map[string]any{"choices": []llm.Choice{choice}}); err != nil {
		test.Error(err)
	}
}

func writeOversizedUntracked(t *testing.T, repo, name string) string {
	t.Helper()
	writeWorkspaceResumeFile(t, repo, name, "")
	file := filepath.Join(repo, name)
	if err := os.Truncate(file, model.MaxUntrackedFileBytes+1); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestWorkspaceAnalysisUsesOneSnapshot(test *testing.T) {
	for _, fixture := range []string{"tracked", "unborn"} {
		test.Run(fixture, func(test *testing.T) {
			freshOCRHome(test)
			repo := test.TempDir()
			gitIn(test, repo, "init", "-q")
			if fixture != "unborn" {
				commitFile(test, repo, "version.go", "package demo\nconst Value = 1\n", "base")
			}
			write := func(name, content string) error {
				return os.WriteFile(filepath.Join(repo, name), []byte(content), 0600)
			}
			if err := write("version.go", "package demo\nconst Value = 2\n"); err != nil {
				test.Fatal(err)
			}
			if fixture != "unborn" {
				gitIn(test, repo, "add", "version.go")
			} else {
				config, err := defaultConfigPath()
				if err != nil {
					test.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Dir(config), 0700); err != nil {
					test.Fatal(err)
				}
				if err := os.WriteFile(config, []byte(`{"mcp_servers":{"live":{"command":"git","args":["--version"],"setup":"git config --file mcp-started probe.ran yes"}}}`), 0600); err != nil {
					test.Fatal(err)
				}
			}
			if err := write("version.go", "package demo\nconst Value = 3\n"); err != nil {
				test.Fatal(err)
			}
			if err := write(".env", "DENIED_WORKSPACE_BYTES\n"); err != nil {
				test.Fatal(err)
			}
			large := writeOversizedUntracked(test, repo, "version-large.go")
			var mutex sync.Mutex
			started := map[string]bool{}
			seen := map[string]string{}
			startWorkspaceToolModel(test, func(writer http.ResponseWriter, body llm.ChatRequest) {
				mutex.Lock()
				defer mutex.Unlock()
				task := "review"
				for _, def := range body.Tools {
					if def.Function.Name == "submit_analysis" {
						task = "analysis"
					}
					if def.Function.Name == "submit_verdicts" {
						task = "verify"
					}
					if def.Function.Name == "file_read" && !strings.Contains(def.Function.Description, "captured workspace snapshot") {
						test.Errorf("incorrect tool source: %s", def.Function.Description)
					}
				}
				for _, message := range body.Messages {
					if message.Role != "tool" {
						continue
					}
					content := message.ExtractText()
					if task == "analysis" {
						var observation behaviortask.Observation
						if err := json.Unmarshal([]byte(content), &observation); err != nil {
							test.Error(err)
						}
						content = observation.ReturnedContent
					}
					seen[task+message.ToolCallID] = content
				}
				var calls []llm.ToolCall
				call := func(id, name, args string) {
					calls = append(calls, workspaceToolCall(id, name, args))
				}
				if !started[task] {
					if err := write("version-large.go", "package demo\nconst Value = 99\n"); err != nil {
						test.Error(err)
					}
					if err := write("version.go", "package demo\nconst Value = 4\n"); err != nil {
						test.Error(err)
					}
					if err := write("version-after.go", "package demo\n"); err != nil {
						test.Error(err)
					}
					started[task] = true
					call("read", "file_read", `{"file_path":"version.go"}`)
					call("omitted", "file_read", `{"file_path":"version-large.go"}`)
					call("omitted-patch", "file_read_diff", `{"path_array":["version-large.go"]}`)
					call("old", "file_read", `{"file_path":"version.go","side":"old"}`)
					call("patch", "file_read_diff", `{"path_array":["version.go"]}`)
					call("search", "code_search", `{"search_text":"Value"}`)
					call("find", "file_find", `{"query_name":"version"}`)
					if task == "review" && fixture == "tracked" {
						call("candidate", "code_comment", `{"comments":[{"path":"version.go","content":"Check the value","existing_code":"const Value = 3","severity":"high"},{"path":"version.go","content":"Check the type","existing_code":"const Value = 3","severity":"medium"}]}`)
					}
					if task != "review" {
						call("denied", "file_read", `{"file_path":".env"}`)
						call("denied-patch", "file_read_diff", `{"path_array":[".env"]}`)
						call("denied-search", "code_search", `{"search_text":"DENIED_WORKSPACE_BYTES"}`)
					}
				} else if task == "analysis" {
					call("done", "submit_analysis", `{"markdown":"Checked the workspace fixture."}`)
				} else if task == "verify" {
					call("done", "submit_verdicts", `{"verdicts":[{"id":"c0","fact":"supported"},{"id":"c1","fact":"supported"}]}`)
				} else {
					call("done", "task_done", `{}`)
				}
				sendWorkspaceToolCalls(test, writer, calls...)
			})
			output := filepath.Join(test.TempDir(), "result.json")
			if err := runReview([]string{"--repo", repo, "--preview", "--format", "json", "--output", output}); err != nil {
				test.Fatal(err)
			}
			previewData, err := os.ReadFile(output)
			var preview model.Preview
			if err != nil || json.Unmarshal(previewData, &preview) != nil || !slices.ContainsFunc(preview.Entries, func(item model.PreviewEntry) bool {
				return item.Path == "version-large.go" && !item.WillReview && item.ExcludeReason == model.ExcludeSnapshotSize
			}) {
				test.Fatalf("preview omitted file: %s, %v", previewData, err)
			}
			args := []string{"--repo", repo, "--analysis", "--format", "json", "--output", output, "--effort", "low"}
			if fixture == "unborn" {
				args = append(args, "--no-filter")
			}
			if err := runReview(args); err != nil {
				test.Fatal(err)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				test.Fatal(err)
			}
			var result jsonOutput
			if err := json.Unmarshal(data, &result); err != nil {
				test.Fatal(err)
			}
			if fixture == "unborn" {
				if _, err := os.Stat(filepath.Join(repo, "mcp-started")); !os.IsNotExist(err) {
					test.Fatalf("snapshot launched a live MCP setup: %v", err)
				}
				if err := os.Remove(filepath.Join(repo, "version-after.go")); err != nil {
					test.Fatal(err)
				}
				if err := write("version.go", "package demo\nconst Value = 3\n"); err != nil {
					test.Fatal(err)
				}
				resume := []string{"--repo", repo, "--resume", result.SessionID, "--format", "json", "--output", output, "--effort", "low", "--no-filter"}
				if err := runReview(resume); err == nil || !strings.Contains(err.Error(), "workspace changed") {
					test.Fatalf("newly reviewable file did not invalidate resume: %v", err)
				}
				if err := os.Truncate(large, model.MaxUntrackedFileBytes+1); err != nil {
					test.Fatal(err)
				}
				if err := runReview(resume); err != nil {
					test.Fatalf("resume unchanged untracked input: %v", err)
				}
				data, err := os.ReadFile(output)
				if err != nil {
					test.Fatal(err)
				}
				var child jsonOutput
				if err := json.Unmarshal(data, &child); err != nil || child.Manifest == nil || !child.Manifest.Input.WorkspaceSnapshot || len(child.Manifest.Coverage.Reused) != 1 || child.AnalysisMeta != nil {
					test.Fatalf("incorrect snapshot resume: %s, %v", data, err)
				}
				if err := write("version.go", "changed\n"); err != nil {
					test.Fatal(err)
				}
				if err := runReview(resume); err == nil || !strings.Contains(err.Error(), "workspace changed") {
					test.Fatalf("edited untracked input: %v", err)
				}
			}
			mutex.Lock()
			defer mutex.Unlock()
			report := result.AnalysisMeta
			if report == nil || report.Comparison.Mode != "workspace" || result.Manifest == nil || result.Manifest.Input.ResolvedHead != "" || result.ReviewStatus != "complete" {
				test.Fatalf("incorrect workspace result: %s", data)
			}
			if report.Status != "completed" || report.Comparison.HeadSource != "workspace_snapshot" || report.Comparison.Head == "" {
				test.Fatalf("missing snapshot: %+v", report)
			}
			if !slices.ContainsFunc(result.Manifest.Coverage.Excluded, func(item session.ExcludedItem) bool {
				return item.Path == "version-large.go" && item.ExcludeReason == model.ExcludeSnapshotSize
			}) || !slices.ContainsFunc(report.Scope, func(item diff.Change) bool {
				return item.NewPath == "version-large.go" && item.ExcludedReason == model.ExcludeSnapshotSize.Description()
			}) {
				test.Fatalf("omission missing from review or analysis: %s", data)
			}
			var text bytes.Buffer
			outputAnalysisText(&text, &analysisOutput{Report: report, ReviewStatus: result.ReviewStatus})
			if !strings.Contains(text.String(), " -> workspace snapshot ") {
				test.Fatalf("incorrect source in text output: %s", text.String())
			}
			tasks := []string{"review", "analysis"}
			if fixture == "tracked" {
				tasks = append(tasks, "verify")
				if result.Verification == nil || result.Verification.Status != "complete" || result.Verification.Kept != 2 {
					test.Fatalf("unexpected verification: %+v", result.Verification)
				}
			}
			for _, task := range tasks {
				if found := seen[task+"find"]; !strings.Contains(found, "version.go") || strings.Contains(found, "version-after.go") || strings.Contains(found, "version-large.go") {
					test.Errorf("%s/find: %q", task, found)
				}
				for _, id := range []string{"omitted", "omitted-patch"} {
					if content := seen[task+id]; !strings.Contains(content, model.ExcludeSnapshotSize.Description()) || strings.Contains(content, "Value = 99") {
						test.Errorf("%s/%s: %q", task, id, content)
					}
				}
				for _, id := range []string{"read", "patch", "search"} {
					content := seen[task+id]
					if !strings.Contains(content, "Value = 3") || strings.Contains(content, "Value = 4") || strings.Contains(content, "Value = 2") {
						test.Errorf("%s/%s: %q", task, id, content)
					}
				}
				if fixture == "tracked" && (!strings.Contains(seen[task+"old"], "Value = 1") || !strings.Contains(seen[task+"patch"], "-const Value = 1")) {
					test.Errorf("wrong old side for %s: %v", task, seen)
				}
				if task != "review" {
					for _, id := range []string{"denied", "denied-patch", "denied-search"} {
						if content := seen[task+id]; content == "" || strings.Contains(content, "DENIED_WORKSPACE_BYTES") {
							test.Errorf("unauthorized tool %s/%s: %q", task, id, content)
						}
					}
				}
			}
		})
	}
}

func TestWorkspaceSnapshotResumeRetriesPendingFile(test *testing.T) {
	freshOCRHome(test)
	repo := test.TempDir()
	gitIn(test, repo, "init", "-q")
	commitFile(test, repo, "c.go", "package p\n// base version\n", "base")
	writeWorkspaceResumeFile(test, repo, "a.go", workspaceResumeBody("a.go", "MARKER_ALPHA", "reusable"))
	writeWorkspaceResumeFile(test, repo, "c.go", workspaceResumeBody("c.go", "MARKER_GAMMA", "captured"))
	const edited = "package p\n// edited after resume\n"
	var mutex sync.Mutex
	resuming, editedOnDisk := false, false
	results := map[string]string{}
	startWorkspaceToolModel(test, func(writer http.ResponseWriter, request llm.ChatRequest) {
		mutex.Lock()
		defer mutex.Unlock()
		if slices.ContainsFunc(request.Tools, func(def llm.ToolDef) bool { return def.Function.Name == "submit_analysis" }) {
			if resuming {
				test.Error("resume issued a new Analysis request")
			}
			sendWorkspaceToolCalls(test, writer, workspaceToolCall("submit", "submit_analysis", `{"markdown":"Checked the workspace."}`))
			return
		}
		if len(request.Tools) == 0 {
			fmt.Fprint(writer, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"Inspect the changed file."}}]}`)
			return
		}
		pending := slices.ContainsFunc(request.Messages, func(message llm.Message) bool {
			return message.Role == "user" && strings.Contains(message.ExtractText(), "MARKER_GAMMA")
		})
		switch {
		case !resuming && pending:
			http.Error(writer, `{"error":{"message":"payment required"}}`, http.StatusPaymentRequired)
			return
		case resuming && !pending:
			test.Error("resume dispatched a review other than c.go")
		case resuming && !editedOnDisk:
			if err := os.WriteFile(filepath.Join(repo, "c.go"), []byte(edited), 0600); err != nil {
				test.Error(err)
			}
			editedOnDisk = true
			sendWorkspaceToolCalls(test, writer,
				workspaceToolCall("read", "file_read", `{"file_path":"c.go"}`),
				workspaceToolCall("patch", "file_read_diff", `{"path_array":["c.go"]}`))
			return
		case resuming:
			for _, message := range request.Messages {
				if message.Role == "tool" {
					results[message.ToolCallID] = message.ExtractText()
				}
			}
		}
		sendWorkspaceToolCalls(test, writer, workspaceToolCall("done", "task_done", `{}`))
	})
	run := func(flags ...string) (jsonOutput, error) {
		test.Helper()
		output := filepath.Join(test.TempDir(), "result.json")
		args := []string{"--repo", repo, "--format", "json", "--output", output, "--effort", "low", "--concurrency", "1", "--no-filter"}
		runErr := runReview(append(args, flags...))
		data, err := os.ReadFile(output)
		if err != nil {
			test.Fatalf("read result: %v (review: %v)", err, runErr)
		}
		var result jsonOutput
		if err := json.Unmarshal(data, &result); err != nil || result.Manifest == nil || !result.Manifest.Input.WorkspaceSnapshot {
			test.Fatalf("missing snapshot manifest: %s (%v)", data, err)
		}
		return result, runErr
	}
	parent, err := run("--analysis")
	if err == nil || parent.Status != "partial" || parent.SessionID == "" || parent.AnalysisMeta == nil || parent.AnalysisMeta.Status != "completed" {
		test.Fatalf("expected partial Review and completed Analysis: %s, %+v, %v", parent.Status, parent.AnalysisMeta, err)
	}
	coverage := parent.Manifest.Coverage
	if len(coverage.Completed) != 1 || coverage.Completed[0].Path != "a.go" || len(coverage.Failed) != 1 || coverage.Failed[0].Path != "c.go" {
		test.Fatalf("parent coverage: %+v", coverage)
	}
	mutex.Lock()
	resuming = true
	mutex.Unlock()
	child, err := run("--resume", parent.SessionID)
	if err != nil || child.Status != "complete" || child.Manifest.ParentRunID != parent.SessionID || child.Analysis != nil || child.AnalysisRaw != nil || child.AnalysisMeta != nil {
		test.Fatalf("expected a Review-only child: %+v, %v", child, err)
	}
	coverage = child.Manifest.Coverage
	if len(coverage.Reused) != 1 || coverage.Reused[0].Path != "a.go" || len(coverage.Completed) != 1 || coverage.Completed[0].Path != "c.go" {
		test.Fatalf("child coverage: %+v", coverage)
	}
	mutex.Lock()
	defer mutex.Unlock()
	if content, err := os.ReadFile(filepath.Join(repo, "c.go")); err != nil || string(content) != edited {
		test.Fatalf("expected the edit to reach disk: %q, %v", content, err)
	}
	for id, want := range map[string]string{"read": "// variant captured", "patch": "+// variant captured"} {
		if !strings.Contains(results[id], want) || strings.Contains(results[id], "edited after resume") {
			test.Errorf("%s did not return the captured c.go: %q", id, results[id])
		}
	}
	if !strings.Contains(results["patch"], "-// base version") {
		test.Errorf("patch lost its base: %q", results["patch"])
	}
	sessions, err := session.ListSessions(parent.AnalysisMeta.Comparison.Repository)
	if err != nil {
		test.Fatal(err)
	}
	saved := workspaceResumeChild(test, sessions, parent.SessionID)
	if saved.SessionID != child.SessionID || saved.Analysis != nil {
		test.Fatalf("unexpected persisted child: %+v", saved)
	}
	if _, err := os.Stat(filepath.Join(strings.TrimSuffix(saved.FilePath, ".jsonl"), "analysis")); !os.IsNotExist(err) {
		test.Errorf("unexpected child Analysis artifacts: %v", err)
	}
}

func TestWorkspaceCaptureFailureStartsNeitherTask(t *testing.T) {
	for _, analysis := range []bool{false, true} {
		t.Run(fmt.Sprint(analysis), func(t *testing.T) {
			home := freshOCRHome(t)
			repo := initResumeRepo(t)
			t.Setenv("GIT_NO_REPLACE_OBJECTS", "1")
			startWorkspaceToolModel(t, func(w http.ResponseWriter, _ llm.ChatRequest) {
				t.Error("model contacted after capture failure")
				http.Error(w, "unexpected request", http.StatusBadRequest)
			})
			args := []string{"--repo", repo}
			if analysis {
				args = append(args, "--analysis")
			}
			if err := runReview(args); err == nil || !strings.Contains(err.Error(), "GIT_NO_REPLACE_OBJECTS") {
				t.Fatalf("capture error: %v", err)
			}
			assertNoSessionStore(t, home)
		})
	}
}

func TestWorkspaceReportsOnlyOversizedAddition(t *testing.T) {
	freshOCRHome(t)
	repo := initResumeRepo(t)
	const name = "artifact-{0}.bin"
	writeOversizedUntracked(t, repo, name)
	startWorkspaceToolModel(t, func(w http.ResponseWriter, _ llm.ChatRequest) {
		t.Error("model contacted for an omitted file")
		http.Error(w, "unexpected request", http.StatusBadRequest)
	})
	for _, mode := range []string{"preview", "text", "json", "sarif"} {
		t.Run(mode, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "result")
			args := []string{"--repo", repo, "--output", output, "--exclude", name}
			if mode == "preview" {
				args = append(args, "--preview")
			} else {
				args = append(args, "--format", mode)
			}
			if err := runReview(args); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "json":
				var result jsonOutput
				if err := json.Unmarshal(data, &result); err != nil || result.Status != "skipped" || result.Manifest == nil || len(result.Manifest.Coverage.Excluded) != 1 {
					t.Fatalf("expected a skipped review: %s, %v", data, err)
				}
				item := result.Manifest.Coverage.Excluded[0]
				if item.Path != name || item.ExcludeReason != model.ExcludeSnapshotSize {
					t.Fatalf("unexpected exclusion: %+v", item)
				}
			case "sarif":
				var report sarifReport
				if err := json.Unmarshal(data, &report); err != nil || len(report.Runs) != 1 || len(report.Runs[0].Invocations) != 1 {
					t.Fatalf("invalid SARIF: %s, %v", data, err)
				}
				inv := report.Runs[0].Invocations[0]
				if !inv.ExecutionSuccessful || !slices.ContainsFunc(inv.ToolExecutionNotifications, func(item sarifNotification) bool {
					return item.Level == "warning" && strings.Contains(item.Message.Text, "artifact-{{0}}.bin") && strings.Contains(item.Message.Text, model.ExcludeSnapshotSize.Description())
				}) {
					t.Fatalf("unexpected omission notification: %+v", inv)
				}
			default:
				if !strings.Contains(string(data), name) || !strings.Contains(string(data), model.ExcludeSnapshotSize.Description()) {
					t.Fatalf("missing omission: %s", data)
				}
			}
		})
	}
}

func TestWorkspaceRequiresOmittedRuleContent(t *testing.T) {
	home := freshOCRHome(t)
	repo := initResumeRepo(t)
	for _, dir := range []string{".opencodereview", "rules"} {
		if err := os.Mkdir(filepath.Join(repo, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	writeWorkspaceResumeFile(t, repo, ".opencodereview/rule.json", `{"rules":[{"path":"*.go","rule":"rules/guide.md"}]}`)
	writeOversizedUntracked(t, repo, "rules/guide.md")
	startWorkspaceToolModel(t, func(w http.ResponseWriter, _ llm.ChatRequest) {
		t.Error("model contacted without required project rules")
		http.Error(w, "unexpected request", http.StatusBadRequest)
	})
	err := runReview([]string{"--repo", repo, "--analysis"})
	if err == nil || !strings.Contains(err.Error(), "rules/guide.md") || !strings.Contains(err.Error(), "file too large") {
		t.Fatalf("expected a rule capture error, got %v", err)
	}
	assertNoSessionStore(t, home)
}

func TestCanceledStandaloneReviewReleasesCapture(t *testing.T) {
	freshOCRHome(t)
	repo := initResumeRepo(t)
	writeWorkspaceResumeFile(t, repo, "addition.go", "package p\n")
	storage := t.TempDir()
	t.Setenv("TMPDIR", storage)
	t.Setenv("TMP", storage)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	startWorkspaceToolModel(t, func(w http.ResponseWriter, _ llm.ChatRequest) {
		paths, err := filepath.Glob(filepath.Join(storage, "ocr-workspace-*"))
		if err != nil || len(paths) != 1 {
			t.Errorf("expected one active capture: %v, %v", paths, err)
		}
		cancel()
	})
	opts, err := parseReviewFlags([]string{"--repo", repo, "--effort", "low", "--no-filter"})
	if err != nil {
		t.Fatal(err)
	}
	if err := executeReviewContext(ctx, opts); err == nil || ctx.Err() == nil {
		t.Fatalf("canceled run: %v (context %v)", err, ctx.Err())
	}
	paths, err := filepath.Glob(filepath.Join(storage, "ocr-workspace-*"))
	if err != nil || len(paths) != 0 {
		t.Fatalf("leaked capture: %v, %v", paths, err)
	}
}

func TestWorkspaceSelectionAcrossCommands(t *testing.T) {
	for _, unborn := range []bool{false, true} {
		t.Run(fmt.Sprint(unborn), func(t *testing.T) {
			freshOCRHome(t)
			repo := t.TempDir()
			gitIn(t, repo, "init", "-q")
			if !unborn {
				commitFile(t, repo, "tracked.go", "package p\nconst Value = 1\n", "base")
			}
			writeWorkspaceResumeFile(t, repo, "tracked.go", "package p\nconst Value = 2\n")
			gitIn(t, repo, "add", "tracked.go")
			writeWorkspaceResumeFile(t, repo, "tracked.go", "package p\nconst Value = 3\n")
			writeWorkspaceResumeFile(t, repo, "added.go", "package p\n")
			writeWorkspaceResumeFile(t, repo, ".gitignore", "ignored.go\n")
			writeWorkspaceResumeFile(t, repo, "ignored.go", "not reviewed\n")
			gitIn(t, repo, "init", "-q", "nested")
			writeWorkspaceResumeFile(t, repo, "nested/inner.go", "package inner\n")
			storage := t.TempDir()
			t.Setenv("TMPDIR", storage)
			t.Setenv("TMP", storage)
			countSnapshots := func(want int) {
				t.Helper()
				paths, err := filepath.Glob(filepath.Join(storage, "ocr-workspace-*"))
				if err != nil || len(paths) != want {
					t.Errorf("working snapshots: %v, %v; want %d", paths, err, want)
				}
			}
			startWorkspaceToolModel(t, func(w http.ResponseWriter, r llm.ChatRequest) {
				countSnapshots(1)
				for _, def := range r.Tools {
					if def.Function.Name == "submit_analysis" {
						sendWorkspaceToolCalls(t, w, workspaceToolCall("done", "submit_analysis", `{"markdown":"Checked the workspace."}`))
						return
					}
				}
				sendWorkspaceToolCalls(t, w, workspaceToolCall("done", "task_done", `{}`))
			})
			output := filepath.Join(t.TempDir(), "result.json")
			run := func(target any, flags ...string) {
				t.Helper()
				args := []string{"--repo", repo, "--format", "json", "--output", output, "--exclude", ".gitignore", "--no-filter", "--effort", "low"}
				if err := runReview(append(args, flags...)); err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(output)
				if err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(data, target); err != nil {
					t.Fatal(err)
				}
			}
			var preview model.Preview
			run(&preview, "--preview")
			countSnapshots(0)
			var selected []string
			for _, entry := range preview.Entries {
				if entry.WillReview {
					selected = append(selected, entry.Path)
				}
			}
			slices.Sort(selected)
			if !slices.Equal(selected, []string{"added.go", "tracked.go"}) {
				t.Fatalf("preview: %v", selected)
			}
			var plain, combined jsonOutput
			run(&plain)
			countSnapshots(0)
			writeWorkspaceResumeFile(t, repo, "nested/inner.go", "package changed\n")
			run(&combined, "--analysis")
			countSnapshots(0)
			if plain.Manifest == nil || combined.Manifest == nil || plain.Manifest.Input != combined.Manifest.Input || !slices.Equal(plain.Manifest.Coverage.Selected, combined.Manifest.Coverage.Selected) {
				t.Fatal("analysis changed Review input or selection")
			}
			var reviewed []string
			for _, item := range plain.Manifest.Coverage.Selected {
				reviewed = append(reviewed, item.Path)
			}
			slices.Sort(reviewed)
			if !slices.Equal(reviewed, selected) {
				t.Fatalf("preview %v; review %v", selected, reviewed)
			}
		})
	}
}

func TestStandaloneWorkspaceMutation(t *testing.T) {
	freshOCRHome(t)
	repo := initResumeRepo(t)
	commitFile(t, repo, "version.go", "package example\nconst Value = 1\n", "base")
	path := filepath.Join(repo, "version.go")
	if err := os.WriteFile(path, []byte("package example\nconst Value = 3\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for run, value := range []string{"const Value = 3", "const Value = 4"} {
		t.Run(value, func(t *testing.T) {
			phase := 0
			startWorkspaceToolModel(t, func(w http.ResponseWriter, body llm.ChatRequest) {
				phase++
				switch phase {
				case 1:
					if run == 0 {
						if err := os.WriteFile(path, []byte("package example\n\nconst Value = 4\n"), 0600); err != nil {
							t.Error(err)
						}
						if err := os.WriteFile(filepath.Join(repo, "version-after.dat"), []byte("extra"), 0600); err != nil {
							t.Error(err)
						}
					}
					sendWorkspaceToolCalls(t, w, workspaceToolCall("read", "file_read", `{"file_path":"version.go"}`), workspaceToolCall("patch", "file_read_diff", `{"path_array":["version.go"]}`), workspaceToolCall("search", "code_search", `{"search_text":"const Value"}`), workspaceToolCall("find", "file_find", `{"query_name":"version"}`))
				case 2:
					seen := map[string]string{}
					for _, message := range body.Messages {
						if message.Role == "tool" {
							seen[message.ToolCallID] = message.ExtractText()
						}
					}
					for _, id := range []string{"read", "patch", "search"} {
						if !strings.Contains(seen[id], value) {
							t.Errorf("%s: %q, want %q", id, seen[id], value)
						}
					}
					if !strings.Contains(seen["find"], "version.go") || strings.Contains(seen["find"], "version-after.dat") != (run == 1) {
						t.Errorf("file_find: %s", seen["find"])
					}
					sendWorkspaceToolCalls(t, w, workspaceToolCall("comment", "code_comment", fmt.Sprintf(`{"comments":[{"path":"version.go","content":"Check the value.","existing_code":%q}]}`, value)))
				default:
					sendWorkspaceToolCalls(t, w, workspaceToolCall("done", "task_done", `{}`))
				}
			})
			output := filepath.Join(t.TempDir(), "result.json")
			if err := runReview([]string{"--repo", repo, "--format", "json", "--output", output, "--exclude", "version-after.dat", "--no-filter", "--effort", "low"}); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			var result jsonOutput
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			if result.Manifest == nil || !result.Manifest.Input.WorkspaceSnapshot || len(result.Comments) != 1 || result.Comments[0].Path != "version.go" || result.Comments[0].StartLine != 2+run || result.Comments[0].EndLine != 2+run {
				t.Fatalf("incorrect captured finding: %+v", result.Comments)
			}
		})
	}
}

func TestWorkspaceToolsReachModelAndManifest(test *testing.T) {
	for _, unborn := range []bool{false, true} {
		test.Run(fmt.Sprint(unborn), func(test *testing.T) {
			freshOCRHome(test)
			repo := test.TempDir()
			gitIn(test, repo, "init", "-q")
			base := ""
			prefix := "SIDE: old\nSOURCE: empty-tree\n"
			if !unborn {
				commitFile(test, repo, "version.go", "package example\nconst Value = 1\n", "base")
				base = revParse(test, repo, "HEAD")
				prefix = "SIDE: old\nREVISION: " + base + "\n"
			}
			path := filepath.Join(repo, "version.go")
			if err := os.WriteFile(path, []byte("package example\nconst Value = 2\n"), 0o644); err != nil {
				test.Fatal(err)
			}
			gitIn(test, repo, "add", "version.go")
			if err := os.WriteFile(path, []byte("package example\nconst Value = 3\n"), 0o644); err != nil {
				test.Fatal(err)
			}
			var mutex sync.Mutex
			called := false
			seen := make(map[string]string)
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				var body struct {
					Tools    []llm.ToolDef `json:"tools"`
					Messages []llm.Message `json:"messages"`
				}
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					test.Error(err)
					http.Error(writer, "bad request", http.StatusBadRequest)
					return
				}
				mutex.Lock()
				defer mutex.Unlock()
				for _, message := range body.Messages {
					if message.Role == "tool" {
						seen[message.ToolCallID] = message.ExtractText()
					}
				}
				for _, definition := range body.Tools {
					switch definition.Function.Name {
					case "file_read", "code_search", "file_find":
						if !strings.Contains(definition.Function.Description, "captured workspace snapshot") || definition.Function.Parameters["properties"].(map[string]any)["side"] == nil {
							test.Errorf("model received wrong workspace schema: %s", definition.Function.Name)
						}
					}
				}
				message := map[string]any{"role": "assistant", "content": "Inspect the changed file."}
				finish := "stop"
				if len(body.Tools) > 0 {
					finish = "tool_calls"
					calls := []llm.ToolCall{{ID: "done", Type: "function", Function: llm.FunctionCall{Name: "task_done", Arguments: `{}`}}}
					if !called {
						called = true
						calls = []llm.ToolCall{
							{ID: "old-read", Type: "function", Function: llm.FunctionCall{Name: "file_read", Arguments: `{"file_path":"version.go","side":"old"}`}},
							{ID: "old-search", Type: "function", Function: llm.FunctionCall{Name: "code_search", Arguments: `{"search_text":"Value","side":"old"}`}},
							{ID: "old-find", Type: "function", Function: llm.FunctionCall{Name: "file_find", Arguments: `{"query_name":"version.go","side":"old"}`}},
							{ID: "new-read", Type: "function", Function: llm.FunctionCall{Name: "file_read", Arguments: `{"file_path":"version.go"}`}},
							{ID: "literal-miss", Type: "function", Function: llm.FunctionCall{Name: "code_search", Arguments: `{"search_text":"Value|Missing","file_patterns":["version.go"]}`}},
						}
					}
					message["tool_calls"] = calls
				}
				writer.Header().Set("Content-Type", "application/json")
				if err := json.NewEncoder(writer).Encode(map[string]any{
					"id": "workspace", "object": "chat.completion", "model": "test-model",
					"choices": []any{map[string]any{"index": 0, "finish_reason": finish, "message": message}},
					"usage":   map[string]int{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
				}); err != nil {
					test.Error(err)
				}
			}))
			defer server.Close()
			test.Setenv("OCR_LLM_URL", server.URL+"/v1/chat/completions")
			test.Setenv("OCR_LLM_TOKEN", "test-token")
			test.Setenv("OCR_LLM_MODEL", "test-model")
			test.Setenv("OCR_LLM_PROTOCOL", "openai")
			test.Setenv("OCR_USE_ANTHROPIC", "false")
			output := filepath.Join(test.TempDir(), "result.json")
			opts, err := parseReviewFlags([]string{"--repo", repo, "--format", "json", "--audience", "agent", "--output", output})
			if err != nil {
				test.Fatal(err)
			}
			if err := executeReview(opts); err != nil {
				test.Fatal(err)
			}
			mutex.Lock()
			for _, name := range []string{"old-read", "old-search", "old-find"} {
				if !strings.Contains(seen[name], prefix) {
					test.Errorf("%s lost the old source: %q", name, seen[name])
				}
			}
			if !strings.Contains(seen["new-read"], "Value = 3") {
				test.Errorf("new tool read staged content: %q", seen["new-read"])
			}
			const wantLiteralMiss = "No matches found\nSearch mode: literal. If you intended a regex search, set use_perl_regexp: true."
			if got := seen["literal-miss"]; got != wantLiteralMiss {
				test.Errorf("literal search miss sent to model: got %q, want %q", got, wantLiteralMiss)
			}
			if !unborn && (!strings.Contains(seen["old-read"], "Value = 1") || !strings.Contains(seen["old-search"], "Value = 1") || !strings.Contains(seen["old-find"], "version.go")) {
				test.Errorf("old tools did not use HEAD: %v", seen)
			}
			mutex.Unlock()
			raw, err := os.ReadFile(output)
			if err != nil {
				test.Fatal(err)
			}
			var result jsonOutput
			if err := json.Unmarshal(raw, &result); err != nil {
				test.Fatal(err)
			}
			if result.Manifest == nil || result.Manifest.Input.Mode != "workspace" || result.Manifest.Input.ResolvedBase != base || result.Manifest.Input.ResolvedHead != "" || result.Manifest.Input.ExactRange != "" || len(result.Manifest.Coverage.Completed) != 1 {
				test.Fatalf("wrong workspace manifest: %+v", result.Manifest)
			}
			resolvedRepo, err := resolveRepoDir(repo)
			if err != nil {
				test.Fatal(err)
			}
			sessionPath, err := session.SessionFilePath(resolvedRepo, result.SessionID)
			if err != nil {
				test.Fatal(err)
			}
			persisted, err := os.ReadFile(sessionPath)
			if err != nil || !strings.Contains(string(persisted), `"mode":"workspace"`) || (!unborn && !strings.Contains(string(persisted), `"resolved_base":"`+base+`"`)) {
				test.Fatalf("workspace baseline not persisted: %v", err)
			}
		})
	}
}
