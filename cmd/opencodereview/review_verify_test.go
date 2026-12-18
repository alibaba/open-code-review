// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/agent"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/verifytask"
)

func TestVerifyRespectsExcludedPaths(t *testing.T) {
	for _, mode := range []string{"workspace", "commit", "range"} {
		t.Run(mode, func(t *testing.T) {
			repo := initTestGitRepo(t)
			if err := os.MkdirAll(filepath.Join(repo, "src/sensitive"), 0700); err != nil {
				t.Fatal(err)
			}
			const private = "src/sensitive/config.go"
			commitFile(t, repo, private, "package config\nconst marker = PRIVATE_OLD\n", "Base")
			for path, content := range map[string]string{
				private:     "package config\nconst marker = PRIVATE_NEW\n",
				"sample.go": "package sample\nconst marker = 42\n",
			} {
				if err := os.WriteFile(filepath.Join(repo, path), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			gitIn(t, repo, "add", ".")
			args := []string{"--repo", repo, "--effort", "low", "--exclude", "**/sensitive/**", "--format", "json", "-o", filepath.Join(t.TempDir(), "result.json")}
			if mode != "workspace" {
				gitIn(t, repo, "commit", "-qm", "Change both files")
				if mode == "commit" {
					args = append(args, "--commit", "HEAD")
				} else {
					args = append(args, "--from", "HEAD~1", "--to", "HEAD")
				}
			}
			steps := []struct{ want, tool, args string }{
				{"excluded_reason", "file_read_diff", `{"path_array":["sample.go","src/sensitive/config.go"]}`},
				{"+const marker = 42", "file_read", `{"file_path":"src/sensitive/config.go"}`},
				{"unavailable in the authorized new scope", "file_read", `{"file_path":"src/sensitive/config.go","side":"old"}`},
				{"unavailable in the authorized old scope", "file_find", `{"query_name":"config.go"}`},
				{"No authorized files", "code_search", `{"search_text":"marker"}`},
				{"2|const marker = 42", "submit_verdicts", `{"verdicts":[{"id":"c0","fact":"supported"},{"id":"c1","fact":"supported"}]}`},
			}
			var reviewed atomic.Bool
			var calls atomic.Int32
			startFakeLLM(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				var packet struct {
					Tools    []struct{ Name string }
					Messages []json.RawMessage
				}
				if err := json.NewDecoder(request.Body).Decode(&packet); err != nil || len(packet.Messages) == 0 {
					t.Errorf("unexpected request: %v", err)
					return
				}
				name, payload := "task_done", `{"state":"DONE"}`
				if slices.ContainsFunc(packet.Tools, func(def struct{ Name string }) bool { return def.Name == "submit_verdicts" }) {
					index := int(calls.Add(1)) - 1
					last := string(packet.Messages[len(packet.Messages)-1])
					if index >= len(steps) || !strings.Contains(last, steps[index].want) || strings.Contains(last, "PRIVATE_") || index == 0 && !strings.Contains(last, private) {
						t.Errorf("unexpected Verify input at step %d: %s", index, last)
						http.Error(writer, "unexpected Verify input", http.StatusBadRequest)
						return
					}
					name, payload = steps[index].tool, steps[index].args
				} else if !reviewed.Swap(true) {
					name, payload = "code_comment", `{"comments":[{"path":"sample.go","content":"Check marker","existing_code":"const marker = 42","severity":"high"},{"path":"sample.go","content":"Check marker type","existing_code":"const marker = 42","severity":"medium"}]}`
				}
				writer.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(writer, `{"id":"msg","type":"message","role":"assistant","model":"claude-test","content":[{"type":"tool_use","id":"tool","name":%q,"input":%s}],"stop_reason":"tool_use","usage":{"input_tokens":10,"output_tokens":5}}`, name, payload)
			}))
			if err := runReview(args); err != nil || int(calls.Load()) != len(steps) {
				t.Fatalf("Verify calls=%d, err=%v", calls.Load(), err)
			}
		})
	}
}

