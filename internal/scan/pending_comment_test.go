// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewtask"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

type pendingCommentClient struct {
	submitted bool
	release   chan struct{}
}

func (c *pendingCommentClient) CompletionsWithCtx(ctx context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
	if strings.Contains(llm.SessionKeyFromContext(ctx), string(session.ReLocationTask)) {
		<-c.release
		content := "Cannot locate this code."
		return &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &content}}}}, nil
	}
	if !c.submitted {
		c.submitted = true
		return scanCodeCommentResponse("finding"), nil
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRun_CancelWithPendingCommentAndNoCheckpoints(t *testing.T) {
	repo := initTestRepo(t)
	for _, name := range []string{"a.go", "b.go"} {
		writeFile(t, repo, name, []byte("package main\n"))
	}
	tpl := makeTemplateWithFullScan()
	tpl.BatchStrategy = string(BatchByLanguage)
	tpl.ReLocationTask = &template.LlmConversation{
		Messages: []template.ChatMessage{{Role: "user", Content: "Locate {existing_code} in {diff}."}},
	}
	collector := tool.NewCommentCollector()
	registry := tool.NewRegistry()
	registry.Register(&tool.CodeCommentProvider{Collector: collector})
	synctest.Test(t, func(t *testing.T) {
		client := &pendingCommentClient{release: make(chan struct{})}
		a := NewAgent(Args{
			RepoDir:           repo,
			Template:          tpl,
			LLMClient:         client,
			Model:             "test-model",
			CommentCollector:  collector,
			Tools:             registry,
			MaxConcurrency:    1,
			CommentWorkerPool: reviewtask.NewCommentWorkerPool(1),
			MainToolDefs:      []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "code_comment"}}},
		})
		ctx, cancel := context.WithCancel(t.Context())
		var comments []model.LlmComment
		var err error
		done := make(chan struct{})
		go func() {
			defer close(done)
			comments, err = a.Run(ctx)
		}()

		// The first file is waiting for its next turn and the second for a worker slot.
		synctest.Wait()
		cancel()
		synctest.Wait()
		select {
		case <-done:
			t.Error("Run returned before the pending comment was resolved")
		default:
		}
		close(client.release)
		<-done
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Run error = %v, want context.Canceled", err)
		}
		if len(comments) != 1 || comments[0].Path != "a.go" || comments[0].Content != "finding" {
			t.Errorf("Run comments = %+v, want the pending finding on a.go", comments)
		}
		state, err := session.LoadResumeState(repo, a.SessionID())
		if err != nil {
			t.Fatal(err)
		}
		if len(state.Items) != 0 {
			t.Errorf("unexpected checkpoints for incomplete batch: %+v", state.Items)
		}
	})
}
