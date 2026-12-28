// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/agent"
	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/config/toolsconfig"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/reviewtask"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

func TestSnapshotReadersAndRuleFilter(test *testing.T) {
	freshOCRHome(test)
	repo := initResumeRepo(test)
	commitFile(test, repo, "deleted.go", "before\n", "base")
	gitIn(test, repo, "rm", "deleted.go")
	if err := os.Mkdir(filepath.Join(repo, "pkg"), 0700); err != nil {
		test.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "pkg", "new.go"), []byte("added\n"), 0600); err != nil {
		test.Fatal(err)
	}
	rule := filepath.Join(test.TempDir(), "rule.json")
	writeRule := func(pattern string) {
		test.Helper()
		if err := os.WriteFile(rule, []byte(`{"exclude":["`+pattern+`"],"rules":[{"path":"*.go","rule":"`+pattern+`"}]}`), 0600); err != nil {
			test.Fatal(err)
		}
	}
	writeRule("old.go")
	cc, err := loadCommonContext(repo, rule, "", 0, 1, true)
	if err != nil {
		test.Fatal(err)
	}
	opts := reviewOptions{rulePath: rule, excludes: "cli.go"}
	applyCLIExcludes(cc, splitPaths(opts.excludes))
	if err := os.Remove(rule); err != nil {
		test.Fatal(err)
	}
	setup, err := prepareReviewCodeTools(test.Context(), cc, opts, nil)
	if err != nil {
		test.Fatal(err)
	}
	defer setup.snapshot.Close()
	input := analysisInputForReview(cc, opts, &llmRuntime{}, "review", *setup.resolution).input
	if cc.Resolver.Resolve("new.go") != "old.go" || !slices.Equal(input.ExcludePatterns, []string{"old.go", "cli.go"}) {
		test.Fatalf("rule text and filters differ: %q, %v", cc.Resolver.Resolve("new.go"), input.ExcludePatterns)
	}
	provider := &tool.FileReadProvider{Access: setup.access}
	for _, fixture := range []struct {
		side, path string
		missing    bool
	}{{"new", "deleted.go", true}, {"old", "pkg/new.go", true}, {"new", "pkg", false}} {
		_, err := provider.Execute(test.Context(), map[string]any{"file_path": fixture.path, "side": fixture.side})
		var pathErr *tool.FileReadPathError
		if !errors.As(err, &pathErr) || errors.Is(err, os.ErrNotExist) != fixture.missing || (!fixture.missing && !strings.Contains(err.Error(), "directory")) {
			test.Errorf("%s/%s: %v", fixture.side, fixture.path, err)
		}
	}
}

func TestPrepareReviewCodeTools(test *testing.T) {
	repo := initResumeRepo(test)
	commitFile(test, repo, "version.go", "package example\nconst Value = 1\n", "old")
	previous := revParse(test, repo, "HEAD")
	commitFile(test, repo, "version.go", "package example\nconst Value = 2\n", "new")
	head := revParse(test, repo, "HEAD")
	cc := analysisTestContext(test, repo)
	for _, opts := range []reviewOptions{{from: previous, to: "HEAD"}, {commit: "HEAD"}} {
		setup, err := prepareReviewCodeTools(context.Background(), cc, opts, nil)
		if err != nil {
			test.Fatal(err)
		}
		if setup.access == nil || setup.resolution.ResolvedHead != head || setup.resolution.ResolvedBase != previous {
			test.Fatalf("incorrect setup: %+v", setup)
		}
		registry := buildToolRegistryWithCodeAccess(nil, setup.reader, setup.access)
		provider, _ := registry.Get("file_read")
		for _, side := range []string{"old", "new"} {
			got, err := provider.Execute(context.Background(), map[string]any{"file_path": "version.go", "side": side})
			want := "Value = 2"
			if side == "old" {
				want = "Value = 1"
			}
			if err != nil || !strings.Contains(got, want) {
				test.Fatalf("%s: %q %v", side, got, err)
			}
		}
	}
	opts := reviewOptions{commit: "HEAD"}
	setup, err := prepareReviewCodeTools(context.Background(), cc, opts, nil)
	if err != nil {
		test.Fatal(err)
	}
	commitFile(test, repo, "version.go", "package example\nconst Value = 3\n", "advance")
	got, err := setup.reader.Read(context.Background(), "version.go")
	if err != nil || !strings.Contains(got, "Value = 2") {
		test.Fatalf("new side moved with HEAD: %q %v", got, err)
	}
	for _, resumedOpts := range []reviewOptions{opts, {from: previous, to: "HEAD"}} {
		resumed, err := prepareReviewCodeTools(context.Background(), cc, resumedOpts, setup.resolution)
		if err != nil {
			test.Fatal(err)
		}
		if resumed.access == nil || resumed.reader.Ref != head {
			test.Fatalf("resume lost comparison access or snapshot: %+v", resumed)
		}
	}
	workspace, err := prepareReviewCodeTools(context.Background(), cc, reviewOptions{}, nil)
	if err != nil || workspace.access == nil || workspace.snapshot == nil || workspace.reader.Ref != workspace.snapshot.Head {
		test.Fatalf("workspace changed: %+v %v", workspace, err)
	}
	defer workspace.snapshot.Close()
	root := revParse(test, repo, "HEAD~4")
	empty, err := prepareReviewCodeTools(context.Background(), cc, reviewOptions{commit: root}, nil)
	if err != nil || !empty.resolution.BaseIsEmpty || empty.access == nil {
		test.Fatalf("root comparison: %+v %v", empty, err)
	}
}

