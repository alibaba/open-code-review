// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"errors"
	"testing"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
)

func TestCancellationBetweenDispatchAndVerification(test *testing.T) {
	reviewer := newManifestFlowAgent(test, makeBudgetDiffs(1), nil)
	ctx, cancel := context.WithCancel(test.Context())
	comments, err := reviewer.dispatchSubtasks(ctx)
	cancel()
	if err != nil {
		test.Fatal(err)
	}
	_, err = reviewer.finishVerification(ctx, comments, diff.DiffSet{}, nil)
	manifest := finishManifestFlow(test, reviewer)
	if !errors.Is(err, context.Canceled) || reviewer.Verification().Reason != "review_incomplete" {
		test.Fatalf("err=%v verification=%+v", err, reviewer.Verification())
	}
	if manifest.RunFailure == nil || manifest.RunFailure.Classification != session.RunFailureCancelled || len(manifest.Coverage.Completed) != 1 {
		test.Fatalf("expected cancellation with completed coverage: %+v", manifest)
	}
}

func TestShouldSkipSparseVerification(test *testing.T) {
	for _, scenario := range []struct {
		name       string
		insertions int64
		paths      []string
		wantSkip   bool
	}{
		{"single candidate below threshold", 1, []string{"a.go"}, true},
		{"single unknown candidate below threshold", 1, []string{"unknown.go"}, true},
		{"99 lines despite deleted and excluded files", 49, []string{"a.go", "b.go"}, false},
		{"two candidates at 100 lines", 50, []string{"a.go", "b.go"}, true},
		{"five candidates in one group", 50, []string{"a.go", "b.go", "a.go", "a.go", "b.go"}, true},
		{"six candidates in one file", 51, []string{"a.go", "a.go", "a.go", "a.go", "a.go", "a.go"}, false},
		{"one group and unknown", 50, []string{"a.go", "unknown.go", "b.go"}, true},
		{"only unknown paths", 50, []string{"unknown.go", "other.go"}, true},
		{"two groups with the same label", 50, []string{"a.go", "c.go"}, false},
		{"two groups and unknown", 50, []string{"unknown.go", "b.go", "c.go"}, false},
		{"renamed file uses new path", 50, []string{"old.go", "c.go"}, true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			reviewer := &Agent{}
			files := []model.Diff{
				{NewPath: "a.go", Insertions: scenario.insertions},
				{NewPath: "b.go", Deletions: 49},
				{OldPath: "old.go", NewPath: "c.go", IsRenamed: true, Insertions: 1},
				{OldPath: "deleted.go", IsDeleted: true, Deletions: 500},
				{NewPath: ".env", Insertions: 500},
			}
			reviewer.diffs, _ = summarizeSelection(reviewer.selectFiles(files))
			reviewer.fileGroups = []FileGroup{
				{Label: "shared", Diffs: files[:2]},
				{Label: "shared", Diffs: files[2:3]},
			}
			var candidates []model.LlmComment
			for _, path := range scenario.paths {
				candidates = append(candidates, model.LlmComment{Path: path})
			}
			if got := reviewer.shouldSkipSparseVerification(candidates); got != scenario.wantSkip {
				test.Fatalf("skip = %v, want %v", got, scenario.wantSkip)
			}
		})
	}
}