func TestReviewGlobalVerification(t *testing.T) {
	for _, scenario := range []string{"range", "commit", "root", "workspace", "unborn", "workspace drift", "partial", "budget", "disabled", "no candidates", "resume", "single candidate", "sparse findings"} {
		t.Run(scenario, func(t *testing.T) {
			repo := initTestGitRepo(t)
			const file = "sample.go"
			target := "package sample\nconst answer = 42\n"
			wantReason := map[string]string{
				"disabled":         "disabled",
				"no candidates":    "no_candidates",
				"single candidate": "sparse_findings",
				"sparse findings":  "sparse_findings",
			}[scenario]
			wantSkipped := wantReason != ""
			if wantSkipped && scenario != "single candidate" {
				target += strings.Repeat("var _ = answer\n", 98)
			}
			if scenario != "root" && scenario != "unborn" {
				commitFile(t, repo, file, "package sample\nconst answer = 0\n", "base")
			}
			args := []string{"--repo", repo, "--format", "json", "--effort", "low", "--background", "retain source evidence"}
			switch scenario {
			case "workspace", "unborn", "workspace drift", "partial":
				if err := os.WriteFile(filepath.Join(repo, file), []byte(target), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(repo, ".env"), []byte("metadata-only-fixture-content\n"), 0600); err != nil {
					t.Fatal(err)
				}
				gitIn(t, repo, "add", "-f", ".env")
			default:
				commitFile(t, repo, file, target, "target")
				if scenario == "range" {
					args = append(args, "--from", "HEAD~1", "--to", "HEAD")
				} else {
					args = append(args, "--commit", "HEAD")
				}
				if err := os.WriteFile(filepath.Join(repo, file), []byte("not the committed target"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "disabled" {
				args = append(args, "--no-filter")
			}
			if scenario == "budget" {
				args = append(args, "--max-tokens-budget", "100000")
			}
			var mainCalls, verifyCalls atomic.Int32
			startFakeLLM(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				var body struct {
					Tools    []struct{ Name string }
					Messages json.RawMessage
				}
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					t.Error(err)
					return
				}
				var names []string
				for _, def := range body.Tools {
					names = append(names, def.Name)
				}
				name, payload := "task_done", `{"state":"DONE"}`
				inputTokens := 10
				writer.Header().Set("Content-Type", "application/json")
				switch {
				case len(names) == 0 && wantSkipped:
					io.WriteString(writer, `{"id":"plan","type":"message","role":"assistant","model":"claude-test","content":[{"type":"text","text":"Check answer."}],"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":5}}`)
					return
				case slices.Contains(names, "submit_verdicts"):
					call := verifyCalls.Add(1)
					if scenario == "range" || scenario == "commit" {
						if call == 1 {
							if scenario == "range" {
								name, payload = "file_read", `{"file_path":"missing.go"}`
							} else {
								name, payload = "submit_verdicts", `{"verdicts":[]}`
							}
							break
						}
						call--
					}
					if scenario == "resume" {
						call = (call-1)%2 + 1
					}
					const refuted = `{"id":"c0","fact":"refuted"}`
					const verdicts = `{"verdicts":[` + refuted + `,{"id":"c1","fact":"uncertain"}]}`
					switch call {
					case 1:
						if scenario == "workspace" || scenario == "unborn" || scenario == "workspace drift" {
							text := string(body.Messages)
							if !strings.Contains(text, ".env") || !strings.Contains(text, "excluded_reason") || strings.Contains(text, "metadata-only-fixture-content") {
								t.Error("Verify must list the excluded workspace path and reason without its contents")
							}
						}
						if !strings.Contains(string(body.Messages), "downstream limit") || !strings.Contains(string(body.Messages), "answer is still zero") || !strings.Contains(string(body.Messages), "retain source evidence") {
							t.Error("Verify did not receive all candidates and background")
						}
						if scenario == "workspace drift" {
							if err := os.WriteFile(filepath.Join(repo, file), []byte("package example\nconst answer = 0\n"), 0600); err != nil {
								t.Error(err)
							}
						}
						name, payload = "file_read", `{"file_path":"sample.go"}`
						if scenario == "range" {
							name, payload = "file_read_diff", `{"path_array":["sample.go"]}`
						}
						if scenario == "partial" {
							name, payload = "submit_verdicts", `{"verdicts":[{"id":"c1","fact":"refuted"}]}`
						}
					case 2:
						if scenario == "budget" {
							inputTokens = 100001
						}
						if scenario == "partial" {
							http.Error(writer, `{"type":"error","error":{"type":"invalid_request_error","message":"fixture failure"}}`, http.StatusPaymentRequired)
							return
						}
						if scenario == "range" {
							if !strings.Contains(string(body.Messages), "-const answer = 0") || !strings.Contains(string(body.Messages), "+const answer = 42") {
								t.Error("missing reviewed patch")
							}
						} else if !strings.Contains(string(body.Messages), "2|const answer = 42") {
							t.Error("Verify did not read the reviewed side")
						}
						name, payload = "submit_verdicts", verdicts
						if scenario == "commit" {
							name, payload = "file_read", `{"side":"old","file_path":"sample.go"}`
						}
					case 3:
						if scenario != "commit" || !strings.Contains(string(body.Messages), "2|const answer = 0") {
							t.Error("missing pinned old-side content")
						}
						name, payload = "submit_verdicts", verdicts
					default:
						t.Errorf("unexpected verify call %d", call)
						http.Error(writer, "unexpected verify call", http.StatusBadRequest)
						return
					}
				case slices.Contains(names, "code_comment"):
					if mainCalls.Add(1) == 1 && scenario != "no candidates" {
						name, payload = "code_comment", `{"comments":[{"path":"sample.go","content":"answer is still zero","existing_code":"const answer = 42","severity":"high"},{"path":"sample.go","content":"answer may exceed the downstream limit","existing_code":"const answer = 42","severity":"medium"}]}`
						if scenario == "single candidate" {
							payload = `{"comments":[{"path":"sample.go","content":"answer may exceed the downstream limit","existing_code":"const answer = 42","severity":"medium"}]}`
						}
					}
				default:
					t.Errorf("unexpected tools: %v", names)
				}
				fmt.Fprintf(writer, `{"id":"msg_v","type":"message","role":"assistant","model":"claude-test","content":[{"type":"tool_use","id":"tool_v","name":%q,"input":%s}],"stop_reason":"tool_use","usage":{"input_tokens":%d,"output_tokens":5}}`, name, payload, inputTokens)
			}))
			run := func(extra ...string) jsonOutput {
				t.Helper()
				output := filepath.Join(t.TempDir(), "report.json")
				if err := runReview(append(append(slices.Clone(args), "-o", output), extra...)); err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(output)
				if err != nil {
					t.Fatal(err)
				}
				var report jsonOutput
				if err := json.Unmarshal(data, &report); err != nil {
					t.Fatal(err)
				}
				return report
			}
			report := run()
			if scenario == "range" || scenario == "commit" {
				failedTool, expectedError := "file_read", "unavailable in the authorized new scope"
				wantCalls := map[string]int64{"code_comment": 1, "file_read": 1, "file_read_diff": 1, "submit_verdicts": 1}
				if scenario == "commit" {
					failedTool, expectedError = "submit_verdicts", "Invalid submission:"
					wantCalls = map[string]int64{"code_comment": 1, "file_read": 2, "submit_verdicts": 2}
				}
				calls := report.ToolCalls
				if calls == nil || calls.Total != int64(1+verifyCalls.Load()) || !reflect.DeepEqual(calls.ByTool, wantCalls) ||
					calls.Failure != 1 || !reflect.DeepEqual(calls.FailureByTool, map[string]int64{failedTool: 1}) || len(calls.FailureDetails) != 1 {
					t.Fatalf("unexpected combined tool calls: %+v", calls)
				}
				detail := calls.FailureDetails[0]
				if detail.ToolCallNumber != 2 || detail.ToolName != failedTool || detail.FilePath != "__verify__" || !strings.Contains(detail.Error, expectedError) {
					t.Fatalf("unexpected verification failure: %+v", detail)
				}
			}
			if scenario == "resume" {
				before := mainCalls.Load()
				report = run("--resume", report.SessionID)
				if before != mainCalls.Load() || verifyCalls.Load() != 4 {
					t.Fatal("resume must reverify original checkpoints without rerunning Main")
				}
			}
			want := 1
			wantContent := "answer may exceed the downstream limit"
			switch scenario {
			case "no candidates":
				want = 0
			case "disabled", "sparse findings":
				want = 2
			case "partial":
				wantContent = "answer is still zero"
			}
			if wantSkipped != (verifyCalls.Load() == 0) || len(report.Comments) != want || want == 1 && report.Comments[0].Content != wantContent {
				t.Fatalf("calls=%d findings=%+v warnings=%+v", verifyCalls.Load(), report.Comments, report.Warnings)
			}
			if slices.ContainsFunc(report.Warnings, func(w agent.AgentWarning) bool { return w.Type == "verification_incomplete" }) != (scenario == "partial") {
				t.Fatalf("unexpected warnings: %+v", report.Warnings)
			}
			sessionRepo, err := resolveRepoDir(repo)
			if err != nil {
				t.Fatal(err)
			}
			comments, err := session.LoadComments(sessionRepo, report.SessionID)
			if err != nil || len(comments) != want || want == 1 && comments[0].Content != wantContent {
				t.Fatalf("published session findings: %+v, %v", comments, err)
			}
			verification := report.Verification
			if verification == nil || verification.Kept != want || verification.Input != verification.Kept+verification.Rejected+verification.Duplicates {
				t.Fatalf("verification counts: %+v", verification)
			}
			elapsed, err := time.ParseDuration(verification.Elapsed)
			if err != nil || elapsed < 0 || elapsed%time.Second != 0 {
				t.Fatalf("verification elapsed: %q", verification.Elapsed)
			}
			switch {
			case wantSkipped:
				if verification.Status != "skipped" || verification.Reason != wantReason || verification.Elapsed != "0s" || verification.Tokens != 0 {
					t.Fatalf("skipped verification: %+v", verification)
				}
			case scenario == "partial":
				if verification.Status != "partial" || verification.Reason == "" {
					t.Fatalf("incomplete verification: %+v", verification)
				}
				if len(verification.Decisions) != 1 || verification.Rejected != 1 || verification.Decisions[0].ID != "c1" || verification.Decisions[0].Comment.Content != "answer may exceed the downstream limit" || !strings.Contains(verification.Reason, "402") {
					t.Fatalf("partial decision: %+v", verification)
				}
			default:
				if verification.Status != "complete" || verification.Rejected != 1 || len(verification.Decisions) != 2 {
					t.Fatalf("complete verification: %+v", verification)
				}
				rejected, kept := verification.Decisions[0], verification.Decisions[1]
				if rejected.ID != "c0" || rejected.Fact != "refuted" || rejected.Action != "reject" || rejected.Comment != (session.VerificationComment{Path: file, Content: "answer is still zero", StartLine: 2, EndLine: 2}) {
					t.Fatalf("rejected candidate: %+v", rejected)
				}
				if kept.ID != "c1" || kept.Fact != "uncertain" || kept.Action != "keep" || kept.Comment.Content != report.Comments[0].Content {
					t.Fatalf("kept candidate: %+v", kept)
				}
			}
			if verification.Status == "skipped" && (verification.Decisions != nil || verification.Input != verification.Kept) {
				t.Fatalf("unapplied verdicts leaked: %+v", verification)
			}
			assertPersistedVerification(t, sessionRepo, report)
			if scenario == "sparse findings" {
				if comments[0].Content != "answer is still zero" || comments[1].Content != wantContent || !slices.Equal(inCommentSeverityOrder(comments, comments), report.Comments) {
					t.Fatalf("sparse verification changed candidates: report=%+v session=%+v", report.Comments, comments)
				}
				before := mainCalls.Load()
				resumed := run("--resume", report.SessionID)
				if mainCalls.Load() != before || verifyCalls.Load() != 0 || !reflect.DeepEqual(resumed.Comments, report.Comments) || !reflect.DeepEqual(resumed.Verification, verification) {
					t.Fatalf("unexpected sparse resume: %+v", resumed)
				}
				assertPersistedVerification(t, sessionRepo, resumed)
			}
		})
	}
}

