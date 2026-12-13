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

	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/config/toolsconfig"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/gitcmd"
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
	setup, err := prepareReviewCodeTools(test.Context(), repo, opts, cc.GitRunner, nil)
	if err != nil {
		test.Fatal(err)
	}
	if err := os.Remove(rule); err != nil {
		test.Fatal(err)
	}
	if err := setup.captureWorkspace(test.Context(), cc, opts); err != nil {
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

func TestSnapshotCaptureUsesSnapshotRedactRules(test *testing.T) {
	repo := initResumeRepo(test)
	commitFile(test, repo, "sample.txt", "safe\n", "base")
	if err := os.WriteFile(filepath.Join(repo, "sample.txt"), []byte("working-secret\nsnapshot-secret\n"), 0600); err != nil {
		test.Fatal(err)
	}
	working, err := diff.NewRedactor([]diff.RedactRule{{
		Name:    "working-key",
		Pattern: `working-secret`,
	}})
	if err != nil {
		test.Fatal(err)
	}
	cc := &commonContext{
		RepoDir:   repo,
		Resolver:  &snapshotRedactResolver{},
		Redactor:  working,
		GitRunner: gitcmd.New(1),
	}
	opts := reviewOptions{}
	setup, err := prepareReviewCodeTools(test.Context(), repo, opts, cc.GitRunner, nil)
	if err != nil {
		test.Fatal(err)
	}
	if err := setup.captureWorkspace(test.Context(), cc, opts); err != nil {
		test.Fatal(err)
	}
	defer setup.snapshot.Close()

	if rules := cc.Redactor.Rules(); len(rules) != 1 || rules[0].Name != "snapshot-key" {
		test.Fatalf("snapshot redactor rules = %+v, want snapshot-key", rules)
	}
	var sample string
	for _, change := range setup.snapshot.Patches() {
		if change.NewPath == "sample.txt" {
			sample = change.Diff
		}
	}
	if sample == "" || strings.Contains(sample, "snapshot-secret") || !strings.Contains(sample, "<redacted>") {
		test.Fatalf("snapshot sample diff = %q, want snapshot-secret redacted", sample)
	}
	if !strings.Contains(sample, "working-secret") {
		test.Fatalf("snapshot sample diff = %q, want the working-tree-only secret left alone", sample)
	}
}

type snapshotRedactResolver struct {
	snapshot bool
}

func (resolver *snapshotRedactResolver) Resolve(string) string {
	return "working rule"
}

func (resolver *snapshotRedactResolver) WithWorkspaceSnapshot(
	context.Context, string, *gitcmd.Runner,
) (rules.LoadedResolver, *rules.FileFilter, error) {
	return &snapshotRedactResolver{snapshot: true}, nil, nil
}

func (resolver *snapshotRedactResolver) RedactRules() []diff.RedactRule {
	if resolver.snapshot {
		return []diff.RedactRule{{Name: "snapshot-key", Pattern: `snapshot-secret`}}
	}
	return []diff.RedactRule{{Name: "working-key", Pattern: `working-secret`}}
}

func TestPrepareReviewCodeTools(test *testing.T) {
	repo := initResumeRepo(test)
	commitFile(test, repo, "version.go", "package example\nconst Value = 1\n", "old")
	previous := revParse(test, repo, "HEAD")
	commitFile(test, repo, "version.go", "package example\nconst Value = 2\n", "new")
	head := revParse(test, repo, "HEAD")
	runner := gitcmd.New(2)
	for _, opts := range []reviewOptions{{from: previous, to: "HEAD"}, {commit: "HEAD"}} {
		setup, err := prepareReviewCodeTools(context.Background(), repo, opts, runner, nil)
		if err != nil {
			test.Fatal(err)
		}
		if setup.access == nil || setup.resolution.ResolvedHead != head || setup.resolution.ResolvedBase != previous {
			test.Fatalf("incorrect setup: %+v", setup)
		}
		registry := buildToolRegistryWithCodeAccess(nil, setup.reader, setup.access, nil)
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
	setup, err := prepareReviewCodeTools(context.Background(), repo, opts, runner, nil)
	if err != nil {
		test.Fatal(err)
	}
	commitFile(test, repo, "version.go", "package example\nconst Value = 3\n", "advance")
	got, err := setup.reader.Read(context.Background(), "version.go")
	if err != nil || !strings.Contains(got, "Value = 2") {
		test.Fatalf("new side moved with HEAD: %q %v", got, err)
	}
	for _, resumedOpts := range []reviewOptions{opts, {from: previous, to: "HEAD"}} {
		resumed, err := prepareReviewCodeTools(context.Background(), repo, resumedOpts, runner, setup.resolution)
		if err != nil {
			test.Fatal(err)
		}
		if resumed.access == nil || resumed.reader.Ref != head {
			test.Fatalf("resume lost comparison access or snapshot: %+v", resumed)
		}
	}
	workspace, err := prepareReviewCodeTools(context.Background(), repo, reviewOptions{}, runner, nil)
	if err != nil || workspace.access == nil || workspace.reader.Mode != tool.ModeWorkspace || workspace.reader.Ref != "" {
		test.Fatalf("workspace changed: %+v %v", workspace, err)
	}
	root := revParse(test, repo, "HEAD~4")
	empty, err := prepareReviewCodeTools(context.Background(), repo, reviewOptions{commit: root}, runner, nil)
	if err != nil || !empty.resolution.BaseIsEmpty || empty.access == nil {
		test.Fatalf("root comparison: %+v %v", empty, err)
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
		if _, err := prepareReviewCodeTools(context.Background(), repo, scenario.opts, nil, scenario.resolution); err == nil {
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
	setup, err := prepareReviewCodeTools(context.Background(), repo, reviewOptions{from: previous, to: "HEAD"}, gitcmd.New(2), nil)
	if err != nil {
		t.Fatal(err)
	}
	collector := tool.NewCommentCollector()
	registry := buildToolRegistryWithCodeAccess(collector, setup.reader, setup.access, nil)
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
