// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

// TestEstimateDiffFileTokens_ZeroForSkipped verifies deleted and empty diffs
// project to zero tokens so they never trip the budget gate (they are skipped
// before dispatch). Also asserts a normal diff projects a sane positive value
// bounded below by the fixed per-file overhead.
func TestEstimateDiffFileTokens_ZeroForSkipped(t *testing.T) {
	if got := estimateDiffCost(nil, []model.Diff{{IsDeleted: true, Diff: "+x"}}).TotalTokens; got != 0 {
		t.Errorf("deleted diff projected %d tokens, want 0", got)
	}
	if got := estimateDiffCost(nil, []model.Diff{{NewPath: "a.go", Diff: ""}}).TotalTokens; got != 0 {
		t.Errorf("empty diff projected %d tokens, want 0", got)
	}
	got := estimateDiffCost(nil, []model.Diff{{NewPath: "a.go", Diff: "+package main\nfunc f() {}\n"}}).TotalTokens
	if got <= 0 {
		t.Errorf("normal diff projected %d tokens, want > 0", got)
	}
	// The look-ahead must be at least the fixed per-file overhead
	// (promptOverhead*(1+rounds) + plan output + main output) so even a tiny
	// diff carries meaningful cost in the projection.
	const minExpected = 21_300
	if got < minExpected {
		t.Errorf("projected %d, want >= %d (fixed overhead floor)", got, minExpected)
	}
}

// TestEstimateDiffCost verifies the aggregate estimate sums per-file costs,
// skips deleted/empty diffs, and satisfies TotalTokens == Input + Output. Used
// by the pre-review scale warning.
func TestEstimateDiffCost(t *testing.T) {
	diffs := []model.Diff{
		{NewPath: "a.go", Diff: "+a\n"},
		{NewPath: "b.go", Diff: "+b\n"},
		{NewPath: "c.go", IsDeleted: true, Diff: "+c\n"}, // skipped
		{NewPath: "d.go", Diff: ""},                      // skipped
	}
	est := estimateDiffCost(nil, diffs)
	if est.Files != 2 {
		t.Errorf("Files = %d, want 2 (deleted + empty skipped)", est.Files)
	}
	perFile := estimateDiffCost(nil, []model.Diff{diffs[0]}).TotalTokens
	if est.TotalTokens != perFile*2 {
		t.Errorf("TotalTokens = %d, want 2*%d = %d", est.TotalTokens, perFile, perFile*2)
	}
	if est.InputTokens <= 0 || est.OutputTokens <= 0 {
		t.Errorf("expected non-zero input/output splits, got in=%d out=%d", est.InputTokens, est.OutputTokens)
	}
	// Split invariant the String() rendering relies on.
	if est.TotalTokens != est.InputTokens+est.OutputTokens {
		t.Errorf("TotalTokens = %d, want Input(%d)+Output(%d) = %d",
			est.TotalTokens, est.InputTokens, est.OutputTokens, est.InputTokens+est.OutputTokens)
	}
	if s := est.String(); s == "" || !strings.Contains(s, "token") {
		t.Errorf("expected non-empty estimate string mentioning tokens, got %q", s)
	}
}

// TestEstimateDiffCost_ScalesWithContent verifies that a larger diff projects
// strictly more tokens than a small one (the estimate isn't a flat constant).
func TestEstimateDiffCost_ScalesWithContent(t *testing.T) {
	small := estimateDiffCost(nil, []model.Diff{{NewPath: "a.go", Diff: "+x\n"}}).TotalTokens
	large := estimateDiffCost(nil, []model.Diff{{NewPath: "a.go", Diff: strings.Repeat("line of code\n", 200)}}).TotalTokens
	if large <= small {
		t.Errorf("expected large diff to project more tokens than small: large=%d small=%d", large, small)
	}
}
