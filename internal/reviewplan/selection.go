// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewplan

import (
	"fmt"
	"strings"

	allowedext "github.com/alibaba/open-code-review/internal/config/allowlist"
	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/stdout"
)

// Exclusion applies the static rules before mode-specific size and deletion gates.
// A rename cannot hide a secret on either side, even behind an explicit include.
func Exclusion(filter *rules.FileFilter, oldPath, newPath string, binary bool) model.ExcludeReason {
	if binary {
		return model.ExcludeBinary
	}
	if allowedext.IsSecretPath(oldPath) || (oldPath != newPath && allowedext.IsSecretPath(newPath)) {
		return model.ExcludeSecret
	}
	path := newPath
	if path == "/dev/null" {
		path = oldPath
	}
	if filter != nil && filter.IsUserExcluded(path) {
		return model.ExcludeUserRule
	}
	if filter != nil && filter.HasInclude() && filter.IsUserIncluded(path) {
		return model.ExcludeNone
	}
	if ext := Extension(path); ext != "" && !allowedext.IsAllowedExt(ext) {
		return model.ExcludeExtension
	}
	if allowedext.IsExcludedPath(path) {
		return model.ExcludeDefaultPath
	}
	return model.ExcludeNone
}

// Extension treats dotfiles without a second dot as extensionless.
func Extension(path string) string {
	base := path[strings.LastIndexByte(path, '/')+1:]
	dot := strings.LastIndexByte(base, '.')
	if dot <= 0 {
		return ""
	}
	return strings.ToLower(base[dot:])
}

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

// LogExclusions preserves the two progress sections: static filters first,
// oversized inputs second. Snapshot omissions and deletions have separate reporting.
func LogExclusions[T any](decisions []T, maxTokens int, details func(T) (string, model.ExcludeReason, int)) {
	staticSkipped := 0
	for _, d := range decisions {
		path, reason, _ := details(d)
		var message string
		switch reason {
		case model.ExcludeBinary:
			message = "binary file"
		case model.ExcludeSecret:
			message = "matches a built-in secret path"
		case model.ExcludeUserRule, model.ExcludeExtension, model.ExcludeDefaultPath:
			message = "filtered by path/extension rules"
		default:
			continue
		}
		fmt.Fprintf(stdout.Writer(), "[ocr] Skipping %s — %s\n", path, message)
		staticSkipped++
	}
	if staticSkipped > 0 {
		fmt.Fprintf(stdout.Writer(), "[ocr] Filtered %d file(s) by include/exclude rules\n", staticSkipped)
	}
	largeSkipped := 0
	for _, d := range decisions {
		path, reason, tokens := details(d)
		if reason != model.ExcludeTooLarge {
			continue
		}
		fmt.Fprintf(stdout.Writer(), "[ocr] Skipping %s (~%d tokens exceeds 80%% of max_tokens(%d))\n", path, tokens, maxTokens)
		largeSkipped++
	}
	if largeSkipped > 0 {
		fmt.Fprintf(stdout.Writer(), "[ocr] Pre-filtered %d file(s) exceeding 80%% of max_tokens\n", largeSkipped)
	}
}
