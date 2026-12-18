// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
)

type verifyRequestFunc func(context.Context, llm.ChatRequest) (*llm.ChatResponse, error)

func (request verifyRequestFunc) CompletionsWithCtx(ctx context.Context, req llm.ChatRequest) (*llm.ChatResponse, error) {
	return request(ctx, req)
}

func TestWorkspaceVerificationInterruption(t *testing.T) {
	for _, scenario := range []string{"verify timeout", "review canceled"} {
		t.Run(scenario, func(t *testing.T) {
			repo := initPreviewRepo(t)
			if err := os.WriteFile(filepath.Join(repo, "a.go"), []byte("package example\n"), 0600); err != nil {
				t.Fatal(err)
			}
			args := capturedArgs(t, Args{RepoDir: repo, Model: "test", ConcurrentTaskTimeout: 1})
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				calls := 0
				client := verifyRequestFunc(func(verifyCtx context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
					calls++
					if calls == 1 {
						call := llm.ToolCall{ID: "verdict", Type: "function", Function: llm.FunctionCall{Name: "submit_verdicts", Arguments: `{"verdicts":[{"id":"c1","fact":"refuted"}]}`}}
						return &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{ToolCalls: []llm.ToolCall{call}}}}}, nil
					}
					if scenario == "review canceled" {
						cancel()
					}
					<-verifyCtx.Done()
					return nil, verifyCtx.Err()
				})
				args.LLMClient = client
				agent := New(args)
				defer agent.Session().Finalize()
				changes, err := agent.loadDiffs(ctx)
				if err != nil {
					t.Fatal(err)
				}
				comments := []model.LlmComment{{Path: "a.go", Content: "unverified"}, {Path: "a.go", Content: "missing package declaration"}}
				kept := agent.verifyComments(ctx, comments, changes)
				report := agent.Verification()
				if calls != 2 || report.Status != "partial" || len(kept) == 0 || kept[0].Content != "unverified" {
					t.Fatalf("calls=%d kept=%v report=%+v", calls, kept, report)
				}
				if scenario == "verify timeout" {
					if ctx.Err() != nil || len(kept) != 1 || report.Rejected != 1 || report.Reason != context.DeadlineExceeded.Error() {
						t.Fatal(report)
					}
				} else if ctx.Err() != context.Canceled || len(kept) != 2 || len(report.Decisions) != 0 {
					t.Fatal(report)
				}
			})
		})
	}
}

func TestWorkspacePreviewAndReviewShareBaseline(test *testing.T) {
	repo := initPreviewRepo(test)
	commitIn(test, repo, "version.go", "package example\nconst Value = 1\n", "base")
	args := Args{RepoDir: repo}
	base, err := ResolveComparisonInput(context.Background(), args)
	if err != nil || base == nil {
		test.Fatalf("resolve workspace: %+v %v", base, err)
	}
	args.SealedInput = base
	commitIn(test, repo, "version.go", "package example\nconst Value = 2\n", "advance")
	if err := os.WriteFile(filepath.Join(repo, "version.go"), []byte("package example\nconst Value = 3\n"), 0o644); err != nil {
		test.Fatal(err)
	}
	previewAgent := &Agent{args: capturedArgs(test, args)}
	preview, err := previewAgent.preview(context.Background())
	if err != nil {
		test.Fatal(err)
	}
	reviewAgent := &Agent{args: capturedArgs(test, args)}
	if _, err := reviewAgent.loadDiffs(context.Background()); err != nil {
		test.Fatal(err)
	}
	if preview.ReviewableCount != 1 || !reflect.DeepEqual(previewAgent.diffs, reviewAgent.diffs) || reviewAgent.inputResolution != *base {
		test.Fatalf("preview and review disagree: %+v %+v", preview, reviewAgent.inputResolution)
	}
	if !strings.Contains(reviewAgent.diffs[0].Diff, "-const Value = 1") || strings.Contains(reviewAgent.diffs[0].Diff, "Value = 2") {
		test.Fatalf("sealed workspace base ignored: %s", reviewAgent.diffs[0].Diff)
	}
	if err := os.WriteFile(filepath.Join(repo, "version.go"), []byte("package example\nconst Value = 2\n"), 0o644); err != nil {
		test.Fatal(err)
	}
	gitIn(test, repo, "add", "version.go")
	if err := os.WriteFile(filepath.Join(repo, "version.go"), []byte("package example\nconst Value = 1\n"), 0o644); err != nil {
		test.Fatal(err)
	}
	preview, err = Preview(context.Background(), args)
	if err != nil || preview.TotalFiles != 0 {
		test.Fatalf("preview fell back to staged changes: %+v %v", preview, err)
	}
	reviewAgent.args = capturedArgs(test, args)
	if _, err := reviewAgent.loadDiffs(context.Background()); err != nil || len(reviewAgent.diffs) != 0 {
		test.Fatalf("review fell back to staged changes: %+v %v", reviewAgent.diffs, err)
	}
}

func TestWorkspacePreviewAndReviewDoNotUseIndex(test *testing.T) {
	for _, name := range []string{"committed", "unborn"} {
		test.Run(name, func(test *testing.T) {
			repo := initPreviewRepo(test)
			if name == "committed" {
				commitIn(test, repo, "version.go", "package example\nconst Value = 1\n", "base")
			}
			path := filepath.Join(repo, "version.go")
			if err := os.WriteFile(path, []byte("package example\nconst Value = 2\n"), 0o644); err != nil {
				test.Fatal(err)
			}
			gitIn(test, repo, "add", "version.go")
			if name == "committed" {
				if err := os.WriteFile(path, []byte("package example\nconst Value = 1\n"), 0o644); err != nil {
					test.Fatal(err)
				}
			} else if err := os.Remove(path); err != nil {
				test.Fatal(err)
			}
			args := Args{RepoDir: repo}
			preview, err := Preview(context.Background(), args)
			if err != nil || preview.TotalFiles != 0 {
				test.Fatalf("preview fell back to staged content: %+v %v", preview, err)
			}
			review := &Agent{args: capturedArgs(test, args)}
			if _, err := review.loadDiffs(context.Background()); err != nil || len(review.diffs) != 0 {
				test.Fatalf("review fell back to staged content: %+v %v", review.diffs, err)
			}
		})
	}
}
