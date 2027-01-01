// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewtask"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/stdout"
	"github.com/alibaba/open-code-review/internal/tool"
)

// fakeScanClient is a minimal LLM client for scan tests that returns
// pre-configured responses in sequence.
type fakeScanClient struct {
	responses    []*llm.ChatResponse
	idx          int
	calls        int
	lastMessages []llm.Message
}

func (f *fakeScanClient) CompletionsWithCtx(_ context.Context, req llm.ChatRequest) (*llm.ChatResponse, error) {
	f.calls++
	f.lastMessages = req.Messages
	if f.idx >= len(f.responses) {
		empty := ""
		return &llm.ChatResponse{
			Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &empty}}},
			Usage:   &llm.UsageInfo{},
		}, nil
	}
	resp := f.responses[f.idx]
	f.idx++
	return resp, nil
}

func (client *fakeScanClient) assertUserMessage(test *testing.T, want string) {
	test.Helper()
	if len(client.lastMessages) != 1 || client.lastMessages[0].Role != "user" {
		test.Fatalf("expected one user message, got %+v", client.lastMessages)
	}
	if got := client.lastMessages[0].ExtractText(); got != want {
		test.Errorf("user message = %q, want %q", got, want)
	}
}

// errorScanClient always returns an error.
type errorScanClient struct {
	err error
}

func (e *errorScanClient) CompletionsWithCtx(_ context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
	return nil, e.err
}

func TestAgent_Getters(t *testing.T) {
	tpl := makeTemplateWithFullScan()
	a := newAgentForTest(t, tpl)
	a.items = []model.ScanItem{
		{Path: "a.go", Content: "package a", LineCount: 1},
		{Path: "b.go", Content: "package b", LineCount: 1},
	}

	if a.ProjectSummary() != "" {
		t.Errorf("ProjectSummary() should be empty, got %q", a.ProjectSummary())
	}
	if a.Session() == nil {
		t.Error("Session() should not be nil")
	}
	if a.FilesReviewed() != 2 {
		t.Errorf("FilesReviewed() = %d, want 2", a.FilesReviewed())
	}
	diffs := a.Diffs()
	if len(diffs) != 2 {
		t.Fatalf("Diffs() len = %d, want 2", len(diffs))
	}
	if diffs[0].NewPath != "a.go" || diffs[1].NewPath != "b.go" {
		t.Errorf("Diffs paths wrong: %q, %q", diffs[0].NewPath, diffs[1].NewPath)
	}
	if a.TotalTokensUsed() != 0 {
		t.Errorf("TotalTokensUsed() = %d, want 0", a.TotalTokensUsed())
	}
	if len(a.ToolCalls()) != 0 {
		t.Errorf("ToolCalls() should be empty")
	}
}

func TestLookupDiff(t *testing.T) {
	a := newAgentForTest(t, makeTemplateWithFullScan())
	a.items = []model.ScanItem{
		{Path: "main.go", Content: "package main\n", LineCount: 1},
		{Path: "lib.go", Content: "package lib\n", LineCount: 1},
	}

	d := a.lookupDiff("main.go")
	if d == nil {
		t.Fatal("expected non-nil for existing path")
	}
	if d.NewPath != "main.go" {
		t.Errorf("NewPath = %q, want main.go", d.NewPath)
	}
	if d.NewFileContent != "package main\n" {
		t.Errorf("NewFileContent = %q", d.NewFileContent)
	}

	if d2 := a.lookupDiff("nonexist.go"); d2 != nil {
		t.Errorf("expected nil for missing path, got %+v", d2)
	}
}

func TestSelectScanItems_Reviewability(t *testing.T) {
	a := NewAgent(Args{
		Template: makeTemplateWithFullScan(),
		FileFilter: &rules.FileFilter{
			Exclude: []string{"vendor/**"},
		},
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})

	items := []model.ScanItem{
		{Path: "main.go", Content: "package main\n", LineCount: 1},
		{Path: "image.png", Content: "", IsBinary: true},
		{Path: "vendor/dep.go", Content: "package dep\n", LineCount: 1},
		{Path: "handler.go", Content: "package h\n", LineCount: 1},
	}

	kept := selectedScanItems(a.selectScanItems(items))
	if len(kept) != 2 {
		t.Fatalf("expected 2 kept, got %d", len(kept))
	}
	for _, it := range kept {
		if it.Path == "image.png" || it.Path == "vendor/dep.go" {
			t.Errorf("should not keep %s", it.Path)
		}
	}
}

func TestSelectScanItems_Empty(t *testing.T) {
	a := &Agent{args: Args{
		Template: makeTemplateWithFullScan(),
		FileFilter: &rules.FileFilter{
			Include: []string{"templates/**"},
			Exclude: []string{"vendor/**"},
		},
	}}

	items := []model.ScanItem{
		{Path: "main.go", Content: "package main\n", LineCount: 1},
		{Path: "pkg/__init__.py", Content: ""},
		// Only a file with no bytes at all is skipped; whitespace is content.
		{Path: "pkg/blank.py", Content: "   \n", LineCount: 1},
		// An empty file that a more specific rule already excludes keeps
		// that rule's reason.
		{Path: ".env", Content: ""},
		{Path: "logo.png", Content: "", IsBinary: true},
		{Path: "vendor/empty.go", Content: ""},
		{Path: "notes.xyz", Content: ""},
		{Path: "node_modules/x/index.js", Content: ""},
		// An include glob admits an unsupported extension, but not an empty file.
		{Path: "templates/empty.xyz", Content: ""},
		{Path: "templates/mail.xyz", Content: "mail\n", LineCount: 1},
	}
	want := map[string]model.ExcludeReason{
		"main.go":                 model.ExcludeNone,
		"pkg/__init__.py":         model.ExcludeEmpty,
		"pkg/blank.py":            model.ExcludeNone,
		".env":                    model.ExcludeSecret,
		"logo.png":                model.ExcludeBinary,
		"vendor/empty.go":         model.ExcludeUserRule,
		"notes.xyz":               model.ExcludeExtension,
		"node_modules/x/index.js": model.ExcludeDefaultPath,
		"templates/empty.xyz":     model.ExcludeEmpty,
		"templates/mail.xyz":      model.ExcludeNone,
	}
	decisions := a.selectScanItems(items)
	if len(decisions) != len(items) {
		t.Fatalf("got %d decisions for %d items", len(decisions), len(items))
	}
	for _, d := range decisions {
		if d.reason != want[d.item.Path] {
			t.Errorf("%s: reason = %q, want %q", d.item.Path, d.reason, want[d.item.Path])
		}
	}

	kept := selectedScanItems(decisions)
	est := estimateCost(a.tokenCounts, kept, a.planEnabledFor, false, false)
	if est.Files != len(kept) {
		t.Errorf("estimate counts %d file(s) but %d are selected", est.Files, len(kept))
	}
}

