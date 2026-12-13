// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewtask

import (
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

func TestCodeCommentReviewDecisionsDistinguishMalformedAndUnlocated(t *testing.T) {
	const file = "settings.go"
	repo := t.TempDir()
	history := session.NewAnalysisTrace("", t.TempDir(), repo, "test", session.SessionOptions{Operation: session.OperationReview})
	t.Cleanup(func() {
		if err := history.Finalize(); err != nil {
			t.Error(err)
		}
	})
	history.Manifest().SetInput(session.ManifestInput{Mode: session.InputModeWorkspace})
	collector := tool.NewCommentCollector()
	registry := tool.NewRegistry()
	registry.Register(&tool.CodeCommentProvider{Collector: collector})
	pool := NewCommentWorkerPool(1)
	r := NewRunner(Deps{Session: history, CommentCollector: collector, CommentWorkerPool: pool, Tools: registry, DiffLookup: func(path string) *model.Diff {
		if path == file {
			return &model.Diff{NewPath: file, Diff: "@@ -5 +5 @@\n-oldValue()\n+newValue()"}
		}
		return nil
	}})
	rec := history.GetOrCreateFileSession(file).AppendTaskRecord(session.MainTask, nil)
	unreadable := r.executeToolCall(t.Context(), file, llm.ToolCall{ID: "unreadable", Function: llm.FunctionCall{
		Name: "code_comment", Arguments: `{"comments":`,
	}}, rec, "")
	if !strings.Contains(unreadable.Data, "Error parsing tool arguments") {
		t.Fatalf("unreadable result = %q", unreadable.Data)
	}
	got := r.executeToolCall(t.Context(), file, llm.ToolCall{ID: "batch", Function: llm.FunctionCall{
		Name: "code_comment", Arguments: `{"comments":[false,{"path":"settings.go"},{"content":"Needs a location.","existing_code":"noMatch()"},{"content":"Located finding.","existing_code":"newValue()"}]}`,
	}}, rec, "")
	pool.AwaitKey(file)
	if got.Data != tool.CommentSucceed {
		t.Fatalf("batch result = %q", got.Data)
	}
	comments := collector.Comments()
	if len(comments) != 2 || comments[0].StartLine != 0 || comments[1].StartLine != 5 {
		t.Fatalf("published comments = %+v", comments)
	}
	manifest, err := history.Manifest().Finalize(0)
	if err != nil {
		t.Fatal(err)
	}
	history.SetFinalManifest(&manifest)
	want := []struct{ id, code, path, outcome string }{
		{"batch/comment-0", "comment_entry_not_object", "", "rejected"},
		{"batch/comment-1", "comment_body_missing", file, "rejected"},
		{"batch/comment-2", "comment_excerpt_unlocated", file, "unlocated"},
		{"unreadable", "comment_arguments_invalid", "", "rejected"},
	}
	if len(manifest.ReviewDecisions) != len(want) {
		t.Fatalf("review decisions = %+v", manifest.ReviewDecisions)
	}
	for i, expected := range want {
		d := manifest.ReviewDecisions[i]
		if d.CandidateID != expected.id || d.ReasonCode != expected.code || d.Path != expected.path ||
			d.Outcome != expected.outcome || d.Request != rec.RequestNo || d.ReasonSource != "engine" || d.Reason == "" {
			t.Fatalf("decision = %+v, want %+v", d, expected)
		}
	}
}
