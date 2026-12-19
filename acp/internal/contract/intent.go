// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package contract

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// ReviewType represents the type of review operation.
type ReviewType string

const (
	ReviewTypeWorkspace ReviewType = "workspace"
	ReviewTypeRange     ReviewType = "range"
	ReviewTypeCommit    ReviewType = "commit"
)

// fixedArgs are the integration flags the adapter owns. They are appended last
// because flag parsing is last-wins, so a flag that slipped past the whitelist
// still could not override them.
var fixedArgs = []string{"--format", "json", "--audience", "human", "--color", "never"}

// ReviewIntent represents a structured review request.
type ReviewIntent struct {
	Type   ReviewType
	From   string // Required for range
	To     string // Required for range
	Commit string // Required for commit

	// Extra holds optional OCR CLI flags forwarded verbatim to the child
	// process. Every element is validated against reviewExtraFlags: unknown
	// flags, missing values, and enum values outside the allowed set are all
	// rejected. Only the flags listed there can be forwarded; integration
	// flags such as --format, --audience, --output and --repo are fixed by
	// the adapters above and cannot be overridden from here.
	Extra []string
}

// ScanIntent represents a structured scan request.
type ScanIntent struct {
	Paths []string // Relative paths to scan; empty means scan root

	// Extra mirrors ReviewIntent.Extra but is validated against
	// scanExtraFlags, which is a different set: the OCR CLI registers
	// different flags on `scan` than on `review`.
	Extra []string
}

// extraFlagSpec describes one flag that callers may forward through Extra.
type extraFlagSpec struct {
	takesValue bool
	// enum, when non-empty, lists the only values the flag accepts. The OCR
	// CLI silently falls back to a default for unknown values on some flags
	// (e.g. --batch), so the adapter rejects them instead of guessing.
	enum []string
}

// reviewExtraFlags is the whitelist for ReviewIntent.Extra. It matches the
// flags registered by registerReviewFlags in cmd/opencodereview/shared_flags.go.
var reviewExtraFlags = map[string]extraFlagSpec{
	"--effort":          {takesValue: true, enum: []string{"low", "medium", "high"}},
	"--no-filter":       {},
	"--background":      {takesValue: true},
	"--background-file": {takesValue: true},
	// --exclude narrows a review by path pattern. mergeExcludeExtra collapses
	// repeated occurrences and normalizes directory patterns, see its comment.
	"--exclude": {takesValue: true},
}

// scanExtraFlags is the whitelist for ScanIntent.Extra. It matches the flags
// registered by registerScanFlags in cmd/opencodereview/shared_flags.go.
// Note that `scan` has no --effort and `review` has no --batch, so a flag
// valid on one command is rejected on the other.
var scanExtraFlags = map[string]extraFlagSpec{
	"--batch":      {takesValue: true, enum: []string{"none", "by-language", "by-directory"}},
	"--no-plan":    {},
	"--no-dedup":   {},
	"--no-summary": {},
	"--background": {takesValue: true},
}

// BuildReviewArgs constructs OCR CLI arguments from ReviewIntent.
// Returns error if intent is invalid, required fields are missing, or Extra
// contains a flag outside reviewExtraFlags.
func BuildReviewArgs(intent *ReviewIntent) ([]string, error) {
	if intent == nil {
		return nil, fmt.Errorf("review intent is nil")
	}

	args := []string{"review"}

	switch intent.Type {
	case ReviewTypeWorkspace:
		// Workspace is the default mode; the range and commit fields are
		// mutually exclusive with it, so a caller that sets them has a bug
		// rather than a request to silently widen the scope.
		if intent.From != "" || intent.To != "" || intent.Commit != "" {
			return nil, fmt.Errorf("workspace review must not set from, to or commit")
		}
	case ReviewTypeRange:
		if intent.Commit != "" {
			return nil, fmt.Errorf("range review must not set commit")
		}
		if intent.From == "" && intent.To == "" {
			return nil, fmt.Errorf("range review requires both --from and --to")
		} else if intent.From == "" {
			return nil, fmt.Errorf("range review requires --from")
		} else if intent.To == "" {
			return nil, fmt.Errorf("range review requires --to")
		}
		args = append(args, "--from", intent.From, "--to", intent.To)
	case ReviewTypeCommit:
		if intent.From != "" || intent.To != "" {
			return nil, fmt.Errorf("commit review must not set from or to")
		}
		if intent.Commit == "" {
			return nil, fmt.Errorf("commit review requires --commit")
		}
		args = append(args, "--commit", intent.Commit)
	default:
		return nil, fmt.Errorf("unknown review type: %s", intent.Type)
	}

	if err := validateExtra(intent.Extra, reviewExtraFlags); err != nil {
		return nil, err
	}
	args = append(args, mergeExcludeExtra(intent.Extra)...)
	args = append(args, fixedArgs...)

	return args, nil
}

