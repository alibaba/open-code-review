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
		{"registration", []model.Diff{{NewPath: "modules/nodes.py", Insertions: 9000}, {NewPath: "registry.py", Diff: "@@ -0,0 +1 @@\n+  \"nodes.py\","}}, []string{"modules/nodes.py", "registry.py"}},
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

func TestGroupingTestNames(t *testing.T) {
	for _, name := range []string{"test-parser.js", "test_parser.py", "ParserTest.java", "parser_test.go", "parser.spec.ts"} {
		if !profile(name).test {
			t.Errorf("missed test file %s", name)
		}
	}
	if profile("latest.go").test {
		t.Fatal("mistook latest.go for a test")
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
			if !hasAllGroupingFiles(prompt, files) || !strings.Contains(prompt, "test/source") || strings.Contains(prompt, "Keep together") {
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
		{"direct reference above threshold", []model.Diff{{NewPath: "main.c", Insertions: 250, Diff: "@@ -0,0 +1 @@\n+#include \"client.h\""}, {NewPath: "client.h"}}, false, 1},
		{"incomplete pair", []model.Diff{{NewPath: "a.go", Insertions: 250}, {NewPath: "a_test.go"}, {NewPath: "caller.go"}}, true, 2},
		{"large direct pair", []model.Diff{{NewPath: "a.go", Insertions: 3000}, {NewPath: "a_test.go"}}, false, 1},
		{"pairs in one module", []model.Diff{{NewPath: "a.go"}, {NewPath: "a_test.go"}, {NewPath: "b.go"}, {NewPath: "b_test.go"}}, true, 2},
		{"independent pairs", []model.Diff{{NewPath: "lib/a.go", Insertions: 3000}, {NewPath: "lib/a_test.go"}, {NewPath: "cli/b.cc"}, {NewPath: "cli/b.h"}}, false, 2},
		{"cross module evidence", []model.Diff{{NewPath: "lib/a.go", Diff: "@@ -0,0 +1 @@\n+SharedAPI(OtherAPI)"}, {NewPath: "lib/a_test.go"}, {NewPath: "cli/b.cc", Diff: "@@ -0,0 +1 @@\n+SharedAPI(OtherAPI)"}, {NewPath: "cli/b.h"}}, true, 2},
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

func TestGroupingLinkedPairs(t *testing.T) {
	files := []model.Diff{
		{NewPath: "lib/view.cpp", Diff: "@@ -0,0 +1 @@\n+#include \"util.h\"", Insertions: 1},
		{NewPath: "lib/view.h"},
		{NewPath: "lib/util.cpp"},
		{NewPath: "lib/util.h"},
	}
	tpl := groupingSkipTemplate(2, 200)
	client := &fakeGroupingClient{toolCalls: groupingCalls(`{"groups":[{"label":"a","files":[0,1]},{"label":"b","files":[2,3]}]}`)}
	got := groupDiffs(t.Context(), files, client, "fake", tpl, 10000, nil).groups
	if !client.called || !hasAllGroupingFiles(client.gotReq.Messages[0].ExtractText(), files) {
		t.Fatal("linked pairs must be considered together by the model")
	}
	if len(got) != 2 || !reflect.DeepEqual(got[0].Diffs, files[:2]) || !reflect.DeepEqual(got[1].Diffs, files[2:]) {
		t.Fatalf("a cross-pair link overrode the submitted groups: %+v", got)
	}
	client = &fakeGroupingClient{}
	got = groupDiffs(t.Context(), files, client, "fake", tpl, 10000, nil).groups
	if !client.called || len(got) != 1 || !reflect.DeepEqual(got[0].Diffs, files) {
		t.Fatalf("lost the local fallback: %+v", got)
	}
}

func TestGroupingHints(t *testing.T) {
	files := []model.Diff{{NewPath: "caller.go"}, {NewPath: "service.go"}, {NewPath: "service_test.go"}}
	facts := map[int]groupsyntax.Facts{0: {Clean: true, References: []string{"ChangedHandler"}}, 1: {Clean: true, Definitions: []string{"ChangedHandler"}}}
	a := analyzeGrouping(t.Context(), files, 0, facts)
	hints := a.hints(facts)
	tpl := groupingSkipTemplate(2, 0)
	prompt := groupingMessages(files, tpl, 0, hints)[0].ExtractText()
	want := buildFileList(files) + evidenceHeader + "- [1] forms a test/source pair with [2]\n- [0] possibly references [1]: ChangedHandler"
	if prompt != want {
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
		t.Fatalf("unexpected split of a large proposal: %v", got)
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
	files[0].Deletions = 250
	client := &fakeGroupingClient{}
	pair := []model.Diff{files[0], files[2]}
	if result := groupDiffs(t.Context(), pair, client, "fake", tpl, 10000, nil); !client.called || len(result.groups) != 2 {
		t.Fatal("a possible move alone must not merge files")
	}
	if !strings.Contains(client.gotReq.Messages[0].ExtractText(), "[0 -> 1] Possible migration: RunTask, TaskState") {
		t.Fatal("missing migration hint")
	}
	client = &fakeGroupingClient{}
	result := groupDiffs(t.Context(), files, client, "fake", tpl, 10000, nil)
	if !client.called || !hasAllGroupingFiles(client.gotReq.Messages[0].ExtractText(), files) {
		t.Fatal("a multi-source move needs the complete file list")
	}
	if len(result.groups) != 2 || fileGroupKey(result.groups[0].Diffs) != "old.cc,old.h" || fileGroupKey(result.groups[1].Diffs) != "new.cc,new.h" {
		t.Fatalf("lost header pairs on fallback: %+v", result.groups)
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
	files := []model.Diff{
		{NewPath: "Extension.java", Insertions: 90, Diff: "@@ -0,0 +1 @@\n+Register(FirstFunction.class, SecondFunction.class, ConfigKey);"},
		{NewPath: "FirstFunction.java", Insertions: 100, Diff: "@@ -0,0 +1 @@\n+class FirstFunction implements ConfigKey {}"},
		{NewPath: "SecondFunction.java", Insertions: 100, Diff: "@@ -0,0 +1 @@\n+class SecondFunction implements ConfigKey {}"},
	}
	facts := map[int]groupsyntax.Facts{
		0: {Clean: true, References: []string{"FirstFunction", "SecondFunction", "ConfigKey"}},
		1: {Clean: true, Definitions: []string{"FirstFunction"}, References: []string{"ConfigKey"}},
		2: {Clean: true, Definitions: []string{"SecondFunction"}, References: []string{"ConfigKey"}},
	}
	tpl := groupingSkipTemplate(2, 200)
	a := analyzeGrouping(t.Context(), files, 0, facts)
	if groups, ok := a.localGroups(tpl, 290); ok || len(groups) != 1 {
		t.Fatalf("a multi-file dependency should only be a fallback: %+v", groups)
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

func TestGroupingModuleReferences(t *testing.T) {
	for _, code := range []string{`import "./foo.js";`, `export { x } from './foo.js';`, `const x = require('./foo.js');`, `await import("./foo.js");`} {
		files := []model.Diff{{NewPath: "src/main.js", Diff: "@@ -0,0 +1 @@\n+" + code}, {NewPath: "src/foo.js"}}
		groups, certain := analyzeGrouping(t.Context(), files, 0, nil).localGroups(groupingSkipTemplate(2, 200), 200)
		if !certain || len(groups) != 1 {
			t.Errorf("missed relative import %s", code)
		}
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

func TestGroupingFileMentionsAreHints(t *testing.T) {
	for _, tc := range []struct{ file, code, target string }{
		{"a/reader.go", `os.ReadFile("config.json")`, "b/config.json"},
		{"a/reader.go", `os.ReadFile("./config.json")`, "a/config.json"},
		{"src/main.cpp", `auto name = "detail/util.h";`, "detail/util.h"},
		{"src/main.cpp", `#include "detail/util.h"`, "detail/util.h"},
		{"src/main.cpp", `#include "util.h"`, "lib/util.h"},
		{"main.ts", `import { ChangedApi } from "foo.ts";`, "lib/foo.ts"},
		{"main.ts", `const path = "./foo.ts";`, "foo.ts"},
		{"main.ts", `const path = require("./foo.ts" + suffix);`, "foo.ts"},
		{"main.ts", `import "./other.ts"; const path = "./foo.ts";`, "foo.ts"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			files := []model.Diff{{NewPath: tc.file, Insertions: 200, Diff: "@@ -0,0 +1 @@\n+" + tc.code}, {NewPath: tc.target}}
			client := &fakeGroupingClient{}
			got := groupDiffs(t.Context(), files, client, "fake", groupingSkipTemplate(2, 200), 10000, nil)
			if !client.called || len(got.groups) != 2 || !strings.Contains(client.gotReq.Messages[0].ExtractText(), "[0] mentions a file matching [1]") {
				t.Fatalf("a file mention should inform the model, not merge files: %+v", got.groups)
			}
		})
	}
}

func TestGroupingSymbolEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, dir, symbol, extra string
		strong, hint             bool
	}{
		{"generic name", "b", "Request", "", false, false},
		{"generic with overlap", "a", "Request", "ExtraName", false, false},
		{"different directories", "b", "BuildClient", "ExtraName", false, true},
		{"matching stem alone", "a", "BuildClient", "", false, true},
		{"generic overlap", "a", "BuildClient", "Request", false, true},
		{"corroborated", "a", "BuildClient", "ExtraName", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			patch := "@@ -0,0 +1 @@\n+" + tc.symbol + " " + tc.extra
			files := []model.Diff{{NewPath: "a/" + tc.symbol + ".java", Diff: patch}, {NewPath: tc.dir + "/Client.java", Diff: patch}}
			facts := map[int]groupsyntax.Facts{0: {Clean: true, Definitions: []string{tc.symbol}}, 1: {Clean: true, References: []string{tc.symbol}}}
			a := analyzeGrouping(t.Context(), files, 10000, facts)
			groups, certain := a.localGroups(groupingSkipTemplate(2, 200), 200)
			hints := strings.Join(a.hints(facts), "\n")
			if certain != tc.strong || (len(groups) == 1) != tc.strong || strings.Contains(hints, "possibly references [0]: "+tc.symbol) != tc.hint {
				t.Fatalf("unexpected evidence: groups=%v certain=%t hints=%s", groups, certain, hints)
			}
		})
	}
}
