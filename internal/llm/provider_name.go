// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import (
	"fmt"
	"slices"
	"strings"
)

// ResolveProviderName returns the saved key, or the spelling to use for a new
// entry. The CLI and runtime decode the same sections into different types.
func ResolveProviderName[T any](name string, providers, customProviders map[string]T) (string, error) {
	preset, builtin := LookupProvider(name)
	if !builtin {
		return MatchProviderName(name, customProviders)
	}
	key, err := MatchProviderName(name, providers)
	// LookupProvider trims for registry lookup, but spaces are part of saved keys.
	if _, exists := providers[key]; !exists && err == nil && strings.EqualFold(name, preset.Name) {
		return preset.Name, nil
	}
	return key, err
}

// MatchProviderName searches a single section, returning the original name on a miss.
// Whole-entry deletion must search custom_providers even for legacy names
// that are now reserved by a preset.
func MatchProviderName[T any](name string, entries map[string]T) (string, error) {
	if _, exact := entries[name]; exact {
		return name, nil
	}
	var matches []string
	for key := range entries {
		if strings.EqualFold(key, name) {
			matches = append(matches, key)
		}
	}
	switch len(matches) {
	case 0:
		return name, nil
	case 1:
		return matches[0], nil
	default:
		slices.Sort(matches)
		return "", fmt.Errorf("ambiguous provider %q: matches %q; use the exact spelling", name, matches)
	}
}
