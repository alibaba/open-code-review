// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
)

func TestOverlappingSuggestions(t *testing.T) {
	files := []model.Diff{{NewPath: "a.go"}, {NewPath: "b.go"}, {NewPath: "c.go"}, {NewPath: "d.go"}}
	var previous []FileGroup
	for _, response := range []string{
		`{"groups":[{"label":"bc","files":[2,1]},{"label":"ab","files":[1,0]},{"label":"cd","files":[2,3]}]}`,
		`{"groups":[{"label":"cd","files":[3,2]},{"label":"ab","files":[0,1,1]},{"label":"bc","files":[1,2]},{"label":"bc","files":[2,1]}]}`,
	} {
		client := &fakeGroupingClient{toolCalls: groupingCalls(response)}
		got := groupDiffs(t.Context(), files, client, "fake", groupingSkipTemplate(4, 200), 10000, nil).groups
		if len(got) != 2 || got[0].Label != "ab" || got[1].Label != "cd" || !reflect.DeepEqual(got[0].Diffs, files[:2]) || !reflect.DeepEqual(got[1].Diffs, files[2:]) {
			t.Fatalf("overlapping claims changed ownership: %v", got)
		}
		if previous != nil && !reflect.DeepEqual(got, previous) {
			t.Fatal("order or repeat count changed a decision")
		}
		previous = got
	}
}

func TestChangedContractEvidence(t *testing.T) {
	files := []model.Diff{
		{NewPath: "client.ts", Diff: "@@ -1 +1 @@\n-this.captureTask()\n+this.captureTask(id)"},
		{NewPath: "service.ts", Diff: "@@ -1,4 +1,4 @@\n /*\n-OldExample()\n+PrivateExample()\n */\n-public captureTask() {\n+public captureTask(id: string) {"},
		{NewPath: "other.ts", Diff: "@@ -0,0 +1 @@\n+PrivateExample()"},
		{NewPath: "data.yaml", Diff: "@@ -0,0 +1 @@\n+key: captureTask(id)"},
	}
	a := analyzeGrouping(t.Context(), files, 10000, nil)
	if len(a.edges) != 1 || a.edges[0].kind != contractAffinity || a.edges[0].filePair != pair(0, 1) {
		t.Fatalf("contract edges = %+v", a.edges)
	}
	if got := a.resolve(nil, 0); len(got) != 3 || !reflect.DeepEqual(got[0].Indices, []int{0, 1}) {
		t.Fatalf("lost local contract: %+v", got)
	}
	files[2].Diff = files[1].Diff
	if got := analyzeGrouping(t.Context(), files, 10000, nil); len(got.edges) != 0 {
		t.Fatalf("ambiguous definition: %+v", got.edges)
	}
}

func TestBidirectionalContractHints(t *testing.T) {
	files := []model.Diff{
		{NewPath: "one.go", Diff: "@@ -0,0 +1 @@\n+func FirstCall() { SecondCall() }"},
		{NewPath: "two.go", Diff: "@@ -0,0 +1 @@\n+func SecondCall() { FirstCall() }"},
	}
	for range 30 {
		h := analyzeGrouping(t.Context(), files, 0, nil).hints()
		if len(h) == 0 || h[0] != "- [0] shares a possible definition/call link with [1]" {
			t.Fatalf("unstable direction: %v", h)
		}
	}
}

func TestGroupingContractScope(test *testing.T) {
	for _, sample := range []struct {
		name, symbol, caller, extra string
		linked                      bool
	}{
		{"private across packages", "normalize", "b/handler.go", "", false},
		{"private within package", "normalize", "a/handler.go", "", true},
		{"private in separate packages", "normalize", "a/handler.go", "b/other.go", true},
		{"exported across packages", "ReadRecord", "b/handler.go", "", true},
		{"other language", "ReadRecord", "a/handler.go", "other.py", true},
		{"ambiguous definition", "ReadRecord", "a/handler.go", "b/other.go", false},
	} {
		test.Run(sample.name, func(test *testing.T) {
			declaration := "@@ -0,0 +1 @@\n+func " + sample.symbol + "() {}"
			files := []model.Diff{
				{NewPath: "a/service.go", Diff: declaration, Insertions: 201},
				{NewPath: sample.caller, Diff: "@@ -0,0 +1 @@\n+" + sample.symbol + "()", Insertions: 201},
			}
			if sample.extra != "" {
				if strings.HasSuffix(sample.extra, ".py") {
					declaration = "@@ -0,0 +1 @@\n+def " + sample.symbol + "(): pass"
				}
				files = append(files, model.Diff{NewPath: sample.extra, Diff: declaration})
			}
			plan := analyzeGrouping(test.Context(), files, 10000, nil)
			groups := plan.resolve(nil, 200)
			if slices.Equal(groups[0].Indices, []int{0, 1}) != sample.linked || (plan.relatedContext([]int{1}) != "") != sample.linked {
				test.Fatalf("groups=%v edges=%v, want link=%t", groups, plan.edges, sample.linked)
			}
		})
	}
}