// Without its own branch a credential path is reported as "filtered by
// path/extension rules", which misstates why it was skipped.
func TestLogSelection_SecretPath(t *testing.T) {
	a := NewAgent(Args{
		Template: makeTemplateWithFullScan(),
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
	decisions := []scanSelection{
		{item: model.ScanItem{Path: ".env"}, reason: model.ExcludeSecret},
	}

	var buf bytes.Buffer
	restore := stdout.Swap(&buf)
	a.logSelection(decisions)
	restore()

	got := buf.String()
	if !strings.Contains(got, "secret path") {
		t.Errorf("log = %q, want secret-specific wording", got)
	}
	if strings.Contains(got, "path/extension rules") {
		t.Errorf("log = %q, want the secret path not reported as a path/extension filter", got)
	}
}

func TestLogSelection_EmptyFile(t *testing.T) {
	a := &Agent{}
	decisions := []scanSelection{
		{item: model.ScanItem{Path: "pkg/__init__.py"}, reason: model.ExcludeEmpty},
	}

	var buf bytes.Buffer
	restore := stdout.Swap(&buf)
	a.logSelection(decisions)
	restore()

	got := buf.String()
	if !strings.Contains(got, "pkg/__init__.py — empty file") {
		t.Errorf("log = %q, want the empty file named as such", got)
	}
	if strings.Contains(got, "path/extension rules") {
		t.Errorf("log = %q, want the empty file not reported as a path/extension filter", got)
	}
	if strings.Contains(got, "Filtered ") {
		t.Errorf("log = %q, want the empty file left out of the filter summary", got)
	}
}

func TestWhyExcluded_AllBranches(t *testing.T) {
	tests := []struct {
		name   string
		item   model.ScanItem
		filter *rules.FileFilter
		want   model.ExcludeReason
	}{
		{
			name: "binary",
			item: model.ScanItem{Path: "img.png", IsBinary: true},
			want: model.ExcludeBinary,
		},
		{
			name:   "user exclude",
			item:   model.ScanItem{Path: "vendor/dep.go", Content: "x"},
			filter: &rules.FileFilter{Exclude: []string{"vendor/**"}},
			want:   model.ExcludeUserRule,
		},
		{
			name: "unsupported extension",
			item: model.ScanItem{Path: "data.xyz123"},
			want: model.ExcludeExtension,
		},
		{
			name:   "user include match passes",
			item:   model.ScanItem{Path: "src/main.go", Content: "x"},
			filter: &rules.FileFilter{Include: []string{"src/**"}},
			want:   model.ExcludeNone,
		},
		{
			name:   "user include overrides extension allowlist",
			item:   model.ScanItem{Path: "templates/email.ftl", Content: "x"},
			filter: &rules.FileFilter{Include: []string{"**/*.ftl"}},
			want:   model.ExcludeNone,
		},
		{
			name: "default excluded path",
			item: model.ScanItem{Path: "pkg/handler_test.go", Content: "x"},
			want: model.ExcludeDefaultPath,
		},
		{
			name: "allowed file passes",
			item: model.ScanItem{Path: "main.go", Content: "x"},
			want: model.ExcludeNone,
		},
		{
			name: "rust integration test excluded",
			item: model.ScanItem{Path: "tests/api.rs", Content: "x"},
			want: model.ExcludeDefaultPath,
		},
		{
			name: "cpp unittest excluded",
			item: model.ScanItem{Path: "base/string_util_unittest.cc", Content: "x"},
			want: model.ExcludeDefaultPath,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := NewAgent(Args{
				Template:   makeTemplateWithFullScan(),
				FileFilter: tt.filter,
				Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
					ReviewMode: session.ReviewModeFullScan,
				}),
			})
			got := a.whyExcluded(tt.item)
			if got != tt.want {
				t.Errorf("whyExcluded(%q) = %q, want %q", tt.item.Path, got, tt.want)
			}
		})
	}
}

// Scan must apply the same secret precedence as the review side, so a credential
// path is classified identically whichever selection path reaches it.
func TestWhyExcluded_SecretPath(t *testing.T) {
	tests := []struct {
		name   string
		path   string
		filter *rules.FileFilter
		want   model.ExcludeReason
	}{
		{
			name: "secret path excluded with no user config",
			path: ".env",
			want: model.ExcludeSecret,
		},
		{
			name: "nested secret path excluded",
			path: "foo/bar/.env",
			want: model.ExcludeSecret,
		},
		{
			name: "ssh directory contents excluded",
			path: "foo/.ssh/id_ed25519",
			want: model.ExcludeSecret,
		},
		{
			// A scan over a home directory or dotfiles checkout reaches these directly.
			name: "git credential store excluded",
			path: "home/.git-credentials",
			want: model.ExcludeSecret,
		},
		{
			name: "cargo registry token excluded",
			path: "home/.cargo/credentials.toml",
			want: model.ExcludeSecret,
		},
		{
			name:   "include cannot override a secret path",
			path:   ".env",
			filter: &rules.FileFilter{Include: []string{"**/.env"}},
			want:   model.ExcludeSecret,
		},
		{
			name:   "user exclude does not change the reason",
			path:   ".env",
			filter: &rules.FileFilter{Exclude: []string{"**/.env"}},
			want:   model.ExcludeSecret,
		},
		{
			name:   "env template with explicit include stays reviewable",
			path:   ".env.example",
			filter: &rules.FileFilter{Include: []string{"**/.env.example"}},
			want:   model.ExcludeNone,
		},
		{
			name: "dockerfile unchanged",
			path: "Dockerfile",
			want: model.ExcludeNone,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := NewAgent(Args{
				Template:   makeTemplateWithFullScan(),
				FileFilter: tt.filter,
				Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
					ReviewMode: session.ReviewModeFullScan,
				}),
			})
			got := a.whyExcluded(model.ScanItem{Path: tt.path, Content: "x"})
			if got != tt.want {
				t.Errorf("whyExcluded(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestExtFromPath(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"main.go", ".go"},
		{"src/lib/utils.ts", ".ts"},
		{"Makefile", ""},
		{".gitignore", ""},
		{"path/to/FILE.Go", ".go"},
		{"a/b/c.Test.JS", ".js"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got := extFromPath(tt.path)
			if got != tt.want {
				t.Errorf("extFromPath(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestMaybeRunPlan_Success(t *testing.T) {
	planJSON := `{"summary":"check error handling","checkpoints":[{"focus":"nil check","lines":"10-20","why":"potential NPE"}]}`
	client := &fakeScanClient{
		responses: []*llm.ChatResponse{{
			Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &planJSON}}},
			Usage:   &llm.UsageInfo{PromptTokens: 100, CompletionTokens: 50},
		}},
	}

	tpl := makeTemplateWithFullScan()
	tpl.PlanTask = &template.LlmConversation{
		Messages: []template.ChatMessage{
			{Role: "user", Content: "{{current_system_date_time}}\n{{current_file_path}}\n{{system_rule}}\n{{file_content}}"},
		},
	}

	a := NewAgent(Args{
		Template:         tpl,
		LLMClient:        client,
		Model:            "test",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
	a.currentDate = "2026-06-26 10:00"

	it := model.ScanItem{Path: "{{system_rule}}/{{file_content}}.go", Content: `const name = "{{current_file_path}}"`}
	const rule = "Check {{file_content}} escaping"
	guidance := a.maybeRunPlan(context.Background(), it, rule)
	client.assertUserMessage(t, a.currentDate+"\n"+it.Path+"\n"+rule+"\n"+it.Content)

	if !strings.Contains(guidance, "nil check") {
		t.Errorf("guidance missing checkpoint, got: %q", guidance)
	}
	if !strings.Contains(guidance, "check error handling") {
		t.Errorf("guidance missing summary, got: %q", guidance)
	}
	if a.TotalTokensUsed() != 150 {
		t.Errorf("TotalTokensUsed() = %d, want 150", a.TotalTokensUsed())
	}
}

func TestMaybeRunProjectSummary_Success(t *testing.T) {
	summaryText := "Overall the code has good error handling but lacks input validation."
	client := &fakeScanClient{
		responses: []*llm.ChatResponse{{
			Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &summaryText}}},
			Usage:   &llm.UsageInfo{PromptTokens: 200, CompletionTokens: 80},
		}},
	}

	tpl := makeTemplateWithFullScan()
	tpl.ProjectSummaryTask = &template.LlmConversation{
		Messages: []template.ChatMessage{
			{Role: "user", Content: "Summarize {{comment_count}} comments across {{file_count}} files:\n{{all_comments}}"},
		},
	}

	a := NewAgent(Args{
		Template:         tpl,
		LLMClient:        client,
		Model:            "test",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})

	comments := []model.LlmComment{
		{Path: "a.go", Content: "missing error check"},
		{Path: "a.go", Content: "Keep {{comment_count}}, {{file_count}} and {{all_comments}} literal"},
		{Path: "b.go", Content: "no input validation"},
	}

	a.maybeRunProjectSummary(context.Background(), comments)
	client.assertUserMessage(t, "Summarize 3 comments across 2 files:\n"+buildSummaryCommentsList(comments))

	if a.ProjectSummary() != summaryText {
		t.Errorf("ProjectSummary() = %q, want %q", a.ProjectSummary(), summaryText)
	}
}

func TestMaybeRunProjectSummary_SkipWhenDisabled(t *testing.T) {
	a := newAgentForTest(t, makeTemplateWithFullScan())
	a.maybeRunProjectSummary(context.Background(), []model.LlmComment{{Path: "a.go", Content: "x"}})
	if a.ProjectSummary() != "" {
		t.Error("summary should be empty when template has no ProjectSummaryTask")
	}
}

func TestMaybeRunProjectSummary_SkipWhenNoComments(t *testing.T) {
	tpl := makeTemplateWithFullScan()
	tpl.ProjectSummaryTask = &template.LlmConversation{
		Messages: []template.ChatMessage{{Role: "user", Content: "{{all_comments}}"}},
	}
	a := NewAgent(Args{
		Template:         tpl,
		LLMClient:        &fakeScanClient{},
		Model:            "test",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})

	a.maybeRunProjectSummary(context.Background(), nil)
	if a.ProjectSummary() != "" {
		t.Error("summary should be empty when no comments")
	}
}

func TestMaybeRunDedup_Success(t *testing.T) {
	dedupResp := `{"groups":[{"members":["c-0","c-1"],"merged_content":"combined finding"},{"members":["c-2"]}]}`
	client := &fakeScanClient{
		responses: []*llm.ChatResponse{{
			Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &dedupResp}}},
			Usage:   &llm.UsageInfo{PromptTokens: 80, CompletionTokens: 30},
		}},
	}

	tpl := makeTemplateWithFullScan()
	tpl.DedupTask = &template.LlmConversation{
		Messages: []template.ChatMessage{
			{Role: "user", Content: "Dedup: {{batch_comments}}"},
		},
	}

	collector := tool.NewCommentCollector()
	collector.Add(model.LlmComment{Path: "a.go", Content: "duplicate finding 1"})
	collector.Add(model.LlmComment{Path: "a.go", Content: "duplicate finding 2"})
	collector.Add(model.LlmComment{Path: "b.go", Content: "unique finding"})

	a := NewAgent(Args{
		Template:         tpl,
		LLMClient:        client,
		Model:            "test",
		CommentCollector: collector,
		Tools:            tool.NewRegistry(),
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})

	batchStart := 0
	a.maybeRunDedup(context.Background(), 0, batchStart)

	comments := collector.Comments()
	if len(comments) != 2 {
		t.Fatalf("expected 2 deduped comments, got %d", len(comments))
	}
	if comments[0].Content != "combined finding" {
		t.Errorf("merged comment content = %q, want 'combined finding'", comments[0].Content)
	}
	if comments[1].Content != "unique finding" {
		t.Errorf("second comment = %q, want 'unique finding'", comments[1].Content)
	}
}

