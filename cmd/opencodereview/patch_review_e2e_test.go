// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
)

func patchReviewGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func writeReviewPatch(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "changes.diff")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPatchReviewPreviewSelectsOnlySuppliedFile(t *testing.T) {
	freshOCRHome(t)
	repo := initTestGitRepo(t)
	gitCommitFile(t, repo, "base.go", "package example\n", "base")
	for _, file := range []string{"a.go", "b.go"} {
		if err := os.WriteFile(filepath.Join(repo, file), []byte("package example\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	patchReviewGit(t, repo, "add", "a.go", "b.go")
	patchReviewGit(t, repo, "commit", "-m", "add two files")
	patch := writeReviewPatch(t, patchReviewGit(t, repo, "diff", "--no-color", "HEAD~1", "HEAD", "--", "a.go"))

	preview := previewJSON(t, repo, "--patch-file", patch, "--to", "HEAD")
	if len(preview.Entries) != 1 || preview.Entries[0].Path != "a.go" || !preview.Entries[0].WillReview || preview.Entries[0].Insertions != 1 {
		t.Fatalf("want only a.go eligible for review with one insertion, got %+v", preview.Entries)
	}
	excluded := previewJSON(t, repo, "--patch-file", patch, "--to", "HEAD", "--exclude", "a.go")
	if len(excluded.Entries) != 1 || excluded.Entries[0].WillReview || excluded.Entries[0].ExcludeReason != model.ExcludeUserRule {
		t.Fatalf("expected existing exclusions to apply to a supplied patch: %+v", excluded.Entries)
	}
}

func TestPatchReviewPreviewResolvesTargetDespiteGitWarning(t *testing.T) {
	freshOCRHome(t)
	repo := initTestGitRepo(t)
	gitCommitFile(t, repo, "base.go", "package example\n", "base")
	gitCommitFile(t, repo, "a.go", "package example\n", "add a")
	patchReviewGit(t, repo, "config", "core.warnAmbiguousRefs", "true")
	patchReviewGit(t, repo, "branch", "review-target")
	patchReviewGit(t, repo, "tag", "review-target")
	patch := writeReviewPatch(t, patchReviewGit(t, repo, "diff", "--no-color", "HEAD~1", "HEAD"))

	preview := previewJSON(t, repo, "--patch-file", patch, "--to", "review-target")
	if len(preview.Entries) != 1 || preview.Entries[0].Path != "a.go" || !preview.Entries[0].WillReview {
		t.Fatalf("want a.go eligible for review despite the Git warning, got %+v", preview.Entries)
	}
}

type patchToolCall struct {
	ID   string
	Name string
	Args any
}

func patchModelReply(w http.ResponseWriter, calls ...patchToolCall) {
	toolCalls := make([]any, 0, len(calls))
	for _, call := range calls {
		args, _ := json.Marshal(call.Args)
		toolCalls = append(toolCalls, map[string]any{"id": call.ID, "type": "function", "function": map[string]string{"name": call.Name, "arguments": string(args)}})
	}
	message := map[string]any{"role": "assistant", "content": "Inspect the supplied changes."}
	reason := "stop"
	if len(calls) != 0 {
		message["tool_calls"] = toolCalls
		reason = "tool_calls"
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"id": "patch-test", "object": "chat.completion", "model": "test-model", "choices": []any{map[string]any{"index": 0, "finish_reason": reason, "message": message}}, "usage": map[string]int{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}})
}

type patchModelRequest struct {
	Tools    []llm.ToolDef `json:"tools"`
	Messages []struct {
		Role       string          `json:"role"`
		ToolCallID string          `json:"tool_call_id"`
		Content    json.RawMessage `json:"content"`
	} `json:"messages"`
}

func runPatchWithModel(t *testing.T, repo, patch, target string, handle func(http.ResponseWriter, patchModelRequest)) jsonOutput {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req patchModelRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		handle(w, req)
	}))
	t.Cleanup(server.Close)
	t.Setenv("OCR_LLM_URL", server.URL+"/v1/chat/completions")
	t.Setenv("OCR_LLM_TOKEN", "test-token")
	t.Setenv("OCR_LLM_MODEL", "test-model")
	t.Setenv("OCR_LLM_PROTOCOL", "openai")
	t.Setenv("OCR_USE_ANTHROPIC", "false")
	output := filepath.Join(t.TempDir(), "review.json")
	if err := runReview([]string{"--repo", repo, "--patch-file", patch, "--to", target, "--format", "json", "--audience", "agent", "--output", output, "--no-filter", "--effort", "low"}); err != nil {
		t.Fatalf("patch review failed: %v", err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var result jsonOutput
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestPatchReviewReadsTargetCommitOutsidePatch(t *testing.T) {
	freshOCRHome(t)
	repo := initTestGitRepo(t)
	gitCommitFile(t, repo, "base.go", "package example\n", "base")
	gitCommitFile(t, repo, "a.go", "package example\nconst SelectedMarker = 1\n", "add a")
	gitCommitFile(t, repo, "b.go", "package example\nconst version = \"target-context-marker\"\n", "add b")
	target := strings.TrimSpace(patchReviewGit(t, repo, "rev-parse", "HEAD"))
	patch := writeReviewPatch(t, patchReviewGit(t, repo, "diff", "--no-color", "HEAD~2", target, "--", "a.go"))
	gitCommitFile(t, repo, "b.go", "package example\nconst version = \"workspace-context-marker\"\n", "move checkout")

	result := runPatchWithModel(t, repo, patch, target, func(w http.ResponseWriter, req patchModelRequest) {
		if len(req.Tools) == 0 {
			patchModelReply(w)
			return
		}
		for _, def := range req.Tools {
			if def.Function.Name == "file_read" || def.Function.Name == "code_search" {
				props, _ := def.Function.Parameters["properties"].(map[string]any)
				if _, ok := props["side"]; ok {
					t.Errorf("%s unexpectedly exposes another snapshot", def.Function.Name)
				}
			}
		}
		seen := make(map[string]string)
		for _, msg := range req.Messages {
			if msg.Role == "tool" {
				var content string
				_ = json.Unmarshal(msg.Content, &content)
				seen[msg.ToolCallID] = content
			}
		}
		if len(seen) == 0 {
			patchModelReply(w,
				patchToolCall{"read", "file_read", map[string]string{"file_path": "b.go"}},
				patchToolCall{"search", "code_search", map[string]string{"search_text": "target-context-marker"}},
				patchToolCall{"diff", "file_read_diff", map[string]any{"path_array": []string{"a.go", "b.go"}}})
			return
		}
		for _, id := range []string{"read", "search"} {
			if got := seen[id]; !strings.Contains(got, "target-context-marker") || strings.Contains(got, "workspace-context-marker") {
				t.Errorf("%s did not read the target commit: %q", id, got)
			}
		}
		if got := seen["diff"]; !strings.Contains(got, "+const SelectedMarker = 1") || strings.Contains(got, "target-context-marker") {
			t.Errorf("diff tool returned the wrong changes: %q", got)
		}
		patchModelReply(w, patchToolCall{"done", "task_done", map[string]string{"state": "DONE"}})
	})
	manifest := result.Manifest
	if manifest == nil || manifest.Input.Mode != "patch" || manifest.Input.ResolvedHead != target || manifest.Input.ResolvedBase != "" ||
		len(manifest.Coverage.Completed) != 1 || manifest.Coverage.Completed[0].Path != "a.go" {
		t.Fatalf("unexpected patch review manifest: %+v", manifest)
	}
	for _, tool := range []string{"file_read", "code_search", "file_read_diff"} {
		if result.ToolCalls == nil || result.ToolCalls.ByTool[tool] != 1 {
			t.Errorf("expected the model to call %s once, got %+v", tool, result.ToolCalls)
		}
	}
}

func TestPatchReviewPublishesOnlyFindingsOnRetainedHunks(t *testing.T) {
	freshOCRHome(t)
	repo := initTestGitRepo(t)
	gap := strings.Repeat("// unchanged\n", 12)
	gitCommitFile(t, repo, "a.go", "package example\n"+gap+"const Selected = 0\n", "base")
	gitCommitFile(t, repo, "a.go", "package example\nconst Omitted = 1\n"+gap+"const Selected = 2\n", "change")
	full := patchReviewGit(t, repo, "diff", "--no-color", "-U1", "HEAD~1", "HEAD")
	hi := strings.Index(full, "\n@@ ")
	if hi < 0 {
		t.Fatalf("expected a first hunk: %s", full)
	}
	next := strings.Index(full[hi+1:], "\n@@ ")
	if next < 0 {
		t.Fatalf("expected two hunks: %s", full)
	}
	patch := writeReviewPatch(t, full[:hi]+full[hi+1+next:])
	result := runPatchWithModel(t, repo, patch, "HEAD", func(w http.ResponseWriter, req patchModelRequest) {
		if len(req.Tools) == 0 {
			patchModelReply(w)
			return
		}
		if patchModelHasToolResult(req) {
			patchModelReply(w, patchToolCall{"done", "task_done", map[string]string{"state": "DONE"}})
			return
		}
		messages, _ := json.Marshal(req.Messages)
		if strings.Contains(string(messages), "const Omitted = 1") || !strings.Contains(string(messages), "+const Selected = 2") {
			t.Errorf("model did not receive only the selected hunk: %s", messages)
		}
		patchModelReply(w, patchToolCall{"comment", "code_comment", map[string]any{"comments": []map[string]string{
			{"path": "a.go", "existing_code": "const Selected = 2", "content": "Selected finding"},
			{"path": "a.go", "existing_code": "const Omitted = 1", "content": "Omitted finding"},
			{"path": "a.go", "existing_code": "// unchanged", "content": "Context finding"},
			{"path": "a.go", "existing_code": "const Selected = 0", "content": "Old-side finding"},
			{"path": "outside.go", "existing_code": "const Selected = 2", "content": "Outside finding"},
		}}})
	})
	if len(result.Comments) != 1 || result.Comments[0].Path != "a.go" || result.Comments[0].StartLine != 15 || result.Comments[0].EndLine != 15 || result.Comments[0].Content != "Selected finding" {
		t.Fatalf("want only a.go:15 on the new side, got %+v", result.Comments)
	}
}

func TestPatchReviewDeletionFindingNeedsAdjacentContext(t *testing.T) {
	for _, tc := range []struct {
		name, unified string
		wantLine      int
	}{
		{"neighbor", "-U1", 1},
		{"no neighbor", "-U0", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			freshOCRHome(t)
			repo := initTestGitRepo(t)
			gitCommitFile(t, repo, "a.go", "package example\nconst Guard = true\nconst Remains = 1\n", "before")
			gitCommitFile(t, repo, "a.go", "package example\nconst Remains = 1\n", "remove guard")
			patch := writeReviewPatch(t, patchReviewGit(t, repo, "diff", "--no-color", tc.unified, "HEAD~1", "HEAD"))
			result := runPatchWithModel(t, repo, patch, "HEAD", func(w http.ResponseWriter, req patchModelRequest) {
				if len(req.Tools) == 0 {
					patchModelReply(w)
					return
				}
				if patchModelHasToolResult(req) {
					patchModelReply(w, patchToolCall{"done", "task_done", map[string]string{"state": "DONE"}})
					return
				}
				patchModelReply(w, patchToolCall{"comment", "code_comment", map[string]any{"comments": []map[string]string{
					{"path": "a.go", "existing_code": "const Guard = true", "content": "Removing Guard removes an expected check.", "suggestion_code": "const Guard = true"},
					{"path": "a.go", "existing_code": "const Remains = 1", "content": "Unrelated context finding"},
				}}})
			})
			if result.Manifest == nil || len(result.Manifest.Coverage.Completed) != 1 {
				t.Fatalf("deletion hunk should be reviewed: %+v", result.Manifest)
			}
			if tc.wantLine == 0 {
				if len(result.Comments) != 0 {
					t.Fatalf("unanchored deletion published findings: %+v", result.Comments)
				}
				return
			}
			if len(result.Comments) != 1 || result.Comments[0].StartLine != tc.wantLine || result.Comments[0].EndLine != tc.wantLine ||
				!strings.Contains(result.Comments[0].Content, "Removing Guard") || result.Comments[0].SuggestionCode != "" {
				t.Fatalf("expected one deletion finding at a.go:%d without a replacement for the anchor: %+v", tc.wantLine, result.Comments)
			}
		})
	}
}

func patchModelHasToolResult(req patchModelRequest) bool {
	for _, msg := range req.Messages {
		if msg.Role == "tool" {
			return true
		}
	}
	return false
}

func TestPatchReviewRejectsAmbiguousFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"empty filename", []string{"--patch-file", ""}},
		{"missing target", []string{"--patch-file", "changes.diff"}},
		{"range", []string{"--patch-file", "changes.diff", "--to", "HEAD", "--from", "main"}},
		{"commit", []string{"--patch-file", "changes.diff", "--to", "HEAD", "--commit", "HEAD"}},
		{"resume", []string{"--patch-file", "changes.diff", "--to", "HEAD", "--resume", "session-id"}},
		{"analysis", []string{"--patch-file", "changes.diff", "--to", "HEAD", "--analysis"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseReviewFlags(tc.args)
			if err == nil || !strings.Contains(err.Error(), "--patch-file") {
				t.Fatalf("expected patch flag error, got %v", err)
			}
		})
	}
}

