// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/groupsyntax"
	"github.com/alibaba/open-code-review/internal/model"
)

func TestGroupingNamedEvidence(t *testing.T) {
	files := []model.Diff{
		{NewPath: "client.go", Insertions: 1, Deletions: 1, Diff: "@@ -1 +1 @@\n-OldClient()\n+FetchItems(SharedOption)"},
		{NewPath: "server.go", Diff: "@@ -1 +1 @@\n-OldClient()\n+func FetchItems(SharedOption) {}"},
		{NewPath: "policy.go", Diff: "@@ -1 +1 @@\n-MovedPolicy()\n+OtherPolicy()"},
		{NewPath: "entry.go", Diff: "@@ -1 +1 @@\n-OtherPolicy()\n+MovedPolicy()"},
	}
	facts := map[int]groupsyntax.Facts{
		0: {Clean: true, References: []string{"FetchItems", "SharedOption"}, Definitions: []string{"RunClient"}},
		1: {Clean: true, Definitions: []string{"FetchItems", "ServerConfig"}, References: []string{"SharedOption", "RunClient"}},
	}
	a := analyzeGrouping(t.Context(), files, 10000, facts)
	h := a.hints(facts)
	prompt := groupingMessages(files, groupingSkipTemplate(2, 200), 10000, h)[0].ExtractText()
	for _, want := range []string{"[0] possibly references [1]: FetchItems", "[1] possibly references [0]: RunClient", "[0, 1] Removed: OldClient", "[0, 1] Added: SharedOption", "[2 -> 3] Possible migration: MovedPolicy", "[3 -> 2] Possible migration: OtherPolicy", "[1] Changed definitions: ServerConfig", "(+1/-1) work="} {
		if !strings.Contains(prompt, want) {
			t.Errorf("missing %q in %s", want, prompt)
		}
	}
	for _, symbol := range []string{"FetchItems", "RunClient", "SharedOption"} {
		if strings.Count(prompt, symbol) != 1 {
			t.Errorf("duplicated %s in %s", symbol, prompt)
		}
	}
	for _, bad := range []string{"Shared identifier counts", "Changed syntax", "+0 +1", "Keep together", "func FetchItems"} {
		if strings.Contains(prompt, bad) {
			t.Errorf("unexpected %s in %s", bad, prompt)
		}
	}
	if got := a.hints(facts); !reflect.DeepEqual(h, got) {
		t.Fatal("rendering mutated the input evidence")
	}
}

