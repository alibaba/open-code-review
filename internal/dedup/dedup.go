// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// Package dedup provides the deterministic final deduplication pass for review
// comments. It is the fail-safe net behind the best-effort LLM batch dedup in
// internal/scan: that pass is batch-local, gated by DEDUP_MIN_COMMENTS and
// silently keeps the originals when the LLM fails. This pass runs over the
// complete final comment set at output time, so JSON/agent output and every
// downstream consumer (for example the GitLab inline-comment poster) see one
// comment per finding.
package dedup

import (
	"strings"
	"unicode"

	"github.com/alibaba/open-code-review/internal/model"
)

// Thresholds for normalized token-set overlap.
const (
	// highJaccard is the bar for merging two comments on content alone. It is
	// deliberately high: long boilerplate comments can share most of their
	// tokens while asserting different defects, so anything below this bar
	// requires a shared code anchor.
	highJaccard = 0.90
	// anchorJaccard / anchorContainment apply when two comments cite the same
	// existing code at the same location: the shared snippet is strong evidence
	// that the wording paraphrases one finding.
	anchorJaccard     = 0.45
	anchorContainment = 0.60
)

// Normalize lowercases and collapses every run of non-letter/non-digit
// characters (including CJK punctuation) into a single space, preserving
// non-ASCII letters so CJK comments are not reduced to an empty string.
func Normalize(s string) string {
	var b strings.Builder
	lastSpace := true
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

// isCJKRune reports whether r is a script that is written without spaces, so
// each rune is treated as a token.
func isCJKRune(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r)
}

// tokenize builds a token set. Latin/digit runs become whole words; CJK runs
// are split per rune so overlap comparison works for ja/zh text.
func tokenize(s string) map[string]struct{} {
	tokens := make(map[string]struct{})
	var word []rune
	flush := func() {
		if len(word) > 0 {
			tokens[string(word)] = struct{}{}
			word = word[:0]
		}
	}
	for _, r := range strings.ToLower(s) {
		switch {
		case isCJKRune(r):
			flush()
			tokens[string(r)] = struct{}{}
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			word = append(word, r)
		default:
			flush()
		}
	}
	flush()
	return tokens
}

type commentSignature struct {
	norm             string
	tokens           map[string]struct{}
	path             string
	startLine        int
	endLine          int
	existingCodeNorm string
}

func newSignature(cm model.LlmComment) commentSignature {
	norm := Normalize(cm.Content)
	return commentSignature{
		norm:             norm,
		tokens:           tokenize(norm),
		path:             cm.Path,
		startLine:        cm.StartLine,
		endLine:          cm.EndLine,
		existingCodeNorm: Normalize(cm.ExistingCode),
	}
}

// DedupeComments returns comments with deterministic near-duplicates removed.
// The first occurrence of each finding is kept (matching the LLM grouping
// convention where members[0] is the canonical comment).
//
// A pair is considered duplicate only when it targets the same path and a
// compatible location (unknown line ranges are treated as compatible), and:
//   - normalized content is identical; or
//   - token sets overlap at least highJaccard; or
//   - the comments share the same normalized existing code at that location and
//     overlap enough to be paraphrases of one finding.
//
// Different paths, disjoint resolved line ranges, or low-overlap comments
// without a shared code anchor are never merged, to avoid dropping distinct
// claims that differ only in a short qualifier.
func DedupeComments(comments []model.LlmComment) []model.LlmComment {
	if len(comments) < 2 {
		return comments
	}

	kept := make([]commentSignature, 0, len(comments))
	out := make([]model.LlmComment, 0, len(comments))
	for _, cm := range comments {
		sig := newSignature(cm)
		duplicate := false
		for _, canonical := range kept {
			if isDuplicate(sig, canonical) {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		kept = append(kept, sig)
		out = append(out, cm)
	}
	return out
}

func isDuplicate(a, b commentSignature) bool {
	if a.path != b.path || !locationsCompatible(a, b) {
		return false
	}
	if a.norm == "" || b.norm == "" {
		return false
	}
	if a.norm == b.norm {
		return true
	}
	// Comments with no tokenizable content can only be matched by the exact
	// normalized equality above; do not run similarity on empty token sets.
	if len(a.tokens) == 0 || len(b.tokens) == 0 {
		return false
	}

	jaccard, containment := tokenOverlap(a.tokens, b.tokens)
	if jaccard >= highJaccard {
		return true
	}

	// Below the strict content threshold, require a shared code anchor so two
	// long comments differing in one claim qualifier are not folded.
	if a.existingCodeNorm != "" && a.existingCodeNorm == b.existingCodeNorm &&
		jaccard >= anchorJaccard && containment >= anchorContainment {
		return true
	}
	return false
}

// locationsCompatible reports whether two comments may describe the same site.
// When either comment lacks resolved lines the location is unknown and the
// content match decides; two known but disjoint ranges are different sites.
func locationsCompatible(a, b commentSignature) bool {
	if a.startLine <= 0 || b.startLine <= 0 {
		return true
	}
	aEnd := max(a.endLine, a.startLine)
	bEnd := max(b.endLine, b.startLine)
	return a.startLine <= bEnd && b.startLine <= aEnd
}

func tokenOverlap(a, b map[string]struct{}) (jaccard, containment float64) {
	if len(a) == 0 || len(b) == 0 {
		return 0, 0
	}
	intersection := 0
	for tok := range a {
		if _, ok := b[tok]; ok {
			intersection++
		}
	}
	union := len(a) + len(b) - intersection
	jaccard = float64(intersection) / float64(union)
	smaller := min(len(a), len(b))
	containment = float64(intersection) / float64(smaller)
	return jaccard, containment
}
