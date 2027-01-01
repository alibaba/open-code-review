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
	args = append(args, intent.Extra...)
	args = append(args, fixedArgs...)

	return args, nil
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

// ExtraFlagErrorKind classifies why an element of an intent's Extra list was
// rejected, so callers can answer with a hint about the flag problem instead
// of a generic one.
type ExtraFlagErrorKind string

const (
	// ExtraFlagUnknown means the flag is not on the command's whitelist.
	ExtraFlagUnknown ExtraFlagErrorKind = "unknown"
	// ExtraFlagMissingValue means a value-taking flag arrived without a usable
	// value: none at all, or a token that looks like another flag.
	ExtraFlagMissingValue ExtraFlagErrorKind = "missing-value"
	// ExtraFlagInvalidValue means an inline value failed the flag's enum or
	// boolean grammar.
	ExtraFlagInvalidValue ExtraFlagErrorKind = "invalid-value"
)

// ExtraFlagError marks a rejected element of an intent's Extra list. The
// message text is the unchanged validation error; Kind, Flag and Allowed let
// callers (see the intent package) classify the failure with errors.As. Path
// and intent-shape failures stay plain errors so they remain distinguishable.
type ExtraFlagError struct {
	Kind ExtraFlagErrorKind
	// Flag is the rejected flag token when it has a flag shape (starts with
	// "-"); empty for a stray non-flag token.
	Flag string
	// Allowed lists the accepted values for an enum flag whose value was
	// rejected. It is nil for a rejected boolean value.
	Allowed []string
	// MissingFlags lists the value-taking flags from the rejected position
	// onward that still lack values, in encounter order.
	MissingFlags []string
	err          error
}

func (e *ExtraFlagError) Error() string { return e.err.Error() }

func (e *ExtraFlagError) Unwrap() error { return e.err }

// ScanExtraFlagHint maps a rejected scan extra flag to a corrective hint.
// The hint distinguishes the scan target flag --path from the forwarded Extra
// flags, shows valid slash syntax, and tells the user to repair the rejected
// flag without changing their other options.
func ScanExtraFlagHint(e *ExtraFlagError) string {
	if e == nil {
		return "Use a supported scan flag."
	}
	switch e.Kind {
	case ExtraFlagUnknown:
		return "Scan accepts --path <path> as its target (for example /scan --path <path>), plus the extra flags --batch, --no-plan, --no-dedup, --no-summary, and --background; " + unknownFlagFix(e.Flag)
	case ExtraFlagMissingValue:
		return missingValueHint(e, scanExtraFlags, "/scan --path <path>")
	case ExtraFlagInvalidValue:
		return invalidValueHint(e)
	default:
		return "Use a supported scan flag."
	}
}

// ReviewExtraFlagHint is the review counterpart of ScanExtraFlagHint. It
// names the scope flags separately from the forwarded Extra flags and never
// suggests a bare /review rerun, which would change the requested scope.
func ReviewExtraFlagHint(e *ExtraFlagError) string {
	if e == nil {
		return "Use a supported review flag."
	}
	switch e.Kind {
	case ExtraFlagUnknown:
		return "Review accepts --from <base> --to <head> or --commit <ref> for its scope, plus the extra flags --effort, --no-filter, --background, and --background-file; " + unknownFlagFix(e.Flag)
	case ExtraFlagMissingValue:
		return missingValueHint(e, reviewExtraFlags, "")
	case ExtraFlagInvalidValue:
		return invalidValueHint(e)
	default:
		return "Use a supported review flag."
	}
}

func unknownFlagFix(flag string) string {
	if flag == "" {
		return "remove or correct the unsupported argument while keeping the rest of the command."
	}
	return "remove or replace " + flag + " (and any value it carried) with one of the allowed flags while keeping the rest of the command."
}

func missingValueHint(e *ExtraFlagError, allowed map[string]extraFlagSpec, examplePrefix string) string {
	flags := e.MissingFlags
	if len(flags) == 0 && e.Flag != "" {
		flags = []string{e.Flag}
	}
	if len(flags) == 0 {
		return "The flag needs a value: place the value right after the flag, or drop the flag."
	}
	if len(flags) == 1 {
		return flags[0] + " needs a value: place the value right after the flag, or drop the flag."
	}
	hint := joinFlagNames(flags) + " need values: supply a value after each flag"
	if examplePrefix != "" {
		parts := []string{examplePrefix}
		for _, flag := range flags {
			parts = append(parts, flag, sampleFlagValue(flag, allowed))
		}
		hint += " (for example " + strings.Join(parts, " ") + ")"
	}
	return hint + ", or omit the flags you did not request."
}

