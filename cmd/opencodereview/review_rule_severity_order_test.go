// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

// Rule severity (high/medium/low) drives output ordering: findings from
// high-severity rules come first. A finding's rule severity wins over its
// LLM-reported severity for ordering purposes.
func TestInCommentRuleSeverityOrder(t *testing.T) {
	comments := []model.LlmComment{
		{Path: "low.go", Content: "low-rule finding", Severity: "critical", RuleSeverity: "low"},
		{Path: "mid.go", Content: "medium-rule finding", Severity: "", RuleSeverity: "medium"},
		{Path: "high.go", Content: "high-rule finding", Severity: "low", RuleSeverity: "high"},
	}
	ordered := inCommentSeverityOrder(comments, comments)
	want := []string{"low.go", "mid.go", "high.go"}
	for i, w := range want {
		if ordered[i].Path != w {
			t.Fatalf("ordered[%d].Path = %q, want %q (full order: %v)",
				i, ordered[i].Path, w, pathsOf(ordered))
		}
	}
}

// Findings without a rule severity keep the existing LLM-severity ordering.
func TestInCommentSeverityOrderUnchangedWithoutRuleSeverity(t *testing.T) {
	comments := []model.LlmComment{
		{Path: "a", Severity: "low"},
		{Path: "b", Severity: "high"},
		{Path: "c"},
	}
	ordered := inCommentSeverityOrder(comments, comments)
	want := []string{"c", "a", "b"}
	for i, w := range want {
		if ordered[i].Path != w {
			t.Fatalf("ordered[%d].Path = %q, want %q", i, ordered[i].Path, w)
		}
	}
}

func pathsOf(comments []model.LlmComment) []string {
	out := make([]string, len(comments))
	for i, c := range comments {
		out[i] = c.Path
	}
	return out
}
