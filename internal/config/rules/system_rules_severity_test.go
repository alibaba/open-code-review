// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package rules

import (
	"encoding/json"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestSystemRuleRuleSeverityMap(t *testing.T) {
	const config = `{
  "default_rule": "default.md",
  "rule_severity_map": {
    "default": "low",
    "**/*.go": "high",
    "**/*.php": "bogus"
  },
  "path_rule_map": {
    "**/*.go": "go.md",
    "**/*.php": "php.md",
    "**/*.py": "python.md"
  }
}`
	var rule SystemRule
	if err := json.Unmarshal([]byte(config), &rule); err != nil {
		t.Fatal(err)
	}
	if got := rule.PathRules[0].Severity; got != "high" {
		t.Errorf("go rule severity = %q, want high", got)
	}
	// Invalid values fall back to the sane default.
	if got := rule.PathRules[1].Severity; got != RuleSeverityDefault {
		t.Errorf("php rule severity = %q, want %q", got, RuleSeverityDefault)
	}
	// Unlisted patterns inherit the default-rule severity ("default" key: low).
	if got := rule.PathRules[2].Severity; got != "low" {
		t.Errorf("python rule severity = %q, want low", got)
	}
	if got := rule.defaultSeverity; got != "low" {
		t.Errorf("defaultSeverity = %q, want low", got)
	}
}

func TestSystemRuleResolveSeverity(t *testing.T) {
	const config = `{
  "default_rule": "default.md",
  "rule_severity_map": {"**/*.go": "high"},
  "path_rule_map": {"**/*.go": "go.md"}
}`
	var rule SystemRule
	if err := json.Unmarshal([]byte(config), &rule); err != nil {
		t.Fatal(err)
	}
	if got := rule.ResolveSeverity("cmd/main.go"); got != "high" {
		t.Errorf("ResolveSeverity(go) = %q, want high", got)
	}
	// Fallback without a "default" key: sane default.
	if got := rule.ResolveSeverity("docs/readme.md"); got != RuleSeverityDefault {
		t.Errorf("ResolveSeverity(fallback) = %q, want %q", got, RuleSeverityDefault)
	}
}

func TestStampFindings(t *testing.T) {
	const config = `{
  "default_rule": "default.md",
  "rule_severity_map": {"**/*.go": "high"},
  "path_rule_map": {"**/*.go": "go.md"}
}`
	var rule SystemRule
	if err := json.Unmarshal([]byte(config), &rule); err != nil {
		t.Fatal(err)
	}
	comments := []model.LlmComment{
		{Path: "a/b.go", Content: "x"},
		{Path: "a/b.go", Content: "y", RuleSeverity: "low"}, // already stamped: untouched
		{Path: "readme.md", Content: "z"},
	}
	stamped := StampFindings(comments, &rule)
	if stamped[0].RuleSeverity != "high" {
		t.Errorf("go finding rule severity = %q, want high", stamped[0].RuleSeverity)
	}
	if stamped[1].RuleSeverity != "low" {
		t.Errorf("pre-stamped finding changed: %q", stamped[1].RuleSeverity)
	}
	if stamped[2].RuleSeverity != RuleSeverityDefault {
		t.Errorf("fallback finding rule severity = %q, want %q", stamped[2].RuleSeverity, RuleSeverityDefault)
	}
	// Nil resolver is a no-op.
	if got := StampFindings(comments, nil); got[0].RuleSeverity != "high" {
		t.Error("nil resolver must not clear severities")
	}
}
