// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/alibaba/open-code-review/internal/model"
	"github.com/bmatcuk/doublestar/v4"
)

const (
	RedactOnMatchMask        = "mask"
	RedactOnMatchDropHunk    = "drop_hunk"
	RedactDefaultReplacement = "<redacted>"
	maxRedactPathExpansions  = 1024
)

// RedactRule is one opt-in content redaction rule from rule.json.
type RedactRule struct {
	Name        string `json:"name"`
	Path        string `json:"path,omitempty"`
	Pattern     string `json:"pattern"`
	Replacement string `json:"replacement,omitempty"`
	OnMatch     string `json:"on_match,omitempty"`
}

// CanonicalConfig returns the effective rule fields used for run identity.
func (rule RedactRule) CanonicalConfig() []string {
	onMatch := rule.OnMatch
	if onMatch == "" {
		onMatch = RedactOnMatchMask
	}
	replacement := rule.Replacement
	if replacement == "" {
		replacement = RedactDefaultReplacement
	}
	return []string{
		"name", rule.Name,
		"path", rule.Path,
		"pattern", rule.Pattern,
		"replacement", replacement,
		"on_match", onMatch,
	}
}

// MatchPathPattern reports whether path matches one case-insensitive,
// brace-expanded doublestar pattern.
func MatchPathPattern(pattern, path string) bool {
	expanded, err := expandRedactBraces(pattern)
	if err != nil {
		return false
	}
	return matchExpandedPathPatterns(expanded, strings.ToLower(path))
}

func matchExpandedPathPatterns(patterns []string, lowerPath string) bool {
	for _, pattern := range patterns {
		matched, err := doublestar.Match(strings.ToLower(pattern), lowerPath)
		if err == nil && matched {
			return true
		}
	}
	return false
}

func expandRedactBraces(value string) ([]string, error) {
	open, close, found, err := findRedactBraceGroup(value)
	if err != nil || !found {
		if err != nil {
			return nil, err
		}
		return []string{value}, nil
	}

	options := splitRedactBraceOptions(value[open+1 : close])
	if len(options) < 2 {
		return nil, fmt.Errorf("brace group must contain a comma")
	}

	prefix := value[:open]
	suffix := value[close+1:]
	expanded := make([]string, 0, len(options))
	for _, option := range options {
		candidates, err := expandRedactBraces(prefix + option + suffix)
		if err != nil {
			return nil, err
		}
		expanded = append(expanded, candidates...)
		if len(expanded) > maxRedactPathExpansions {
			return nil, fmt.Errorf("brace expansion exceeds %d patterns", maxRedactPathExpansions)
		}
	}
	return expanded, nil
}

func findRedactBraceGroup(value string) (open, close int, found bool, err error) {
	depth := 0
	open = -1
	for index := 0; index < len(value); index++ {
		switch value[index] {
		case '\\':
			index++
		case '{':
			if depth == 0 {
				open = index
			}
			depth++
		case '}':
			if depth == 0 {
				return 0, 0, false, fmt.Errorf("unmatched closing brace")
			}
			depth--
			if depth == 0 {
				return open, index, true, nil
			}
		}
	}
	if depth != 0 {
		return 0, 0, false, fmt.Errorf("unmatched opening brace")
	}
	return -1, -1, false, nil
}

func splitRedactBraceOptions(value string) []string {
	var options []string
	depth := 0
	start := 0
	for index := 0; index < len(value); index++ {
		switch value[index] {
		case '\\':
			index++
		case '{':
			depth++
		case '}':
			depth--
		case ',':
			if depth == 0 {
				options = append(options, value[start:index])
				start = index + 1
			}
		}
	}
	return append(options, value[start:])
}

type compiledRedactRule struct {
	name        string
	path        string
	paths       []string
	pattern     *regexp.Regexp
	replacement string
	dropHunk    bool
}

// Redactor applies configured content rules to materialized review text.
// It is immutable after construction; summaries are returned per application.
type Redactor struct {
	config []RedactRule
	rules  []compiledRedactRule
}

