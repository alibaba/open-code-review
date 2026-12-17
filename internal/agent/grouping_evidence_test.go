// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/groupsyntax"
	"github.com/alibaba/open-code-review/internal/model"
)

func TestChangedNames(test *testing.T) {
	patch := `diff --git a/HeaderName b/HeaderName
--- a/HeaderName
+++ b/HeaderName
@@ -1,3 +1,4 @@ ParentName
 ContextName()
-old_api(SharedName)
+newAPI(SharedName) // CommentName
-return removed()
+return result("SecretName")
+# IgnoreMe
@@ -7 +8,2 @@
-ignored = 'HiddenValue'
+result(123)
+/* FakeName */`
	want := map[string]changeSide{
		"old_api": removedSide, "newAPI": addedSide, "SharedName": addedSide | removedSide,
		"removed": removedSide, "result": addedSide,
	}
	got := changedNames(patch)
	if !reflect.DeepEqual(got, want) {
		test.Fatalf("changed names: %v, want %v", got, want)
	}
	if names := changedNames("@@ -1 +1 @@\n+" + strings.Repeat("A", 4097)); len(names) != 0 {
		test.Fatal("oversized line was scanned")
	}
	var many strings.Builder
	many.WriteString("@@ -0,0 +1,600 @@\n")
	for index := range maxEvidenceNames + 1 {
		fmt.Fprintf(&many, "+Name%d\n", index)
	}
	if got := len(changedNames(many.String())); got != maxEvidenceNames {
		test.Fatalf("name limit: %d", got)
	}
}

func evidenceDiffs() []model.Diff {
	return []model.Diff{
		{NewPath: "caller.go", Diff: "@@ -1 +1 @@\n-OldAPI(SharedName)\n+NewAPI(SharedName, ExtraName)"},
		{NewPath: "other.go", Diff: "@@ -0,0 +1 @@\n+Unrelated()"},
		{NewPath: "impl.go", Diff: "@@ -1 +1 @@\n-OldAPI(SharedName)\n+NewAPI(SharedName, ExtraName)"},
		{NewPath: "test.go", Diff: "@@ -1 +1 @@\n-SharedName\n+TestName"},
	}
}

func TestGroupingEvidence(test *testing.T) {
	rows := sharedChanges(namePostings(test.Context(), evidenceDiffs()))
	if len(rows) != 3 || len(rows[0].names) != 2 || rows[0].pattern != " +0 +2" || rows[1].pattern != " -0 -2" || rows[2].pattern != " ~0 ~2 -3" {
		test.Fatalf("unexpected internal patterns: %+v", rows)
	}
	unchanged := model.Diff{Diff: "@@ -1 +1 @@\n-OldAPI(1)\n+OldAPI(2)"}
	if len(sharedChanges(namePostings(test.Context(), []model.Diff{unchanged, unchanged}))) != 0 {
		test.Fatal("unchanged name generated evidence")
	}
	file := evidenceDiffs()[0]
	for _, exclude := range []model.Diff{{IsBinary: true, Diff: file.Diff}, {IsDeleted: true, Diff: file.Diff}, {Diff: file.Diff + strings.Repeat(" ", maxEvidenceFileBytes)}, {NewFileContent: file.Diff}} {
		if len(sharedChanges(namePostings(test.Context(), []model.Diff{file, exclude}))) != 0 {
			test.Fatal("excluded file generated evidence")
		}
	}
}

func TestGroupingEvidenceLimits(test *testing.T) {
	changes := func(diffs []model.Diff) []sharedChange {
		return sharedChanges(namePostings(test.Context(), diffs))
	}
	diffs := make([]model.Diff, maxEvidenceFiles+1)
	for index := range diffs {
		diffs[index].Diff = fmt.Sprintf("@@ -1 +1 @@\n+CommonName Name%d", index/2)
	}
	if got := changes(diffs); len(got) != 0 {
		test.Fatal("oversized file list was processed")
	}
	rows := changes(diffs[:maxEvidenceFiles])
	if len(rows) != maxEvidenceRows || rows[0].pattern != " +0 +1" || len(rows[0].names) != 1 {
		test.Fatalf("unexpected capped rows: %v", rows)
	}
	for index := range maxEvidenceFanout + 1 {
		diffs[index].Diff = "@@ -1 +1 @@\n+CommonName"
	}
	if got := changes(diffs[:maxEvidenceFanout+1]); len(got) != 0 {
		test.Fatal("high-fanout name was truncated into an apparent match")
	}
	large := strings.Repeat("a", maxEvidenceFileBytes)
	for index := range maxEvidenceBytes / maxEvidenceFileBytes {
		diffs[index+2].Diff = large
	}
	if got := changes(diffs[:maxEvidenceFiles]); len(got) != 0 {
		test.Fatal("partial results were used after exceeding the byte limit")
	}
}

