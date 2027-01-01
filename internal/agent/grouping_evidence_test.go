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
	"github.com/alibaba/open-code-review/internal/model"
)

func namePostings(ctx context.Context, diffs []model.Diff) map[string][]nameOccurrence {
	postings, _ := indexChangedSymbols(ctx, diffs)
	return postings
}

func changedNames(patch string) map[string]changeSide {
	names := make(map[string]changeSide)
	symbols, _ := changedSymbols(patch, ".go")
	for name, occ := range symbols {
		names[name] = occ.side
	}
	return names
}

func TestGroupingMultilineBoundaries(test *testing.T) {
	for _, sample := range []struct {
		name, path, patch string
	}{
		{"quoted delimiter", "main.go", "@@ -0,0 +1,2 @@\n+var pattern = \"assets/*\"\n+func ReadRecord() {}"},
		{"escaped quote", "main.go", "@@ -0,0 +1,2 @@\n+var pattern = \"\\\"/*\"\n+func ReadRecord() {}"},
		{"line comment", "main.go", "@@ -0,0 +1,2 @@\n+// Example: ` or /*\n+func ReadRecord() {}"},
		{"python comment", "main.py", "@@ -0,0 +1,2 @@\n+# Example: '''\n+def ReadRecord(): pass"},
		{"php comment", "main.php", "@@ -0,0 +1,2 @@\n+# Example: /*\n+function ReadRecord() {}"},
		{"php attribute", "main.php", "@@ -0,0 +1,4 @@\n+#[Example] /*\n+HiddenCall()\n+*/\n+function ReadRecord() {}"},
		{"rust lifetime", "main.rs", "@@ -0,0 +1,4 @@\n+fn inspect(text: &'static str) { /*\n+HiddenCall()\n+*/ }\n+fn ReadRecord() {}"},
		{"rust lifetime and apostrophe", "main.rs", "@@ -0,0 +1,4 @@\n+fn inspect(text: &'static str) { /* don't run\n+HiddenCall()\n+*/ }\n+fn ReadRecord() {}"},
		{"escaped slash", "main.js", "@@ -0,0 +1,4 @@\n+const slash = /\\//; /*\n+HiddenCall()\n+*/\n+function ReadRecord() {}"},
		{"quotes in regex", "main.ts", "@@ -0,0 +1,4 @@\n+const quotes = /['\"]/g; /* don't run\n+HiddenCall()\n+*/\n+function ReadRecord() {}"},
		{"negated regex", "main.ts", "@@ -0,0 +1,2 @@\n+const valid = !/[/*]/.test(name);\n+function ReadRecord() {}"},
		{"escaped backtick", "main.js", "@@ -0,0 +1,2 @@\n+const text = `a\\`b`;\n+function ReadRecord() {}"},
		{"raw backslash", "main.go", "@@ -0,0 +1,2 @@\n+var text = `a\\`\n+func ReadRecord() {}"},
		{"raw string end after gap", "main.go", "@@ -1 +1,2 @@\n var text = `\n+HiddenCall()\n@@ -20 +21,2 @@\n `\n+func ReadRecord() {}"},
		{"hunk gap", "main.go", "@@ -0,0 +1,2 @@\n+/*\n+HiddenCall()\n@@ -20,0 +23 @@\n+func ReadRecord() {}"},
		{"adjacent hunks", "main.go", "@@ -0,0 +1 @@\n+/*\n@@ -0,0 +2,3 @@\n+HiddenCall()\n+*/\n+func ReadRecord() {}"},
		{"block after string", "main.go", "@@ -0,0 +1,4 @@\n+var pattern = \"//\" /*\n+HiddenCall()\n+// */\n+func ReadRecord() {}"},
	} {
		test.Run(sample.name, func(test *testing.T) {
			postings := namePostings(test.Context(), []model.Diff{{NewPath: sample.path, Diff: sample.patch}})
			if len(postings["ReadRecord"]) != 1 || !postings["ReadRecord"][0].defines || len(postings["HiddenCall"]) != 0 {
				test.Fatalf("bad multiline evidence: %v", postings)
			}
		})
	}
}

