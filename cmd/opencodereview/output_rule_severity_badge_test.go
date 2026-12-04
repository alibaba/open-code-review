// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"os"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

// These tests pin the rule-vs-LLM severity source used for badges and coloring
// to the same source as inCommentSeverityOrder: effectiveSeverity.

func TestEffectiveSeverity(t *testing.T) {
	tests := []struct {
		name    string
		comment model.LlmComment
		want    string
	}{
		{"rule severity wins", model.LlmComment{Severity: "critical", RuleSeverity: "low"}, "low"},
		{"falls back to LLM severity", model.LlmComment{Severity: "high"}, "high"},
		{"both empty", model.LlmComment{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := effectiveSeverity(tt.comment); got != tt.want {
				t.Errorf("effectiveSeverity(%+v) = %q, want %q", tt.comment, got, tt.want)
			}
		})
	}
}

// TestBadgeMatchesOrderSeverity is the red→green regression test for the OCR
// bot finding: when the rule severity (low) disagrees with the LLM severity
// (critical), the badge must show the rule severity — the same source the
// ordering uses — so sorted-low output is not badged critical.
func TestBadgeMatchesOrderSeverity(t *testing.T) {
	comment := model.LlmComment{
		Category:     "security",
		Severity:     "critical",
		RuleSeverity: "low",
	}
	wantBadge := "[security · low]"
	if got := buildBadge(comment); got != wantBadge {
		t.Errorf("buildBadge() = %q, want %q", got, wantBadge)
	}
	// Ordering must rank the same comment as low.
	ordered := inCommentSeverityOrder([]model.LlmComment{comment, {Severity: "critical"}}, []model.LlmComment{comment, {Severity: "critical"}})
	if ordered[0] != comment {
		t.Errorf("expected rule-low comment ordered before LLM-critical comment")
	}
}

func TestRenderCommentBadgeUsesRuleSeverity(t *testing.T) {
	setColor(t, true)
	out := captureStdout(t, func() {
		renderComment(model.LlmComment{
			Path:         "internal/mcp/client.go",
			StartLine:    1,
			EndLine:      1,
			Content:      "Potential environment variable leak.",
			Category:     "security",
			Severity:     "critical",
			RuleSeverity: "low",
		}, os.Stdout)
	})
	if !strings.Contains(out, "[security · low]") {
		t.Errorf("expected rule-severity badge in output, got:\n%s", out)
	}
	// The badge must be colored as low (bright blue), not critical (bold bright red).
	if !strings.Contains(out, "\033[94m[security · low]\033[0m") {
		t.Errorf("expected low-severity colorized badge, got:\n%q", out)
	}
	if strings.Contains(out, "\033[1;91m") {
		t.Errorf("badge must not use critical color when rule severity is low, got:\n%q", out)
	}
}
