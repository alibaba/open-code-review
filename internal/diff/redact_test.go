// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestRedactorMasksBothDiffSidesAndKeepsLineStructure(t *testing.T) {
	patch := strings.Join([]string{
		"diff --git a/app.yml b/app.yml",
		"@@ -1,3 +1,3 @@",
		" key: value",
		"-password: old-secret",
		"+password: new-secret",
		"",
	}, "\n")
	redactor, err := NewRedactor([]RedactRule{{
		Name:        "password",
		Pattern:     `(?i)password:\s*(old|new)-secret`,
		Replacement: "password: <redacted>",
	}})
	if err != nil {
		t.Fatalf("NewRedactor: %v", err)
	}

	changes := []model.Diff{{NewPath: "app.yml", Diff: patch}}
	summary := redactor.ApplyDiffs(changes)
	change := changes[0]

	wantLines := []string{
		"diff --git a/app.yml b/app.yml",
		"@@ -1,3 +1,3 @@",
		" key: value",
		"-password: <redacted>",
		"+password: <redacted>",
		"",
	}
	if got := change.Diff; got != strings.Join(wantLines, "\n") {
		t.Fatalf("redacted diff = %q, want %q", got, strings.Join(wantLines, "\n"))
	}
	if got, want := strings.Count(change.Diff, "\n"), strings.Count(patch, "\n"); got != want {
		t.Fatalf("redacted diff has %d newlines, want %d", got, want)
	}
	if summary.MaskedMatches != 2 || summary.MaskedFiles != 1 {
		t.Fatalf("summary = %+v, want two matches in one file", summary)
	}
}

func TestRedactorMaskIsIdempotent(t *testing.T) {
	config := []RedactRule{{
		Name:        "aws-key",
		Pattern:     `AKIA[0-9A-Z]{16}`,
		Replacement: "AKIA****************",
	}}
	redactor, err := NewRedactor(config)
	if err != nil {
		t.Fatalf("NewRedactor: %v", err)
	}
	changes := []model.Diff{{
		NewPath: "main.go",
		Diff:    "@@ -1 +1 @@\n+key := \"AKIAABCDEFGHIJKLMNOP\"",
	}}

	redactor.ApplyDiffs(changes)
	first := changes[0].Diff
	redactor.ApplyDiffs(changes)
	if changes[0].Diff != first {
		t.Fatalf("second application changed %q to %q", first, changes[0].Diff)
	}
}

func TestRedactorDropsOnlyMatchingHunk(t *testing.T) {
	patch := strings.Join([]string{
		"diff --git a/app.yml b/app.yml",
		"@@ -1,2 +1,2 @@",
		" context: safe",
		"+internal.example.com",
		"@@ -10,2 +10,2 @@",
		" other: safe",
		"+safe.example.com",
		"",
	}, "\n")
	redactor, err := NewRedactor([]RedactRule{{
		Name:    "internal-host",
		Pattern: `internal\.example\.com`,
		OnMatch: RedactOnMatchDropHunk,
	}})
	if err != nil {
		t.Fatalf("NewRedactor: %v", err)
	}

	changes := []model.Diff{{NewPath: "app.yml", Diff: patch}}
	summary := redactor.ApplyDiffs(changes)
	change := changes[0]

	if strings.Contains(change.Diff, "internal.example.com") {
		t.Fatalf("dropped hunk remains in diff: %q", change.Diff)
	}
	if !strings.Contains(change.Diff, "@@ -10,2 +10,2 @@") ||
		!strings.Contains(change.Diff, "+safe.example.com") {
		t.Fatalf("unrelated hunk was dropped: %q", change.Diff)
	}
	if len(summary.DroppedHunks) != 1 {
		t.Fatalf("dropped hunks = %+v, want one entry", summary.DroppedHunks)
	}
	if got := summary.DroppedHunks[0]; got.Path != "app.yml" || got.Rule != "internal-host" {
		t.Fatalf("dropped hunk = %+v, want app.yml/internal-host", got)
	}
	if summary.MaskedMatches != 0 {
		t.Fatalf("masked matches = %d, want zero", summary.MaskedMatches)
	}
}