func TestGroupingRemovedEvidenceAfterGap(test *testing.T) {
	patch := "@@ -1,2 +0,0 @@\n-/*\n-HiddenCall()\n@@ -30 +27,0 @@\n-RemovedCall()"
	if got := changedNames(patch); !reflect.DeepEqual(got, map[string]changeSide{"RemovedCall": removedSide}) {
		test.Fatalf("unexpected removed names: %v", got)
	}
}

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
	unchanged := model.Diff{NewPath: "handler.go", Diff: "@@ -1 +1 @@\n-OldAPI(1)\n+OldAPI(2)"}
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
		diffs[index].NewPath = fmt.Sprintf("file%d.go", index)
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

func TestCanReuseSeparatelyRequiresCompleteEvidence(t *testing.T) {
	first := model.Diff{NewPath: "one.go", Diff: "@@ -0,0 +1 @@\n+SharedName()"}
	second := model.Diff{NewPath: "two.go", Diff: "@@ -0,0 +1 @@\n+UniqueName()"}
	var many strings.Builder
	fmt.Fprintf(&many, "@@ -0,0 +1,%d @@\n", maxEvidenceNames+1)
	for i := range maxEvidenceNames {
		fmt.Fprintf(&many, "+Name%d\n", i)
	}
	many.WriteString("+SharedName()")
	for _, tc := range []struct {
		name string
		file model.Diff
	}{
		{"binary", model.Diff{NewPath: "two.go", Diff: second.Diff, IsBinary: true}},
		{"deleted", model.Diff{NewPath: "two.go", Diff: second.Diff, IsDeleted: true}},
		{"unsupported file", model.Diff{NewPath: "two.json", Diff: second.Diff}},
		{"oversized patch", model.Diff{NewPath: "two.go", Diff: second.Diff + strings.Repeat(" ", maxEvidenceFileBytes)}},
		{"oversized line", model.Diff{NewPath: "two.go", Diff: second.Diff + strings.Repeat(" ", 4097)}},
		{"truncated symbols", model.Diff{NewPath: "two.go", Diff: many.String()}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := analyzeGrouping(t.Context(), []model.Diff{first, tc.file}, 0, nil)
			if a.canReuseSeparately(a.singletons()) {
				t.Fatal("accepted incomplete symbol evidence")
			}
		})
	}

	// The last occurrence crosses groups but falls beyond the fanout cap.
	files := make([]model.Diff, maxEvidenceFanout+2)
	for i := range files {
		files[i] = model.Diff{NewPath: fmt.Sprintf("file%d.go", i), Diff: fmt.Sprintf("@@ -0,0 +1 @@\n+SharedName(Name%d)", i)}
	}
	a := analyzeGrouping(t.Context(), files, 0, nil)
	p := a.singletons()
	for i := 1; i <= maxEvidenceFanout; i++ {
		p[i] = p[0]
	}
	if a.canReuseSeparately(p) {
		t.Fatal("accepted truncated fanout")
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
	hints := analyzeGrouping(test.Context(), diffs, 10000, nil).hints()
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
	if got := groupingMessages(diffs[:2], *tpl, 10000, analyzeGrouping(test.Context(), diffs[:2], 10000, nil).hints()); strings.Contains(got[1].ExtractText(), evidenceHeader) {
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
	a := analyzeGrouping(t.Context(), files, 0, nil)
	if groups, certain := a.localGroups(groupingSkipTemplate(2, 200), 200); certain || len(groups) != 2 {
		t.Fatal("a possible move inside a string decided the partition")
	}
	if !strings.Contains(strings.Join(a.hints(), "\n"), "Possible migration") {
		t.Fatal("expected a tentative migration hint")
	}
}
