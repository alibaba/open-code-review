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
	lowerPath := strings.ToLower(path)
	for _, expanded := range expandRedactBraces(pattern) {
		if matched, _ := doublestar.Match(strings.ToLower(expanded), lowerPath); matched {
			return true
		}
	}
	return false
}

func expandRedactBraces(value string) []string {
	open := strings.IndexByte(value, '{')
	if open < 0 {
		return []string{value}
	}
	close := strings.IndexByte(value[open:], '}')
	if close < 0 {
		return []string{value}
	}
	close += open

	prefix := value[:open]
	suffix := value[close+1:]
	options := strings.Split(value[open+1:close], ",")
	expanded := make([]string, 0, len(options))
	for _, option := range options {
		expanded = append(expanded, prefix+option+suffix)
	}
	return expanded
}

type compiledRedactRule struct {
	name        string
	path        string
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
		applicable := redactor.rulesForPath(path)
		if len(applicable) == 0 {
			continue
		}

		if change.Diff != "" {
			redacted, hunkSummary := redactor.redactPatch(path, change.Diff, applicable)
			change.Diff = redacted
			summary.MaskedMatches += hunkSummary.MaskedMatches
			if hunkSummary.MaskedMatches > 0 {
				summary.MaskedFiles++
			}
			summary.DroppedHunks = append(summary.DroppedHunks, hunkSummary.DroppedHunks...)
		}
		if change.NewFileContent != "" {
			change.NewFileContent = redactor.redactContent(path, change.NewFileContent, applicable)
		}
	}
	return summary
}

func (redactor *Redactor) RedactContent(path, content string) string {
	if redactor == nil {
		return content
	}
	return redactor.redactContent(path, content, redactor.rulesForPath(path))
}

func (redactor *Redactor) rulesForPath(path string) []compiledRedactRule {
	if redactor == nil || len(redactor.rules) == 0 {
		return nil
	}

	var applicable []compiledRedactRule
	for _, rule := range redactor.rules {
		if rule.path == "" || MatchPathPattern(rule.path, path) {
			applicable = append(applicable, rule)
		}
	}
	return applicable
}

func (redactor *Redactor) redactPatch(path, patch string, applicable []compiledRedactRule) (string, RedactionSummary) {
	lines := strings.Split(patch, "\n")
	for index, line := range lines {
		lines[index] = strings.TrimSuffix(line, "\r")
	}

	var output []string
	var hunk []string
	inHunk := false
	var summary RedactionSummary

	flush := func() {
		if !inHunk {
			return
		}
		dropped := redactor.droppedHunks(path, hunk, applicable)
		if len(dropped) > 0 {
			summary.DroppedHunks = append(summary.DroppedHunks, dropped...)
			return
		}

		masked := make([]string, len(hunk))
		maskedFile := false
		copy(masked, hunk)
		for index, line := range masked {
			if !isDiffContentLine(line) {
				continue
			}
			count := 0
			maskedBody, count := redactor.maskBody(line[1:], applicable)
			masked[index] = line[:1] + maskedBody
			if count > 0 {
				summary.MaskedMatches += count
				maskedFile = true
			}
		}
		if maskedFile {
			summary.MaskedFiles++
		}
		output = append(output, masked...)
	}

	for _, line := range lines {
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

	return strings.Join(output, "\n"), summary
}

func (redactor *Redactor) droppedHunks(path string, hunk []string, applicable []compiledRedactRule) []DroppedHunk {
	var dropped []DroppedHunk
	seen := make(map[string]struct{})
	for _, line := range hunk {
		if !isDiffContentLine(line) {
			continue
		}
		for _, rule := range applicable {
			if !rule.dropHunk || !rule.pattern.MatchString(line[1:]) {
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

func (redactor *Redactor) redactContent(path, content string, applicable []compiledRedactRule) string {
	if len(applicable) == 0 {
		return content
	}

	lines := strings.Split(content, "\n")
	for index, line := range lines {
		body, hadCR := strings.CutSuffix(line, "\r")
		lines[index], _ = redactor.maskBody(body, applicable)
		if hadCR {
			lines[index] += "\r"
		}
	}
	return strings.Join(lines, "\n")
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
	if strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") {
		return false
	}
	return line != "" && (line[0] == '+' || line[0] == '-' || line[0] == ' ')
}