func TestPatchReviewNoWorkDoesNotNeedModel(t *testing.T) {
	freshOCRHome(t)
	repo := initTestGitRepo(t)
	gitCommitFile(t, repo, "a.go", "package example\n", "add a")
	patchReviewGit(t, repo, "rm", "a.go")
	patchReviewGit(t, repo, "commit", "-m", "remove a")
	for _, tc := range []struct {
		name, patch string
		deleted     bool
	}{
		{"empty", "", false},
		{"whole file deletion", patchReviewGit(t, repo, "diff", "--no-color", "HEAD~1", "HEAD"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			patch := writeReviewPatch(t, tc.patch)
			preview := previewJSON(t, repo, "--patch-file", patch, "--to", "HEAD")
			if tc.deleted {
				if len(preview.Entries) != 1 || preview.Entries[0].WillReview || preview.Entries[0].ExcludeReason != model.ExcludeDeleted {
					t.Fatalf("expected skipped whole-file deletion, got %+v", preview.Entries)
				}
			} else if len(preview.Entries) != 0 {
				t.Fatalf("empty patch must not review anything, got %+v", preview.Entries)
			}
			out := filepath.Join(t.TempDir(), "review.json")
			if err := runReview([]string{"--repo", repo, "--patch-file", patch, "--to", "HEAD", "--provider", "nonexistent-patch-test-provider", "--format", "json", "--output", out}); err != nil {
				t.Fatalf("a patch without review work must succeed without a configured model: %v", err)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			var result jsonOutput
			if err := json.Unmarshal(data, &result); err != nil {
				t.Fatal(err)
			}
			if result.Manifest == nil || result.Manifest.TerminalState != "skipped" || result.Manifest.Input.Mode != "patch" || len(result.Comments) != 0 {
				t.Fatalf("unexpected no-work result: %s", data)
			}
		})
	}
}

func TestPatchReviewAcceptsGitFileMarkersAndLineEndings(t *testing.T) {
	for _, tc := range []struct{ name, path, before, after string }{
		{"spaces", "file with space.go", "package example\n", "package example\nconst A = 1\n"},
		{"C-quoted", "file-\U0001f4a1.go", "package example\n", "package example\nconst A = 1\n"},
		{"no final newline", "a.go", "package example\nconst A = 1", "package example\nconst A = 2"},
		{"CRLF blob", "a.go", "package example\r\nconst A = 1\r\n", "package example\r\nconst A = 2\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			freshOCRHome(t)
			repo := initTestGitRepo(t)
			patchReviewGit(t, repo, "config", "core.autocrlf", "false")
			gitCommitFile(t, repo, tc.path, tc.before, "before")
			gitCommitFile(t, repo, tc.path, tc.after, "after")
			patch := writeReviewPatch(t, patchReviewGit(t, repo, "diff", "--no-color", "HEAD~1", "HEAD"))
			preview := previewJSON(t, repo, "--patch-file", patch, "--to", "HEAD")
			if len(preview.Entries) != 1 || preview.Entries[0].Path != tc.path || !preview.Entries[0].WillReview {
				t.Fatalf("expected %q to be reviewed: %+v", tc.path, preview.Entries)
			}
		})
	}
}

