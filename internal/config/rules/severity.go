// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package rules

import (
	"strings"

	"github.com/alibaba/open-code-review/internal/model"
)

// SeverityResolver is the optional capability for resolvers that can attribute
// findings to a rule-level severity. Resolvers that do not implement it (mocks,
// plain custom rule resolvers) and unconfigured resolvers carry no rule-level
// severity, and StampFindings must treat them as no-ops.
type SeverityResolver interface {
	ResolveSeverity(path string) string
	// RuleSeverityConfigured reports whether any rule-level severity was
	// explicitly configured. When false, ResolveSeverity returns "" for every
	// path and findings must not be stamped.
	RuleSeverityConfigured() bool
}

// NormalizeRuleSeverity maps a configured severity to high/medium/low.
// Empty or unrecognized values yield "" (no rule-level severity): an
// unconfigured or invalid severity must never masquerade as a real level.
func NormalizeRuleSeverity(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "high":
		return "high"
	case "medium":
		return "medium"
	case "low":
		return "low"
	default:
		return ""
	}
}

// StampFindings attaches each finding's rule-level severity, resolved from the
// finding's file path. It only fires when the resolver both implements the
// SeverityResolver capability and has an explicitly configured
// rule_severity_map; otherwise findings keep the LLM-reported severity alone,
// so behavior without explicit configuration is byte-for-byte unchanged.
// Pre-stamped findings (e.g. replayed sessions) are left untouched.
func StampFindings(comments []model.LlmComment, r any) []model.LlmComment {
	sr, ok := r.(SeverityResolver)
	if !ok || !sr.RuleSeverityConfigured() || len(comments) == 0 {
		return comments
	}
	for i := range comments {
		if comments[i].RuleSeverity == "" {
			comments[i].RuleSeverity = sr.ResolveSeverity(comments[i].Path)
		}
	}
	return comments
}