func TestMultilineEvidenceSides(t *testing.T) {
	text := "@@ -1,4 +1,4 @@\n-/*\n+func ClientCall() {}\n-OldPrivate()\n+var text = `\n-*/\n+NewPrivate()\n-OldCall()\n+`\n@@ -20 +20 @@\n-OldName()\n+NewName()"
	got := changedNames(text)
	if !reflect.DeepEqual(got, map[string]changeSide{"ClientCall": addedSide, "OldCall": removedSide, "OldName": removedSide, "NewName": addedSide}) {
		t.Fatalf("exposed non-code or lost evidence: %v", got)
	}
}

func TestRelatedContextBudget(t *testing.T) {
	files := []model.Diff{
		{NewPath: "main.c", Diff: "@@ -0,0 +1,3 @@\n+#include \"a.h\"\n+#include \"b.h\"\n+#include \"c.h\""},
		{NewPath: "a.h", Diff: "+" + strings.Repeat(" big", 2000)},
		{NewPath: "b.h", Diff: "+int example();"},
		{NewPath: "c.h", Diff: "+int third();"},
	}
	plan := analyzeGrouping(t.Context(), files, 10000, nil)
	text := plan.relatedContext([]int{0})
	if !strings.Contains(text, "a.h") || strings.Contains(text, " big") || !strings.Contains(text, "example()") || strings.Contains(text, "third()") || llm.CountTokens(text) > maxRelatedTokens {
		t.Fatalf("unexpected context: %s", text)
	}
	plan.limit = 20
	if got := plan.relatedContext([]int{0}); got != "" {
		t.Fatalf("context over budget: %s", got)
	}
}

func TestReadOnlyContextRendering(t *testing.T) {
	tpl, err := template.LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	files := []model.Diff{
		{NewPath: "consumer.go", Diff: "@@ -0,0 +1 @@\n+FetchUser(id)", Insertions: 205},
		{NewPath: "service.go", Diff: "@@ -0,0 +1 @@\n+func FetchUser(id int) {}", Insertions: 1},
	}
	for _, over := range []bool{false, true} {
		spy := &promptSpy{}
		a := newManifestFlowAgentWithClient(t, files, nil, spy)
		a.args.Template = *tpl
		g := groupDiffs(t.Context(), files, nil, "", *tpl, 10000, nil).groups[0]
		if len(g.Diffs) != 1 || g.related == "" {
			t.Fatalf("missing boundary: %+v", g)
		}
		if over {
			a.args.Template.MaxTokens = 10000
			g.related = strings.Repeat(" data", 10000) + g.related
		}
		completed, _, err := a.executeGroupSubtask(t.Context(), g)
		if err != nil || !completed || len(spy.prompts) != 2 {
			t.Fatalf("plan/main: %t %v %d", completed, err, len(spy.prompts))
		}
		for _, p := range spy.prompts {
			if strings.Contains(p, "func FetchUser") == over || !strings.Contains(p, "+FetchUser(id)") || strings.Contains(p, `<file path="service.go"`) || strings.Contains(p, "{{related_changes}}") {
				t.Fatalf("review scope or budget: %s", p)
			}
		}
	}
}

func TestGroupingCompleteSuggestionsThroughFileLimit(t *testing.T) {
	for n := 2; n <= maxFilesPerGroup; n++ {
		files := make([]model.Diff, n)
		ids := make([]int, n)
		for i := range files {
			files[i] = model.Diff{NewPath: fmt.Sprintf("unit%d/part.unknown", i), Insertions: 1}
			ids[i] = i
		}
		proposal, err := json.Marshal(map[string]any{"groups": []any{map[string]any{"label": "one change", "files": ids}}})
		if err != nil {
			t.Fatal(err)
		}
		client := &fakeGroupingClient{toolCalls: groupingCalls(string(proposal))}
		got := groupDiffs(t.Context(), files, client, "fake", groupingSkipTemplate(2, 200), 10000, nil).groups
		if !client.called || len(got) != 1 || got[0].Label != "one change" || !reflect.DeepEqual(got[0].Diffs, files) {
			t.Fatalf("unexpected boundary for %d files: %v", n, got)
		}
	}
}

