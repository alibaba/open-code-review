// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewplan"
)

type scanSelection struct {
	item   model.ScanItem
	reason model.ExcludeReason
	tokens int
}

// selectScanItems is the single pre-dispatch selection pass shared by Run and
// Preview. Keep the size check after the normal reviewability rules so an item
// has one stable exclusion reason and the two paths cannot drift.
func (a *Agent) selectScanItems(items []model.ScanItem) []scanSelection {
	limit := llmloop.PromptTokenLimit(a.args.Template.MaxTokens)
	decisions := make([]scanSelection, 0, len(items))
	for _, it := range items {
		decision := scanSelection{
			item:   it,
			reason: a.whyExcluded(it),
		}
		if decision.reason == model.ExcludeNone {
			decision.tokens, decision.reason = reviewplan.SizeGate(a.tokenCounts, it.Content, limit)
		}
		decisions = append(decisions, decision)
	}
	return decisions
}

func selectedScanItems(decisions []scanSelection) []model.ScanItem {
	kept := make([]model.ScanItem, 0, len(decisions))
	for _, decision := range decisions {
		if decision.reason == model.ExcludeNone {
			kept = append(kept, decision.item)
		}
	}
	return kept
}

func (a *Agent) logSelection(decisions []scanSelection) {
	reviewplan.LogExclusions(decisions, a.args.Template.MaxTokens, func(d scanSelection) (string, model.ExcludeReason, int) {
		return d.item.Path, d.reason, d.tokens
	})
}

func (a *Agent) whyExcluded(it model.ScanItem) model.ExcludeReason {
	return reviewplan.Exclusion(a.args.FileFilter, it.Path, it.Path, it.IsBinary)
}
