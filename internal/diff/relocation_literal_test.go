// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/model"
)

// TestBuildReLocationMessages_LiteralPlaceholdersSurvive pins the one-pass
// expansion: a literal placeholder inside the diff, the code snippet, or the
// suggestion must render byte-for-byte instead of being expanded as a
// template variable.
func TestBuildReLocationMessages_LiteralPlaceholdersSurvive(t *testing.T) {
	task := &template.LlmConversation{
		Messages: []template.ChatMessage{
			{Role: "system", Content: "you relocate {existing_code}"},
			{Role: "user", Content: "<diff>\n{diff}\n</diff>\ncode:\n{existing_code}\nsuggestion:\n{suggestion_content}"},
		},
	}
	const diffBody = "@@ -1 +1,2 @@\n+q := \"{existing_code}\" // {suggestion_content}\n"
	cm := model.LlmComment{
		Path:         "a.go",
		Content:      "suggestion referencing {diff}",
		ExistingCode: "p := \"{suggestion_content}\"",
	}
	d := &model.Diff{NewPath: "a.go", Diff: diffBody}

	msgs := BuildReLocationMessages(&cm, d, task)
	if len(msgs) != 2 {
		t.Fatalf("got %d messages, want 2", len(msgs))
	}
	// The template's own placeholders expand in every message, including
	// the system one.
	if got, want := msgs[0].ExtractText(), "you relocate "+cm.ExistingCode; got != want {
		t.Errorf("system = %q, want %q", got, want)
	}
	want := "<diff>\n" + diffBody + "\n</diff>\ncode:\n" + cm.ExistingCode + "\nsuggestion:\n" + cm.Content
	if got := msgs[1].ExtractText(); got != want {
		t.Errorf("user = %q, want %q", got, want)
	}
}
