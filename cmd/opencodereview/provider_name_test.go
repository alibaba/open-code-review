// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestProviderNameConfigCommands(t *testing.T) {
	path := isolatedConfigPath(t)
	for _, step := range [][2]string{
		{"provider", "OpenAI"},
		{"model", "demo-model"},
		{"providers.OpenAI.timeout_sec", "120"},
		{"providers.openai.timeout_sec", ""},
		{"providers.openai.timeout_sec", "600"},
	} {
		var err error
		if step[1] == "" {
			err = runConfigUnset(step[0])
		} else {
			err = runConfigSet(step[0], step[1])
		}
		if err != nil {
			t.Fatalf("%v: %v", step, err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := decodeConfigDocument(t, data)
	want := decodeConfigDocument(t, []byte(`{"openai":{"model":"demo-model","timeout_sec":600}}`))
	if got["provider"] != "openai" || !reflect.DeepEqual(got["providers"], want) {
		t.Fatalf("unexpected settings: %s", data)
	}
}

func TestProviderNamePreservesExistingKey(t *testing.T) {
	for _, name := range []string{"OpenAI", "My-Gateway", "Team.Gateway"} {
		t.Run(name, func(t *testing.T) {
			cfg := &Config{Provider: strings.ToUpper(name), Model: "Fallback-ID"}
			entries := cfg.ensureProviderSection(name)
			entries[name] = ProviderEntry{APIKey: "dummy", URL: "https://example.invalid/Keep"}
			for _, step := range [][2]string{
				{"model", "Model-ID"},
				{"provider", strings.ToLower(name)},
				{"providers." + strings.ToUpper(name) + ".timeout_sec", "600"},
			} {
				if err := setConfigValue(cfg, step[0], step[1]); err != nil {
					t.Fatal(err)
				}
			}
			want := ProviderEntry{Model: "Model-ID", TimeoutSec: 600, APIKey: "dummy", URL: "https://example.invalid/Keep"}
			if cfg.Provider != name || cfg.Model != "Fallback-ID" || len(entries) != 1 || !reflect.DeepEqual(entries[name], want) {
				t.Fatalf("unexpected selection or entry for %q", name)
			}
		})
	}
}

func TestProviderNameAmbiguousEditsDoNotWrite(t *testing.T) {
	path := isolatedConfigPath(t)
	const input = `{"provider":"OPENAI","providers":{"OpenAI":{"api_key":"dummy-secret"},"openai":{}},
		"custom_providers":{"My-Gateway":{},"my-gateway":{"api_key":"dummy-secret"}}}`
	if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ key, value, matches string }{
		{"provider", "OPENAI", `["OpenAI" "openai"]`},
		{"model", "new", `["OpenAI" "openai"]`},
		{"providers.OPENAI.timeout_sec", "120", `["OpenAI" "openai"]`},
		{"custom_providers.OPENAI.timeout_sec", "120", `["OpenAI" "openai"]`},
		{"providers.OPENAI.timeout_sec", "", `["OpenAI" "openai"]`},
		{"custom_providers.OPENAI.timeout_sec", "", `["OpenAI" "openai"]`},
		{"provider", "MY-GATEWAY", `["My-Gateway" "my-gateway"]`},
		{"custom_providers.MY-GATEWAY.model", "new", `["My-Gateway" "my-gateway"]`},
		{"providers.MY-GATEWAY.timeout_sec", "", `["My-Gateway" "my-gateway"]`},
		{"custom_providers.MY-GATEWAY", "", `["My-Gateway" "my-gateway"]`},
	} {
		var err error
		if tc.value == "" {
			err = runConfigUnset(tc.key)
		} else {
			err = runConfigSet(tc.key, tc.value)
		}
		if err == nil || !strings.Contains(err.Error(), tc.matches) || strings.Contains(err.Error(), "dummy-secret") {
			t.Fatalf("wrong diagnostic for %q: %v", tc.key, err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != input {
			t.Fatalf("%q changed config: %v", tc.key, err)
		}
	}
	if err := runConfigSet("provider", "anthropic"); err != nil {
		t.Fatalf("unrelated provider blocked: %v", err)
	}
}

func TestProviderNamePresetHintsTargetExactEntry(t *testing.T) {
	path := isolatedConfigPath(t)
	const input = `{"providers":{"OpenAI":{"timeout_sec":120},"openai":{"timeout_sec":60}}}`
	if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	const wrong, hint = "custom_providers.OpenAI.timeout_sec", "providers.OpenAI.timeout_sec"
	for _, unset := range []bool{false, true} {
		apply := func(key string) error {
			if unset {
				return runConfigUnset(key)
			}
			return runConfigSet(key, "600")
		}
		if err := apply(wrong); err == nil || !strings.Contains(err.Error(), "use "+hint) {
			t.Fatalf("incorrect hint: %v", err)
		}
		if err := apply(hint); err != nil {
			t.Fatal(err)
		}
		want := 600
		if unset {
			want = 0
		}
		cfg, err := LoadAppConfig(path)
		if err != nil || len(cfg.Providers) != 2 || cfg.Providers["OpenAI"].TimeoutSec != want || cfg.Providers["openai"].TimeoutSec != 60 {
			t.Fatalf("hint targeted the wrong entry: %v", err)
		}
	}
}

func TestProviderNameLegacyCustomDeletion(t *testing.T) {
	path := isolatedConfigPath(t)
	const input = `{"provider":"openai","model":"Keep","providers":{"OpenAI":{"timeout_sec":120}},
		"custom_providers":{"OpenAI":{},"openai":{},"openai.timeout_sec":{}}}`
	if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runConfigUnset("custom_providers.OpenAI.timeout_sec"); err == nil || !strings.Contains(err.Error(), "providers.OpenAI.timeout_sec") {
		t.Fatalf("expected a field hint without deleting the dotted provider: %v", err)
	}
	if err := runConfigUnset("custom_providers.openai"); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadAppConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	_, other := cfg.CustomProviders["OpenAI"]
	_, dotted := cfg.CustomProviders["openai.timeout_sec"]
	if len(cfg.CustomProviders) != 2 || !other || !dotted || cfg.Provider != "openai" || cfg.Model != "Keep" || cfg.Providers["OpenAI"].TimeoutSec != 120 {
		t.Fatal("custom deletion affected another entry or the active preset")
	}
}

func TestProviderNameDottedUnset(t *testing.T) {
	path := isolatedConfigPath(t)
	const input = `{"provider":"TEAM.GW","custom_providers":{"Team.GW":{"timeout_sec":120},"Team.GW.timeout_sec":{"model":"Keep"}}}`
	if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runConfigUnset("custom_providers.team.gw.timeout_sec"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("expected ambiguity: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != input {
		t.Fatalf("ambiguous unset changed config: %v", err)
	}
	for range 2 {
		if err := runConfigUnset("providers.team.gw.timeout_sec"); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := LoadAppConfig(path)
	if err != nil || len(cfg.CustomProviders) != 2 || cfg.CustomProviders["Team.GW"].TimeoutSec != 0 || cfg.CustomProviders["Team.GW.timeout_sec"].Model != "Keep" {
		t.Fatalf("field removal changed provider identity: %v", err)
	}
	if err := runConfigUnset("custom_providers.Team.GW.timeout_sec"); err != nil {
		t.Fatal(err)
	}
	if err := runConfigUnset("custom_providers.team.gw"); err != nil {
		t.Fatal(err)
	}
	if cfg, err := LoadAppConfig(path); err != nil || len(cfg.CustomProviders) != 0 || cfg.Provider != "" {
		t.Fatalf("expected both entries and active selection removed: %v", err)
	}
}
