// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"reflect"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/groupsyntax"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
)

func TestLocalAffinity(test *testing.T) {
	for _, sample := range []struct {
		name  string
		files []model.Diff
		want  []string
	}{
		{"test above churn threshold", []model.Diff{{NewPath: "auth.go", Insertions: 250}, {NewPath: "auth_test.go", Insertions: 60}, {NewPath: "log.yml"}}, []string{"auth.go,auth_test.go", "log.yml"}},
		{"header and source", []model.Diff{{NewPath: "api.cc", Insertions: 250}, {NewPath: "api.h"}}, []string{"api.cc,api.h"}},
		{"registration", []model.Diff{{NewPath: "modules/nodes.py", Insertions: 9000}, {NewPath: "registry.py", Diff: "@@ -0,0 +1 @@\n+  \"nodes.py\","}}, []string{"modules/nodes.py,registry.py"}},
		{"duplicate basename", []model.Diff{{NewPath: "one/api.py", Insertions: 250}, {NewPath: "two/api.py"}, {NewPath: "registry.py", Diff: "@@ -0,0 +1 @@\n+  \"api.py\","}}, []string{"one/api.py", "two/api.py", "registry.py"}},
		{"separate documentation", []model.Diff{{NewPath: "docs/install.md", Insertions: 10}, {NewPath: "server/auth.go", Insertions: 3}}, []string{"docs/install.md", "server/auth.go"}},
		{"cross-directory test", []model.Diff{{NewPath: "lib/repl.js", Diff: "@@ -0,0 +1 @@\n+export function start() {}", NewFileContent: "export function start() {}"}, {NewPath: "test/parallel/test-repl.js", Diff: "@@ -0,0 +1 @@\n+start()", NewFileContent: "start()"}}, []string{"lib/repl.js,test/parallel/test-repl.js"}},
		{"independent modules", []model.Diff{{NewPath: "one/a.go"}, {NewPath: "two/b.cc"}, {NewPath: "two/b.h"}, {NewPath: "one/a_test.go"}}, []string{"one/a.go,one/a_test.go", "two/b.cc,two/b.h"}},
	} {
		test.Run(sample.name, func(test *testing.T) {
			client := &fakeGroupingClient{}
			result := groupDiffs(test.Context(), sample.files, client, "fake", groupingSkipTemplate(4, 200), 10000, nil)
			var keys []string
			for _, group := range result.groups {
				keys = append(keys, fileGroupKey(group.Diffs))
			}
			if client.called || !reflect.DeepEqual(keys, sample.want) {
				test.Fatalf("called=%t groups=%v", client.called, keys)
			}
		})
	}
}

func TestGroupingWorkload(test *testing.T) {
	for _, name := range []string{"test-parser.js", "test_parser.py", "ParserTest.java", "parser_test.go", "parser.spec.ts"} {
		info := profile(model.Diff{NewPath: name, Insertions: 100}, groupsyntax.Facts{Clean: true, Functions: 10, Branches: 5})
		if !info.test || info.work != 24 {
			test.Fatalf("unexpected test workload for %s: %+v", name, info)
		}
	}
	if info := profile(model.Diff{NewPath: "latest.go", Insertions: 100}, groupsyntax.Facts{}); info.test || info.work != 20 {
		test.Fatalf("unexpected fallback: %+v", info)
	}
	file := model.Diff{NewPath: "planner.go", Insertions: 260, Diff: "@@ -0,0 +1,260 @@", IsNew: true}
	facts := groupsyntax.Facts{Clean: true, Functions: 9, Branches: 52, Contracts: 3}
	if work := profile(file, facts).work; work != 45 {
		test.Fatalf("unexpected new file work: %d", work)
	}
	file.IsNew = false
	if work := profile(file, facts).work; work != 58 {
		test.Fatalf("unexpected modified file work: %d", work)
	}
}

func TestGroupingFullProposal(t *testing.T) {
	files := []model.Diff{{NewPath: "auth.go"}, {NewPath: "first.ts"}, {NewPath: "auth_test.go"}, {NewPath: "second.ts"}}
	for _, tc := range []struct {
		name, answer string
		want         []string
	}{
		{"combine a pair with its consumer", `{"groups":[{"label":"other","files":[3]},{"label":"feature","files":[2,1,0]}]}`, []string{"auth.go,auth_test.go,first.ts", "second.ts"}},
		{"split a pair", `{"groups":[{"label":"api","files":[1,0]},{"label":"tests","files":[3,2]}]}`, []string{"auth.go,first.ts", "auth_test.go,second.ts"}},
		{"invalid submission keeps local fallback", `{}`, []string{"auth.go,auth_test.go", "first.ts", "second.ts"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeGroupingClient{toolCalls: groupingCalls(tc.answer)}
			result := groupDiffs(t.Context(), files, client, "fake", groupingSkipTemplate(4, 200), 10000, nil)
			var got []string
			for _, g := range result.groups {
				got = append(got, fileGroupKey(g.Diffs))
			}
			if !client.called || result.usage == nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("called=%t groups=%v", client.called, got)
			}
			prompt := client.gotReq.Messages[0].ExtractText()
			if !hasAllGroupingFiles(prompt, files) || !strings.Contains(prompt, "test/source") || !strings.Contains(prompt, " work=") || strings.Contains(prompt, "Keep together") {
				t.Fatalf("unexpected prompt: %s", prompt)
			}
		})
	}
}

