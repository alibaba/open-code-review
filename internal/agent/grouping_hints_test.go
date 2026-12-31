// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestGroupingNamedEvidence(t *testing.T) {
	files := []model.Diff{
		{NewPath: "client.go", Insertions: 1, Deletions: 1, Diff: "@@ -1 +1 @@\n-OldClient()\n+FetchItems(SharedOption)"},
		{NewPath: "server.go", Diff: "@@ -1 +1 @@\n-OldClient()\n+func FetchItems(SharedOption) {}"},
		{NewPath: "policy.go", Diff: "@@ -1 +1 @@\n-MovedPolicy()\n+OtherPolicy()"},
		{NewPath: "entry.go", Diff: "@@ -1 +1 @@\n-OtherPolicy()\n+MovedPolicy()"},
	}
	a := analyzeGrouping(t.Context(), files, 10000, nil)
	h := a.hints()
	prompt := groupingMessages(files, groupingSkipTemplate(2, 200), 10000, h)[0].ExtractText()
	for _, want := range []string{"[0, 1] Removed: OldClient", "[0, 1] Added: FetchItems, SharedOption", "[2 -> 3] Possible migration: MovedPolicy", "[3 -> 2] Possible migration: OtherPolicy", "(+1/-1)\n"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("missing %q in %s", want, prompt)
		}
	}
	for _, symbol := range []string{"FetchItems", "OldClient", "SharedOption"} {
		if strings.Count(prompt, symbol) != 1 {
			t.Errorf("duplicated %s in %s", symbol, prompt)
		}
	}
	for _, bad := range []string{"+0 +1", "Keep together", "func FetchItems"} {
		if strings.Contains(prompt, bad) {
			t.Errorf("unexpected %s in %s", bad, prompt)
		}
	}
	if got := a.hints(); !slices.Equal(h, got) {
		t.Fatal("rendering mutated the input evidence")
	}
}

func TestGroupingLexicalEvidence(t *testing.T) {
	files := evidenceDiffs()
	for range 10 {
		h := analyzeGrouping(t.Context(), files, 0, nil).hints()
		want := []string{"- [0, 2] Added: ExtraName, NewAPI", "- [0, 2] Removed: OldAPI", "- [0, 2, 3] Shared: SharedName"}
		if !slices.Equal(h, want) {
			t.Fatalf("unstable or ambiguous lexical hints: %v", h)
		}
	}
}

func TestGroupingHintDataBoundaries(t *testing.T) {
	files := []model.Diff{
		{NewPath: "a.json", Diff: "@@ -1 +1 @@\n-  \"MAX_FILES\": \"OldValue\"\n+  \"MAX_FILES\": \"PrivateValue\""},
		{NewPath: "b.yaml", Diff: "@@ -0,0 +1,3 @@\n+enabled: PrivateValue\n+script: |\n+  PayloadName: PrivateValue"},
		{NewPath: "a.go", Diff: "@@ -1 +1 @@\n-// OldNote\n+// NewNote"},
		{NewPath: "b.go", Diff: "@@ -0,0 +1 @@\n+func SharedHandler() { log(\"PrivateValue\") } // NewNote"},
		{NewPath: "c.go", Diff: "@@ -0,0 +1 @@\n+func SharedHandler() { log(\"PrivateValue\") } // NewNote"},
	}
	rows := analyzeGrouping(t.Context(), files, 0, nil).hints()
	want := []string{"- [0] Changed config keys: MAX_FILES", "- [1] Changed config keys: enabled, script", "- [2] Comment-only change", "- [3, 4] Added: SharedHandler"}
	if !slices.Equal(rows, want) {
		t.Fatalf("unexpected content: %v", rows)
	}
	for _, body := range []string{"/*\n+PrivateValue\n+*/", "var text = `\n+PrivateValue\n+`", "// CommentName", "func() { return Context }"} {
		file := model.Diff{NewPath: "a.go", Diff: "@@ -0,0 +1 @@\n+" + body}
		h := analyzeGrouping(t.Context(), []model.Diff{file, file}, 0, nil).hints()
		if strings.Contains(strings.Join(h, "\n"), "[0, 1]") {
			t.Errorf("not a code relationship: %v", h)
		}
	}
}

func TestGroupingSingleLineLiteral(t *testing.T) {
	file := model.Diff{NewPath: "a.go", Diff: "@@ -1,2 +1,2 @@\n var marker = `LiteralText`\n-PreviousHandler()\n+CurrentHandler()"}
	peer := file
	peer.NewPath = "b.go"
	h := analyzeGrouping(t.Context(), []model.Diff{file, peer}, 0, nil).hints()
	if len(h) != 2 || !strings.Contains(h[0], "CurrentHandler") || !strings.Contains(h[1], "PreviousHandler") {
		t.Fatalf("lost evidence around a literal: %v", h)
	}
}

