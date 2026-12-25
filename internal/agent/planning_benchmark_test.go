// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"fmt"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
)

func BenchmarkChangeFileLists(b *testing.B) {
	for _, tc := range []struct{ files, groupSize int }{
		{1, 1}, {3, 3}, {3, 1}, {16, 1}, {256, 8}, {256, 1},
	} {
		b.Run(fmt.Sprintf("%d-files/%d-per-group", tc.files, tc.groupSize), func(b *testing.B) {
			files := make([]model.Diff, tc.files)
			for i := range files {
				path := fmt.Sprintf("src/pkg/file_%03d.go", i)
				files[i] = model.Diff{OldPath: path, NewPath: path, Insertions: int64(i)}
			}
			groups := tc.files / tc.groupSize
			b.ReportAllocs()
			for b.Loop() {
				a := Agent{diffs: files}
				a.prepareChangeList(len(files) > maxFilesPerGroup)
				a.prepareChangeList(groups > 1)
				for i := 0; i < len(files); i += tc.groupSize {
					got := a.buildChangeFilesExceptGroup(files[i : i+tc.groupSize])
					if (got == "") != (groups == 1) {
						b.Fatal(i)
					}
				}
			}
		})
	}
}

func BenchmarkBudgetPlanning(b *testing.B) {
	files := make([]model.Diff, 16)
	for i := range files {
		path := fmt.Sprintf("src/file_%d.go", i)
		files[i] = model.Diff{OldPath: path, NewPath: path, Diff: fmt.Sprintf("@@ -1 +1 @@\n-old%d\n", i) + strings.Repeat("+return value + offset\n", 100)}
	}
	ctx := b.Context()
	b.ReportAllocs()
	for b.Loop() {
		a := Agent{diffs: files, tokenCounts: make(llm.TokenCounts)}
		a.args.Template.MaxTokens = 50000
		kept, _ := summarizeSelection(a.selectFiles(files))
		est := estimateDiffCost(a.tokenCounts, kept)
		plan := analyzeGrouping(ctx, kept, 40000, a.tokenCounts)
		var total int64
		for _, d := range kept {
			total += estimateDiffCost(a.tokenCounts, []model.Diff{d}).TotalTokens
		}
		if len(plan.profiles) != len(files) || total != est.TotalTokens {
			b.Fatal(est, total)
		}
	}
}
