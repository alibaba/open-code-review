// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
)

// failingRetryClient fails every request after recording one attempt with the
// given status, the way the HTTP observer does for a real provider.
type failingRetryClient struct {
	collector *llm.RetryCollector
	class     llm.ErrorClass
	status    int
}

func (c failingRetryClient) CompletionsWithCtx(ctx context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
	err := errors.New("provider request failed")
	if meta, ok := llm.RequestMetaFromContext(ctx); ok {
		now := time.Now()
		c.collector.RecordAttempt(meta, llm.AttemptRecord{
			ErrorClass:   c.class,
			FailurePhase: llm.FailurePhaseHTTP,
			StatusCode:   c.status,
		}, now, now)
		c.collector.Finalize(meta, err, false)
	}
	return nil, err
}

// recordRecovered adds a request that hit 429 once and then succeeded.
func recordRecovered(collector *llm.RetryCollector, filePath string) {
	meta := llm.RequestMeta{Model: "fake", FilePath: filePath, TaskType: string(session.MainTask), RequestNo: 1}
	now := time.Now()
	collector.RecordAttempt(meta, llm.AttemptRecord{ErrorClass: llm.ErrorClassRateLimited, FailurePhase: llm.FailurePhaseHTTP, StatusCode: 429}, now, now)
	collector.RecordAttempt(meta, llm.AttemptRecord{StatusCode: 200}, now, now)
	collector.Finalize(meta, nil, false)
}

func allFailedError(t *testing.T, class llm.ErrorClass, status int) error {
	t.Helper()
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	sess := session.New(repoDir, "feature", "fake", session.SessionOptions{
		ReviewMode: session.ReviewModeRange,
		DiffFrom:   "main",
		DiffTo:     "feature",
	})
	t.Cleanup(func() { _ = sess.Finalize() })
	collector := llm.NewRetryCollector()
	// Like a real throttled run: other requests hit 429 and recovered before
	// the one that failed.
	recordRecovered(collector, "other.go")
	a := New(Args{
		From:           "main",
		To:             "feature",
		LLMClient:      failingRetryClient{collector: collector, class: class, status: status},
		RetryCollector: collector,
		Model:          "fake",
		Session:        sess,
		Template: template.Template{
			MaxTokens:           100000,
			MaxToolRequestTimes: 1,
			MainTask: template.LlmConversation{
				Messages: []template.ChatMessage{{Role: "user", Content: "Review {{diffs}}"}},
			},
		},
	})
	a.diffs = []model.Diff{{NewPath: "main.go", OldPath: "main.go", Diff: "+x", Insertions: 1}}
	a.currentDate = "2026-12-15 10:00"

	_, err := a.dispatchSubtasks(context.Background())
	if err == nil || !strings.Contains(err.Error(), "all 1 file review(s) failed") {
		t.Fatalf("expected all-failed error, got %v", err)
	}
	return err
}

func TestDispatchSubtasks_AllFailedRateLimitedNamesTheCause(t *testing.T) {
	err := allFailedError(t, llm.ErrorClassRateLimited, 429)
	if !strings.Contains(err.Error(), "rate-limited") || !strings.Contains(err.Error(), "HTTP 429") {
		t.Fatalf("error = %q, want it to say the provider rate-limited the requests", err)
	}
	if strings.Contains(err.Error(), "API key") {
		t.Fatalf("error = %q, must not point at the API key when every request was rate-limited", err)
	}
}

func TestDispatchSubtasks_AllFailedOtherCauseKeepsConfigurationHint(t *testing.T) {
	err := allFailedError(t, llm.ErrorClassAuthentication, 401)
	if !strings.Contains(err.Error(), "check your LLM configuration and API key") {
		t.Fatalf("error = %q, want the configuration hint", err)
	}
}

func TestDispatchSubtasks_AllFailedWithOnlyRecoveredRateLimitKeepsConfigurationHint(t *testing.T) {
	setTestHome(t, t.TempDir())
	sess := session.New(t.TempDir(), "main", "test", session.SessionOptions{ReviewMode: "diff"})
	t.Cleanup(func() { _ = sess.Finalize() })
	// A request that hit 429 once and then succeeded is in the report, but no
	// request failed: the files failed for another reason.
	collector := llm.NewRetryCollector()
	recordRecovered(collector, "other.go")
	a := New(Args{
		LLMClient:      &fakeAgentClient{},
		RetryCollector: collector,
		Model:          "test",
		Session:        sess,
		Template: template.Template{
			MaxTokens:           100000,
			MaxToolRequestTimes: 5,
			MainTask:            template.LlmConversation{Messages: nil},
		},
	})
	a.diffs = []model.Diff{{NewPath: "a.go", Diff: "+x", Insertions: 1}}
	a.currentDate = "2026-12-15"

	_, err := a.dispatchSubtasks(context.Background())
	if err == nil || !strings.Contains(err.Error(), "check your LLM configuration and API key") {
		t.Fatalf("error = %v, want the configuration hint", err)
	}
}
