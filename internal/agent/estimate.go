// SPDX-License-Identifier: Apache-2.0
// Copyright 2027 alibaba/open-code-review Contributors

package agent

import (
	"fmt"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewplan"
)

type Estimate reviewplan.Cost

// Diff estimates always include planning, even when the group later skips it.
func estimateDiffCost(counts llm.TokenCounts, diffs []model.Diff) Estimate {
	var cost reviewplan.Cost
	for _, d := range diffs {
		if dispatchable(d) && d.Diff != "" {
			cost.Add(reviewplan.FileCost(counts.Count(d.Diff), true))
		}
	}
	return Estimate(cost)
}

func (e Estimate) String() string {
	return fmt.Sprintf("~%d file(s), est. %s input + %s output ≈ %s total tokens (rough; agent tool-use inflates this — actual reported after run)",
		e.Files, reviewplan.HumanTokens(e.InputTokens), reviewplan.HumanTokens(e.OutputTokens), reviewplan.HumanTokens(e.TotalTokens))
}
