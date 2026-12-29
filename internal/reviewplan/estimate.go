// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// Package reviewplan holds the pre-dispatch policies common to diff and full-file reviews.
package reviewplan

import "fmt"

// PromptOverheadTokens estimates the system prompt, template wrappers and tools.
const PromptOverheadTokens = 2000

type Cost struct {
	Files        int
	InputTokens  int64
	OutputTokens int64
	TotalTokens  int64
}

// FileCost feeds both the headline estimate and the dispatch gate. Actual
// usage comes from the provider; tool results can inflate later prompts.
func FileCost(tokens int, plan bool) Cost {
	const mainRounds = 7
	const outputPerRound = 700
	input := int64(tokens) + PromptOverheadTokens
	cost := Cost{Files: 1, InputTokens: input * mainRounds, OutputTokens: mainRounds * outputPerRound}
	if plan {
		cost.InputTokens += input
		cost.OutputTokens += 400
	}
	cost.TotalTokens = cost.InputTokens + cost.OutputTokens
	return cost
}

func (c *Cost) Add(other Cost) {
	c.Files += other.Files
	c.InputTokens += other.InputTokens
	c.OutputTokens += other.OutputTokens
	c.TotalTokens += other.TotalTokens
}

func HumanTokens(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.0fK", float64(n)/1_000)
	default:
		return fmt.Sprintf("%d", n)
	}
}