func TestWorkspaceFreezesIgnoredRuleInputs(t *testing.T) {
	for _, trackedConfig := range []bool{false, true} {
		t.Run(map[bool]string{true: "tracked config", false: "ignored config"}[trackedConfig], func(t *testing.T) {
			freshOCRHome(t)
			repo := initResumeRepo(t)
			const config = ".opencodereview/rule.json"
			if err := os.Mkdir(filepath.Join(repo, ".opencodereview"), 0700); err != nil {
				t.Fatal(err)
			}
			writeWorkspaceResumeFile(t, repo, config, `{"exclude":["skip.go"],"rules":[{"path":"*.go","rule":"policy.md"}]}`)
			if trackedConfig {
				gitIn(t, repo, "add", config)
				gitIn(t, repo, "commit", "-qm", "add rules")
			}
			writeWorkspaceResumeFile(t, repo, ".git/info/exclude", config+"\npolicy.md\n")
			writeWorkspaceResumeFile(t, repo, "policy.md", "First policy\n")
			writeWorkspaceResumeFile(t, repo, "sample.go", "package sample\n")
			load := func() *commonContext {
				cc, err := loadContextWithRuleOptions(repo, "", rules.ResolverOptions{StrictProjectRules: true}, 0, 1, true)
				if err != nil {
					t.Fatal(err)
				}
				return cc
			}
			frozen := load()
			writeWorkspaceResumeFile(t, repo, "policy.md", "Second policy\n")
			identity := func(cc *commonContext, want string) session.RunIdentity {
				setup, err := prepareReviewCodeTools(t.Context(), cc, reviewOptions{}, nil)
				if err != nil {
					t.Fatal(err)
				}
				defer setup.snapshot.Close()
				if cc.Resolver.Resolve("sample.go") != want || !cc.FileFilter.IsUserExcluded("skip.go") {
					t.Fatal("unexpected frozen rules")
				}
				if _, err := setup.reader.Read(t.Context(), "policy.md"); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("ignored reference exposed as code: %v", err)
				}
				if !trackedConfig {
					if _, err := setup.reader.Read(t.Context(), config); !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("ignored config exposed as code: %v", err)
					}
				}
				sealed, err := agent.ResolveIdentity(t.Context(), agent.Args{RepoDir: repo, WorkspaceSnapshot: setup.snapshot, SystemRule: cc.Resolver, FileFilter: cc.FileFilter})
				if err != nil {
					t.Fatal(err)
				}
				return sealed.Identity
			}
			before, after := identity(frozen, "First policy"), identity(load(), "Second policy")
			if before.SourceArtifactSHA256 != after.SourceArtifactSHA256 || before.RuleConfigSHA256 == after.RuleConfigSHA256 {
				t.Fatal("ignored rule edit must change only the config identity")
			}
		})
	}
}

