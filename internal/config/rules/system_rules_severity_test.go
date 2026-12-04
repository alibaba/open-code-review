// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package rules

import (
	"encoding/json"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

// unconfigured must be completely inert: no rule_severity_map in the config
// means every severity stays "" and the feature has zero effect.
const unconfigured = `{
  "default_rule": "default.md",
  "path_rule_map": {
    "**/*.go": "go.md",
    "**/*.php": "php.md"
  }
}`

func TestSystemRuleNoSeverityMapIsInert(t *testing.T) {
	var rule SystemRule
	if err := json.Unmarshal([]byte(unconfigured), &rule); err != nil {
		t.Fatal(err)
	}
	if rule.RuleSeverityConfigured() {
		t.Error("no rule_severity_map: RuleSeverityConfigured() = true, want false")
	}
	for _, pr := range rule.PathRules {
		if pr.Severity != "" {
			t.Errorf("pattern %q severity = %q, want \"\" without rule_severity_map", pr.Pattern, pr.Severity)
		}
	}
	if got := rule.defaultSeverity; got != "" {
		t.Errorf("defaultSeverity = %q, want \"\"", got)
	}
	if got := rule.ResolveSeverity("cmd/main.go"); got != "" {
		t.Errorf("ResolveSeverity(go) = %q, want \"\"", got)
	}
	if got := rule.resolveDetail("cmd/main.go").RuleSeverity; got != "" {
		t.Errorf("ResolveDetail.RuleSeverity = %q, want \"\"", got)
	}
}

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
	if !rule.RuleSeverityConfigured() {
		t.Error("explicit rule_severity_map: RuleSeverityConfigured() = false, want true")
	}
	if got := rule.PathRules[0].Severity; got != "high" {
		t.Errorf("go rule severity = %q, want high", got)
	}
	// Invalid values carry no severity rather than faking a default level.
	if got := rule.PathRules[1].Severity; got != "" {
		t.Errorf("php rule severity = %q, want \"\"", got)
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
	// No "default" key: the fallback rule carries no severity.
	if got := rule.ResolveSeverity("docs/readme.md"); got != "" {
		t.Errorf("ResolveSeverity(fallback) = %q, want \"\"", got)
	}
	// ResolveDetail and ResolveSeverity agree for the same input.
	if got, want := rule.resolveDetail("cmd/main.go").RuleSeverity, rule.ResolveSeverity("cmd/main.go"); got != want {
		t.Errorf("ResolveDetail.RuleSeverity = %q, ResolveSeverity = %q", got, want)
	}
}

func TestStampFindingsOnlyWhenConfigured(t *testing.T) {
	var unconfiguredRule SystemRule
	if err := json.Unmarshal([]byte(unconfigured), &unconfiguredRule); err != nil {
		t.Fatal(err)
	}
	comments := []model.LlmComment{
		{Path: "a/b.go", Severity: "critical"},
		{Path: "a/b.go", RuleSeverity: "low"}, // pre-stamped: untouched
	}
	// Without an explicit rule_severity_map, stamping must be a no-op so
	// behavior is byte-for-byte identical to main.
	stamped := StampFindings(comments, &unconfiguredRule)
	if stamped[0].RuleSeverity != "" || stamped[1].RuleSeverity != "low" {
		t.Errorf("unconfigured stamping changed findings: %+v", stamped)
	}

	const config = `{
  "default_rule": "default.md",
  "rule_severity_map": {"**/*.go": "high"},
  "path_rule_map": {"**/*.go": "go.md"}
}`
	var rule SystemRule
	if err := json.Unmarshal([]byte(config), &rule); err != nil {
		t.Fatal(err)
	}
	stamped = StampFindings(comments, &rule)
	if stamped[0].RuleSeverity != "high" {
		t.Errorf("go finding rule severity = %q, want high", stamped[0].RuleSeverity)
	}
	if stamped[1].RuleSeverity != "low" {
		t.Errorf("pre-stamped finding changed: %q", stamped[1].RuleSeverity)
	}
	// Nil resolver is a no-op (on a fresh copy: stamping mutates in place).
	fresh := []model.LlmComment{{Path: "a/b.go", Severity: "critical"}}
	if got := StampFindings(fresh, nil); got[0].RuleSeverity != "" {
		t.Error("nil resolver must not stamp findings")
	}
}

// TestResolveDetailResolveSeverityConsistency pins the OCR bot's second
// finding: for the same path, ResolveDetail().RuleSeverity and
// ResolveSeverity() must agree — for user-layer rules too, where the detail
// used to come back "" while ResolveSeverity reported "medium".
func TestResolveDetailResolveSeverityConsistency(t *testing.T) {
	project := &ProjectRule{Rules: []ProjectRuleEntry{
		{Path: "user/*.go", Rule: "user.md"},
	}}
	for _, tc := range []struct {
		name   string
		config string
	}{
		{"unconfigured", unconfigured},
		{"configured", `{"default_rule":"default.md","rule_severity_map":{"**/*.go":"high","user/*.go":"low"},"path_rule_map":{"**/*.go":"go.md"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var system SystemRule
			if err := json.Unmarshal([]byte(tc.config), &system); err != nil {
				t.Fatal(err)
			}
			cr := &composedResolver{project: project, system: &system}
			for _, path := range []string{"user/a.go", "cmd/main.go", "docs/readme.md"} {
				detail := cr.ResolveDetail(path)
				if detail.RuleSeverity != cr.ResolveSeverity(path) {
					t.Errorf("path %s: ResolveDetail.RuleSeverity = %q but ResolveSeverity = %q",
						path, detail.RuleSeverity, cr.ResolveSeverity(path))
				}
			}
		})
	}
}