type DroppedHunk struct {
	Path string `json:"path"`
	Rule string `json:"rule"`
}

type RedactionSummary struct {
	MaskedMatches int           `json:"masked_matches"`
	MaskedFiles   int           `json:"masked_files"`
	DroppedHunks  []DroppedHunk `json:"dropped_hunks,omitempty"`
	DroppedFiles  []string      `json:"dropped_files,omitempty"`
}

func NewRedactor(config []RedactRule) (*Redactor, error) {
	if len(config) == 0 {
		return &Redactor{}, nil
	}

	compiled := make([]compiledRedactRule, 0, len(config))
	for index, rule := range config {
		if rule.Name == "" {
			return nil, fmt.Errorf("redact rule %d: name is required", index+1)
		}
		if rule.Pattern == "" {
			return nil, fmt.Errorf("redact rule %q: pattern is required", rule.Name)
		}
		if strings.ContainsAny(rule.Replacement, "\r\n") {
			return nil, fmt.Errorf("redact rule %q: replacement must not contain a newline", rule.Name)
		}

		var paths []string
		if rule.Path != "" {
			expanded, expandErr := expandRedactBraces(rule.Path)
			if expandErr != nil {
				return nil, fmt.Errorf("redact rule %q: expand path: %w", rule.Name, expandErr)
			}
			paths = expanded
			for _, candidate := range paths {
				if _, matchErr := doublestar.Match(strings.ToLower(candidate), ""); matchErr != nil {
					return nil, fmt.Errorf("redact rule %q: validate path pattern %q: %w", rule.Name, candidate, matchErr)
				}
			}
		}

		pattern, err := regexp.Compile(rule.Pattern)
		if err != nil {
			return nil, fmt.Errorf("redact rule %q: compile pattern: %w", rule.Name, err)
		}

		dropHunk := false
		switch rule.OnMatch {
		case "", RedactOnMatchMask:
		case RedactOnMatchDropHunk:
			dropHunk = true
		default:
			return nil, fmt.Errorf("redact rule %q: unsupported on_match %q", rule.Name, rule.OnMatch)
		}

		replacement := rule.Replacement
		if replacement == "" {
			replacement = RedactDefaultReplacement
		}
		compiled = append(compiled, compiledRedactRule{
			name:        rule.Name,
			path:        rule.Path,
			paths:       paths,
			pattern:     pattern,
			replacement: replacement,
			dropHunk:    dropHunk,
		})
	}
	return &Redactor{config: append([]RedactRule(nil), config...), rules: compiled}, nil
}

func (redactor *Redactor) Rules() []RedactRule {
	if redactor == nil {
		return nil
	}
	return redactor.config
}

func (redactor *Redactor) ApplyDiffs(diffs []model.Diff) RedactionSummary {
	if redactor == nil {
		return RedactionSummary{}
	}

	var summary RedactionSummary
	for index := range diffs {
		change := &diffs[index]
		path := change.NewPath
		if path == "/dev/null" {
			path = change.OldPath
		}
		fileMasked := false
		applicable := redactor.rulesForPath(path)
		if len(applicable) == 0 {
			continue
		}

		if change.Diff != "" {
			redacted, hunkSummary, allDropped := redactor.redactPatch(path, change.Diff, applicable)
			change.Diff = redacted
			fileMasked = hunkSummary.MaskedMatches > 0
			summary.MaskedMatches += hunkSummary.MaskedMatches
			summary.DroppedHunks = append(summary.DroppedHunks, hunkSummary.DroppedHunks...)
			if allDropped {
				summary.DroppedFiles = append(summary.DroppedFiles, path)
			}
		}
		if change.NewFileContent != "" {
			content, matches := redactor.redactContent(path, change.NewFileContent, applicable)
			change.NewFileContent = content
			summary.MaskedMatches += matches
			fileMasked = fileMasked || matches > 0
		}
		if fileMasked {
			summary.MaskedFiles++
		}
	}
	return summary
}