func TestMaybeRunDedup_SkipWhenDisabled(t *testing.T) {
	collector := tool.NewCommentCollector()
	collector.Add(model.LlmComment{Path: "a.go", Content: "c1"})
	collector.Add(model.LlmComment{Path: "a.go", Content: "c2"})
	collector.Add(model.LlmComment{Path: "a.go", Content: "c3"})

	a := newAgentForTest(t, makeTemplateWithFullScan())
	a.args.CommentCollector = collector
	a.maybeRunDedup(context.Background(), 0, 0)

	if len(collector.Comments()) != 3 {
		t.Errorf("comments should be unchanged when dedup is disabled")
	}
}

func TestMaybeRunDedup_SkipWhenTooFewComments(t *testing.T) {
	tpl := makeTemplateWithFullScan()
	tpl.DedupTask = &template.LlmConversation{
		Messages: []template.ChatMessage{{Role: "user", Content: "{{batch_comments}}"}},
	}
	tpl.DedupMinComments = 5

	collector := tool.NewCommentCollector()
	collector.Add(model.LlmComment{Path: "a.go", Content: "only one"})

	a := NewAgent(Args{
		Template:         tpl,
		LLMClient:        &fakeScanClient{},
		Model:            "test",
		CommentCollector: collector,
		Tools:            tool.NewRegistry(),
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})

	a.maybeRunDedup(context.Background(), 0, 0)
	if len(collector.Comments()) != 1 {
		t.Error("comments should be unchanged when below min threshold")
	}
}

