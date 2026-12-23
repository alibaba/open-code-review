// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"testing"

	extensionast "github.com/yuin/goldmark/extension/ast"
)

func TestLayoutMarkdownTableEdgeCases(t *testing.T) {
	if got := layoutMarkdownTable(nil, []extensionast.Alignment{extensionast.AlignLeft}, 1); got != "" {
		t.Fatalf("expected empty string for empty rows, got %q", got)
	}
	if got := layoutMarkdownTable([][]string{{"H1"}}, nil, 40); got != "" {
		t.Fatalf("expected empty string for zero alignments, got %q", got)
	}
	// Ragged rows with more cells than header/alignments must not panic.
	_ = layoutMarkdownTable([][]string{{"H1"}, {"a", "b"}}, []extensionast.Alignment{extensionast.AlignLeft}, 1)
	_ = layoutMarkdownTable([][]string{{"H1"}, {"a", "b"}}, []extensionast.Alignment{extensionast.AlignLeft}, 40)
}