func TestGroupingEvidenceDefault(test *testing.T) {
	tpl, err := template.LoadDefault()
	if err != nil {
		test.Fatal(err)
	}
	diffs := evidenceDiffs()
	legacy := metadataOnlyMessages(diffs, *tpl)
	client := &fakeGroupingClient{toolCalls: groupingCalls(`{"groups":[{"label":"change","files":[0,2]}]}`)}
	result := groupDiffs(test.Context(), diffs, client, "fake", *tpl, 10000, nil)
	if len(result.groups) != 3 || len(result.groups[0].Diffs) != 2 || result.usage.TotalTokens != 100 {
		test.Fatalf("unexpected dispatch: %+v", result)
	}
	messages := client.gotReq.Messages
	if !reflect.DeepEqual(messages[0], legacy[0]) || !strings.Contains(messages[1].ExtractText(), evidenceHeader) {
		test.Fatal("only the user message should gain evidence")
	}
	if !strings.Contains(messages[1].ExtractText(), groupingToolName) || !strings.Contains(messages[0].ExtractText(), groupingToolName) {
		test.Fatal("missing grouping tool instruction")
	}
	hints := analyzeGrouping(test.Context(), diffs, 10000, nil).hints(nil)
	if got := groupingMessages(diffs, *tpl, groupingPromptTokens(legacy), hints); !reflect.DeepEqual(got, legacy) {
		test.Fatal("optional evidence displaced the file list")
	}
	client = &fakeGroupingClient{}
	groupDiffs(test.Context(), diffs[:3], client, "fake", *tpl, 10000, nil)
	if client.called {
		test.Fatal("evidence triggered a grouping request below threshold")
	}
	ctx, cancel := context.WithCancel(test.Context())
	cancel()
	groupDiffs(ctx, diffs, client, "fake", *tpl, 10000, nil)
	if client.called {
		test.Fatal("canceled grouping reached the provider")
	}
	if got := groupingMessages(diffs[:2], *tpl, 10000, analyzeGrouping(test.Context(), diffs[:2], 10000, nil).hints(nil)); strings.Contains(got[1].ExtractText(), evidenceHeader) {
		test.Fatal("unrelated changes generated evidence")
	}
}

func TestGroupingNameLimitUpdatesSides(t *testing.T) {
	var patch strings.Builder
	fmt.Fprintf(&patch, "@@ -1,%d +1,3 @@\n", maxEvidenceNames)
	for i := range maxEvidenceNames {
		fmt.Fprintf(&patch, "-Name%d\n", i)
	}
	fmt.Fprintf(&patch, "+OverflowName\n+Name0\n+Name%d", maxEvidenceNames-1)
	names := changedNames(patch.String())
	if len(names) != maxEvidenceNames || names["OverflowName"] != 0 || names["Name0"] != addedSide|removedSide || names[fmt.Sprintf("Name%d", maxEvidenceNames-1)] != addedSide|removedSide {
		t.Fatal("the name cap lost changes to previously indexed names")
	}
}

func TestGroupingTextAloneCannotEstablishMove(t *testing.T) {
	for _, tc := range []struct {
		name, ext, source string
		mixed             bool
	}{
		{"multiline import", ".ts", "import {\n  FooClient,\n  BarClient,\n} from 'module'", false},
		{"partial import list", ".ts", "  FooClient,\n  BarClient,", false},
		{"block comment", ".go", "/*\nFooClient BarClient\n*/", false},
		{"block comment with call", ".go", "/*\nFooClient(BarClient)\n*/", false},
		{"import only", ".py", "from common_utils import HelperClass", false},
		{"one non-import symbol", ".py", "from common_utils import HelperClass\nRunTask()", false},
		{"mixed directions", ".go", "RunTask(TaskState)", true},
		{"prose", ".md", "Fixed Windows support", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines := strings.Count(tc.source, "\n") + 1
			files := []model.Diff{
				{NewPath: "old" + tc.ext, Diff: fmt.Sprintf("@@ -1,%d +0,0 @@\n-", lines) + strings.ReplaceAll(tc.source, "\n", "\n-")},
				{NewPath: "new" + tc.ext, Diff: fmt.Sprintf("@@ -0,0 +1,%d @@\n+", lines) + strings.ReplaceAll(tc.source, "\n", "\n+")},
			}
			if tc.mixed {
				files = append(files, model.Diff{NewPath: "caller.go", Diff: "@@ -1 +1 @@\n-RunTask(TaskState, 1)\n+RunTask(TaskState, 2)"})
			}
			a := analyzeGrouping(t.Context(), files, 0, nil)
			if _, certain := a.localGroups(groupingSkipTemplate(0, 0), 10); certain {
				t.Fatal("weak textual evidence resolved the entire partition")
			}
		})
	}
}

func TestGroupingDocstringMove(t *testing.T) {
	files := []model.Diff{
		{NewPath: "old.py", Diff: "@@ -20 +19,0 @@\n-BuildClient(DefaultOptions)"},
		{NewPath: "new.py", Diff: "@@ -19,0 +20 @@\n+BuildClient(DefaultOptions)"},
	}
	for _, facts := range []map[int]groupsyntax.Facts{nil, {1: {Clean: true}}} {
		a := analyzeGrouping(t.Context(), files, 0, facts)
		if groups, certain := a.localGroups(groupingSkipTemplate(2, 200), 200); certain || len(groups) != 2 {
			t.Fatal("a possible move inside a string decided the partition")
		}
		hints := strings.Join(a.hints(facts), "\n")
		if strings.Contains(hints, "Possible migration") != (facts == nil) {
			t.Fatalf("unexpected hints: %q", hints)
		}
	}
}

func TestGroupingTruncatedSyntaxUsesDiff(t *testing.T) {
	var calls strings.Builder
	for i := range 128 {
		fmt.Fprintf(&calls, "Call%d();", i)
	}
	source := "package demo\nfunc Run() {" + calls.String() + "BuildClient() }"
	files := []model.Diff{
		{NewPath: "reader.go", NewFileContent: source, Diff: "@@ -0,0 +1,2 @@\n+" + strings.ReplaceAll(source, "\n", "\n+")},
		{NewPath: "client.go", NewFileContent: "package demo\nfunc BuildClient() {}", Diff: "@@ -0,0 +1,2 @@\n+package demo\n+func BuildClient() {}"},
	}
	facts := groupsyntax.Extract(t.Context(), files)
	hints := analyzeGrouping(t.Context(), files, 0, facts).hints(facts)
	if !strings.Contains(strings.Join(hints, "\n"), "[0, 1] Added: BuildClient") {
		t.Fatalf("lost a shared name to incomplete syntax: %v", hints)
	}
}