func TestExecuteSubtask_Success(t *testing.T) {
	doneContent := ""
	client := &fakeScanClient{
		responses: []*llm.ChatResponse{{
			Choices: []llm.Choice{{
				Message: llm.ResponseMessage{
					Content: &doneContent,
					ToolCalls: []llm.ToolCall{{
						ID: "c1", Type: "function",
						Function: llm.FunctionCall{Name: "task_done", Arguments: "{}"},
					}},
				},
			}},
			Usage: &llm.UsageInfo{PromptTokens: 50, CompletionTokens: 20},
		}},
	}

	tpl := makeTemplateWithFullScan()
	tpl.MaxTokens = 100000

	a := NewAgent(Args{
		MainToolDefs:     []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
		Template:         tpl,
		LLMClient:        client,
		Model:            "test",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		SkipPlan:         true,
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
	a.currentDate = "2026-06-26 10:00"

	it := model.ScanItem{Path: "main.go", Content: "package main\n", LineCount: 1}
	completed, _, err := a.executeSubtask(context.Background(), it)
	if err != nil {
		t.Fatalf("executeSubtask: %v", err)
	}
	if !completed {
		t.Fatal("executeSubtask should complete after task_done")
	}
	if a.TotalTokensUsed() != 70 {
		t.Errorf("TotalTokensUsed() = %d, want 70", a.TotalTokensUsed())
	}
}

func TestExecuteSubtask_WithPlan(t *testing.T) {
	planJSON := `{"summary":"focus on error paths","checkpoints":[]}`
	doneContent := ""
	client := &fakeScanClient{
		responses: []*llm.ChatResponse{
			{
				Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &planJSON}}},
				Usage:   &llm.UsageInfo{PromptTokens: 30, CompletionTokens: 20},
			},
			{
				Choices: []llm.Choice{{
					Message: llm.ResponseMessage{
						Content: &doneContent,
						ToolCalls: []llm.ToolCall{{
							ID: "c1", Type: "function",
							Function: llm.FunctionCall{Name: "task_done", Arguments: "{}"},
						}},
					},
				}},
				Usage: &llm.UsageInfo{PromptTokens: 60, CompletionTokens: 30},
			},
		},
	}

	tpl := makeTemplateWithFullScan()
	tpl.MaxTokens = 100000
	tpl.PlanTask = &template.LlmConversation{
		Messages: []template.ChatMessage{
			{Role: "user", Content: "Plan {{current_file_path}}: {{file_content}}"},
		},
	}

	a := NewAgent(Args{
		MainToolDefs:     []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
		Template:         tpl,
		LLMClient:        client,
		Model:            "test",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
	a.currentDate = "2026-06-26 10:00"

	it := model.ScanItem{Path: "handler.go", Content: "package h\nfunc Handle() error { return nil }\n", LineCount: 2}
	completed, _, err := a.executeSubtask(context.Background(), it)
	if err != nil {
		t.Fatalf("executeSubtask: %v", err)
	}
	if !completed {
		t.Fatal("executeSubtask should complete after task_done")
	}
}

func TestExecuteSubtask_ContextCancelled(t *testing.T) {
	a := newAgentForTest(t, makeTemplateWithFullScan())
	a.currentDate = "2026-06-26"

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := a.executeSubtask(ctx, model.ScanItem{Path: "a.go", Content: "x", LineCount: 1})
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

func TestRun_EmptyTemplate(t *testing.T) {
	a := NewAgent(Args{
		Template: template.ScanTemplate{},
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
	_, err := a.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "MAIN_TASK is missing") {
		t.Errorf("expected MAIN_TASK error, got: %v", err)
	}
}

func TestRun_NoReviewableFiles(t *testing.T) {
	repo := initTestRepo(t)
	writeFile(t, repo, "img.png", []byte{0x89, 0x50, 0x4e, 0x47})
	gitCommit(t, repo, "binary")

	a := NewAgent(Args{
		RepoDir:          repo,
		Template:         makeTemplateWithFullScan(),
		LLMClient:        &fakeScanClient{},
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		SkipPlan:         true,
		SkipDedup:        true,
		SkipSummary:      true,
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})

	comments, err := a.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(comments) != 0 {
		t.Errorf("expected 0 comments for binary-only repo, got %d", len(comments))
	}
}

func TestRun_FullPipeline(t *testing.T) {
	repo := initTestRepo(t)
	writeFile(t, repo, "main.go", []byte("package main\nfunc main() {}\n"))
	gitCommit(t, repo, "init")

	doneContent := ""
	client := &fakeScanClient{
		responses: []*llm.ChatResponse{{
			Choices: []llm.Choice{{
				Message: llm.ResponseMessage{
					Content: &doneContent,
					ToolCalls: []llm.ToolCall{{
						ID: "c1", Type: "function",
						Function: llm.FunctionCall{Name: "task_done", Arguments: "{}"},
					}},
				},
			}},
			Usage: &llm.UsageInfo{PromptTokens: 100, CompletionTokens: 50},
		}},
	}

	tpl := makeTemplateWithFullScan()
	tpl.MaxTokens = 100000

	a := NewAgent(Args{
		MainToolDefs:     []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
		RepoDir:          repo,
		Template:         tpl,
		LLMClient:        client,
		Model:            "test",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1,
		SkipPlan:         true,
		SkipDedup:        true,
		SkipSummary:      true,
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})

	comments, err := a.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	_ = comments

	if a.FilesReviewed() != 1 {
		t.Errorf("FilesReviewed = %d, want 1", a.FilesReviewed())
	}
	if a.TotalTokensUsed() == 0 {
		t.Error("expected non-zero tokens after run")
	}
}

func TestRun_PlanThreshold(t *testing.T) {
	zeroThreshold, negativeThreshold := 0, -1
	for _, testCase := range []struct {
		name              string
		lineCount         int
		noTrailingNewline bool
		skipPlan          bool
		threshold         *int
		wantPlanCalls     int
	}{
		{name: "below threshold", lineCount: 199},
		{name: "at threshold", lineCount: 200, wantPlanCalls: 1},
		{name: "above threshold", lineCount: 201, wantPlanCalls: 1},
		{name: "below threshold without final newline", lineCount: 199, noTrailingNewline: true},
		{name: "at threshold without final newline", lineCount: 200, noTrailingNewline: true, wantPlanCalls: 1},
		{name: "global override", lineCount: 201, skipPlan: true},
		{name: "zero threshold", lineCount: 1, threshold: &zeroThreshold, wantPlanCalls: 1},
		{name: "negative threshold", lineCount: 1, threshold: &negativeThreshold, wantPlanCalls: 1},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			repo := initTestRepo(t)
			content := "package fixture\n" + strings.Repeat("var _ = 1\n", testCase.lineCount-1)
			if testCase.noTrailingNewline {
				content = strings.TrimSuffix(content, "\n")
			}
			writeFile(t, repo, "fixture.go", []byte(content))
			gitCommit(t, repo, "add scan fixture")

			scanTemplate, err := template.LoadScanDefault()
			if err != nil {
				t.Fatalf("LoadScanDefault: %v", err)
			}
			if testCase.threshold != nil {
				scanTemplate.PlanModeLineThreshold = *testCase.threshold
			}
			planJSON := `{"summary":"inspect fixture declarations","checkpoints":[]}`
			client := &fakeScanClient{}
			if testCase.wantPlanCalls > 0 {
				client.responses = append(client.responses, &llm.ChatResponse{
					Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &planJSON}}},
				})
			}
			client.responses = append(client.responses, &llm.ChatResponse{
				Choices: []llm.Choice{{Message: llm.ResponseMessage{
					ToolCalls: []llm.ToolCall{{
						ID: "done", Type: "function",
						Function: llm.FunctionCall{Name: "task_done", Arguments: "{}"},
					}},
				}}},
			})
			agent := NewAgent(Args{
				MainToolDefs:   []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
				RepoDir:        repo,
				Template:       *scanTemplate,
				LLMClient:      client,
				MaxConcurrency: 1,
				SkipPlan:       testCase.skipPlan,
				SkipDedup:      true,
				SkipSummary:    true,
			})
			if _, err := agent.Run(t.Context()); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if agent.FilesReviewed() != 1 {
				t.Errorf("FilesReviewed = %d, want 1", agent.FilesReviewed())
			}
			if client.calls != testCase.wantPlanCalls+1 {
				t.Errorf("LLM calls = %d, want %d", client.calls, testCase.wantPlanCalls+1)
			}
			fileSession := agent.Session().FileSessions["fixture.go"]
			if fileSession == nil {
				t.Fatal("fixture.go must have a file session")
			}
			if got := len(fileSession.TaskRecords[session.PlanTask]); got != testCase.wantPlanCalls {
				t.Errorf("PLAN_TASK calls = %d, want %d", got, testCase.wantPlanCalls)
			}
			mainRecords := fileSession.TaskRecords[session.MainTask]
			if len(mainRecords) != 1 {
				t.Fatalf("MAIN_TASK calls = %d, want 1", len(mainRecords))
			}
			var mainPrompt strings.Builder
			for _, message := range mainRecords[0].RequestMessages {
				mainPrompt.WriteString(message.ExtractText())
			}
			if !strings.Contains(mainPrompt.String(), content) {
				t.Error("MAIN_TASK must receive the complete file content")
			}
			wantGuidance := "(no pre-scan plan; review the entire file as usual)"
			if testCase.wantPlanCalls > 0 {
				wantGuidance = "**Summary**: inspect fixture declarations"
			}
			if !strings.Contains(mainPrompt.String(), wantGuidance) {
				t.Errorf("MAIN_TASK prompt must include %q", wantGuidance)
			}
		})
	}
}

func TestDispatchSubtasks_ResumeSkipsCompletedFiles(t *testing.T) {
	doneContent := ""
	client := &fakeScanClient{
		responses: []*llm.ChatResponse{{
			Choices: []llm.Choice{{
				Message: llm.ResponseMessage{
					Content: &doneContent,
					ToolCalls: []llm.ToolCall{{
						ID: "done", Type: "function",
						Function: llm.FunctionCall{Name: "task_done", Arguments: "{}"},
					}},
				},
			}},
			Usage: &llm.UsageInfo{PromptTokens: 10, CompletionTokens: 5},
		}},
	}

	cachedItem := model.ScanItem{Path: "cached.go", Content: "package cached\n", LineCount: 1}
	freshItem := model.ScanItem{Path: "fresh.go", Content: "package fresh\n", LineCount: 1}
	cachedComment := model.LlmComment{Path: "cached.go", Content: "cached finding"}
	resume := &session.ResumeState{
		SessionID:  "prior-session",
		Model:      "old-model",
		ReviewMode: session.ReviewModeFullScan,
		Items: map[string]session.ResumeItem{
			scanItemFingerprint(cachedItem): {
				FilePath:    cachedItem.Path,
				OldPath:     cachedItem.Path,
				NewPath:     cachedItem.Path,
				Fingerprint: scanItemFingerprint(cachedItem),
				Comments:    []model.LlmComment{cachedComment},
			},
		},
	}

	a := NewAgent(Args{
		Template:         makeTemplateWithFullScan(),
		LLMClient:        client,
		Model:            "new-model",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1,
		SkipPlan:         true,
		SkipDedup:        true,
		SkipSummary:      true,
		Resume:           resume,
		Session: session.New(t.TempDir(), "main", "new-model", session.SessionOptions{
			ReviewMode:  session.ReviewModeFullScan,
			ResumedFrom: resume.SessionID,
		}),
	})
	a.items = []model.ScanItem{cachedItem, freshItem}
	a.currentDate = "2026-06-26"

	comments, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}
	if client.idx != 1 {
		t.Fatalf("LLM calls = %d, want 1 for only the fresh file", client.idx)
	}
	if len(comments) != 1 || comments[0].Content != cachedComment.Content {
		t.Fatalf("comments = %+v, want cached comment only", comments)
	}
	info := a.ResumeInfo()
	if info == nil {
		t.Fatal("ResumeInfo should be populated")
	}
	if info.ResumedFrom != resume.SessionID || info.ReusedFiles != 1 || info.RerunFiles != 1 || info.PreviousModel != "old-model" || info.CurrentModel != "new-model" {
		t.Fatalf("ResumeInfo = %+v", info)
	}
}