func TestGroupingAdaptiveDefault(t *testing.T) {
	tpl, err := template.LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		files  []model.Diff
		ask    bool
		groups int
	}{
		{"small unknown", []model.Diff{{NewPath: "a.go", Insertions: 199}, {NewPath: "b.go"}}, false, 1},
		{"ambiguous at threshold", []model.Diff{{NewPath: "a.go", Insertions: 200}, {NewPath: "b.go"}}, true, 2},
		{"connected above threshold", []model.Diff{{NewPath: "a.go", Insertions: 250}, {NewPath: "a_test.go"}}, false, 1},
		{"incomplete pair", []model.Diff{{NewPath: "a.go", Insertions: 250}, {NewPath: "a_test.go"}, {NewPath: "caller.go"}}, true, 2},
		{"overload risk", []model.Diff{{NewPath: "a.go", Insertions: 3000}, {NewPath: "a_test.go"}}, true, 1},
		{"pairs in one module", []model.Diff{{NewPath: "a.go"}, {NewPath: "a_test.go"}, {NewPath: "b.go"}, {NewPath: "b_test.go"}}, true, 2},
		{"independent pairs", []model.Diff{{NewPath: "lib/a.go"}, {NewPath: "lib/a_test.go"}, {NewPath: "cli/b.cc"}, {NewPath: "cli/b.h"}}, false, 2},
		{"cross module evidence", []model.Diff{{NewPath: "lib/a.go", Diff: "@@ -0,0 +1 @@\n+SharedAPI(OtherAPI)"}, {NewPath: "lib/a_test.go"}, {NewPath: "cli/b.cc", Diff: "@@ -0,0 +1 @@\n+SharedAPI(OtherAPI)"}, {NewPath: "cli/b.h"}}, true, 2},
		{"one complete feature", []model.Diff{{NewPath: "lib/a.go", Diff: "@@ -0,0 +1 @@\n+\"./b.go\""}, {NewPath: "lib/a_test.go"}, {NewPath: "lib/b.go"}, {NewPath: "lib/b_test.go"}}, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeGroupingClient{}
			got := groupDiffs(t.Context(), tc.files, client, "fake", *tpl, 10000, nil)
			if client.called != tc.ask || len(got.groups) != tc.groups {
				t.Fatalf("called=%t groups=%+v", client.called, got.groups)
			}
		})
	}
}

func TestGroupingHints(t *testing.T) {
	files := []model.Diff{{NewPath: "caller.go"}, {NewPath: "service.go"}, {NewPath: "service_test.go"}}
	facts := map[int]groupsyntax.Facts{0: {Clean: true, References: []string{"ChangedHandler"}}, 1: {Clean: true, Functions: 2, Branches: 1, Definitions: []string{"ChangedHandler"}}}
	a := analyzeGrouping(t.Context(), files, 0, facts)
	hints := a.hints(facts)
	tpl := groupingSkipTemplate(2, 0)
	prompt := groupingMessages(files, tpl, 0, hints)[0].ExtractText()
	if !strings.Contains(prompt, "[0] possibly references [1]: ChangedHandler") || !strings.Contains(prompt, "work=") || strings.Contains(prompt, "2/1/0") {
		t.Fatalf("unexpected prompt: %s", prompt)
	}
	base := metadataOnlyMessages(files, tpl)
	if got := groupingMessages(files, tpl, groupingPromptTokens(base), hints); !reflect.DeepEqual(got, base) {
		t.Fatalf("evidence displaced file list: %+v", got)
	}
}