func TestGroupingEveryFiveFileGraph(t *testing.T) {
	// Exhaust all graphs on five vertices, including overlapping cliques and disconnected tasks.
	files := []model.Diff{{NewPath: "a"}, {NewPath: "b"}, {NewPath: "c"}, {NewPath: "d"}, {NewPath: "e"}}
	a := analyzeGrouping(t.Context(), files, 0, nil)
	var pairs []filePair
	for i := range files {
		for j := i + 1; j < len(files); j++ {
			pairs = append(pairs, pair(i, j))
		}
	}
	for mask := 0; mask < 1<<len(pairs); mask++ {
		var votes []indexGroup
		supported := make(map[filePair]bool)
		for bit, link := range pairs {
			if mask&(1<<bit) == 0 {
				continue
			}
			supported[link] = true
			votes = append(votes, indexGroup{"same task", []int{link.left, link.right}})
		}
		got := a.resolve(votes, 0)
		slices.Reverse(votes)
		again := a.resolve(slices.Concat(votes, votes), 0)
		if !reflect.DeepEqual(got, again) {
			t.Fatalf("%b: vote order or repetition changed ownership", mask)
		}
		seen := make([]bool, len(files))
		for _, group := range got {
			for i, id := range group.Indices {
				if seen[id] {
					t.Fatalf("%b: duplicate owner for %d", mask, id)
				}
				seen[id] = true
				for _, other := range group.Indices[i+1:] {
					if !supported[pair(id, other)] {
						t.Fatalf("%b: transitively joined %v", mask, group)
					}
				}
			}
		}
		if slices.Contains(seen, false) {
			t.Fatalf("%b: incomplete coverage", mask)
		}
		if mask != 0 && len(got) == len(files) {
			t.Fatalf("%b: no relationship honored", mask)
		}
	}
}

func TestGroupingContractWithMultipleConsumers(t *testing.T) {
	files := []model.Diff{
		{NewPath: "service.go", Diff: "@@ -0,0 +1 @@\n+func ReadRecord(id int) {}"},
		{NewPath: "first.go", Diff: "@@ -0,0 +1 @@\n+ReadRecord(1)"},
		{NewPath: "second.go", Diff: "@@ -0,0 +1 @@\n+ReadRecord(2)"},
	}
	a := analyzeGrouping(t.Context(), files, 10000, nil)
	local := a.validate(a.resolve(nil, 0))
	if len(local) != 2 || fileGroupKey(local[0].Diffs) != "first.go,service.go" || !strings.Contains(local[1].related, "service.go") {
		t.Fatalf("joined independent consumers: %v", local)
	}
	confirmed := a.resolve([]indexGroup{{"same behavior", []int{1, 2}}}, 0)
	if len(confirmed) != 1 {
		t.Fatalf("ignored a supported consumer relationship: %v", confirmed)
	}
	files[0], files[2] = files[2], files[0]
	b := analyzeGrouping(t.Context(), files, 10000, nil)
	reversed := b.validate(b.resolve(nil, 0))
	if len(reversed) != 2 || fileGroupKey(reversed[1].Diffs) != "first.go,service.go" {
		t.Fatalf("file order changed the preferred link: %v", reversed)
	}
}

func TestGroupingWeakNamesCannotEstablishOwnership(t *testing.T) {
	const patch = "@@ -0,0 +1 @@\n+EmitLog(SharedKey, SharedLevel, SharedChannel, SharedTarget)"
	files := []model.Diff{{NewPath: "one.go", Diff: patch}, {NewPath: "two.go", Diff: patch}}
	a := analyzeGrouping(t.Context(), files, 10000, nil)
	if len(a.edges) != 1 || len(a.resolve(nil, 0)) != 2 || a.relatedContext([]int{0}) != "" {
		t.Fatal("a common utility is not a direct dependency")
	}
}

func TestGroupingStandalonePolicy(t *testing.T) {
	files := []model.Diff{{NewPath: "left.go", Insertions: 100}, {NewPath: "right.go", Deletions: 100}}
	vote := []indexGroup{{"combined", []int{0, 1}}}
	a := analyzeGrouping(t.Context(), files, 0, nil)
	if len(a.resolve(vote, 100)) != 2 || len(a.resolve(vote, 101)) != 1 || len(a.resolve(vote, 0)) != 1 {
		t.Fatal("ignored the configured standalone threshold")
	}
	files[0].Diff = "@@ -0,0 +1 @@\n+func ReadData() {}"
	files[1].Diff = "@@ -0,0 +1 @@\n+ReadData()"
	if len(analyzeGrouping(t.Context(), files, 0, nil).resolve(vote, 100)) != 1 {
		t.Fatal("churn split a direct dependency")
	}
}

func TestGroupingMalformedVoteDoesNotEraseValidVotes(t *testing.T) {
	files := make([]model.Diff, maxFilesPerGroup+1)
	for i := range files {
		files[i].NewPath = fmt.Sprintf("file-%d", i)
	}
	const oversized = `{"label":"invalid","files":[0,1,2,3,4,5,6,7,8,9,10]}`
	if _, err := parseGroupingResponse(groupingCalls(`{"groups":[`+oversized+`]}`), files); err == nil {
		t.Fatal("unbounded set accepted")
	}
	const valid = `{"label":"related","files":[0,10]}`
	calls := groupingCalls(`{"groups":[` + oversized + `,` + valid + `]}`)
	votes, err := parseGroupingResponse(calls, files)
	if err != nil {
		t.Fatal(err)
	}
	got := analyzeGrouping(t.Context(), files, 0, nil).resolve(votes, 0)
	if len(got) != len(files)-1 || got[0].Label != "related" || !slices.Equal(got[0].Indices, []int{0, 10}) {
		t.Fatalf("invalid suggestion affected other tasks: %v", got)
	}
}
