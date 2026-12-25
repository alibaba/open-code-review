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
	"regexp"
	"strings"

	"github.com/alibaba/open-code-review/internal/model"
)

// Similarity thresholds for normalized token sets.
const (
	// highJaccard collapses reworded comments whose token sets overlap almost
	// completely.
	highJaccard = 0.80
	// containmentFloor is the minimum Jaccard required when one token set is
	// almost fully contained in the other; it prevents a short generic clause
	// contained in an unrelated long comment from being folded.
	containmentFloor  = 0.45
	highContainment   = 0.85
	anchorJaccard     = 0.45
	anchorContainment = 0.60
)

// separatorRe folds whitespace, punctuation, backticks and underscores alike,
// so "nil-pointer", "nil pointer" and "nil_pointer" normalize identically.
var separatorRe = regexp.MustCompile(`[^a-z0-9]+`)

// Normalize lowercases s and folds every run of non-alphanumeric characters
// into a single space.
func Normalize(s string) string {
	s = strings.ToLower(s)
	s = separatorRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

type commentSignature struct {
	comment model.LlmComment
	norm    string
	tokens  map[string]struct{}
}

func newSignature(cm model.LlmComment) commentSignature {
	norm := Normalize(cm.Content)
	tokens := make(map[string]struct{})
	if norm != "" {
		for _, tok := range strings.Split(norm, " ") {
			if len(tok) >= 2 {
				tokens[tok] = struct{}{}
			}
		}
	}
	return commentSignature{comment: cm, norm: norm, tokens: tokens}
}

// DedupeComments returns comments with deterministic near-duplicates removed.
// The first occurrence of each finding is kept (matching the LLM grouping
// convention where members[0] is the canonical comment).
//
// A pair is considered duplicate only when it targets the same path and a
// compatible location (unknown line ranges are treated as compatible), then
// one of:
//   - identical normalized content;
//   - highly overlapping normalized token sets;
//   - moderate content overlap anchored by the same normalized existing code at
//     the same location, which catches paraphrases of one finding.
//
// Comments on different paths or at disjoint resolved line ranges are never
// merged: they are separate inline findings.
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
	if a.comment.Path != b.comment.Path || !locationsCompatible(a.comment, b.comment) {
		return false
	}
	if a.norm == "" || b.norm == "" {
		return false
	}
	if a.norm == b.norm {
		return true
	}

	jaccard, containment := tokenOverlap(a.tokens, b.tokens)
	if jaccard >= highJaccard {
		return true
	}
	if containment >= highContainment && jaccard >= containmentFloor {
		return true
	}

	// Same code excerpt at the same location is strong evidence that two
	// paraphrased comments describe one finding; require enough shared claim
	// vocabulary to avoid folding distinct problems on one snippet.
	if a.comment.ExistingCode != "" &&
		Normalize(a.comment.ExistingCode) == Normalize(b.comment.ExistingCode) &&
		jaccard >= anchorJaccard && containment >= anchorContainment {
		return true
	}
	return false
}

// locationsCompatible reports whether two comments may describe the same site.
// When either comment lacks resolved lines the location is unknown and the
// content match decides; two known but disjoint ranges are different sites.
func locationsCompatible(a, b model.LlmComment) bool {
	if a.StartLine <= 0 || b.StartLine <= 0 {
		return true
	}
	aEnd := max(a.EndLine, a.StartLine)
	bEnd := max(b.EndLine, b.StartLine)
	return a.StartLine <= bEnd && b.StartLine <= aEnd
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
