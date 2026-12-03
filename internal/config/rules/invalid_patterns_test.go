// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package rules

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewResolverRejectsInvalidPatterns(t *testing.T) {
	for _, layer := range []string{"custom", "project", "global"} {
		for _, field := range []string{"include", "exclude", "rules"} {
			for i, pattern := range []string{"[", "src/{", "trailing\\"} {
				t.Run(fmt.Sprintf("%s/%s/%d", layer, field, i), func(t *testing.T) {
					config := ProjectRule{}
					wantField := field + "[1]"
					switch field {
					case "include":
						config.Include = []string{"**/*.go", pattern}
					case "exclude":
						config.Exclude = []string{"**/*.go", pattern}
					case "rules":
						config.Rules = []ProjectRuleEntry{{Path: "**/*.go", Rule: "First rule"}, {Path: pattern, Rule: "Second rule"}}
						wantField += ".path"
					}
					repo, custom, path := writePatternRuleLayer(t, layer, config)
					_, _, err := NewResolver(repo, custom, ResolverOptions{})
					if err == nil {
						t.Fatalf("invalid %s pattern %q was silently accepted", field, pattern)
					}
					for _, want := range []string{path, wantField, fmt.Sprintf("%q", pattern), "invalid glob pattern"} {
						if !strings.Contains(err.Error(), want) {
							t.Errorf("error %q does not identify %q", err, want)
						}
					}
				})
			}
		}
	}
}

func TestNewResolverPreservesValidPatterns(t *testing.T) {
	for _, layer := range []string{"custom", "project", "global"} {
		t.Run(layer, func(t *testing.T) {
			config := ProjectRule{
				Include: []string{"", "**/*.{go,py}", `literal\[name\].txt`},
				Exclude: []string{"generated/**", "**/test?.go", "src/[ab].go"},
				Rules: []ProjectRuleEntry{
					{Path: "**/*.{go,py}", Rule: "First matching rule"},
					{Path: "**", Rule: "Fallback rule"},
				},
			}
			repo, custom, _ := writePatternRuleLayer(t, layer, config)
			resolver, filter, err := NewResolver(repo, custom, ResolverOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if filter == nil || !filter.IsUserIncluded("src/app.go") || !filter.IsUserIncluded("literal[name].txt") || !filter.IsUserExcluded("generated/app.go") {
				t.Fatalf("valid include/exclude semantics changed: %+v", filter)
			}
			detail := resolver.(DetailResolver).ResolveDetail("src/app.go")
			if detail.Source != layer || detail.Rule != "First matching rule" {
				t.Fatalf("first matching rule changed: %+v", detail)
			}
		})
	}
}

func writePatternRuleLayer(t *testing.T, layer string, config ProjectRule) (repo, custom, path string) {
	t.Helper()
	home := t.TempDir()
	setTestHome(t, home)
	t.Setenv("OCR_HOME", "")
	repo = t.TempDir()
	switch layer {
	case "custom":
		path = filepath.Join(t.TempDir(), "custom.json")
		custom = path
	case "project":
		path = filepath.Join(repo, ".opencodereview", "rule.json")
	case "global":
		path = filepath.Join(home, ".opencodereview", "rule.json")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return repo, custom, path
}
