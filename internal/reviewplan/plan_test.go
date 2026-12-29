// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewplan

import (
	"testing"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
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
