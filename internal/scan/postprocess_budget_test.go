// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

func TestRun_PostprocessingHonorsTokenBudget(t *testing.T) {
	for _, tc := range []struct {
		name          string
		budget        int64
		mainUsage     int64
		dedupUsage    int64
		wantCalls     int
		wantComments  int
		wantSummary   bool
		wantBudgetHit bool
	}{
		{"main exhausts budget", 100_000, 100_001, 10, 1, 2, false, true},
		{"dedup exhausts budget", 100_000, 10, 100_001, 2, 1, false, true},
		{"within budget", 100_000, 10, 10, 3, 1, true, false},
		{"unlimited", 0, 100_001, 100_001, 3, 1, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setTestHome(t, t.TempDir())
			repo := initTestRepo(t)
			const content = "package a\nfunc f() {}\n"
			writeFile(t, repo, "a.go", []byte(content))
			gitCommit(t, repo, "initial source")

			main := scanCodeCommentResponse("first finding", "second finding")
			main.Choices[0].Message.ToolCalls = append(main.Choices[0].Message.ToolCalls,
				scanTaskDoneResponse().Choices[0].Message.ToolCalls...)
			main.Usage = &llm.UsageInfo{PromptTokens: tc.mainUsage, TotalTokens: tc.mainUsage}
			dedup := `{"groups":[{"members":["c-0","c-1"],"merged_content":"combined finding"}]}`
			summary := "Project summary"
			client := &fakeScanClient{responses: []*llm.ChatResponse{
				main,
				{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &dedup}}},
					Usage: &llm.UsageInfo{PromptTokens: tc.dedupUsage, TotalTokens: tc.dedupUsage}},
				{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &summary}}},
					Usage: &llm.UsageInfo{PromptTokens: 10, TotalTokens: 10}},
			}}
			tpl := budgetTestTemplate()
			tpl.BatchStrategy = string(BatchByLanguage)
			tpl.BatchSize = 1
			tpl.DedupMinComments = 2
			tpl.DedupTask = &template.LlmConversation{Messages: []template.ChatMessage{
				{Role: "user", Content: "dedup {{batch_comments}}"},
			}}
			tpl.ProjectSummaryTask = &template.LlmConversation{Messages: []template.ChatMessage{
				{Role: "user", Content: "summarize {{all_comments}}"},
			}}
			collector := tool.NewCommentCollector()
			registry := tool.NewRegistry()
			registry.Register(&tool.CodeCommentProvider{Collector: collector})
			a := NewAgent(Args{
				RepoDir: repo, Template: tpl, LLMClient: client, Model: "test-model",
				Tools: registry, CommentCollector: collector, MaxConcurrency: 1,
				MaxTokensBudget: tc.budget, SkipPlan: true,
				MainToolDefs: []llm.ToolDef{
					{Type: "function", Function: llm.FunctionDef{Name: "code_comment"}},
					{Type: "function", Function: llm.FunctionDef{Name: "task_done"}},
				},
			})
			comments, err := a.Run(t.Context())
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if client.calls != tc.wantCalls {
				t.Errorf("LLM calls = %d, want %d", client.calls, tc.wantCalls)
			}
			if len(comments) != tc.wantComments {
				t.Errorf("comments = %+v, want %d preserved findings", comments, tc.wantComments)
			}
			if got := a.ProjectSummary() != ""; got != tc.wantSummary {
				t.Errorf("summary present = %v, want %v", got, tc.wantSummary)
			}
			if got := a.BudgetExceeded(); got != tc.wantBudgetHit {
				t.Errorf("BudgetExceeded = %v, want %v", got, tc.wantBudgetHit)
			}
			budgetWarnings := 0
			for _, warning := range a.Warnings() {
				if warning.Type == "token_budget_reached" {
					budgetWarnings++
				}
			}
			if tc.wantBudgetHit && budgetWarnings != 1 || !tc.wantBudgetHit && budgetWarnings != 0 {
				t.Errorf("budget warnings = %d, budget stopped post-processing = %v", budgetWarnings, tc.wantBudgetHit)
			}
			state, err := session.LoadResumeState(repo, a.SessionID())
			if err != nil {
				t.Fatalf("LoadResumeState: %v", err)
			}
			item := model.ScanItem{Path: "a.go", Content: content, LineCount: 2}
			saved, ok := state.Item(scanItemFingerprint(item))
			if !ok || len(saved.Comments) != tc.wantComments {
				t.Errorf("completed checkpoint = %+v, found = %v", saved, ok)
			}
			wantContents := []string{"combined finding"}
			if tc.wantComments == 2 {
				wantContents = []string{"first finding", "second finding"}
			}
			for i, want := range wantContents {
				if i < len(comments) && comments[i].Content != want {
					t.Errorf("comment %d = %q, want %q", i, comments[i].Content, want)
				}
				if i < len(saved.Comments) && saved.Comments[i].Content != want {
					t.Errorf("checkpoint comment %d = %q, want %q", i, saved.Comments[i].Content, want)
				}
			}
		})
	}
}