func TestPrepareReviewCodeToolsErrors(test *testing.T) {
	repo := initResumeRepo(test)
	for _, scenario := range []struct {
		opts       reviewOptions
		resolution *diff.InputResolution
	}{
		{opts: reviewOptions{commit: "missing"}},
		{opts: reviewOptions{commit: "HEAD"}, resolution: &diff.InputResolution{}},
		{opts: reviewOptions{commit: "HEAD"}, resolution: &diff.InputResolution{ResolvedHead: "HEAD"}},
		{resolution: &diff.InputResolution{}},
		{resolution: &diff.InputResolution{ResolvedBase: "HEAD", BaseIsEmpty: true}},
		{resolution: &diff.InputResolution{ResolvedBase: "HEAD", ResolvedHead: "HEAD"}},
		{resolution: &diff.InputResolution{ResolvedBase: "HEAD", ExactRange: "HEAD..HEAD"}},
	} {
		if _, err := prepareReviewCodeTools(context.Background(), &commonContext{RepoDir: repo}, scenario.opts, scenario.resolution); err == nil {
			test.Fatalf("accepted invalid setup: %+v", scenario)
		}
	}
}

type reviewToolsClient func(context.Context, llm.ChatRequest) (*llm.ChatResponse, error)

func (c reviewToolsClient) CompletionsWithCtx(ctx context.Context, request llm.ChatRequest) (*llm.ChatResponse, error) {
	return c(ctx, request)
}

func TestReviewLoopPreservesDiffAndComparisonReads(t *testing.T) {
	repo := initResumeRepo(t)
	commitFile(t, repo, "version.go", "package example\nconst Value = 1\n", "old")
	previous := revParse(t, repo, "HEAD")
	commitFile(t, repo, "version.go", "package example\nconst Value = 2\n", "new")
	setup, err := prepareReviewCodeTools(context.Background(), analysisTestContext(t, repo), reviewOptions{from: previous, to: "HEAD"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	collector := tool.NewCommentCollector()
	registry := buildToolRegistryWithCodeAccess(collector, setup.reader, setup.access)
	patch, err := runGitCmd(repo, "diff", previous, "HEAD", "--", "version.go")
	if err != nil {
		t.Fatal(err)
	}
	provider, _ := registry.Get("file_read_diff")
	provider.(*tool.FileReadDiffProvider).SetDiffMap(tool.NewDiffMap(map[string]string{"version.go": string(patch)}))
	defs, err := loadToolDefs([]string{"file_read", "file_read_diff", "task_done"})
	if err != nil {
		t.Fatal(err)
	}
	defs, err = toolsconfig.WithComparisonSides(defs)
	if err != nil {
		t.Fatal(err)
	}
	requests := 0
	client := reviewToolsClient(func(_ context.Context, request llm.ChatRequest) (*llm.ChatResponse, error) {
		requests++
		var calls []llm.ToolCall
		if requests == 1 {
			calls = []llm.ToolCall{
				{ID: "old", Type: "function", Function: llm.FunctionCall{Name: "file_read", Arguments: `{"file_path":"version.go","side":"old"}`}},
				{ID: "new", Type: "function", Function: llm.FunctionCall{Name: "file_read", Arguments: `{"file_path":"version.go","side":"new"}`}},
				{ID: "diff", Type: "function", Function: llm.FunctionCall{Name: "file_read_diff", Arguments: `{"path_array":["version.go"]}`}},
			}
		} else {
			results := map[string]string{}
			for _, message := range request.Messages {
				if message.Role == "tool" {
					results[message.ToolCallID] = message.ExtractText()
				}
			}
			for id, want := range map[string]string{"old": "const Value = 1", "new": "const Value = 2", "diff": string(patch)} {
				if !strings.Contains(results[id], want) {
					t.Errorf("%s result = %q, want %q", id, results[id], want)
				}
			}
			calls = []llm.ToolCall{{ID: "done", Type: "function", Function: llm.FunctionCall{Name: "task_done", Arguments: `{}`}}}
		}
		return &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{ToolCalls: calls}}}}, nil
	})
	runner := reviewtask.NewRunner(reviewtask.Deps{
		LLMClient: client, Model: "test", Template: *loadTestTemplate(t), Tools: registry, MainToolDefs: defs,
		CommentCollector: collector, Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{}),
	})
	completed, _, err := runner.RunMainTask(context.Background(), []llm.Message{llm.NewTextMessage("user", "review version.go")}, "version.go")
	if err != nil || !completed || requests != 2 {
		t.Fatalf("completed=%v, requests=%d, err=%v", completed, requests, err)
	}
}
