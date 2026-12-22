// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewplan

import (
	"bytes"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/stdout"
)

func TestHumanTokens(t *testing.T) {
	cases := map[int64]string{
		0:         "0",
		420:       "420",
		999:       "999",
		1000:      "1K",
		1500:      "2K", // rounds
		850_000:   "850K",
		1_000_000: "1.0M",
		2_400_000: "2.4M",
	}
	for in, want := range cases {
		if got := HumanTokens(in); got != want {
			t.Errorf("HumanTokens(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestExtension(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"main.go", ".go"},
		{"src/lib/utils.ts", ".ts"},
		{"path/to/FILE.Go", ".go"},
		{"a/b/c.Test.JS", ".js"},
		{"src/app.tsx", ".tsx"},
		{"path/to/FILE.JSON", ".json"},
		{"Makefile", ""},
		{".gitignore", ""},
		{"dir/.hidden", ""},
		{"archive.tar.gz", ".gz"},
		{"no-ext", ""},
		{"path/to/", ""},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got := Extension(tt.path)
			if got != tt.want {
				t.Errorf("Extension(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestCostBreakdown(t *testing.T) {
	cost := FileCost(125, false)
	if cost != (Cost{Files: 1, InputTokens: 14875, OutputTokens: 4900, TotalTokens: 19775}) {
		t.Fatal(cost)
	}
	cost.Add(FileCost(125, true))
	if cost != (Cost{Files: 2, InputTokens: 31875, OutputTokens: 10200, TotalTokens: 42075}) {
		t.Fatal(cost)
	}
}

func TestExclusionPrecedence(t *testing.T) {
	filter := &rules.FileFilter{Include: []string{"**"}, Exclude: []string{"blocked.go", ".env"}}
	for _, tc := range []struct {
		filter    *rules.FileFilter
		old, path string
		binary    bool
		want      model.ExcludeReason
	}{
		{filter, ".env", ".env", true, model.ExcludeBinary},
		{filter, ".env", "safe.go", false, model.ExcludeSecret},
		{filter, "safe.go", ".env", false, model.ExcludeSecret},
		{filter, "blocked.go", "/dev/null", false, model.ExcludeUserRule},
		{filter, "src.go", "blocked.go", false, model.ExcludeUserRule},
		{filter, "src.go", "file.unsupported", false, model.ExcludeNone},
		{nil, "src.go", "file.unsupported", false, model.ExcludeExtension},
		{nil, "src.go", "src_test.go", false, model.ExcludeDefaultPath},
		{nil, "src.go", "src.go", false, model.ExcludeNone},
	} {
		if got := Exclusion(tc.filter, tc.old, tc.path, tc.binary); got != tc.want {
			t.Errorf("%q -> %q: got %q, want %q", tc.old, tc.path, got, tc.want)
		}
	}
}

func TestLogExclusionSections(t *testing.T) {
	type file struct {
		path   string
		reason model.ExcludeReason
	}
	var buf bytes.Buffer
	defer stdout.Swap(&buf)()
	files := []file{{"large.go", model.ExcludeTooLarge}, {"bin", model.ExcludeBinary}, {"one.go", model.ExcludeNone}, {"d", model.ExcludeDeleted}, {".env", model.ExcludeSecret}, {"skip", model.ExcludeExtension}, {"big", model.ExcludeSnapshotSize}}
	LogExclusions(files, 100, func(d file) (string, model.ExcludeReason, int) { return d.path, d.reason, 81 })
	const want = `[ocr] Skipping bin — binary file
[ocr] Skipping .env — matches a built-in secret path
[ocr] Skipping skip — filtered by path/extension rules
[ocr] Filtered 3 file(s) by include/exclude rules
[ocr] Skipping large.go (~81 tokens exceeds 80% of max_tokens(100))
[ocr] Pre-filtered 1 file(s) exceeding 80% of max_tokens
`
	if got := buf.String(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSizeGateBoundaries(t *testing.T) {
	const text = "package main\nfunc main() {}\n"
	counts := make(llm.TokenCounts)
	if n, reason := SizeGate(counts, text, 0); n != 0 || reason != model.ExcludeNone || len(counts) != 0 {
		t.Fatalf("disabled gate: %d %s %v", n, reason, counts)
	}
	limit := llm.CountTokens(text)
	if n, reason := SizeGate(counts, text, limit); n != limit || reason != model.ExcludeNone || counts[text] != limit {
		t.Fatalf("at limit: %d %s %v", n, reason, counts)
	}
	if n, reason := SizeGate(counts, text, limit-1); n != limit || reason != model.ExcludeTooLarge || len(counts) != 0 {
		t.Fatalf("above limit: %d %s %v", n, reason, counts)
	}
}