func assertPersistedVerification(t *testing.T, repo string, report jsonOutput) {
	t.Helper()
	path, err := session.SessionFilePath(repo, report.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	var toolCalls, toolFailures int64
	for line := range bytes.Lines(data) {
		var record struct {
			Type         string
			OK           bool
			Verification *session.VerificationReport
		}
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatal(err)
		}
		switch record.Type {
		case "tool_call":
			toolCalls++
			if !record.OK {
				toolFailures++
			}
		case "review_verification":
			count++
			if !reflect.DeepEqual(record.Verification, report.Verification) {
				t.Fatalf("session verification %+v differs from report %+v", record.Verification, report.Verification)
			}
		}
	}
	if count != 1 {
		t.Fatalf("got %d verification records, want one", count)
	}
	if calls := report.ToolCalls; calls == nil || calls.Total != toolCalls || calls.Failure != toolFailures {
		t.Fatalf("session has %d calls and %d failures, report has %+v", toolCalls, toolFailures, calls)
	}
}

func TestReviewResumeAfterAllCandidatesRejected(t *testing.T) {
	for _, outcome := range []session.TerminalState{session.StateComplete, session.StateFailed} {
		t.Run(string(outcome), func(t *testing.T) {
			repo := initTestGitRepo(t)
			commitFile(t, repo, "sample.go", "package sample\nconst answer = 0\n", "base")
			commitFile(t, repo, "sample.go", "package sample\nconst answer = 42\n", "update")
			var mainCalls atomic.Int32
			var resumed atomic.Bool
			startFakeLLM(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				body, err := io.ReadAll(request.Body)
				if err != nil {
					t.Error(err)
					return
				}
				writer.Header().Set("Content-Type", "application/json")
				name, input := "task_done", `{"state":"DONE"}`
				switch {
				case bytes.Contains(body, []byte(`"submit_verdicts"`)):
					name, input = "submit_verdicts", `{"verdicts":[{"id":"c0","fact":"refuted"},{"id":"c1","fact":"refuted"}]}`
				case mainCalls.Add(1) == 1:
					name, input = "code_comment", `{"comments":[{"path":"sample.go","content":"answer is still zero","existing_code":"const answer = 42","severity":"medium"},{"path":"sample.go","content":"answer is negative","existing_code":"const answer = 42","severity":"high"}]}`
				case outcome == session.StateFailed && !resumed.Load():
					fmt.Fprint(writer, `{"id":"msg","type":"message","role":"assistant","model":"claude-test","content":[{"type":"text","text":"Still investigating"}],"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":5}}`)
					return
				}
				fmt.Fprintf(writer, `{"id":"msg","type":"message","role":"assistant","model":"claude-test","content":[{"type":"tool_use","id":"tool","name":%q,"input":%s}],"stop_reason":"tool_use","usage":{"input_tokens":10,"output_tokens":5}}`, name, input)
			}))
			run := func(extra ...string) (jsonOutput, error) {
				t.Helper()
				out, _, runErr := runReviewCapturingBoth(t, repo, "json", append([]string{"--effort", "low"}, extra...)...)
				var report jsonOutput
				if err := json.Unmarshal([]byte(out), &report); err != nil {
					t.Fatalf("decode report: %v (run error: %v)", err, runErr)
				}
				return report, runErr
			}
			parent, err := run()
			if (err != nil) != (outcome == session.StateFailed) || parent.Manifest == nil || parent.Manifest.TerminalState != outcome || parent.Verification == nil || parent.Verification.Rejected != 2 || len(parent.Comments) != 0 {
				t.Fatalf("parent: manifest=%+v verification=%+v comments=%+v err=%v", parent.Manifest, parent.Verification, parent.Comments, err)
			}
			before := mainCalls.Load()
			resumed.Store(true)
			child, err := run("--resume", parent.SessionID)
			if err != nil || child.Manifest == nil || child.Manifest.TerminalState != session.StateComplete || child.Verification == nil || len(child.Comments) != 0 {
				t.Fatalf("child: manifest=%+v verification=%+v comments=%+v err=%v", child.Manifest, child.Verification, child.Comments, err)
			}
			if outcome == session.StateComplete {
				if mainCalls.Load() != before || len(child.Manifest.Coverage.Reused) != 1 || child.Verification.Rejected != 2 {
					t.Fatal("completed review must reuse and reverify even its rejected candidates")
				}
			} else if mainCalls.Load() == before || len(child.Manifest.Coverage.Reused) != 0 || child.Verification.Reason != "no_candidates" {
				t.Fatal("unfinished review must run Main again without importing its candidates")
			}
		})
	}
}

