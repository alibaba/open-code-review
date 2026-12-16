// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"reflect"
	"strings"
	"testing"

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
		{"two fixed pairs", []model.Diff{{NewPath: "a.go"}, {NewPath: "b.go"}, {NewPath: "b_test.go"}, {NewPath: "a_test.go"}}, []string{"a.go,a_test.go", "b.go,b_test.go"}},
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

func TestGroupingCandidatesAndFallback(test *testing.T) {
	files := []model.Diff{{NewPath: "auth.go"}, {NewPath: "first.ts"}, {NewPath: "auth_test.go"}, {NewPath: "second.ts"}}
	for _, valid := range []bool{true, false} {
		client := &fakeGroupingClient{}
		want := 3
		if valid {
			client.toolCalls = groupingCalls(`{"groups":[{"label":"pair","files":[1,0]}]}`)
			want = 2
		}
		result := groupDiffs(test.Context(), files, client, "fake", groupingSkipTemplate(4, 200), 10000, nil)
		if !client.called || result.usage == nil || len(result.groups) != want || fileGroupKey(result.groups[0].Diffs) != "auth.go,auth_test.go" {
			test.Fatalf("lost fixed pair: %+v", result)
		}
		prompt := client.gotReq.Messages[0].ExtractText()
		if strings.Contains(prompt, "auth") || !strings.Contains(prompt, "[0]") || !strings.Contains(prompt, "first.ts") || !strings.Contains(prompt, "[1]") || !strings.Contains(prompt, "second.ts") {
			test.Fatalf("unexpected candidate mapping: %s", prompt)
		}
	}
	client := &fakeGroupingClient{}
	result := groupDiffs(test.Context(), files, client, "fake", groupingSkipTemplate(4, 200), 1, nil)
	if client.called || len(result.groups) != 4 {
		test.Fatal("exceeded hard budget")
	}
}

func TestGroupingFixedClusterConflict(test *testing.T) {
	files := []model.Diff{{NewPath: "service.go"}, {NewPath: "service_test.go"}, {NewPath: "client.go"}}
	facts := map[int]groupsyntax.Facts{0: {Clean: true, Definitions: []string{"ChangedHandler"}}, 2: {Clean: true, References: []string{"ChangedHandler"}}}
	plan := newReviewPlan(test.Context(), files, 0, facts)
	ids := plan.candidates()
	_, hints := plan.request(ids)
	if !strings.Contains(hints.fixed, "Keep together: 0 1") || !strings.Contains(hints.optional, "definition/reference: 0 2") || strings.Contains(hints.optional, "ChangedHandler") {
		test.Fatalf("unexpected hints: %+v", hints)
	}
	if plan.apply(ids, []indexGroup{{"first", []int{0, 2}}, {"second", []int{1}}}) || len(plan.groups()) != 2 {
		test.Fatal("model broke a fixed cluster")
	}
	if !plan.apply(ids, []indexGroup{{"all", []int{0, 1, 2}}}) || len(plan.groups()) != 1 {
		test.Fatal("rejected consistent submission")
	}
}

