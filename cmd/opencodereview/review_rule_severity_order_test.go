// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

// The LLM-reported severity remains the primary ordering key, exactly as on
// main. Rule-level severity is only a tie-break inside one LLM severity
// class, and equal ranks keep the original order.
func TestInCommentRuleSeverityTieBreak(t *testing.T) {
	comments := []model.LlmComment{
		// Same LLM class (critical): unstamped keeps the front position, then
		// rule severity orders low before high.
		{Path: "a-low-rule", Severity: "critical", RuleSeverity: "low"},
		{Path: "b-high-rule", Severity: "critical", RuleSeverity: "high"},
		{Path: "c-unstamped", Severity: "critical"},
		// Other LLM classes are untouched regardless of rule severity: the
		// low-LLM finding still stays in its own class even though its
		// rule severity is high.
		{Path: "d-low-llm", Severity: "low", RuleSeverity: "high"},
	}
	ordered := inCommentSeverityOrder(comments, comments)
	want := []string{"d-low-llm", "c-unstamped", "a-low-rule", "b-high-rule"}
	for i, w := range want {
		if ordered[i].Path != w {
			t.Fatalf("ordered[%d].Path = %q, want %q (full order: %v)",
				i, ordered[i].Path, w, pathsOf(ordered))
		}
	}
}

// Equal rule severities inside one LLM class keep the original order (stable).
func TestInCommentTieBreakStable(t *testing.T) {
	comments := []model.LlmComment{
		{Path: "first", Severity: "high", RuleSeverity: "medium"},
		{Path: "second", Severity: "high", RuleSeverity: "medium"},
	}
	ordered := inCommentSeverityOrder(comments, comments)
	if ordered[0].Path != "first" || ordered[1].Path != "second" {
		t.Errorf("equal ranks must keep original order, got %v", pathsOf(ordered))
	}
}

// TestInCommentSeverityOrderIdenticalToMain is the byte-level regression
// guard: with no rule severities anywhere, the ordering output is exactly
// what main produced — pure LLM-severity buckets in stable original order.
func TestInCommentSeverityOrderIdenticalToMain(t *testing.T) {
	comments := []model.LlmComment{
		{Path: "a", Severity: "low"},
		{Path: "b", Severity: "high"},
		{Path: "c"},
		{Path: "d", Severity: "critical"},
		{Path: "e", Severity: "medium"},
		{Path: "f", Severity: "high"},
		{Path: "g", Severity: "critical"},
	}
	ordered := inCommentSeverityOrder(comments, comments)
	want := []string{"c", "a", "e", "b", "f", "d", "g"}
	for i, w := range want {
		if ordered[i].Path != w {
			t.Fatalf("ordered[%d].Path = %q, want %q", i, ordered[i].Path, w)
		}
	}
}

// TestBadgeAndOrderUnchangedWithoutRuleSeverity pins the "no explicit config
// = zero effect" contract end to end: badges and ordering match main.
func TestBadgeAndOrderUnchangedWithoutRuleSeverity(t *testing.T) {
	comments := []model.LlmComment{
		{Path: "a", Category: "security", Severity: "critical"},
		{Path: "b", Category: "style", Severity: "low"},
	}
	if got, want := buildBadge(comments[0]), "[security · critical]"; got != want {
		t.Errorf("badge = %q, want main-identical %q", got, want)
	}
	ordered := inCommentSeverityOrder(comments, comments)
	if ordered[0].Path != "b" || ordered[1].Path != "a" {
		t.Errorf("ordering without rule severities differs from main: %v", pathsOf(ordered))
	}
}

func pathsOf(comments []model.LlmComment) []string {
	out := make([]string, len(comments))
	for i, c := range comments {
		out[i] = c.Path
	}
	return out
}
