// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestVerificationCanPublishNoCommentsWithoutErasingCheckpoints(t *testing.T) {
	setTestHome(t, t.TempDir())
	repo := t.TempDir()
	history := New(repo, "main", "model", SessionOptions{ReviewMode: ReviewModeCommit})
	history.RecordReviewItemDone("a.go", "a.go", "a.go", "candidate", []model.LlmComment{{Path: "a.go", Content: "incorrect"}})
	history.RecordVerification(&VerificationReport{Status: "complete", Input: 1, Rejected: 1}, []model.LlmComment{})
	if err := history.Finalize(); err != nil {
		t.Fatal(err)
	}
	comments, err := LoadComments(repo, history.SessionID)
	if err != nil || len(comments) != 0 {
		t.Fatalf("published comments=%v, error=%v", comments, err)
	}
	summary, items, err := LoadDetail(repo, history.SessionID)
	if err != nil || summary.TotalComments != 0 || len(items) != 1 || items[0].Comments != 0 {
		t.Fatalf("summary=%+v items=%+v error=%v", summary, items, err)
	}
	state, err := LoadReviewResumeState(repo, history.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if item, ok := state.Item("candidate"); !ok || len(item.Comments) != 1 || item.Comments[0].Content != "incorrect" {
		t.Fatalf("missing rejected candidate in checkpoint: %+v", item)
	}
}

func TestLoadComments_ReturnsCommentsInOrder(t *testing.T) {
	tmpHome := t.TempDir()
	setTestHome(t, tmpHome)
	repoDir := t.TempDir()

	sh := New(repoDir, "main", "test-model", SessionOptions{
		ReviewMode: ReviewModeCommit,
		DiffCommit: "abc123",
	})
	sh.RecordReviewItemDone("a.go", "a.go", "a.go", "fp-a", []model.LlmComment{
		{Path: "a.go", Content: "first", Severity: "high", Category: "bug"},
		{Content: "second, no path", Severity: "low"},
	})
	sh.RecordReviewItemReused("b.go", "b.go", "b.go", "fp-b", "prior-session", []model.LlmComment{
		{Path: "b.go", Content: "cached", Severity: "medium"},
	})
	sh.RecordReviewItemFailed("c.go", "c.go", "c.go", "fp-c", "boom")
	sh.Finalize()

	got, err := LoadComments(repoDir, sh.SessionID)
	if err != nil {
		t.Fatalf("LoadComments: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 comments, got %d: %+v", len(got), got)
	}
	if got[0].Content != "first" || got[1].Content != "second, no path" || got[2].Content != "cached" {
		t.Errorf("unexpected order: %+v", got)
	}
	if got[1].Path != "a.go" {
		t.Errorf("comment without path should inherit record file path, got %q", got[1].Path)
	}
}

func TestLoadComments_LaterCheckpointSupersedes(t *testing.T) {
	tmpHome := t.TempDir()
	setTestHome(t, tmpHome)
	repoDir := t.TempDir()

	sh := New(repoDir, "main", "test-model", SessionOptions{
		ReviewMode: ReviewModeCommit,
		DiffCommit: "abc123",
	})
	sh.RecordReviewItemDone("a.go", "a.go", "a.go", "fp-a", []model.LlmComment{
		{Path: "a.go", Content: "stale"},
	})
	sh.RecordReviewItemDone("a.go", "a.go", "a.go", "fp-a", []model.LlmComment{
		{Path: "a.go", Content: "fresh"},
	})
	sh.RecordReviewItemDone("b.go", "b.go", "b.go", "fp-b", []model.LlmComment{
		{Path: "b.go", Content: "kept"},
	})
	sh.RecordReviewItemFailed("b.go", "b.go", "b.go", "fp-b", "boom")
	sh.Finalize()

	got, err := LoadComments(repoDir, sh.SessionID)
	if err != nil {
		t.Fatalf("LoadComments: %v", err)
	}
	if len(got) != 1 || got[0].Content != "fresh" {
		t.Fatalf("expected only the superseding comment, got %+v", got)
	}
}

func TestLoadComments_MissingSession(t *testing.T) {
	tmpHome := t.TempDir()
	setTestHome(t, tmpHome)
	if _, err := LoadComments(t.TempDir(), "nonexistent"); err == nil {
		t.Fatal("expected error for missing session")
	}
}