func TestRedactorPathFilter(t *testing.T) {
	config := []RedactRule{{
		Name:    "yaml-password",
		Path:    "**/*.yml",
		Pattern: `(?i)password:\s*\S+`,
		OnMatch: RedactOnMatchDropHunk,
	}}
	redactor, err := NewRedactor(config)
	if err != nil {
		t.Fatalf("NewRedactor: %v", err)
	}
	diffs := []model.Diff{
		{NewPath: "config/app.yml", Diff: "@@ -1 +1 @@\n+password: secret"},
		{NewPath: "config/app.json", Diff: "@@ -1 +1 @@\n+password: secret"},
	}

	summary := redactor.ApplyDiffs(diffs)
	if strings.Contains(diffs[0].Diff, "password: secret") {
		t.Fatalf("matched path was not redacted: %q", diffs[0].Diff)
	}
	if !strings.Contains(diffs[1].Diff, "password: secret") {
		t.Fatalf("unmatched path was changed: %q", diffs[1].Diff)
	}
	if len(summary.DroppedHunks) != 1 || summary.DroppedHunks[0].Path != "config/app.yml" {
		t.Fatalf("dropped hunks = %+v, want only config/app.yml", summary.DroppedHunks)
	}
}

func TestRedactorKeepsPatchHeaders(t *testing.T) {
	patch := strings.Join([]string{
		"--- a/secret-path.yml",
		"+++ b/secret-path.yml",
		"@@ -1 +1 @@",
		"+password: secret",
		"",
	}, "\n")
	redactor, err := NewRedactor([]RedactRule{{Name: "path", Pattern: "secret-path|password: secret"}})
	if err != nil {
		t.Fatalf("NewRedactor: %v", err)
	}

	changes := []model.Diff{{NewPath: "safe.yml", Diff: patch}}
	summary := redactor.ApplyDiffs(changes)

	if strings.Contains(changes[0].Diff, "password: secret") {
		t.Fatalf("content match was not redacted: %q", changes[0].Diff)
	}
	if !strings.Contains(changes[0].Diff, "--- a/secret-path.yml") ||
		!strings.Contains(changes[0].Diff, "+++ b/secret-path.yml") {
		t.Fatalf("patch headers were changed: %q", changes[0].Diff)
	}
	if summary.MaskedMatches != 1 {
		t.Fatalf("summary = %+v, want one content match and no path-header match", summary)
	}
}

func TestRedactorRedactsFallbackContentWithoutChangingLineEndings(t *testing.T) {
	redactor, err := NewRedactor([]RedactRule{{
		Name:    "aws-key",
		Pattern: `AKIA[0-9A-Z]{16}`,
		OnMatch: RedactOnMatchDropHunk,
	}})
	if err != nil {
		t.Fatalf("NewRedactor: %v", err)
	}
	content := "key: AKIAABCDEFGHIJKLMNOP\r\nother: safe\r\n"

	got := redactor.RedactContent("app.yml", content)
	want := "key: <redacted>\r\nother: safe\r\n"
	if got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
}

func TestNilRedactorKeepsDiffByteIdentical(t *testing.T) {
	var redactor *Redactor
	changes := []model.Diff{{
		NewPath:        "app.yml",
		Diff:           "diff --git a/app.yml b/app.yml\n@@ -1 +1 @@\n+password: secret",
		NewFileContent: "password: secret\n",
	}}
	wantDiff := changes[0].Diff
	wantContent := changes[0].NewFileContent

	summary := redactor.ApplyDiffs(changes)
	if changes[0].Diff != wantDiff || changes[0].NewFileContent != wantContent {
		t.Fatal("nil redactor changed diff content")
	}
	if summary.MaskedMatches != 0 || summary.MaskedFiles != 0 || len(summary.DroppedHunks) != 0 {
		t.Fatalf("nil redactor summary = %+v, want zero values", summary)
	}
}
