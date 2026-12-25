// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"fmt"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewplan"
)

type Estimate reviewplan.Cost

func estimateFile(counts llm.TokenCounts, it model.ScanItem, planEnabled func(model.ScanItem) bool) reviewplan.Cost {
	if it.IsBinary || it.Content == "" {
		return reviewplan.Cost{}
	}
	return reviewplan.FileCost(counts.Count(it.Content), planEnabled(it))
}

func estimateCost(counts llm.TokenCounts, items []model.ScanItem, planEnabled func(model.ScanItem) bool, dedupEnabled, summaryEnabled bool) Estimate {
	var cost reviewplan.Cost
	for _, it := range items {
		cost.Add(estimateFile(counts, it, planEnabled))
	}
	// Batch dedup and project summary each see roughly three comments per
	// file across all batches. Neither phase belongs in a file's admission cost.
	comments := int64(cost.Files) * 3
	if dedupEnabled && comments > 0 {
		cost.InputTokens += comments*120 + reviewplan.PromptOverheadTokens
		cost.OutputTokens += comments * 20
	}
	if summaryEnabled && comments > 0 {
		cost.InputTokens += comments*120 + reviewplan.PromptOverheadTokens
		cost.OutputTokens += 2000
	}
	cost.TotalTokens = cost.InputTokens + cost.OutputTokens
	return Estimate(cost)
}

func (e Estimate) String() string {
	return fmt.Sprintf("~%d file(s), est. %s input + %s output ≈ %s total tokens (rough; actual reported after run)",
		e.Files, reviewplan.HumanTokens(e.InputTokens), reviewplan.HumanTokens(e.OutputTokens), reviewplan.HumanTokens(e.TotalTokens))
}