func TestGroupingHardLimitsOnly(t *testing.T) {
	patch := "@@ -0,0 +1 @@\n+" + strings.Repeat("test ", 100)
	files := []model.Diff{{NewPath: "a.go", Diff: patch}, {NewPath: "b.go", Diff: patch}, {NewPath: "a_test.go", Diff: patch}, {NewPath: "b_test.go", Diff: patch}}
	for i := range files {
		files[i].Insertions = 10000
	}
	client := &fakeGroupingClient{toolCalls: groupingCalls(`{"groups":[{"label":"all","files":[3,2,1,0]}]}`)}
	tpl := groupingSkipTemplate(4, 200)
	got := groupDiffs(t.Context(), files, client, "fake", tpl, 10000, nil).groups
	if !client.called || len(got) != 1 || got[0].Label != "all" || !reflect.DeepEqual(got[0].Diffs, files) {
		t.Fatalf("work vetoed proposal: %v", got)
	}
	limit := promptOverheadTokens + 2*llm.CountTokens(patch)
	got = groupDiffs(t.Context(), files, client, "fake", tpl, limit, nil).groups
	if len(got) != 2 || fileGroupKey(got[0].Diffs) != "a.go,a_test.go" || fileGroupKey(got[1].Diffs) != "b.go,b_test.go" {
		t.Fatalf("lost pairs on hard split: %v", got)
	}
}

func TestGroupingCoordinatedMove(t *testing.T) {
	files := []model.Diff{
		{NewPath: "old.cc", Diff: "@@ -1 +0,0 @@\n-RunTask(TaskState)"},
		{NewPath: "old.h", Diff: "@@ -1 +0,0 @@\n-RunTask(TaskState)"},
		{NewPath: "new.cc", Diff: "@@ -0,0 +1 @@\n+RunTask(TaskState)"},
		{NewPath: "new.h", Diff: "@@ -0,0 +1 @@\n+RunTask(TaskState)"},
	}
	tpl := groupingSkipTemplate(2, 200)
	client := &fakeGroupingClient{}
	if result := groupDiffs(t.Context(), files, client, "fake", tpl, 10000, nil); client.called || len(result.groups) != 1 {
		t.Fatal("missed a complete move")
	}
	files = append(files, model.Diff{NewPath: "elsewhere.go"})
	groupDiffs(t.Context(), files, client, "fake", tpl, 10000, nil)
	if !client.called || !hasAllGroupingFiles(client.gotReq.Messages[0].ExtractText(), files) {
		t.Fatal("a partial move hid an unresolved file")
	}
}

func TestGroupingProposalValidation(t *testing.T) {
	files := []model.Diff{{NewPath: "a.go"}, {NewPath: "b.go"}}
	a := analyzeGrouping(t.Context(), files, 0, nil)
	for _, ids := range [][]int{{0}, {0, 0}, {-1, 1}, {1, 2}} {
		if got := a.validate([]indexGroup{{"invalid", ids}}); !reflect.DeepEqual(got, toSingleFileGroups(files)) {
			t.Fatalf("lost coverage for %v", ids)
		}
	}
	tpl := groupingSkipTemplate(2, 0)
	tpl.GroupingTask.Messages[0].Content = "no list"
	client := &fakeGroupingClient{}
	groupDiffs(t.Context(), files, client, "fake", tpl, 10000, nil)
	if client.called {
		t.Fatal("submitted an unnumbered request")
	}
}

func TestGroupingSyntaxRegistration(t *testing.T) {
	files := []model.Diff{{NewPath: "Extension.java", Insertions: 90}, {NewPath: "FirstFunction.java", Insertions: 100}, {NewPath: "SecondFunction.java", Insertions: 100}}
	facts := map[int]groupsyntax.Facts{
		0: {Clean: true, References: []string{"FirstFunction", "SecondFunction"}},
		1: {Clean: true, Definitions: []string{"FirstFunction"}},
		2: {Clean: true, Definitions: []string{"SecondFunction"}},
	}
	tpl := groupingSkipTemplate(2, 200)
	a := analyzeGrouping(t.Context(), files, 0, facts)
	if groups, ok := a.localGroups(tpl, 290); !ok || len(groups) != 1 {
		t.Fatalf("unexpected registration groups: %+v", groups)
	}
	files = append(files, model.Diff{NewPath: "unknown.json"})
	a = analyzeGrouping(t.Context(), files, 0, facts)
	if groups, ok := a.localGroups(tpl, 290); ok || len(groups) != 2 {
		t.Fatalf("unexpected partial fallback: %+v", groups)
	}
}

func TestGroupingOverflowStaysInsideProposal(t *testing.T) {
	files := make([]model.Diff, 12)
	for i := range files {
		files[i].NewPath = string(rune('a'+i)) + ".go"
	}
	files[10].NewPath = "a_test.go"
	files[11].NewPath = "b_test.go"
	a := analyzeGrouping(t.Context(), files, 0, nil)
	groups := a.validate([]indexGroup{{"separate", []int{11}}, {"oversized", []int{10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0}}})
	if len(groups) != 3 || len(groups[0].Diffs) != 10 || groups[0].Diffs[9] != files[10] || groups[1].Diffs[0] != files[9] || groups[2].Label != "separate" || groups[2].Diffs[0] != files[11] {
		t.Fatalf("bad hard split: %+v", groups)
	}
}