func TestDispatchSubtasks_AllFailed(t *testing.T) {
	client := &errorScanClient{err: context.DeadlineExceeded}

	tpl := makeTemplateWithFullScan()
	tpl.MaxTokens = 100000

	a := NewAgent(Args{
		Template:         tpl,
		LLMClient:        client,
		Model:            "test",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1,
		SkipPlan:         true,
		SkipDedup:        true,
		SkipSummary:      true,
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
	a.items = []model.ScanItem{{Path: "a.go", Content: "x", LineCount: 1}}
	a.currentDate = "2026-06-26"
	a.args.Tools.Freeze()

	_, err := a.dispatchSubtasks(context.Background())
	if err == nil || !strings.Contains(err.Error(), "failed") {
		t.Errorf("expected all-failed error, got: %v", err)
	}
}

func TestDispatchSubtasks_WithoutTaskDoneIsAllFailed(t *testing.T) {
	empty := ""
	client := &fakeScanClient{responses: []*llm.ChatResponse{{
		Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &empty}}},
		Model:   "test",
		Usage:   &llm.UsageInfo{PromptTokens: 10, CompletionTokens: 1},
	}}}

	tpl := makeTemplateWithFullScan()
	tpl.MaxTokens = 100000
	tpl.MaxToolRequestTimes = 1

	a := NewAgent(Args{
		Template:         tpl,
		LLMClient:        client,
		Model:            "test",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1,
		SkipPlan:         true,
		SkipDedup:        true,
		SkipSummary:      true,
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
	a.items = []model.ScanItem{{Path: "a.go", Content: "x", LineCount: 1}}
	a.currentDate = "2026-06-26"
	a.args.Tools.Freeze()

	_, err := a.dispatchSubtasks(context.Background())
	if err == nil || !strings.Contains(err.Error(), "all 1 file scan(s) failed") {
		t.Fatalf("expected all-failed error, got %v", err)
	}
	// The runner also records the spent round budget, with its incomplete
	// verdict; the scan_subtask_error is the failure diagnostic asserted here.
	var subtaskErrors []llmloop.AgentWarning
	for _, w := range a.Warnings() {
		if w.Type == "scan_subtask_error" {
			subtaskErrors = append(subtaskErrors, w)
		}
	}
	if len(subtaskErrors) != 1 || !strings.Contains(subtaskErrors[0].Message, "main_task did not complete") {
		t.Fatalf("subtask errors = %+v, want one incomplete scan subtask error", subtaskErrors)
	}
	// Scan opts out of the run manifest and --format json discards the progress
	// lines, so this warning is the whole diagnostic: it must name the trigger
	// (here the exhausted MaxToolRequestTimes budget), not just report that the
	// task did not finish.
	if want := llmloop.StopMaxRounds.Reason(); !strings.Contains(subtaskErrors[0].Message, want) {
		t.Errorf("warning %q does not name the stop trigger %q", subtaskErrors[0].Message, want)
	}
}

// A file whose tool budget runs out mid-review but which the model then marks
// done in the grace round must be checkpointed as completed. Treating it as
// failed both misreports the scan and makes the next resume re-run a file that
// was already finished.
func TestDispatchSubtasks_GraceRoundTaskDoneCheckpointed(t *testing.T) {
	testHome := t.TempDir()
	t.Setenv("HOME", testHome)
	t.Setenv("USERPROFILE", testHome)
	repoDir := t.TempDir()
	items := []model.ScanItem{{Path: "a.go", Content: "package a\nfunc f() {}\n", LineCount: 2}}

	tpl := makeTemplateWithFullScan()
	tpl.MaxTokens = 100000
	tpl.MaxToolRequestTimes = 1

	collector := tool.NewCommentCollector()
	registry := tool.NewRegistry()
	registry.Register(&tool.CodeCommentProvider{Collector: collector})
	registry.Freeze()

	// Round 1 spends the only tool-request round on a finding; the grace round
	// then declares the file done.
	client := &fakeScanClient{responses: []*llm.ChatResponse{
		scanCodeCommentResponse("found something"),
		scanTaskDoneResponse(),
	}}

	a := NewAgent(Args{
		Template:  tpl,
		LLMClient: client,
		Model:     "test",
		Tools:     registry,
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "code_comment"}},
			{Type: "function", Function: llm.FunctionDef{Name: "task_done"}},
		},
		CommentCollector: collector,
		MaxConcurrency:   1,
		SkipPlan:         true,
		SkipDedup:        true,
		SkipSummary:      true,
		RepoDir:          repoDir,
		Session: session.New(repoDir, "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
	a.items = items
	a.currentDate = "2026-06-26"

	comments, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}
	if len(comments) != 1 || comments[0].Content != "found something" {
		t.Fatalf("comments = %+v, want the round 1 finding", comments)
	}
	var limitWarnings []llmloop.AgentWarning
	for _, w := range a.Warnings() {
		if w.Type == "scan_subtask_error" {
			t.Fatalf("a file completed in the grace round must not warn as failed: %+v", w)
		}
		if w.Type == reviewtask.WarningReviewLimitReached {
			limitWarnings = append(limitWarnings, w)
		}
	}
	if len(limitWarnings) != 1 || limitWarnings[0].File != items[0].Path ||
		!strings.Contains(limitWarnings[0].Message, "the grace round completed the task") {
		t.Fatalf("limit warnings = %+v, want one completed verdict on %s", limitWarnings, items[0].Path)
	}
	if err := a.Session().Finalize(); err != nil {
		t.Fatalf("finalize session: %v", err)
	}
	state, err := session.LoadResumeState(repoDir, a.SessionID())
	if err != nil {
		t.Fatalf("LoadResumeState: %v", err)
	}
	if _, ok := state.Item(scanItemFingerprint(items[0])); !ok {
		t.Fatal("a grace-round completion must persist a checkpoint that resume can reuse")
	}
}

// The same completion, but with zero findings and nothing after the file, is
// the case where the limit would otherwise vanish entirely: no scan_subtask_error
// fires (the file finished) and no later work can warn again. Both declared
// limits must leave exactly one visible warning while the file stays completed
// and reusable for resume.
func TestDispatchSubtasks_GraceRoundLimitVisibleWithZeroFindings(t *testing.T) {
	const tokenBudget = 30_000
	cases := []struct {
		name            string
		maxToolRequests int
		tokenBudget     int64
		roundOneUsage   int64
	}{
		{name: "max_tool_requests", maxToolRequests: 1},
		{name: "token_budget", maxToolRequests: 5, tokenBudget: tokenBudget, roundOneUsage: tokenBudget + 10_000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testHome := t.TempDir()
			t.Setenv("HOME", testHome)
			t.Setenv("USERPROFILE", testHome)
			repoDir := t.TempDir()
			items := []model.ScanItem{{Path: "a.go", Content: "package a\nfunc f() {}\n", LineCount: 2}}
			if err := os.WriteFile(filepath.Join(repoDir, items[0].Path), []byte(items[0].Content), 0o600); err != nil {
				t.Fatal(err)
			}

			tpl := makeTemplateWithFullScan()
			tpl.MaxTokens = 100000
			tpl.MaxToolRequestTimes = tc.maxToolRequests

			collector := tool.NewCommentCollector()
			registry := tool.NewRegistry()
			registry.Register(&tool.CodeCommentProvider{Collector: collector})
			registry.Register(tool.NewFileRead(&tool.FileReader{RepoDir: repoDir, Mode: tool.ModeWorkspace}))
			registry.Freeze()

			// Round 1 spends the limit on a read and reports no finding; the
			// grace round then declares the file done.
			client := &fakeScanClient{responses: []*llm.ChatResponse{
				{
					Choices: []llm.Choice{{
						Message: llm.ResponseMessage{ToolCalls: []llm.ToolCall{{
							ID: "read", Type: "function",
							Function: llm.FunctionCall{Name: "file_read", Arguments: `{"file_path":"a.go"}`},
						}}},
					}},
					Usage: &llm.UsageInfo{PromptTokens: tc.roundOneUsage},
				},
				scanTaskDoneResponse(),
			}}

			a := NewAgent(Args{
				Template:  tpl,
				LLMClient: client,
				Model:     "test",
				Tools:     registry,
				MainToolDefs: []llm.ToolDef{
					{Type: "function", Function: llm.FunctionDef{Name: "file_read"}},
					{Type: "function", Function: llm.FunctionDef{Name: "code_comment"}},
					{Type: "function", Function: llm.FunctionDef{Name: "task_done"}},
				},
				CommentCollector: collector,
				MaxTokensBudget:  tc.tokenBudget,
				MaxConcurrency:   1,
				SkipPlan:         true,
				SkipDedup:        true,
				SkipSummary:      true,
				RepoDir:          repoDir,
				Session: session.New(repoDir, "main", "test", session.SessionOptions{
					ReviewMode: session.ReviewModeFullScan,
				}),
			})
			a.items = items
			a.currentDate = "2026-06-26"

			comments, err := a.dispatchSubtasks(context.Background())
			if err != nil {
				t.Fatalf("dispatchSubtasks: %v", err)
			}
			if len(comments) != 0 {
				t.Fatalf("comments = %+v, want none", comments)
			}
			if client.calls != 2 {
				t.Fatalf("LLM calls = %d, want 2 (1 round + 1 grace)", client.calls)
			}
			if calls := a.ToolCalls()[tool.FileRead.Name()]; calls != 1 {
				t.Fatalf("file_read calls = %d, want 1", calls)
			}
			if failures := a.ToolFailures(); len(failures) != 0 {
				t.Fatalf("unexpected tool failures: %+v", failures)
			}
			// The file completed, so the run-level budget flag stays false —
			// the warning must not redefine budget_exceeded.
			if a.BudgetExceeded() {
				t.Fatal("a limit the grace round completed must not set BudgetExceeded")
			}
			var limitWarnings []llmloop.AgentWarning
			for _, w := range a.Warnings() {
				if w.Type == "scan_subtask_error" {
					t.Fatalf("a file completed in the grace round must not warn as failed: %+v", w)
				}
				if w.Type == reviewtask.WarningReviewLimitReached {
					limitWarnings = append(limitWarnings, w)
				}
			}
			if len(limitWarnings) != 1 || limitWarnings[0].File != items[0].Path ||
				!strings.Contains(limitWarnings[0].Message, "the grace round completed the task") {
				t.Fatalf("limit warnings = %+v, want one completed verdict on %s", limitWarnings, items[0].Path)
			}
			if err := a.Session().Finalize(); err != nil {
				t.Fatalf("finalize session: %v", err)
			}
			state, err := session.LoadResumeState(repoDir, a.SessionID())
			if err != nil {
				t.Fatalf("LoadResumeState: %v", err)
			}
			if _, ok := state.Item(scanItemFingerprint(items[0])); !ok {
				t.Fatal("the completed checkpoint must stay reusable for resume")
			}
		})
	}
}

