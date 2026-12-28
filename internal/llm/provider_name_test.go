// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
)

func TestResolveProviderName(t *testing.T) {
	for _, tc := range []struct {
		input, want      string
		builtins, custom []string
		ambiguous        string
	}{
		{"OpenAI", "openai", nil, nil, ""},
		{"My-Gateway", "My-Gateway", nil, nil, ""},
		{"OPENAI", "OpenAI", []string{"OpenAI"}, []string{"OPENAI"}, ""},
		{"my-gateway", "My-Gateway", []string{"my-gateway"}, []string{"My-Gateway"}, ""},
		{"OpenAI", "OpenAI", []string{"openai", "OpenAI"}, nil, ""},
		{"openai", "openai", []string{"OpenAI", "openai"}, nil, ""},
		{"OPENAI", "", []string{"openai", "OpenAI", "OpenAi"}, nil, `["OpenAI" "OpenAi" "openai"]`},
		{"Team.GW", "Team.GW", nil, []string{"team.gw", "Team.GW"}, ""},
		{"TEAM.GW", "", nil, []string{"team.gw", "Team.GW"}, `["Team.GW" "team.gw"]`},
		{"unrelated", "unrelated", []string{"openai", "OpenAI"}, []string{"gw", "GW"}, ""},
		{" openai ", " openai ", []string{"openai"}, nil, ""},
		{" OPENAI ", " OpenAI ", []string{" OpenAI ", "openai"}, nil, ""},
		{" Team ", " Team ", nil, []string{"Team"}, ""},
		{" Team ", " Team ", nil, []string{" Team ", "Team"}, ""},
		{" TEAM ", " Team ", nil, []string{" Team ", "Team"}, ""},
		{" TEAM ", "", nil, []string{" team ", " Team ", "Team"}, `[" Team " " team "]`},
		{"", "", nil, nil, ""},
	} {
		t.Run(tc.input, func(t *testing.T) {
			entries := func(names []string) map[string]string {
				out := make(map[string]string)
				for _, name := range names {
					out[name] = "dummy-secret"
				}
				return out
			}
			got, err := ResolveProviderName(tc.input, entries(tc.builtins), entries(tc.custom))
			if tc.ambiguous != "" {
				if got != "" || err == nil || !strings.Contains(err.Error(), "ambiguous") || !strings.Contains(err.Error(), tc.ambiguous) || strings.Contains(err.Error(), "dummy-secret") {
					t.Fatalf("want only the sorted matching names, got %q, %v", got, err)
				}
			} else if got != tc.want || err != nil {
				t.Fatalf("got %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestResolveEndpointProviderSpelling(t *testing.T) {
	clearAllEnv(t)
	first := providerEntryConfig{APIKey: "dummy-first", URL: "https://one.invalid/v1", Protocol: "openai", TimeoutSec: 120}
	second := providerEntryConfig{APIKey: "dummy-second", URL: "https://two.invalid/v1", Model: "Second", Protocol: "openai", TimeoutSec: 600}
	for _, tc := range []struct {
		saved, alias, other string
	}{
		{"OpenAI", "OPENAI", "openai"},
		{"My-Gateway", "MY-GATEWAY", "my-gateway"},
	} {
		t.Run(tc.saved, func(t *testing.T) {
			entries := map[string]providerEntryConfig{tc.saved: first}
			cfg := configFile{Provider: tc.alias, Model: "Fallback-ID"}
			if _, preset := LookupProvider(tc.saved); preset {
				cfg.Providers = entries
			} else {
				cfg.CustomProviders = entries
			}
			check := func(override, key, model string, want providerEntryConfig) {
				t.Helper()
				path, before := writeResolverConfig(t, cfg)
				ep, err := ResolveEndpointWithOptions(path, ResolveOptions{Provider: override})
				if key == "" {
					if err == nil || !strings.Contains(err.Error(), "ambiguous") {
						t.Fatalf("expected ambiguity, got %v", err)
					}
				} else if err != nil || ep.Provider != key || ep.Model != model || ep.URL != want.URL || ep.Token != want.APIKey || ep.Timeout != time.Duration(want.TimeoutSec)*time.Second {
					t.Fatalf("override %q: got %q %q %q, %v", override, ep.Provider, ep.Model, ep.URL, err)
				}
				if after, err := os.ReadFile(path); err != nil || !bytes.Equal(after, before) {
					t.Fatalf("resolution changed config: %v", err)
				}
			}
			check("", tc.saved, "Fallback-ID", first)
			check(tc.other, tc.saved, "Fallback-ID", first)
			entries[tc.other] = second
			check("", "", "", providerEntryConfig{})
			check(tc.other, tc.other, "Second", second)
			cfg.Provider = tc.saved
			check(tc.alias, "", "", providerEntryConfig{})
			check(tc.saved, tc.saved, "Fallback-ID", first)
			check(tc.other, tc.other, "Second", second)
			padded := " " + tc.saved + " "
			check(padded, tc.saved, "Fallback-ID", first)
			entries[padded] = second
			check(padded, tc.saved, "Fallback-ID", first)
			cfg.Provider = padded
			check("", padded, "Second", second)
			check(" "+tc.other+" ", tc.other, "Second", second)
		})
	}
}