func (redactor *Redactor) RedactContent(path, content string) string {
	if redactor == nil {
		return content
	}
	content, _ = redactor.redactContent(path, content, redactor.rulesForPath(path))
	return content
}

func (redactor *Redactor) rulesForPath(path string) []compiledRedactRule {
	if redactor == nil || len(redactor.rules) == 0 {
		return nil
	}

	var applicable []compiledRedactRule
	for _, rule := range redactor.rules {
		if rule.path == "" || matchExpandedPathPatterns(rule.paths, strings.ToLower(path)) {
			applicable = append(applicable, rule)
		}
	}
	return applicable
}

func (redactor *Redactor) redactPatch(path, patch string, applicable []compiledRedactRule) (string, RedactionSummary, bool) {
	var output []string
	var hunk []string
	inHunk := false
	hunkCount := 0
	droppedCount := 0
	var summary RedactionSummary

	flush := func() {
		if !inHunk {
			return
		}
		hunkCount++
		dropped := redactor.droppedHunks(path, hunk, applicable)
		if len(dropped) > 0 {
			droppedCount++
			summary.DroppedHunks = append(summary.DroppedHunks, dropped...)
			return
		}

		masked := make([]string, len(hunk))
		copy(masked, hunk)
		for index, line := range masked {
			if !isDiffContentLine(line) {
				continue
			}
			body, hadCR := strings.CutSuffix(line[1:], "\r")
			maskedBody, count := redactor.maskBody(body, applicable)
			if count > 0 {
				masked[index] = line[:1] + maskedBody
				if hadCR {
					masked[index] += "\r"
				}
				summary.MaskedMatches += count
			}
		}
		output = append(output, masked...)
	}

	for _, line := range strings.Split(patch, "\n") {
		if _, ok := hunkHeader(line); ok {
			flush()
			hunk = []string{line}
			inHunk = true
			continue
		}
		if inHunk {
			hunk = append(hunk, line)
		} else {
			output = append(output, line)
		}
	}
	flush()

	if hunkCount > 0 && droppedCount == hunkCount {
		return "", summary, true
	}
	return strings.Join(output, "\n"), summary, false
}

func (redactor *Redactor) droppedHunks(path string, hunk []string, applicable []compiledRedactRule) []DroppedHunk {
	var dropped []DroppedHunk
	seen := make(map[string]struct{})
	for _, line := range hunk {
		if !isDiffContentLine(line) {
			continue
		}
		body, _ := strings.CutSuffix(line[1:], "\r")
		for _, rule := range applicable {
			if !rule.dropHunk || !rule.pattern.MatchString(body) {
				continue
			}
			if _, ok := seen[rule.name]; ok {
				continue
			}
			seen[rule.name] = struct{}{}
			dropped = append(dropped, DroppedHunk{Path: path, Rule: rule.name})
		}
	}
	return dropped
}

func (redactor *Redactor) redactContent(path, content string, applicable []compiledRedactRule) (string, int) {
	if len(applicable) == 0 {
		return content, 0
	}

	matches := 0
	lines := strings.Split(content, "\n")
	for index, line := range lines {
		body, hadCR := strings.CutSuffix(line, "\r")
		body, count := redactor.maskBody(body, applicable)
		lines[index] = body
		matches += count
		if hadCR {
			lines[index] += "\r"
		}
	}
	return strings.Join(lines, "\n"), matches
}

func (redactor *Redactor) maskBody(body string, applicable []compiledRedactRule) (string, int) {
	count := 0
	for _, rule := range applicable {
		if rule.dropHunk {
			body = rule.pattern.ReplaceAllStringFunc(body, func(string) string {
				return rule.replacement
			})
			continue
		}
		body = rule.pattern.ReplaceAllStringFunc(body, func(string) string {
			count++
			return rule.replacement
		})
	}
	return body, count
}

func isDiffContentLine(line string) bool {
	return line != "" && (line[0] == '+' || line[0] == '-' || line[0] == ' ')
}