func TestDispatchSubtasks_GraceRoundMixedTaskDoneNotCheckpointed(t *testing.T) {
	limits := []struct {
		name            string
		maxToolRequests int
		tokenBudget     int64
	}{
		{name: "max_tool_requests", maxToolRequests: 1},
		{name: "token_budget", maxToolRequests: 5, tokenBudget: 30_000},
	}
	for _, limit := range limits {
		for _, states := range [][]string{{"DONE", "FAILED"}, {"FAILED", "DONE"}} {
			t.Run(limit.name+"/"+strings.Join(states, "_then_"), func(t *testing.T) {
				testHome := t.TempDir()
				t.Setenv("HOME", testHome)
				t.Setenv("USERPROFILE", testHome)
				repoDir := t.TempDir()
				item := model.ScanItem{Path: "a.go", Content: "package a\nfunc f() {}\n", LineCount: 2}
				if err := os.WriteFile(filepath.Join(repoDir, item.Path), []byte(item.Content), 0o600); err != nil {
					t.Fatal(err)
				}
				tpl := makeTemplateWithFullScan()
				tpl.MaxTokens = 100000
				tpl.MaxToolRequestTimes = limit.maxToolRequests

				collector := tool.NewCommentCollector()
				registry := tool.NewRegistry()
				registry.Register(&tool.CodeCommentProvider{Collector: collector})
				registry.Register(tool.NewFileRead(&tool.FileReader{RepoDir: repoDir, Mode: tool.ModeWorkspace}))
				registry.Freeze()

				var calls []llm.ToolCall
				for _, state := range states {
					calls = append(calls, llm.ToolCall{
						ID: state, Type: "function",
						Function: llm.FunctionCall{Name: "task_done", Arguments: `{"state":"` + state + `"}`},
					})
				}
				client := &fakeScanClient{responses: []*llm.ChatResponse{
					{
						Choices: []llm.Choice{{Message: llm.ResponseMessage{ToolCalls: []llm.ToolCall{{
							ID: "read", Type: "function",
							Function: llm.FunctionCall{Name: "file_read", Arguments: `{"file_path":"a.go"}`},
						}}}}},
						Usage: &llm.UsageInfo{PromptTokens: 40_000},
					},
					{Choices: []llm.Choice{{Message: llm.ResponseMessage{ToolCalls: calls}}}},
				}}
				agent := NewAgent(Args{
					Template:  tpl,
					LLMClient: client,
					Model:     "test",
					Tools:     registry,
					MainToolDefs: []llm.ToolDef{
						{Type: "function", Function: llm.FunctionDef{Name: "file_read"}},
						{Type: "function", Function: llm.FunctionDef{Name: "code_comment"}},
						{Type: "function", Function: llm.FunctionDef{Name: "task_done"}},
					},
					CommentCollector: collector,
					MaxTokensBudget:  limit.tokenBudget,
					MaxConcurrency:   1,
					SkipPlan:         true,
					SkipDedup:        true,
					SkipSummary:      true,
					RepoDir:          repoDir,
					Session: session.New(repoDir, "main", "test", session.SessionOptions{
						ReviewMode: session.ReviewModeFullScan,
					}),
				})
				agent.items = []model.ScanItem{item}
				agent.currentDate = "2026-06-26"

				if _, err := agent.dispatchSubtasks(context.Background()); err == nil || !strings.Contains(err.Error(), "all 1 file scan(s) failed") {
					t.Errorf("dispatchSubtasks error = %v, want the single file to fail", err)
				}
				if client.calls != 2 {
					t.Errorf("LLM calls = %d, want 2 (1 main + 1 grace)", client.calls)
				}
				if calls := agent.ToolCalls()[tool.FileRead.Name()]; calls != 1 {
					t.Fatalf("file_read calls = %d, want 1", calls)
				}
				if failures := agent.ToolFailures(); len(failures) != 0 {
					t.Fatalf("unexpected tool failures: %+v", failures)
				}
				if err := agent.Session().Finalize(); err != nil {
					t.Fatalf("finalize session: %v", err)
				}
				resumeState, err := session.LoadResumeState(repoDir, agent.SessionID())
				if err != nil {
					t.Fatalf("LoadResumeState: %v", err)
				}
				if _, ok := resumeState.Item(scanItemFingerprint(item)); ok {
					t.Error("a failed grace round must not leave a reusable completion checkpoint")
				}
			})
		}
	}
}

