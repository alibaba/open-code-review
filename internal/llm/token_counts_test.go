// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import "testing"

func TestTokenCountsScopedToExactText(t *testing.T) {
	var uncached TokenCounts
	counts := make(TokenCounts)
	for _, text := range []string{"", "one", "one\n", "one", "two"} {
		if got, want := counts.Count(text), CountTokens(text); got != want || uncached.Count(text) != want {
			t.Fatalf("%q: %d, want %d", text, got, want)
		}
	}
	if len(counts) != 3 || uncached != nil {
		t.Fatalf("entries: %v, %v", counts, uncached)
	}
}

func TestTokenCountFallbackNotExact(t *testing.T) {
	if count, exact := countTokensWithEncoding("0123456789", "no-such-encoding"); exact || count != 2 {
		t.Fatalf("fallback count=%d, exact=%t", count, exact)
	}
}