// mergeExcludeExtra collapses every --exclude occurrence in extra into a
// single comma-joined flag and normalizes each pattern:
//
//   - The OCR CLI binds --exclude with a scalar StringVar, so pflag keeps only
//     the last occurrence: forwarding two --exclude pairs verbatim would
//     silently drop every pattern except the last.
//   - The CLI matches patterns with doublestar against the file path, so a
//     trailing-slash directory pattern ("notes/") can never match a file even
//     though the flag help calls the patterns gitignore-style. Appending "**"
//     turns that silent no-op into the exclusion the user asked for.
//   - Values are split on commas and trimmed, matching the CLI's own
//     splitPaths handling, so merging cannot re-introduce elements the CLI
//     would drop or trim anyway.
//
// Only called after validateExtra accepted extra, so every "--exclude" here is
// followed by a value and every "--exclude=" carries one inline. Returns
// extra unchanged when it carries no --exclude.
func mergeExcludeExtra(extra []string) []string {
	var patterns []string
	for i := 0; i < len(extra); i++ {
		switch arg := extra[i]; {
		case arg == "--exclude" && i+1 < len(extra):
			patterns = append(patterns, splitExcludeValue(extra[i+1])...)
			i++
		case strings.HasPrefix(arg, "--exclude="):
			patterns = append(patterns, splitExcludeValue(strings.TrimPrefix(arg, "--exclude="))...)
		}
	}
	if len(patterns) == 0 {
		return extra
	}
	merged := "--exclude=" + strings.Join(patterns, ",")
	out := make([]string, 0, len(extra))
	appended := false
	for i := 0; i < len(extra); i++ {
		switch arg := extra[i]; {
		case arg == "--exclude" && i+1 < len(extra):
			i++
			if !appended {
				out = append(out, merged)
				appended = true
			}
		case strings.HasPrefix(arg, "--exclude="):
			if !appended {
				out = append(out, merged)
				appended = true
			}
		default:
			out = append(out, arg)
		}
	}
	return out
}

// splitExcludeValue splits one raw --exclude value into trimmed patterns,
// mirroring the CLI's splitPaths trimming.
func splitExcludeValue(value string) []string {
	var out []string
	for part := range strings.SplitSeq(value, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, excludePattern(part))
		}
	}
	return out
}

// excludePattern rewrites a pattern the CLI's matcher can never match into the
// form that expresses the same intent: doublestar matches patterns against
// file paths, so a trailing slash ("notes/") matches nothing, while the
// directory glob ("notes/**") matches every file below it at any depth.
func excludePattern(pattern string) string {
	if strings.HasSuffix(pattern, "/") {
		return pattern + "**"
	}
	return pattern
}

// BuildScanArgs constructs OCR CLI arguments from ScanIntent.
// Returns error if a path escapes the scan root or Extra contains a flag
// outside scanExtraFlags.
func BuildScanArgs(intent *ScanIntent) ([]string, error) {
	if intent == nil {
		return nil, fmt.Errorf("scan intent is nil")
	}

	args := []string{"scan"}

	if len(intent.Paths) > 0 {
		cleaned := make([]string, 0, len(intent.Paths))
		for _, p := range intent.Paths {
			c, err := normalizePath(p)
			if err != nil {
				return nil, err
			}
			cleaned = append(cleaned, c)
		}
		// The OCR CLI's --path is a single comma-separated string, not a
		// repeatable flag: pflag keeps only the last occurrence of a scalar
		// flag, so one --path per element would silently drop every path
		// except the last. Joining is safe only because normalizePath
		// rejects any element containing a comma; removing that check would
		// let two paths merge into one.
		args = append(args, "--path", strings.Join(cleaned, ","))
	}

	if err := validateExtra(intent.Extra, scanExtraFlags); err != nil {
		return nil, err
	}
	args = append(args, intent.Extra...)
	args = append(args, fixedArgs...)

	return args, nil
}