func TestPhaseEnabled(t *testing.T) {
	tpl := makeTemplateWithFullScan()
	a := newAgentForTest(t, tpl)

	if a.planEnabled() {
		t.Error("planEnabled should be false without PlanTask")
	}
	if a.dedupEnabled() {
		t.Error("dedupEnabled should be false without DedupTask")
	}
	if a.summaryEnabled() {
		t.Error("summaryEnabled should be false without ProjectSummaryTask")
	}

	tpl.PlanTask = &template.LlmConversation{
		Messages: []template.ChatMessage{{Role: "user", Content: "plan"}},
	}
	tpl.DedupTask = &template.LlmConversation{
		Messages: []template.ChatMessage{{Role: "user", Content: "dedup"}},
	}
	tpl.ProjectSummaryTask = &template.LlmConversation{
		Messages: []template.ChatMessage{{Role: "user", Content: "summary"}},
	}

	a2 := NewAgent(Args{
		Template:         tpl,
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
	if !a2.planEnabled() {
		t.Error("planEnabled should be true with PlanTask")
	}
	if !a2.dedupEnabled() {
		t.Error("dedupEnabled should be true with DedupTask")
	}
	if !a2.summaryEnabled() {
		t.Error("summaryEnabled should be true with ProjectSummaryTask")
	}

	a3 := NewAgent(Args{
		Template:         tpl,
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		SkipPlan:         true,
		SkipDedup:        true,
		SkipSummary:      true,
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
	if a3.planEnabled() {
		t.Error("planEnabled should be false with SkipPlan")
	}
	if a3.dedupEnabled() {
		t.Error("dedupEnabled should be false with SkipDedup")
	}
	if a3.summaryEnabled() {
		t.Error("summaryEnabled should be false with SkipSummary")
	}
}

func scanTaskDoneResponse() *llm.ChatResponse {
	doneContent := ""
	return &llm.ChatResponse{
		Choices: []llm.Choice{{
			Message: llm.ResponseMessage{
				Content: &doneContent,
				ToolCalls: []llm.ToolCall{{
					ID: "done", Type: "function",
					Function: llm.FunctionCall{Name: "task_done", Arguments: "{}"},
				}},
			},
		}},
		Usage: &llm.UsageInfo{PromptTokens: 10, CompletionTokens: 5},
	}
}

func scanCodeCommentResponse(contents ...string) *llm.ChatResponse {
	comments := make([]string, 0, len(contents))
	for _, content := range contents {
		comments = append(comments, fmt.Sprintf(`{"content":%q}`, content))
	}
	arguments := `{"comments":[` + strings.Join(comments, ",") + `]}`
	return &llm.ChatResponse{
		Choices: []llm.Choice{{
			Message: llm.ResponseMessage{
				ToolCalls: []llm.ToolCall{{
					ID:   "comment",
					Type: "function",
					Function: llm.FunctionCall{
						Name:      "code_comment",
						Arguments: arguments,
					},
				}},
			},
		}},
		Usage: &llm.UsageInfo{PromptTokens: 10, CompletionTokens: 5},
	}
}

func TestDispatchSubtasks_PersistsDedupedCommentsForResume(t *testing.T) {
	testHome := t.TempDir()
	t.Setenv("HOME", testHome)
	t.Setenv("USERPROFILE", testHome)
	repoDir := t.TempDir()
	items := []model.ScanItem{{Path: "a.go", Content: "package a\nfunc f() {}\n", LineCount: 2}}

	tpl := makeTemplateWithFullScan()
	tpl.DedupTask = &template.LlmConversation{
		Messages: []template.ChatMessage{{Role: "user", Content: "dedup {{batch_comments}}"}},
	}
	tpl.BatchStrategy = string(BatchByLanguage)
	tpl.BatchSize = 1
	tpl.DedupMinComments = 2

	collector := tool.NewCommentCollector()
	registry := tool.NewRegistry()
	registry.Register(&tool.CodeCommentProvider{Collector: collector})
	registry.Freeze()
	dedupContent := `{"groups":[{"members":["c-0","c-1"],"merged_content":"combined finding"}]}`
	client := &fakeScanClient{responses: []*llm.ChatResponse{
		scanCodeCommentResponse("duplicate finding 1", "duplicate finding 2"),
		scanTaskDoneResponse(),
		{
			Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &dedupContent}}},
			Usage:   &llm.UsageInfo{PromptTokens: 10, CompletionTokens: 5},
		},
	}}
	first := NewAgent(Args{
		Template:  tpl,
		LLMClient: client,
		Model:     "test-model",
		Tools:     registry,
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "code_comment"}},
			{Type: "function", Function: llm.FunctionDef{Name: "task_done"}},
		},
		CommentCollector: collector,
		MaxConcurrency:   1,
		SkipPlan:         true,
		SkipSummary:      true,
		RepoDir:          repoDir,
		Session: session.New(repoDir, "main", "test-model", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
	first.items = items
	first.currentDate = "2026-08-21"

	comments, err := first.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("first dispatchSubtasks: %v", err)
	}
	if len(comments) != 1 || comments[0].Content != "combined finding" {
		t.Fatalf("first comments = %+v, want one deduped comment", comments)
	}
	if err := first.Session().Finalize(); err != nil {
		t.Fatalf("finalize first session: %v", err)
	}

	state, err := session.LoadResumeState(repoDir, first.SessionID())
	if err != nil {
		t.Fatalf("LoadResumeState: %v", err)
	}
	firstItem, ok := state.Item(scanItemFingerprint(items[0]))
	if !ok || len(firstItem.Comments) != 1 || firstItem.Comments[0].Content != "combined finding" {
		t.Fatalf("checkpoint for a.go = %+v, want deduped comment", firstItem)
	}
	resumedCollector := tool.NewCommentCollector()
	resumedRegistry := tool.NewRegistry()
	resumedRegistry.Register(&tool.CodeCommentProvider{Collector: resumedCollector})
	resumedRegistry.Freeze()
	resumedClient := &fakeScanClient{}
	resumed := NewAgent(Args{
		Template:  tpl,
		LLMClient: resumedClient,
		Model:     "test-model",
		Tools:     resumedRegistry,
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "code_comment"}},
			{Type: "function", Function: llm.FunctionDef{Name: "task_done"}},
		},
		CommentCollector: resumedCollector,
		MaxConcurrency:   1,
		SkipPlan:         true,
		SkipSummary:      true,
		RepoDir:          repoDir,
		Resume:           state,
		Session: session.New(repoDir, "main", "test-model", session.SessionOptions{
			ReviewMode:  session.ReviewModeFullScan,
			ResumedFrom: first.SessionID(),
		}),
	})
	resumed.items = items
	resumed.currentDate = "2026-08-21"

	comments, err = resumed.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("resumed dispatchSubtasks: %v", err)
	}
	if len(comments) != 1 || comments[0].Content != "combined finding" {
		t.Fatalf("resumed comments = %+v, want one deduped comment", comments)
	}
	if resumedClient.calls != 0 {
		t.Fatalf("resumed LLM calls = %d, want 0 after canonical checkpoint", resumedClient.calls)
	}
	if err := resumed.Session().Finalize(); err != nil {
		t.Fatalf("finalize resumed session: %v", err)
	}

	chainedState, err := session.LoadResumeState(repoDir, resumed.SessionID())
	if err != nil {
		t.Fatalf("LoadResumeState chained: %v", err)
	}
	chainedItem, ok := chainedState.Item(scanItemFingerprint(items[0]))
	if !ok || len(chainedItem.Comments) != 1 || chainedItem.Comments[0].Content != "combined finding" {
		t.Fatalf("chained checkpoint for a.go = %+v, want deduped comment", chainedItem)
	}
}

func TestDispatchSubtasks_PreservesReusedCheckpointAfterDedup(t *testing.T) {
	testHome := t.TempDir()
	t.Setenv("HOME", testHome)
	t.Setenv("USERPROFILE", testHome)
	repoDir := t.TempDir()
	item := model.ScanItem{Path: "a.go", Content: "package a\n", LineCount: 1}
	originalComments := []model.LlmComment{
		{Path: item.Path, Content: "original finding 1"},
		{Path: item.Path, Content: "original finding 2"},
	}
	resume := &session.ResumeState{
		SessionID:  "previous-session",
		Model:      "test-model",
		ReviewMode: session.ReviewModeFullScan,
		Items: map[string]session.ResumeItem{
			scanItemFingerprint(item): {
				FilePath:    item.Path,
				OldPath:     item.Path,
				NewPath:     item.Path,
				Fingerprint: scanItemFingerprint(item),
				Comments:    originalComments,
			},
		},
	}

	tpl := makeTemplateWithFullScan()
	tpl.DedupTask = &template.LlmConversation{
		Messages: []template.ChatMessage{{Role: "user", Content: "dedup {{batch_comments}}"}},
	}
	tpl.DedupMinComments = 2
	dedupContent := `{"groups":[{"members":["c-0","c-1"],"merged_content":"changed by repeated dedup"}]}`
	client := &fakeScanClient{responses: []*llm.ChatResponse{{
		Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &dedupContent}}},
		Usage:   &llm.UsageInfo{PromptTokens: 10, CompletionTokens: 5},
	}}}
	collector := tool.NewCommentCollector()
	a := NewAgent(Args{
		Template:         tpl,
		LLMClient:        client,
		Model:            "test-model",
		CommentCollector: collector,
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1,
		SkipPlan:         true,
		SkipSummary:      true,
		RepoDir:          repoDir,
		Resume:           resume,
		Session: session.New(repoDir, "main", "test-model", session.SessionOptions{
			ReviewMode:  session.ReviewModeFullScan,
			ResumedFrom: resume.SessionID,
		}),
	})
	a.items = []model.ScanItem{item}
	a.currentDate = "2026-08-21"

	comments, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}
	if len(comments) != 1 || comments[0].Content != "changed by repeated dedup" {
		t.Fatalf("comments = %+v, want current run's deduped result", comments)
	}
	if err := a.Session().Finalize(); err != nil {
		t.Fatalf("finalize session: %v", err)
	}

	state, err := session.LoadResumeState(repoDir, a.SessionID())
	if err != nil {
		t.Fatalf("LoadResumeState: %v", err)
	}
	checkpoint, ok := state.Item(scanItemFingerprint(item))
	if !ok || len(checkpoint.Comments) != 2 ||
		checkpoint.Comments[0].Content != originalComments[0].Content ||
		checkpoint.Comments[1].Content != originalComments[1].Content {
		t.Fatalf("reused checkpoint = %+v, want original comments", checkpoint)
	}
}