func TestGroupingBalancedSplit(test *testing.T) {
	patch := "@@ -0,0 +1 @@\n+" + strings.Repeat("test ", 100)
	files := []model.Diff{{NewPath: "a.go", Diff: patch}, {NewPath: "b.go", Diff: patch}, {NewPath: "a_test.go", Diff: patch}, {NewPath: "b_test.go", Diff: patch}}
	limit := promptOverheadTokens + 2*llm.CountTokens(patch)
	for _, budget := range []int{limit, 0} {
		if budget == 0 {
			for index := range files {
				files[index].Insertions = 400
			}
		}
		plan := newReviewPlan(test.Context(), files, budget, nil)
		ids := []int{0, 1, 2, 3}
		plan.apply(ids, []indexGroup{{"all", ids}})
		groups := plan.groups()
		if len(groups) != 2 || fileGroupKey(groups[0].Diffs) != "a.go,a_test.go" || fileGroupKey(groups[1].Diffs) != "b.go,b_test.go" {
			test.Fatalf("lost related pairs: %v", groups)
		}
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

func TestGroupingCompetingLinks(test *testing.T) {
	files := []model.Diff{
		{NewPath: "unrelated.go", Insertions: 10000},
		{NewPath: "Source.go", Insertions: 3600},
		{NewPath: "Consumer.go", Insertions: 3600},
		{NewPath: "Parser.go", Insertions: 3600},
	}
	facts := map[int]groupsyntax.Facts{
		1: {Clean: true, Definitions: []string{"Source"}},
		2: {Clean: true, References: []string{"Source", "Parser"}},
		3: {Clean: true, Definitions: []string{"Parser"}},
	}
	plan := newReviewPlan(test.Context(), files, 0, facts)
	ids := plan.candidates()
	if !reflect.DeepEqual(ids, []int{1, 2, 3}) || plan.owners[1] != plan.owners[2] || plan.owners[2] == plan.owners[3] {
		test.Fatalf("lost local fallback or competing links: %v", ids)
	}
	_, hints := plan.request(ids)
	if hints.fixed != "" || !strings.Contains(hints.optional, "Strong link: 0 1") || !strings.Contains(hints.optional, "Strong link: 1 2") || !strings.Contains(hints.optional, "2:60") {
		test.Fatalf("missing local conflict hints: %+v", hints)
	}
	if !plan.apply(ids, []indexGroup{{"first", []int{0}}, {"alternative", []int{1, 2}}}) || plan.owners[1] == plan.owners[2] || plan.owners[2] != plan.owners[3] {
		test.Fatal("failed to select alternative strong pair")
	}
	plan = newReviewPlan(test.Context(), files, promptOverheadTokens-1, facts)
	if len(plan.candidates()) != 0 || len(plan.groups()) != 4 {
		test.Fatal("conflict overrode hard limit")
	}
	plan = newReviewPlan(test.Context(), files, 0, facts)
	plan.apply(plan.candidates(), []indexGroup{{"all", []int{0, 1, 2}}})
	if len(plan.groups()) != 3 || plan.owners[1] != plan.owners[2] {
		test.Fatal("an oversized proposal should preserve the local pair")
	}
	files[2].NewPath = "Source_test.go"
	plan = newReviewPlan(test.Context(), files, 0, facts)
	if len(plan.candidates()) != 0 || plan.owners[1] != plan.owners[2] {
		test.Fatal("a competing syntax link must not unlock a matching test pair")
	}
}

func TestGroupingLocalReferencePriority(test *testing.T) {
	files := []model.Diff{
		{NewPath: "entry/main.go", Insertions: 2500},
		{NewPath: "syntax/native.go", Insertions: 2500},
		{NewPath: "syntax/worker.go", Insertions: 2500},
	}
	facts := map[int]groupsyntax.Facts{
		0: {Clean: true, References: []string{"InitWorker"}},
		1: {Clean: true, References: []string{"Facts"}},
		2: {Clean: true, Definitions: []string{"InitWorker", "Facts"}},
	}
	plan := newReviewPlan(test.Context(), files, 0, facts)
	plan.apply(plan.candidates(), []indexGroup{{"all", []int{0, 1, 2}}})
	if len(plan.groups()) != 2 || plan.owners[1] != plan.owners[2] {
		test.Fatal("an equal-score cross-directory reference displaced a local dependency")
	}
}

func TestGroupingOptionalHintBudget(test *testing.T) {
	files := []model.Diff{{NewPath: "a.go"}, {NewPath: "a_test.go"}, {NewPath: "client.go"}}
	tpl := groupingSkipTemplate(3, 0)
	hints := groupingHints{fixed: "\nKeep together: 0 1"}
	base := groupingMessages(test.Context(), files, tpl, 0, hints)
	hints.optional = "\nPossible definition/reference: 0 2"
	got := groupingMessages(test.Context(), files, tpl, groupingPromptTokens(base), hints)
	if !reflect.DeepEqual(base, got) || !strings.Contains(got[0].ExtractText(), hints.fixed) {
		test.Fatal("budget fallback must remove optional hints but preserve fixed constraints")
	}
}