// validateExtra rejects any element of extra that is not a whitelisted flag,
// is a whitelisted flag missing its value, or carries a value outside the
// flag's enum. Both "--flag value" and "--flag=value" forms are accepted.
//
// A separated value that itself looks like a flag is rejected rather than
// consumed, so ["--effort", "--no-filter"] reports a missing value instead of
// silently reading "--no-filter" as the effort. The same applies to an inline
// value: "--effort=--no-filter" is rejected.
//
// An empty inline value ("--background=") is accepted for flags without an
// enum, because the OCR CLI treats it the same as omitting the flag. Enum
// flags reject it, since "" is not one of their allowed values.
func validateExtra(extra []string, allowed map[string]extraFlagSpec) error {
	for i := 0; i < len(extra); i++ {
		arg := extra[i]

		name := arg
		value := ""
		hasInlineValue := false
		if idx := strings.IndexByte(arg, '='); idx >= 0 {
			name, value, hasInlineValue = arg[:idx], arg[idx+1:], true
		}

		spec, ok := allowed[name]
		if !ok {
			return fmt.Errorf("flag not allowed: %s", arg)
		}

		if !spec.takesValue {
			// Boolean flags accept a bare form or an explicit --flag=<value>.
			// pflag parses that value with strconv.ParseBool (see pflag's
			// boolConv), so validate with the same function to match the CLI
			// exactly rather than guessing a narrower grammar.
			if hasInlineValue {
				if _, err := strconv.ParseBool(value); err != nil {
					return fmt.Errorf("flag %s: invalid boolean value %q", name, value)
				}
			}
			continue
		}

		if !hasInlineValue {
			i++
			if i >= len(extra) {
				return fmt.Errorf("flag %s requires a value", name)
			}
			value = extra[i]
		}

		if strings.HasPrefix(value, "-") {
			return fmt.Errorf("flag %s requires a value, got %q which looks like a flag", name, value)
		}

		if len(spec.enum) > 0 && !slices.Contains(spec.enum, strings.ToLower(value)) {
			return fmt.Errorf("flag %s: invalid value %q (allowed: %s)",
				name, value, strings.Join(spec.enum, ", "))
		}
	}
	return nil
}

// normalizePath cleans a user-supplied relative path and rejects anything
// that escapes the target root. filepath.Clean collapses "." and "..", but
// it only treats the host separator as a separator: on Unix, "..\\..\\file"
// survives Clean unchanged. We therefore treat both "/" and "\\" as
// separators before cleaning, so a path written for either platform is
// judged the same way on every platform.
func normalizePath(p string) (string, error) {
	if filepath.IsAbs(p) {
		return "", fmt.Errorf("absolute path not allowed: %s", p)
	}
	// filepath.IsAbs does not recognise Windows drive letters on Unix.
	if len(p) >= 2 && p[1] == ':' && isASCIILetter(p[0]) {
		return "", fmt.Errorf("absolute path not allowed: %s", p)
	}
	if strings.Contains(p, ",") {
		return "", fmt.Errorf("path must not contain a comma (--path is comma-separated): %s", p)
	}

	unified := strings.ReplaceAll(p, `\`, "/")
	// Unix absolute paths and Windows drive-root paths (\Windows) become a
	// leading slash after unification. filepath.IsAbs does not treat them as
	// absolute on the opposite OS, so reject the prefix explicitly.
	if strings.HasPrefix(unified, "/") {
		return "", fmt.Errorf("absolute path not allowed: %s", p)
	}
	cleaned := filepath.Clean(filepath.FromSlash(unified))

	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes root: %s", p)
	}
	// Clean can return an absolute path on Windows after unification.
	if filepath.IsAbs(cleaned) {
		return "", fmt.Errorf("absolute path not allowed: %s", p)
	}
	// The CLI trims --path elements and drops empty ones. Reject padding so
	// the requested target cannot change or silently widen to the scan root.
	if cleaned != strings.TrimSpace(cleaned) {
		return "", fmt.Errorf("path has leading or trailing whitespace: %s", p)
	}
	return filepath.ToSlash(cleaned), nil
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