func TestDispatchSubtasks_PreservesMixedDedupCheckpointProvenance(t *testing.T) {
	testHome := t.TempDir()
	t.Setenv("HOME", testHome)
	t.Setenv("USERPROFILE", testHome)
	repoDir := t.TempDir()
	items := []model.ScanItem{
		{Path: "a.go", Content: "package a\n", LineCount: 1},
		{Path: "b.go", Content: "package b\n", LineCount: 1},
	}

	tpl := makeTemplateWithFullScan()
	tpl.DedupTask = &template.LlmConversation{
		Messages: []template.ChatMessage{{Role: "user", Content: "dedup {{batch_comments}}"}},
	}
	tpl.BatchStrategy = string(BatchByLanguage)
	tpl.BatchSize = 2
	tpl.DedupMinComments = 2
	dedupContent := `{"groups":[{"members":["c-0","c-1"],"merged_content":"same-file finding"},{"members":["c-2","c-3"],"merged_content":"cross-file finding"}]}`
	client := &fakeScanClient{responses: []*llm.ChatResponse{
		scanCodeCommentResponse("same-file duplicate 1", "same-file duplicate 2", "cross-file finding from a.go"),
		scanTaskDoneResponse(),
		scanCodeCommentResponse("cross-file finding from b.go"),
		scanTaskDoneResponse(),
		{
			Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &dedupContent}}},
			Usage:   &llm.UsageInfo{PromptTokens: 10, CompletionTokens: 5},
		},
	}}
	collector := tool.NewCommentCollector()
	registry := tool.NewRegistry()
	registry.Register(&tool.CodeCommentProvider{Collector: collector})
	registry.Freeze()
	a := NewAgent(Args{
		Template:  tpl,
		LLMClient: client,
		Model:     "test-model",
		Tools:     registry,
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "code_comment"}},
			{Type: "function", Function: llm.FunctionDef{Name: "task_done"}},
		},
		CommentCollector: collector,
		MaxConcurrency:   1,
		SkipPlan:         true,
		SkipSummary:      true,
		RepoDir:          repoDir,
		Session: session.New(repoDir, "main", "test-model", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
	a.items = items
	a.currentDate = "2026-08-21"

	comments, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}
	if len(comments) != 2 || comments[0].Content != "same-file finding" || comments[1].Content != "cross-file finding" {
		t.Fatalf("comments = %+v, want same-file and cross-file canonical results", comments)
	}
	if err := a.Session().Finalize(); err != nil {
		t.Fatalf("finalize session: %v", err)
	}

	state, err := session.LoadResumeState(repoDir, a.SessionID())
	if err != nil {
		t.Fatalf("LoadResumeState: %v", err)
	}
	aCheckpoint, ok := state.Item(scanItemFingerprint(items[0]))
	if !ok || len(aCheckpoint.Comments) != 2 ||
		aCheckpoint.Comments[0].Content != "same-file finding" ||
		aCheckpoint.Comments[1].Content != "cross-file finding from a.go" {
		t.Fatalf("checkpoint for a.go = %+v, want canonical same-file and raw cross-file comments", aCheckpoint)
	}
	bCheckpoint, ok := state.Item(scanItemFingerprint(items[1]))
	if !ok || len(bCheckpoint.Comments) != 1 || bCheckpoint.Comments[0].Content != "cross-file finding from b.go" {
		t.Fatalf("checkpoint for b.go = %+v, want raw cross-file comment", bCheckpoint)
	}
}

func TestDispatchSubtasks_ResumeRerunsChangedContent(t *testing.T) {
	oldItem := model.ScanItem{Path: "changed.go", Content: "package changed\nconst v = 1\n", LineCount: 2}
	newItem := model.ScanItem{Path: "changed.go", Content: "package changed\nconst v = 2\n", LineCount: 2}
	resume := &session.ResumeState{
		SessionID:  "prior-session",
		Model:      "old-model",
		ReviewMode: session.ReviewModeFullScan,
		Items: map[string]session.ResumeItem{
			scanItemFingerprint(oldItem): {
				FilePath:    oldItem.Path,
				OldPath:     oldItem.Path,
				NewPath:     oldItem.Path,
				Fingerprint: scanItemFingerprint(oldItem),
				Comments:    []model.LlmComment{{Path: oldItem.Path, Content: "old finding"}},
			},
		},
	}
	client := &fakeScanClient{responses: []*llm.ChatResponse{scanTaskDoneResponse()}}
	a := NewAgent(Args{
		MainToolDefs:     []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
		Template:         makeTemplateWithFullScan(),
		LLMClient:        client,
		Model:            "new-model",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1,
		SkipPlan:         true,
		SkipDedup:        true,
		SkipSummary:      true,
		Resume:           resume,
		Session: session.New(t.TempDir(), "main", "new-model", session.SessionOptions{
			ReviewMode:  session.ReviewModeFullScan,
			ResumedFrom: resume.SessionID,
		}),
	})
	a.items = []model.ScanItem{newItem}
	a.currentDate = "2026-06-26"

	_, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}
	if client.idx != 1 {
		t.Fatalf("LLM calls = %d, want 1 because content changed", client.idx)
	}
	info := a.ResumeInfo()
	if info == nil || info.ReusedFiles != 0 || info.RerunFiles != 1 {
		t.Fatalf("ResumeInfo = %+v, want 0 reused / 1 rerun", info)
	}
}

func TestDispatchSubtasks_ResumeMultiBatchAndChained(t *testing.T) {
	items := []model.ScanItem{
		{Path: "a.go", Content: "package p\nconst A = 1\n", LineCount: 2},
		{Path: "b.go", Content: "package p\nconst B = 1\n", LineCount: 2},
		{Path: "c.go", Content: "package p\nconst C = 1\n", LineCount: 2},
		{Path: "d.go", Content: "package p\nconst D = 1\n", LineCount: 2},
		{Path: "e.go", Content: "package p\nconst E = 1\n", LineCount: 2},
	}
	resumeItems := make(map[string]session.ResumeItem)
	for _, idx := range []int{0, 1, 3} {
		it := items[idx]
		fingerprint := scanItemFingerprint(it)
		resumeItems[fingerprint] = session.ResumeItem{
			FilePath:    it.Path,
			OldPath:     it.Path,
			NewPath:     it.Path,
			Fingerprint: fingerprint,
			Comments:    []model.LlmComment{{Path: it.Path, Content: "cached " + it.Path}},
		}
	}
	resume := &session.ResumeState{
		SessionID:  "resume-of-resume",
		Model:      "old-model",
		ReviewMode: session.ReviewModeFullScan,
		Items:      resumeItems,
	}
	tpl := makeTemplateWithFullScan()
	tpl.BatchStrategy = string(BatchByLanguage)
	tpl.BatchSize = 2
	client := &fakeScanClient{responses: []*llm.ChatResponse{scanTaskDoneResponse(), scanTaskDoneResponse()}}
	a := NewAgent(Args{
		MainToolDefs:     []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}},
		Template:         tpl,
		LLMClient:        client,
		Model:            "new-model",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MaxConcurrency:   1,
		SkipPlan:         true,
		SkipDedup:        true,
		SkipSummary:      true,
		Resume:           resume,
		Session: session.New(t.TempDir(), "main", "new-model", session.SessionOptions{
			ReviewMode:  session.ReviewModeFullScan,
			ResumedFrom: resume.SessionID,
		}),
	})
	a.items = items
	a.currentDate = "2026-06-26"

	comments, err := a.dispatchSubtasks(context.Background())
	if err != nil {
		t.Fatalf("dispatchSubtasks: %v", err)
	}
	if client.idx != 2 {
		t.Fatalf("LLM calls = %d, want 2 fresh files across multiple batches", client.idx)
	}
	if len(comments) != 3 {
		t.Fatalf("comments = %+v, want 3 cached comments", comments)
	}
	info := a.ResumeInfo()
	if info == nil || info.ReusedFiles != 3 || info.RerunFiles != 2 {
		t.Fatalf("ResumeInfo = %+v, want 3 reused / 2 rerun", info)
	}
}