func joinFlagNames(flags []string) string {
	if len(flags) <= 1 {
		return strings.Join(flags, "")
	}
	if len(flags) == 2 {
		return flags[0] + " and " + flags[1]
	}
	return strings.Join(flags[:len(flags)-1], ", ") + ", and " + flags[len(flags)-1]
}

func sampleFlagValue(flag string, allowed map[string]extraFlagSpec) string {
	if spec, ok := allowed[flag]; ok && len(spec.enum) > 0 {
		return spec.enum[0]
	}
	switch flag {
	case "--background":
		return "context"
	case "--background-file":
		return "background.txt"
	default:
		return "<value>"
	}
}

// missingValueFlags lists the value-taking flags from start onward that still
// lack values. The hint can then tell the user to fix all of them at once
// instead of leaving a trailing flag without a value.
func missingValueFlags(extra []string, start int, allowed map[string]extraFlagSpec) []string {
	var flags []string
	add := func(name string) {
		if !slices.Contains(flags, name) {
			flags = append(flags, name)
		}
	}
	for j := start; j < len(extra); j++ {
		arg := extra[j]
		name := arg
		hasInline := false
		if idx := strings.IndexByte(arg, '='); idx >= 0 {
			name, hasInline = arg[:idx], true
		}
		spec, ok := allowed[name]
		if !ok || !spec.takesValue || hasInline {
			continue
		}
		if j+1 >= len(extra) || strings.HasPrefix(extra[j+1], "-") {
			add(name)
			continue
		}
		j++
	}
	return flags
}

func invalidValueHint(e *ExtraFlagError) string {
	if len(e.Allowed) > 0 {
		subject := "The flag"
		if e.Flag != "" {
			subject = e.Flag
		}
		return subject + " accepts only " + strings.Join(e.Allowed, ", ") + ": rerun with one of those values, or drop the flag."
	}
	if e.Flag != "" {
		return e.Flag + " is a boolean flag: use " + e.Flag + " (true), " + e.Flag + "=true, or " + e.Flag + "=false, or drop the flag."
	}
	return "Boolean flags accept true or false: use the flag bare or with =true/=false, or drop the flag."
}

// validateExtra rejects any element of extra that is not a whitelisted flag,
// is a whitelisted flag missing its value, or carries a value outside the
// flag's enum. Both "--flag value" and "--flag=value" forms are accepted.
// Every failure is returned as an *ExtraFlagError carrying the failure kind;
// the message text is the plain validation error.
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
		start := i

		name := arg
		value := ""
		hasInlineValue := false
		if idx := strings.IndexByte(arg, '='); idx >= 0 {
			name, value, hasInlineValue = arg[:idx], arg[idx+1:], true
		}

		spec, ok := allowed[name]
		if !ok {
			flag := name
			if !strings.HasPrefix(flag, "-") {
				flag = ""
			}
			return &ExtraFlagError{Kind: ExtraFlagUnknown, Flag: flag,
				err: fmt.Errorf("flag not allowed: %s", arg)}
		}

		if !spec.takesValue {
			// Boolean flags accept a bare form or an explicit --flag=<value>.
			// pflag parses that value with strconv.ParseBool (see pflag's
			// boolConv), so validate with the same function to match the CLI
			// exactly rather than guessing a narrower grammar.
			if hasInlineValue {
				if _, err := strconv.ParseBool(value); err != nil {
					return &ExtraFlagError{Kind: ExtraFlagInvalidValue, Flag: name,
						err: fmt.Errorf("flag %s: invalid boolean value %q", name, value)}
				}
			}
			continue
		}

		if !hasInlineValue {
			i++
			if i >= len(extra) {
				return missingValueError(name, extra, start, allowed,
					fmt.Errorf("flag %s requires a value", name))
			}
			value = extra[i]
		}

		if strings.HasPrefix(value, "-") {
			return missingValueError(name, extra, start, allowed,
				fmt.Errorf("flag %s requires a value, got %q which looks like a flag", name, value))
		}

		if len(spec.enum) > 0 && !slices.Contains(spec.enum, strings.ToLower(value)) {
			return &ExtraFlagError{Kind: ExtraFlagInvalidValue, Flag: name,
				Allowed: slices.Clone(spec.enum),
				err: fmt.Errorf("flag %s: invalid value %q (allowed: %s)",
					name, value, strings.Join(spec.enum, ", "))}
		}
	}
	return nil
}

func missingValueError(name string, extra []string, start int, allowed map[string]extraFlagSpec, err error) *ExtraFlagError {
	missing := missingValueFlags(extra, start, allowed)
	if !slices.Contains(missing, name) {
		missing = append([]string{name}, missing...)
	}
	return &ExtraFlagError{Kind: ExtraFlagMissingValue, Flag: name, MissingFlags: missing, err: err}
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
