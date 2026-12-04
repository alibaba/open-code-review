// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package rules

import (
	"strings"

	"github.com/alibaba/open-code-review/internal/model"
)

// RuleSeverityDefault is the sane severity applied to any rule that does not
// declare one, or declares an unrecognized value. Rule-level severity is one
// of high, medium, low.
const RuleSeverityDefault = "medium"

// SeverityResolver resolves the rule-level severity that applies to a file
// path. It is an optional capability: resolvers that do not implement it have
// no rule-level severity concept (e.g. plain custom rule files), and callers
// must treat findings from them as carrying the default severity.
type SeverityResolver interface {
	ResolveSeverity(path string) string
}

// NormalizeRuleSeverity maps a configured severity to high/medium/low,
// falling back to RuleSeverityDefault for empty or unrecognized values.
func NormalizeRuleSeverity(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "high":
		return "high"
	case "low":
		return "low"
	default:
		return RuleSeverityDefault
	}
}

// StampFindings attaches each finding's rule-level severity, resolved from
// the finding's file path. Pre-stamped findings (e.g. replayed sessions) are
// left untouched. Resolvers without the SeverityResolver capability (mocks,
// plain custom rule resolvers) and a nil resolver are no-ops.
func StampFindings(comments []model.LlmComment, r any) []model.LlmComment {
	sr, ok := r.(SeverityResolver)
	if !ok || len(comments) == 0 {
		return comments
	}
	for i := range comments {
		if comments[i].RuleSeverity == "" {
			comments[i].RuleSeverity = sr.ResolveSeverity(comments[i].Path)
		}
	}
	return comments
}
