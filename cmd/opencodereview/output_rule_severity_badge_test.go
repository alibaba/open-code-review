// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"os"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

// The badge shows the LLM severity — the source that also drives ordering —
// and adds the rule-level severity alongside it when one is configured.
func TestBuildBadgeDualSeverity(t *testing.T) {
	tests := []struct {
		name    string
		comment model.LlmComment
		want    string
	}{
		{
			"rule severity shown alongside, never instead of, LLM severity",
			model.LlmComment{Category: "security", Severity: "critical", RuleSeverity: "low"},
			"[security · rule:low · llm:critical]",
		},
		{
			"rule severity only when LLM severity absent",
			model.LlmComment{Severity: "", RuleSeverity: "medium"},
			"[rule:medium]",
		},
		{
			// Regression pin: without a rule severity the badge is byte-identical
			// to main's output.
			"no rule severity: same badge as main",
			model.LlmComment{Category: "security", Severity: "critical"},
			"[security · critical]",
		},
		{
			"no severities: no badge",
			model.LlmComment{Category: "security"},
			"[security]",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := buildBadge(tt.comment); got != tt.want {
				t.Errorf("buildBadge(%+v) = %q, want %q", tt.comment, got, tt.want)
			}
		})
	}
}

// TestRenderCommentBadgeKeepsLLMSeverityColor: the badge color stays keyed to
// the LLM severity (the ordering source), with the rule severity rendered as
// an inline "rule:low" segment inside the same badge.
func TestRenderCommentBadgeKeepsLLMSeverityColor(t *testing.T) {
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
	if !strings.Contains(out, "[security · rule:low · llm:critical]") {
		t.Errorf("expected dual-severity badge in output, got:\n%s", out)
	}
	// The badge must keep the critical color (bold bright red) from the LLM
	// severity, not drop to the rule severity's low color.
	if !strings.Contains(out, "\033[1;91m[security · rule:low · llm:critical]\033[0m") {
		t.Errorf("expected critical-severity colorized badge, got:\n%q", out)
	}
	if strings.Contains(out, "\033[94m[security") {
		t.Errorf("badge must not use the rule severity's low color, got:\n%q", out)
	}
}