func TestPatchReviewRejectsInvalidInputBeforeModelSetup(t *testing.T) {
	freshOCRHome(t)
	repo := initTestGitRepo(t)
	gitCommitFile(t, repo, "a.go", "package example\nconst A = 1\n", "base")
	gitCommitFile(t, repo, "a.go", "package example\nconst A = 2\n", "change")
	valid := patchReviewGit(t, repo, "diff", "--no-color", "HEAD~1", "HEAD")
	for _, tc := range []struct{ name, patch, diagnostic string }{
		{"unrecognized", "not a patch\n", "patch"},
		{"truncated", strings.TrimSuffix(valid, "+const A = 2\n"), "a.go"},
		{"wrong count", strings.Replace(valid, "+1,2 @@", "+1,3 @@", 1), "a.go"},
		{"wrong path", strings.Replace(valid, "+++ b/a.go", "+++ b/other.go", 1), "a.go"},
		{"wrong content", strings.Replace(valid, "+const A = 2", "+const A = 3", 1), "a.go"},
		{"wrong context", strings.Replace(valid, " package example", " package something", 1), "a.go"},
		{"missing target file", strings.ReplaceAll(valid, "a.go", "missing.go"), "missing.go"},
		{"fake deletion", "diff --git a/a.go b/a.go\ndeleted file mode 100644\n", "a.go"},
		{"incomplete mode pair", "diff --git a/a.go b/a.go\nold mode 100644\n", "a.go"},
		{"wrong newline marker", strings.Replace(valid, "+const A = 2\n", "+const A = 2\n\\ No newline at end of file\n", 1), "a.go"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			patch := writeReviewPatch(t, tc.patch)
			for _, flags := range [][]string{nil, {"--preview"}} {
				args := append([]string{"--repo", repo, "--patch-file", patch, "--to", "HEAD", "--provider", "nonexistent-patch-test-provider"}, flags...)
				err := runReview(args)
				if err == nil || !strings.Contains(err.Error(), "review patch") || !strings.Contains(err.Error(), tc.diagnostic) {
					t.Errorf("flags %v: expected patch validation error containing %q; got %v", flags, tc.diagnostic, err)
				}
			}
		})
	}
}
