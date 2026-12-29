// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

// TokenCounts belongs to one run's serial planner, never to its workers.
// Key by the exact input, not a possibly repeated or renamed path. A nil
// map counts without retaining text (preview and resume admission).
type TokenCounts map[string]int

func (counts TokenCounts) Count(text string) int {
	if n, ok := counts[text]; ok {
		return n
	}
	if text == "" {
		return 0
	}
	n, exact := countTokensWithEncoding(text, encodingForModel(""))
	if counts != nil && exact {
		counts[text] = n
	}
	return n
}
