// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewRulesListsEveryDefaultExcludePattern(t *testing.T) {
	const source = "default_exclude_patterns.json"
	raw, err := os.ReadFile(filepath.Join("..", "..", "internal", "config", "allowlist", source))
	if err != nil {
		t.Fatal(err)
	}
	var patterns []string
	if err := json.Unmarshal(raw, &patterns); err != nil {
		t.Fatalf("parse %s: %v", source, err)
	}

	pages, err := filepath.Glob(filepath.Join("..", "..", "pages", "src", "content", "docs", "*", "review-rules.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) == 0 {
		t.Fatal("no review-rules.md pages found")
	}
	for _, path := range pages {
		t.Run(filepath.Base(filepath.Dir(path)), func(t *testing.T) {
			body, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			_, section, found := strings.Cut(string(body), "/"+source+")")
			if !found {
				t.Fatalf("%s has no link to %s", path, source)
			}
			section, _, _ = strings.Cut(section, "\n#")
			index := 0
			for line := range strings.SplitSeq(section, "\n") {
				entry, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
				if !ok {
					continue
				}
				if index >= len(patterns) {
					t.Fatalf("%s lists an extra pattern %q", path, entry)
				}
				if want := "`" + patterns[index] + "`"; entry != want {
					t.Fatalf("%s pattern %d: got %q, want %q from %s", path, index+1, entry, want, source)
				}
				index++
			}
			if index < len(patterns) {
				t.Fatalf("%s is missing patterns starting at %q", path, patterns[index])
			}
		})
	}
}