func TestReviewVerifiesAcrossCompletedGroups(t *testing.T) {
	repo := retryTestRepo(t)
	file := filepath.Join(repo, "a.go")
	source, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, append(source, bytes.Repeat([]byte("var _ = a\n"), 200)...), 0600); err != nil {
		t.Fatal(err)
	}
	retryTestGit(t, repo, "commit", "-qam", "expand change", "--amend")
	reviewer := newFakeLLM()
	var emitted sync.Map
	var verifyCalls atomic.Int32
	startFakeLLM(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Error(err)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		send := func(name string, input any) {
			payload, err := json.Marshal(input)
			if err != nil {
				t.Error(err)
				return
			}
			fmt.Fprintf(writer, `{"id":"msg","type":"message","role":"assistant","model":"claude-test","content":[{"type":"tool_use","id":"tool","name":%q,"input":%s}],"stop_reason":"tool_use","usage":{"input_tokens":10,"output_tokens":5}}`, name, payload)
		}
		switch {
		case bytes.Contains(body, []byte(`"submit_verdicts"`)):
			verifyCalls.Add(1)
			var packet struct {
				Messages []struct{ Content []struct{ Text string } }
			}
			if err := json.Unmarshal(body, &packet); err != nil || len(packet.Messages) == 0 {
				t.Errorf("opening request: %v", err)
				return
			}
			var section string
			for _, part := range packet.Messages[len(packet.Messages)-1].Content {
				if _, text, found := strings.Cut(part.Text, "# Candidate comments\n\n"); found {
					section = text
				}
			}
			var candidates []struct{ ID, Path string }
			if err := json.NewDecoder(strings.NewReader(section)).Decode(&candidates); err != nil || len(candidates) != len(markers) {
				t.Errorf("incomplete global candidate list: %v %v", candidates, err)
				return
			}
			root := ""
			for _, candidate := range candidates {
				if candidate.Path == "a.go" {
					root = candidate.ID
				}
			}
			var verdicts []verifytask.Verdict
			for _, candidate := range candidates {
				item := verifytask.Verdict{ID: candidate.ID, Fact: "supported"}
				if item.ID != root {
					item.DuplicateOf = root
				}
				verdicts = append(verdicts, item)
			}
			send("submit_verdicts", map[string]any{"verdicts": verdicts})
			return
		case bytes.Contains(body, []byte(`"code_comment"`)):
			path := reviewer.fileOf(body)
			if _, exists := emitted.LoadOrStore(path, true); !exists {
				send("code_comment", map[string]any{"comments": []map[string]string{{"path": path, "content": "shared root cause", "existing_code": "return 2", "severity": "medium"}}})
				return
			}
		}
		request.Body = io.NopCloser(bytes.NewReader(body))
		reviewer.ServeHTTP(writer, request)
	}))
	output := filepath.Join(t.TempDir(), "report.json")
	if err := runReview([]string{"--repo", repo, "--commit", "HEAD", "--effort", "medium", "--format", "json", "-o", output}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var report jsonOutput
	if err := json.Unmarshal(data, &report); err != nil || verifyCalls.Load() != 1 || len(report.Comments) != 1 || report.Comments[0].Path != "a.go" {
		t.Fatalf("global verification calls=%d, comments=%+v, err=%v", verifyCalls.Load(), report.Comments, err)
	}
	verification := report.Verification
	if verification == nil || verification.Kept != 1 || verification.Duplicates != len(markers)-1 || len(verification.Decisions) != len(markers) {
		t.Fatalf("duplicate counts: %+v", verification)
	}
	root := slices.IndexFunc(verification.Decisions, func(item session.VerificationDecision) bool { return item.Comment.Path == "a.go" })
	if root < 0 || verification.Decisions[root].Action != "keep" || verification.Decisions[root].DuplicateOf != "" {
		t.Fatalf("missing retained representative: %+v", verification.Decisions)
	}
	for index, item := range verification.Decisions {
		if item.Fact != "supported" || item.Comment.Content != "shared root cause" || index != root && (item.Action != "duplicate" || item.DuplicateOf != verification.Decisions[root].ID) {
			t.Fatalf("duplicate relationship: %+v", item)
		}
	}
}
