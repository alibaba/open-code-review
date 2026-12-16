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
	if got := changedNames(patch); !reflect.DeepEqual(got, want) {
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
	diffs := evidenceDiffs()
	unchanged := model.Diff{Diff: "@@ -1 +1 @@\n-OldAPI(1)\n+OldAPI(2)"}
	if got := groupingEvidence(test.Context(), []model.Diff{unchanged, unchanged}); got != "" {
		test.Fatalf("unchanged name generated evidence: %q", got)
	}
	want := evidenceHeader + "2: +0 +2\n1: -0 -2\n1: ~0 ~2 -3\n"
	for range 10 {
		if got := groupingEvidence(test.Context(), diffs); got != want {
			test.Fatalf("evidence: %q, want %q", got, want)
		}
	}
	for _, exclude := range []model.Diff{
		{IsBinary: true, Diff: diffs[0].Diff},
		{IsDeleted: true, Diff: diffs[0].Diff},
		{Diff: diffs[0].Diff + strings.Repeat(" ", maxEvidenceFileBytes)},
		{NewFileContent: diffs[0].Diff},
	} {
		if got := groupingEvidence(test.Context(), []model.Diff{diffs[0], exclude}); got != "" {
			test.Fatalf("unexpected evidence: %q", got)
		}
	}
}

func TestGroupingEvidenceLimits(test *testing.T) {
	diffs := make([]model.Diff, maxEvidenceFiles+1)
	for index := range diffs {
		diffs[index].Diff = fmt.Sprintf("@@ -1 +1 @@\n+CommonName Name%d", index/2)
	}
	if got := sharedChanges(test.Context(), diffs); len(got) != 0 {
		test.Fatal("oversized file list was processed")
	}
	rows := sharedChanges(test.Context(), diffs[:maxEvidenceFiles])
	if len(rows) != maxEvidenceRows || rows[0].pattern != " +0 +1" || rows[0].count != 1 {
		test.Fatalf("unexpected capped rows: %v", rows)
	}
	for index := range maxEvidenceFanout + 1 {
		diffs[index].Diff = "@@ -1 +1 @@\n+CommonName"
	}
	if got := sharedChanges(test.Context(), diffs[:maxEvidenceFanout+1]); len(got) != 0 {
		test.Fatal("high-fanout name was truncated into an apparent match")
	}
	large := strings.Repeat("a", maxEvidenceFileBytes)
	for index := range maxEvidenceBytes / maxEvidenceFileBytes {
		diffs[index+2].Diff = large
	}
	if got := sharedChanges(test.Context(), diffs[:maxEvidenceFiles]); len(got) != 0 {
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
	for _, limit := range []int{0, countMessagesTokens(messages), groupingPromptTokens(messages) - 1} {
		if got := groupingMessages(test.Context(), diffs, *tpl, limit, groupingHints{}); !reflect.DeepEqual(got, legacy) {
			test.Fatalf("budget fallback changed the prompt at %d", limit)
		}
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
	if got := groupingMessages(test.Context(), diffs[:2], *tpl, 10000, groupingHints{}); strings.Contains(got[1].ExtractText(), evidenceHeader) {
		test.Fatal("unrelated changes generated evidence")
	}
}
