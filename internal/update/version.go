// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package update

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	versionOutputRE = regexp.MustCompile(`(?m)^open-code-review\s+v?([0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?)(?:\s|$)`)
	versionRE       = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
	devVersionRE    = regexp.MustCompile(`(?m)^open-code-review\s+dev(?:\s|$)`)
)

// isDevelopmentVersionOutput reports whether `ocr version` identified itself
// as an unversioned development build (the Go default when no version is
// stamped with ldflags).
func isDevelopmentVersionOutput(output string) bool {
	return devVersionRE.MatchString(output)
}

// parseVersionOutput extracts the release version from `ocr version` output.
func parseVersionOutput(output string) (string, bool) {
	match := versionOutputRE.FindStringSubmatch(output)
	if match == nil {
		return "", false
	}
	if _, _, ok := splitVersion(match[1]); !ok {
		return "", false
	}
	return match[1], true
}

func parseStableVersion(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	// Homebrew reports the formula revision as a "_N" suffix (for example
	// "1.15.0_1" for a bottle rebuild). It is not part of the semver version
	// the binary reports, so strip it before validating and comparing; the
	// returned version is the normalized semver string.
	if i := strings.LastIndex(raw, "_"); i > 0 && i+1 < len(raw) && allDigits(raw[i+1:]) {
		raw = raw[:i]
	}
	if !versionRE.MatchString(raw) {
		return "", false
	}
	if _, _, ok := splitVersion(raw); !ok {
		return "", false
	}
	return raw, true
}

func allDigits(value string) bool {
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

// greaterVersion reports whether a is a newer release than b. Inputs are
// normalized first (stripping a Homebrew "_N" revision suffix) so the
// comparison uses the same values that were validated.
func greaterVersion(a, b string) bool {
	normA, ok := parseStableVersion(a)
	if !ok {
		return false
	}
	normB, ok := parseStableVersion(b)
	if !ok {
		return false
	}
	cmp, ok := compareVersions(normA, normB)
	return ok && cmp > 0
}

// compareVersions compares two semantic versions. It reports ok = false when
// either core version cannot be parsed as three integers.
func compareVersions(a, b string) (int, bool) {
	coreA, preA, okA := splitVersion(a)
	coreB, preB, okB := splitVersion(b)
	if !okA || !okB {
		return 0, false
	}
	for i := 0; i < 3; i++ {
		if coreA[i] == coreB[i] {
			continue
		}
		if coreA[i] > coreB[i] {
			return 1, true
		}
		return -1, true
	}
	if preA == preB {
		return 0, true
	}
	if preA == "" {
		return 1, true
	}
	if preB == "" {
		return -1, true
	}
	return comparePrerelease(preA, preB), true
}

func splitVersion(version string) ([3]int, string, bool) {
	version = strings.SplitN(version, "+", 2)[0]
	pre := ""
	if i := strings.Index(version, "-"); i >= 0 {
		pre = version[i+1:]
		version = version[:i]
	}
	parts := strings.Split(version, ".")
	var core [3]int
	if len(parts) != 3 {
		return core, "", false
	}
	for i := 0; i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return [3]int{}, "", false
		}
		core[i] = n
	}
	return core, pre, true
}

func comparePrerelease(a, b string) int {
	partsA := strings.Split(a, ".")
	partsB := strings.Split(b, ".")
	for i := 0; i < len(partsA) && i < len(partsB); i++ {
		if partsA[i] == partsB[i] {
			continue
		}
		numA, isNumA := isNumericIdentifier(partsA[i])
		numB, isNumB := isNumericIdentifier(partsB[i])
		switch {
		case isNumA && isNumB:
			if cmp := compareNumericIdentifiers(numA, numB); cmp != 0 {
				return cmp
			}
		case isNumA:
			// Numeric identifiers rank below alphanumeric ones (semver §11).
			return -1
		case isNumB:
			return 1
		default:
			if partsA[i] > partsB[i] {
				return 1
			}
			return -1
		}
	}
	if len(partsA) > len(partsB) {
		return 1
	}
	if len(partsA) < len(partsB) {
		return -1
	}
	return 0
}

// isNumericIdentifier reports whether a prerelease identifier consists only of
// ASCII digits. A leading "-" or "+" is not numeric, and a value too large
// for an int is still numeric.
func isNumericIdentifier(s string) (string, bool) {
	if s == "" {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return "", false
		}
	}
	return s, true
}

// compareNumericIdentifiers compares two digit strings without converting them
// to int, so identifiers larger than int are ordered correctly. Leading zeros
// are ignored when comparing values.
func compareNumericIdentifiers(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		if len(a) > len(b) {
			return 1
		}
		return -1
	}
	if a == b {
		return 0
	}
	if a > b {
		return 1
	}
	return -1
}