func TestGroupingLexicalEvidence(t *testing.T) {
	files := evidenceDiffs()
	for range 10 {
		h := analyzeGrouping(t.Context(), files, 0, nil).hints(nil)
		want := []string{"- [0, 2] Added: ExtraName, NewAPI", "- [0, 2] Removed: OldAPI", "- [0, 2, 3] Shared: SharedName"}
		if !reflect.DeepEqual(h.rows, want) {
			t.Fatalf("unstable or ambiguous lexical hints: %v", h.rows)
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
	facts := map[int]groupsyntax.Facts{3: {Clean: true, Definitions: []string{"Context", "Template", "Diff", "func", "Unsafe\n[0]", strings.Repeat("A", 65), "A.B", "$foo", "4bad", "SafeFunction"}}}
	rows := analyzeGrouping(t.Context(), files, 0, facts).hints(facts).rows
	want := []string{"- [0] Changed config keys: MAX_FILES", "- [1] Changed config keys: enabled, script", "- [2] Comment-only change", "- [3] Changed definitions: SafeFunction"}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("unexpected content: %v", rows)
	}
	for _, body := range []string{"/*\n+PrivateValue\n+*/", "var text = `\n+PrivateValue\n+`", "// CommentName", "func() { return Context }"} {
		file := model.Diff{NewPath: "a.go", Diff: "@@ -0,0 +1 @@\n+" + body}
		h := analyzeGrouping(t.Context(), []model.Diff{file, file}, 0, nil).hints(nil)
		if strings.Contains(strings.Join(h.rows, "\n"), "[0, 1]") {
			t.Errorf("not a code relationship: %v", h.rows)
		}
	}
}

func TestGroupingSingleLineLiteral(t *testing.T) {
	file := model.Diff{NewPath: "a.go", Diff: "@@ -1,2 +1,2 @@\n var marker = `LiteralText`\n-PreviousHandler()\n+CurrentHandler()"}
	peer := file
	peer.NewPath = "b.go"
	h := analyzeGrouping(t.Context(), []model.Diff{file, peer}, 0, nil).hints(nil)
	if len(h.rows) != 2 || !strings.Contains(h.rows[0], "CurrentHandler") || !strings.Contains(h.rows[1], "PreviousHandler") {
		t.Fatalf("lost evidence around a literal: %v", h.rows)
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
		if got, _ := changeSummary("@@ -1 +1 @@\n"+tc.body, tc.ext); got != tc.want {
			t.Errorf("summary(%s) = %q, want %q", tc.ext, got, tc.want)
		}
	}
}

func TestGroupingHintBudget(t *testing.T) {
	var files []model.Diff
	facts := map[int]groupsyntax.Facts{}
	for i := range 40 {
		files = append(files, model.Diff{NewPath: fmt.Sprintf("file%d.go", i)})
		var defs []string
		for j := range 7 {
			defs = append(defs, fmt.Sprintf("Symbol%d_%d_%s", i, j, strings.Repeat("xy", 22)))
		}
		facts[i] = groupsyntax.Facts{Clean: true, Definitions: defs}
	}
	tpl := groupingSkipTemplate(2, 200)
	h := analyzeGrouping(t.Context(), files, 0, facts).hints(facts)
	if len(h.rows) != maxEvidenceRows || strings.Count(h.rows[0], "Symbol") != maxFileSymbols {
		t.Fatalf("uncapped hints: %v", h.rows)
	}
	base := groupingPromptTokens(metadataOnlyMessages(files, tpl))
	for _, extra := range []int{0, 50, 200, 500, maxHintTokens, 3000} {
		got := groupingMessages(files, tpl, base+extra, h)
		prompt := got[0].ExtractText()
		if cost := groupingPromptTokens(got); cost > base+min(extra, maxHintTokens) || !hasAllGroupingFiles(prompt, files) {
			t.Fatalf("budget=%d cost=%d missing files or over budget", base+extra, cost)
		}
		if extra >= maxHintTokens && !strings.Contains(prompt, h.rows[0]) {
			t.Fatal("lost all evidence on truncation")
		}
	}
	if h := analyzeGrouping(t.Context(), make([]model.Diff, maxEvidenceFiles+1), 0, nil).hints(nil); len(h.rows) > 0 || len(h.profiles) > 0 {
		t.Fatal("unbounded enrichment")
	}
}

func TestGroupingRelationshipPriority(t *testing.T) {
	files := []model.Diff{{NewPath: "handler.go"}, {NewPath: "handler_test.go"}}
	names := []string{"FirstSymbol", "SecondSymbol", "ThirdSymbol", "FourthSymbol"}
	facts := map[int]groupsyntax.Facts{0: {Clean: true, Definitions: names}, 1: {Clean: true, References: names}}
	a := analyzeGrouping(t.Context(), files, 0, facts)
	h := a.hints(facts)
	if len(h.rows) != 3 || !strings.Contains(h.rows[0], "test/source") || h.rows[1] != "- [1] possibly references [0]: FirstSymbol, SecondSymbol, ThirdSymbol" || h.rows[2] != "- [0] Changed definitions: FourthSymbol" {
		t.Fatalf("lost pair, direction or cap: %v", h.rows)
	}
	tpl := groupingSkipTemplate(2, 0)
	// Leave enough room for the two relationship rows, but not the definition.
	withoutWork := metadataOnlyMessages(files, tpl)
	withoutWork[0].Content = buildFileList(files, nil) + evidenceHeader + strings.Join(h.rows[:2], "\n")
	got := groupingMessages(files, tpl, groupingPromptTokens(withoutWork), h)
	if got[0].ExtractText() != withoutWork[0].ExtractText() {
		t.Errorf("lost a relationship to fit work estimates: %v", got)
	}
}

func TestGroupingCommentPrefixWithoutLexicalContext(t *testing.T) {
	for _, patch := range []string{
		"@@ -19 +19 @@\n-//old.example/path\n+//new.example/path",
		"@@ -1 +1 @@\n-// Before\n+// After\n@@ -20 +20 @@\n-// old\n+// new",
	} {
		summary, source := changeSummary(patch, ".go")
		if summary == "Comment-only change" || !source.code {
			t.Fatalf("lost code evidence for unknown context: %q %+v", summary, source)
		}
	}
}
