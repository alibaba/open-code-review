// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewplan

import (
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
)

// SizeGate retains token counts only for content that can reach planning.
// An unset limit must not make previews pay the cost of tokenization.
func SizeGate(counts llm.TokenCounts, text string, limit int) (int, model.ExcludeReason) {
	if limit <= 0 {
		return 0, model.ExcludeNone
	}
	n := counts.Count(text)
	if n > limit {
		delete(counts, text)
		return n, model.ExcludeTooLarge
	}
	return n, model.ExcludeNone
}