func TestGroupingExactFileReferences(t *testing.T) {
	for _, tc := range []struct {
		name, ref string
		targets   []string
		want      int
	}{
		{"unmatched relative", "./foo.ts", []string{"lib/foo.ts"}, -1},
		{"exact relative", "./foo.ts", []string{"lib/foo.ts", "foo.ts"}, 2},
		{"unmatched JS fallback", "./foo.js", []string{"lib/foo.ts"}, -1},
		{"exact JS fallback", "./foo.js", []string{"lib/foo.ts", "foo.ts"}, 2},
		{"unique bare name", "foo.ts", []string{"lib/foo.ts"}, 1},
		{"ambiguous bare name", "foo.ts", []string{"lib/foo.ts", "foo.ts"}, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := []model.Diff{{NewPath: "main.ts", Diff: "@@ -0,0 +1 @@\n+import { ChangedApi } from \"" + tc.ref + "\";"}}
			for _, target := range tc.targets {
				files = append(files, model.Diff{NewPath: target, Diff: "@@ -0,0 +1 @@\n+export function ChangedApi() {}"})
			}
			a := analyzeGrouping(t.Context(), files, 0, nil)
			if tc.want < 0 {
				if len(a.edges) != 0 {
					t.Fatalf("unexpected links: %+v", a.edges)
				}
				return
			}
			if len(a.edges) != 1 || a.edges[0].filePair != pair(0, tc.want) || a.edges[0].score != strongAffinity {
				t.Fatalf("unexpected links: %+v", a.edges)
			}
		})
	}
}

func TestGroupingHeaderStem(t *testing.T) {
	files := []model.Diff{{NewPath: "foo.h"}, {NewPath: "foo.cpp"}, {NewPath: "foo_test.h"}, {NewPath: "foo_test.cpp"}}
	a := analyzeGrouping(t.Context(), files, 0, nil)
	got := map[filePair]bool{}
	for _, e := range a.edges {
		got[e.filePair] = true
	}
	want := map[filePair]bool{pair(0, 1): true, pair(2, 3): true, pair(0, 2): true, pair(1, 3): true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected header or test pairs: %v", got)
	}
}

func TestGroupingExternalFanout(t *testing.T) {
	files := []model.Diff{{NewPath: "BuildBuffer.go"}}
	facts := map[int]groupsyntax.Facts{0: {Clean: true, Definitions: []string{"BuildBuffer"}, References: []string{"BuildBuffer"}}}
	for i := 1; i <= maxEvidenceFanout+1; i++ {
		files = append(files, model.Diff{NewPath: string(rune('a'+i)) + ".go"})
		facts[i] = groupsyntax.Facts{Clean: true, References: []string{"BuildBuffer"}}
		if i < maxEvidenceFanout {
			continue
		}
		got := analyzeGrouping(t.Context(), files, 0, facts).edges
		if i == maxEvidenceFanout && len(got) != i || i > maxEvidenceFanout && len(got) != 0 {
			t.Fatalf("%d external callers: %d links", i, len(got))
		}
	}
}

func TestGroupingQuotedIncludes(t *testing.T) {
	for _, tc := range []struct {
		file, code string
		targets    []string
		want       int
	}{
		{"main.c", `#include "a.h"`, []string{"a.h"}, 1},
		{"src/main.c", `#include "detail/util.h"`, []string{"detail/util.h", "src/detail/util.h"}, 2},
		{"src/main.cpp", `# include "util.h"`, []string{"util.h", "src/util.h"}, 2},
		{"src/main.cpp", `#include "detail/util.h"`, []string{"detail/util.h"}, 1},
		{"src/main.cpp", `auto name = "detail/util.h";`, []string{"detail/util.h", "src/detail/util.h"}, 1},
	} {
		files := []model.Diff{{NewPath: tc.file, Diff: "@@ -0,0 +1 @@\n+" + tc.code}}
		for _, path := range tc.targets {
			files = append(files, model.Diff{NewPath: path})
		}
		edges := analyzeGrouping(t.Context(), files, 0, nil).edges
		if len(edges) != 1 || edges[0].filePair != pair(0, tc.want) || edges[0].score != strongAffinity {
			t.Errorf("%s: unexpected links: %+v", tc.code, edges)
		}
	}
}
