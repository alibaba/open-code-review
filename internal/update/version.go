// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package update

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	versionOutputRE = regexp.MustCompile(`(?m)^open-code-review\s+v?([0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.-]+)?)`)
	versionRE       = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.-]+)?$`)
)

// parseVersionOutput extracts the release version from `ocr version` output.
func parseVersionOutput(output string) (string, bool) {
	match := versionOutputRE.FindStringSubmatch(output)
	if match == nil {
		return "", false
	}
	return match[1], true
}

func parseStableVersion(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if !versionRE.MatchString(raw) {
		return "", false
	}
	return raw, true
}

// greaterVersion reports whether a is a newer release than b.
func greaterVersion(a, b string) bool {
	if _, ok := parseStableVersion(a); !ok {
		return false
	}
	if _, ok := parseStableVersion(b); !ok {
		return false
	}
	return compareVersions(a, b) > 0
}

func compareVersions(a, b string) int {
	coreA, preA := splitVersion(a)
	coreB, preB := splitVersion(b)
	for i := 0; i < 3; i++ {
		if coreA[i] == coreB[i] {
			continue
		}
		if coreA[i] > coreB[i] {
			return 1
		}
		return -1
	}
	if preA == preB {
		return 0
	}
	if preA == "" {
		return 1
	}
	if preB == "" {
		return -1
	}
	return comparePrerelease(preA, preB)
}

func splitVersion(version string) ([3]int, string) {
	version = strings.SplitN(version, "+", 2)[0]
	pre := ""
	if i := strings.Index(version, "-"); i >= 0 {
		pre = version[i+1:]
		version = version[:i]
	}
	parts := strings.Split(version, ".")
	var core [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		core[i], _ = strconv.Atoi(parts[i])
	}
	return core, pre
}

func comparePrerelease(a, b string) int {
	partsA := strings.Split(a, ".")
	partsB := strings.Split(b, ".")
	for i := 0; i < len(partsA) && i < len(partsB); i++ {
		if partsA[i] == partsB[i] {
			continue
		}
		numA, errA := strconv.Atoi(partsA[i])
		numB, errB := strconv.Atoi(partsB[i])
		switch {
		case errA == nil && errB == nil:
			if numA > numB {
				return 1
			}
			return -1
		case errA == nil:
			return -1
		case errB == nil:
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
