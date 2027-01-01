// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package dedup

import (
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestNormalize_IgnoresCaseWhitespaceAndPunctuation(t *testing.T) {
	cases := map[string]string{
		"Potential nil-pointer dereference here.": "potential nil pointer dereference here",
		"  MISSING   nil_check !!":                "missing nil check",
		"`config.asdf` is missing":                "config asdf is missing",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDedupeComments_IdenticalAfterNormalizationKeepsOne(t *testing.T) {
	comments := []model.LlmComment{
		{Path: "a.go", Content: "Potential nil-pointer dereference here."},
		{Path: "a.go", Content: "  potential NIL-POINTER dereference HERE!! "},
	}
	got := DedupeComments(comments)
	if len(got) != 1 {
		t.Fatalf("expected 1 comment, got %d: %+v", len(got), got)
	}
	if got[0].Content != comments[0].Content {
		t.Errorf("expected first occurrence kept verbatim, got %q", got[0].Content)
	}
}

func TestDedupeComments_NearDuplicateKeepsOne(t *testing.T) {
	comments := []model.LlmComment{
		{
			Path:    "a.go",
			Content: "Missing nil check before accessing the map value, which can panic.",
		},
		{
			Path:    "a.go",
			Content: "Missing nil check before accessing the map value, which can panic now.",
		},
	}
	got := DedupeComments(comments)
	if len(got) != 1 {
		t.Fatalf("expected 1 near-duplicate comment, got %d: %+v", len(got), got)
	}
}

func TestDedupeComments_DifferentIssuesAreKept(t *testing.T) {
	comments := []model.LlmComment{
		{Path: "a.go", Content: "Missing nil check on the map before writing, which can panic at runtime."},
		{Path: "a.go", Content: "The loop uses nnz(blabla) which is slower than numel for dense arrays; prefer numel."},
		{Path: "a.go", Content: "SQL query concatenates user input and is vulnerable to injection."},
	}
	got := DedupeComments(comments)
	if len(got) != len(comments) {
		t.Fatalf("expected all %d distinct comments, got %d: %+v", len(comments), len(got), got)
	}
}

func TestDedupeComments_SameTextDifferentPathsAreKept(t *testing.T) {
	// Same generic finding in different files is a separate inline comment.
	comments := []model.LlmComment{
		{Path: "a.go", Content: "Missing error check on the returned value."},
		{Path: "b.go", Content: "Missing error check on the returned value."},
	}
	got := DedupeComments(comments)
	if len(got) != 2 {
		t.Fatalf("cross-file findings must survive, got %d: %+v", len(got), got)
	}
}

func TestDedupeComments_DisjointLinesAreKept(t *testing.T) {
	comments := []model.LlmComment{
		{Path: "a.go", Content: "Missing nil check before the map write.", StartLine: 10, EndLine: 10},
		{Path: "a.go", Content: "Missing nil check before the map write.", StartLine: 42, EndLine: 42},
	}
	got := DedupeComments(comments)
	if len(got) != 2 {
		t.Fatalf("same text at disjoint lines is a separate site, got %d", len(got))
	}
}

func TestDedupeComments_OverlappingLinesAreDeduped(t *testing.T) {
	comments := []model.LlmComment{
		{Path: "a.go", Content: "Missing nil check before the map write.", StartLine: 20, EndLine: 20},
		{Path: "a.go", Content: "Missing nil check before the map write.", StartLine: 19, EndLine: 21},
	}
	got := DedupeComments(comments)
	if len(got) != 1 {
		t.Fatalf("overlapping ranges should be one site, got %d", len(got))
	}
}

// TestDedupeComments_Issue709Paraphrase reproduces the reported pair: same
// file/line/existing code, wording differs substantially but claims one defect.
func TestDedupeComments_Issue709Paraphrase(t *testing.T) {
	comments := []model.LlmComment{
		{
			Path:         "Models/asdf.m",
			Content:      "The code accesses `config.asdf` before verifying that the `asdf` field exists in `config`. If `config.asdf` is missing, this will raise a runtime error before the later `assert(isfield(config, 'asdf'), ...)` can catch the problem. Add an existence check (e.g., `isfield(config, 'asdf') && isfield(config.asdf, 'skip_DB_connection')`) or move the `assert(isfield(config, 'asdf'), ...)` before the conditional.",
			ExistingCode: "if ~config.asdf.skip_DB_connection",
			StartLine:    20,
			EndLine:      20,
		},
		{
			Path:         "Models/asdf.m",
			Content:      "The code accesses `config.asdf.skip_DB_connection` before confirming the `asdf` field exists, which can cause a runtime error when the field is missing. Move the existence check before the conditional or include an `isfield` guard.",
			ExistingCode: "+if ~config.asdf.skip_DB_connection",
			StartLine:    20,
			EndLine:      20,
		},
	}
	got := DedupeComments(comments)
	if len(got) != 1 {
		t.Fatalf("issue #709 paraphrase pair should collapse, got %d: %+v", len(got), got)
	}
	if got[0].Content != comments[0].Content {
		t.Errorf("expected the more detailed first comment to survive")
	}
}

// TestDedupeComments_SameLineAndCodeDifferentClaimKept guards against
// over-eager folding of distinct defects anchored to one snippet.
func TestDedupeComments_SameLineAndCodeDifferentClaimKept(t *testing.T) {
	comments := []model.LlmComment{
		{
			Path:         "a.go",
			Content:      "Accessing config.asdf.skip_db_connection without checking config.asdf exists can panic when the field is missing.",
			ExistingCode: "if ~config.asdf.skip_db_connection",
			StartLine:    20,
			EndLine:      20,
		},
		{
			Path:         "a.go",
			Content:      "Repeatedly reading config.asdf.skip_db_connection inside the loop is wasteful; cache it in a local variable.",
			ExistingCode: "if ~config.asdf.skip_db_connection",
			StartLine:    20,
			EndLine:      20,
		},
	}
	got := DedupeComments(comments)
	if len(got) != 2 {
		t.Fatalf("distinct claims on one snippet must survive, got %d: %+v", len(got), got)
	}
}

func TestDedupeComments_PreservesOrderAndFields(t *testing.T) {
	comments := []model.LlmComment{
		{Path: "a.go", Content: "First unique finding.", Severity: "high", Category: "bug"},
		{Path: "a.go", Content: "First unique finding!!", Severity: "high", Category: "bug"},
		{Path: "b.go", Content: "Second unique finding.", Severity: "low", Category: "style"},
	}
	got := DedupeComments(comments)
	if len(got) != 2 {
		t.Fatalf("expected 2, got %d", len(got))
	}
	if got[0].Content != "First unique finding." || got[0].Severity != "high" || got[0].Category != "bug" {
		t.Errorf("canonical comment fields not preserved: %+v", got[0])
	}
	if got[1].Path != "b.go" {
		t.Errorf("order not preserved: %+v", got)
	}
}

func TestDedupeComments_EmptyAndSingleton(t *testing.T) {
	if got := DedupeComments(nil); got != nil {
		t.Errorf("nil input should return nil, got %+v", got)
	}
	one := []model.LlmComment{{Path: "a.go", Content: "solo"}}
	if got := DedupeComments(one); len(got) != 1 {
		t.Errorf("singleton should pass through, got %d", len(got))
	}
}

// TestDedupeComments_DistinctQualifierWithoutAnchorKept guards against long
// boilerplate comments that share most tokens but assert different defects.
func TestDedupeComments_DistinctQualifierWithoutAnchorKept(t *testing.T) {
	comments := []model.LlmComment{
		{
			Path:      "a.go",
			Content:   "When the input slice is nil, indexing it can panic before the length check runs.",
			StartLine: 10, EndLine: 12,
		},
		{
			Path:      "a.go",
			Content:   "When the input slice is empty, indexing it can panic before the length check runs.",
			StartLine: 10, EndLine: 12,
		},
	}
	got := DedupeComments(comments)
	if len(got) != 2 {
		t.Fatalf("distinct nil/empty claims without a code anchor must survive, got %d: %+v", len(got), got)
	}
}

func TestDedupeComments_CJKDuplicatesAndDistinct(t *testing.T) {
	// Identical CJK comments must still collapse; the old ASCII-only tokenizer
	// reduced them to an empty normalized string.
	same := []model.LlmComment{
		{Path: "a.go", Content: "访问切片之前需要先判空，否则可能触发空指针异常。"},
		{Path: "a.go", Content: "访问切片之前需要先判空，否则可能触发空指针异常！"},
	}
	if got := DedupeComments(same); len(got) != 1 {
		t.Fatalf("identical CJK comments should merge, got %d", len(got))
	}

	distinct := []model.LlmComment{
		{Path: "a.go", Content: "访问切片之前需要先判空，否则可能触发空指针异常。", StartLine: 10, EndLine: 10},
		{Path: "a.go", Content: "循环里重复读取配置字段，建议缓存到局部变量以提升性能。", StartLine: 10, EndLine: 10},
	}
	if got := DedupeComments(distinct); len(got) != 2 {
		t.Fatalf("distinct CJK findings must survive, got %d", len(got))
	}
}