func TestGroupingChangeSummary(t *testing.T) {
	for _, tc := range []struct{ ext, body, want string }{
		{".go", "-// old\n+// new", "Comment-only change"},
		{".py", "+# note", "Comment-only change"},
		{".go", "-return 1\n+// note", ""},
		{".go", "+//go:generate something", ""},
		{".go", "+// #cgo LDFLAGS: -lm", ""},
		{".go", "+// +build linux", ""},
		{".ts", "+/// <reference path=\"./types.d.ts\" />", ""},
		{".tsx", "+// @ts-nocheck", ""},
		{".js", "-// @ts-check\n+// ordinary comment", ""},
		{".ts", "+// ordinary comment", "Comment-only change"},
		{".py", "+#!/usr/bin/python", ""},
		{".py", "+# -*- coding: utf-8 -*-", ""},
		{".pyi", "+# coding=latin-1", ""},
		{".rb", "-# frozen_string_literal: false\n+# frozen_string_literal: true", ""},
		{".rb", "+# encoding: utf-8", ""},
		{".rb", "+# ordinary comment", "Comment-only change"},
		{".go", "+  ", ""},
		{".go", "+//" + strings.Repeat("a", 4097), ""},
		{".json", "+{\"validKey\": \"PrivateName\"}", "Changed config keys: validKey"},
		{".json", "+\"bad key\": 1", ""},
		{".yml", "+SomeKey: value", "Changed config keys: SomeKey"},
		{".md", "+// note", ""},
	} {
		if got := changeSummary("@@ -1 +1 @@\n"+tc.body, tc.ext); got != tc.want {
			t.Errorf("summary(%s) = %q, want %q", tc.ext, got, tc.want)
		}
	}
}

func TestGroupingHintBudget(t *testing.T) {
	var files []model.Diff
	for i := range maxEvidenceRows + 1 {
		var keys strings.Builder
		keys.WriteString("@@ -0,0 +1,7 @@\n")
		for j := range 7 {
			fmt.Fprintf(&keys, "+Option%d_%d_%s: true\n", i, j, strings.Repeat("xy", 22))
		}
		files = append(files, model.Diff{NewPath: fmt.Sprintf("file%d.yaml", i), Diff: keys.String()})
	}
	tpl := groupingSkipTemplate(2, 200)
	h := analyzeGrouping(t.Context(), files, 0, nil).hints()
	if len(h) != maxEvidenceRows || strings.Count(h[0], "Option") != maxConfigKeys {
		t.Fatalf("uncapped hints: %v", h)
	}
	base := groupingPromptTokens(metadataOnlyMessages(files, tpl))
	for _, extra := range []int{0, 50, 200, 500, maxHintTokens, 3000} {
		got := groupingMessages(files, tpl, base+extra, h)
		prompt := got[0].ExtractText()
		if cost := groupingPromptTokens(got); cost > base+min(extra, maxHintTokens) || !hasAllGroupingFiles(prompt, files) {
			t.Fatalf("budget=%d cost=%d missing files or over budget", base+extra, cost)
		}
		if extra >= maxHintTokens && !strings.Contains(prompt, h[0]) {
			t.Fatal("lost all evidence on truncation")
		}
	}
	if h := analyzeGrouping(t.Context(), make([]model.Diff, maxEvidenceFiles+1), 0, nil).hints(); len(h) > 0 {
		t.Fatal("unbounded enrichment")
	}
}

func TestGroupingRelationshipPriority(t *testing.T) {
	call := "+RunTest(AlphaName, BetaName, GammaName)"
	files := []model.Diff{
		{NewPath: "util.h"},
		{NewPath: "handler.c", Diff: "@@ -0,0 +1,2 @@\n+#include \"util.h\"\n" + call},
		{NewPath: "handler_test.c", Diff: "@@ -0,0 +1 @@\n" + call},
	}
	h := analyzeGrouping(t.Context(), files, 0, nil).hints()
	want := []string{
		"- [1] forms a test/source pair with [2]",
		"- [1] mentions a file matching [0]",
		"- [1, 2] Added: AlphaName, BetaName, GammaName",
	}
	if !slices.Equal(h, want) {
		t.Fatalf("lost pair, direction or cap: %v", h)
	}
	tpl := groupingSkipTemplate(2, 0)
	// Leave enough room for the two relationship rows, but not the shared names.
	relationships := metadataOnlyMessages(files, tpl)
	relationships[0].Content = buildFileList(files) + evidenceHeader + strings.Join(h[:2], "\n")
	got := groupingMessages(files, tpl, groupingPromptTokens(relationships), h)
	if got[0].ExtractText() != relationships[0].ExtractText() {
		t.Errorf("lost a relationship to fit lower priority evidence: %v", got)
	}
}

func TestGroupingCommentPrefixWithoutLexicalContext(t *testing.T) {
	for _, patch := range []string{
		"@@ -19 +19 @@\n-//old.example/path\n+//new.example/path",
		"@@ -1 +1 @@\n-// Before\n+// After\n@@ -20 +20 @@\n-// old\n+// new",
	} {
		summary := changeSummary(patch, ".go")
		if summary == "Comment-only change" {
			t.Fatalf("assumed a comment-only patch without lexical context: %q", summary)
		}
	}
}

func TestGroupingUsesOnlyChangedNames(t *testing.T) {
	files := []model.Diff{
		{NewPath: "BuildClient.go", Diff: "@@ -2,0 +3 @@\n+func BuildClient() {}", NewFileContent: "package demo\nfunc UnchangedName() {}\nfunc BuildClient() {}"},
		{NewPath: "caller.go", Diff: "@@ -3,0 +4 @@\n+BuildClient()", NewFileContent: "package demo\nfunc Run() {\nUnchangedName()\nBuildClient()\n}"},
	}
	a := analyzeGrouping(t.Context(), files, 0, nil)
	if groups, certain := a.localGroups(groupingSkipTemplate(2, 200), 200); certain || len(groups) != 2 {
		t.Fatal("a matching filename and symbol alone determined grouping")
	}
	if got := a.hints(); !slices.Equal(got, []string{"- [0] shares a possible definition/call link with [1]", "- [0, 1] Added: BuildClient"}) {
		t.Fatalf("unexpected evidence: %v", got)
	}
}
