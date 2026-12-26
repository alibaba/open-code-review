// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestProviderNameEmptySelection(t *testing.T) {
	for _, active := range []string{"", "OpenAI", "OPENAI"} {
		t.Run(active, func(t *testing.T) {
			cfg := &Config{Provider: active, Model: "Keep", Providers: map[string]ProviderEntry{"OpenAI": {}, "openai": {}}}
			if err := setConfigValue(cfg, "provider", ""); err != nil {
				t.Fatal(err)
			}
			if cfg.Provider != "" || cfg.Model != "" || cfg.CustomProviders != nil || len(cfg.Providers) != 2 {
				t.Fatalf("empty selection changed provider entries: %#v", cfg)
			}
			path := isolatedConfigPath(t)
			const input = `{"provider":"OPENAI","model":"Keep","providers":{"OpenAI":{},"openai":{}},"custom_providers":{"Keep":{}}}`
			if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := runConfigSet("provider", ""); err != nil {
				t.Fatal(err)
			}
			loaded, err := LoadAppConfig(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, exists := loaded.CustomProviders[""]; exists || loaded.Provider != "" || loaded.Model != "" || len(loaded.CustomProviders) != 1 || len(loaded.Providers) != 2 {
				t.Fatalf("empty selection persisted an invalid entry: %#v", loaded)
			}
		})
	}
}

func TestProviderNameWhitespaceRejectedWithoutWrites(t *testing.T) {
	var cfg Config
	for _, name := range []string{" openai ", " My-Gateway ", "openai\t", "\tMy-Gateway", "Team. Gateway", "Team .Gateway", "Team. Gateway .V2"} {
		t.Run(name, func(t *testing.T) {
			if err := cfg.validateProviderName(name); err == nil || !strings.Contains(err.Error(), "invalid provider name") || !strings.Contains(err.Error(), "whitespace") {
				t.Fatalf("expected whitespace diagnostic: %v", err)
			}
			path := isolatedConfigPath(t)
			const input = `{"provider":"OpenAI","model":"Keep","providers":{"OpenAI":{}},"custom_providers":{"My-Gateway":{}}}`
			if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
				t.Fatal(err)
			}
			past := time.Now().Add(-2 * time.Second)
			if err := os.Chtimes(path, past, past); err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"provider", "providers." + name + ".model", "custom_providers." + name + ".model"} {
				value := "New-Model"
				if key == "provider" {
					value = name
				}
				if err := runConfigSet(key, value); err == nil || !strings.Contains(err.Error(), "invalid provider name") {
					t.Errorf("set %q accepted whitespace or gave the wrong diagnostic: %v", key, err)
				}
				if data, err := os.ReadFile(path); err != nil || string(data) != input {
					t.Fatalf("rejected set changed file bytes: %v", err)
				}
				if after, err := os.Stat(path); err != nil || !after.ModTime().Equal(before.ModTime()) {
					t.Fatalf("rejected set changed file mtime: %v", err)
				}
			}
		})
	}
	if err := cfg.validateProviderName("My Gateway.Team One"); err != nil {
		t.Fatalf("internal spaces should remain valid: %v", err)
	}
}

func TestProviderNameExactLegacyPadding(t *testing.T) {
	for _, name := range []string{" OpenAI ", " My-Gateway "} {
		t.Run(name, func(t *testing.T) {
			path := isolatedConfigPath(t)
			cfg := &Config{Provider: name, Model: "Keep"}
			entries := cfg.ensureProviderSection(name)
			entries[name] = ProviderEntry{Model: "Exact", TimeoutSec: 120}
			entries[strings.TrimSpace(name)] = ProviderEntry{Model: "Other", TimeoutSec: 60}
			if err := saveConfig(path, cfg); err != nil {
				t.Fatal(err)
			}
			if err := runConfigSet("provider", name); err != nil {
				t.Fatal(err)
			}
			if err := runConfigSet("providers."+name+".model", "Updated"); err != nil {
				t.Fatal(err)
			}
			if err := runConfigUnset("providers." + name + ".timeout_sec"); err != nil {
				t.Fatal(err)
			}
			saved, err := LoadAppConfig(path)
			if err != nil {
				t.Fatal(err)
			}
			entries = saved.ensureProviderSection(name)
			other := entries[strings.TrimSpace(name)]
			if saved.Provider != name || saved.Model != "Keep" || len(entries) != 2 || entries[name].Model != "Updated" || entries[name].TimeoutSec != 0 || other.Model != "Other" || other.TimeoutSec != 60 {
				t.Fatal("editing the exact legacy key changed its identity or its sibling")
			}
		})
	}
}

func TestProviderNameBlankActiveModel(t *testing.T) {
	cfg := &Config{Provider: "  ", Model: "Old"}
	if err := setConfigValue(cfg, "model", "New"); err != nil {
		t.Fatal(err)
	}
	if cfg.Model != "New" || cfg.CustomProviders != nil {
		t.Fatal("a blank active name must not create an empty provider key")
	}
	if _, err := modelConfigForProvider(cfg, ""); err == nil || !strings.Contains(err.Error(), "no provider configured") {
		t.Fatalf("unexpected model picker error: %v", err)
	}
}

func TestProviderNameDottedPresetUnset(t *testing.T) {
	for _, preset := range []string{"", "openai", "OpenAI"} {
		t.Run("preset="+preset, func(t *testing.T) {
			path := isolatedConfigPath(t)
			cfg := &Config{CustomProviders: map[string]ProviderEntry{"OpenAI.timeout_sec": {Model: "Keep"}}}
			if preset != "" {
				cfg.Providers = map[string]ProviderEntry{preset: {TimeoutSec: 120}}
			}
			if err := saveConfig(path, cfg); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			err = runConfigUnset("custom_providers.openai.timeout_sec")
			if preset == "" {
				if err != nil {
					t.Fatalf("unconfigured preset should not prevent deletion: %v", err)
				}
				loaded, err := LoadAppConfig(path)
				if err != nil || len(loaded.CustomProviders) != 0 || len(loaded.Providers) != 0 {
					t.Fatalf("dotted custom provider was not removed: %v", err)
				}
				return
			}
			hint := "providers." + preset + ".timeout_sec"
			if err == nil || !strings.Contains(err.Error(), "ambiguous") || !strings.Contains(err.Error(), hint) {
				t.Fatalf("expected an actionable ambiguity hint %q: %v", hint, err)
			}
			if after, err := os.ReadFile(path); err != nil || !bytes.Equal(after, before) {
				t.Fatalf("ambiguous unset changed config: %v", err)
			}
			if err := runConfigUnset(hint); err != nil {
				t.Fatalf("suggested field path failed: %v", err)
			}
			loaded, err := LoadAppConfig(path)
			if err != nil || loaded.Providers[preset].TimeoutSec != 0 || loaded.CustomProviders["OpenAI.timeout_sec"].Model != "Keep" {
				t.Fatalf("suggested path changed the wrong entry: %v", err)
			}
		})
	}
}

func TestProviderNameUnsetRejectsCoreFieldBeforePresetHint(t *testing.T) {
	path := isolatedConfigPath(t)
	const input = `{"providers":{"OpenAI":{"model":"Keep"}}}`
	if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	err := runConfigUnset("custom_providers.OpenAI.model")
	if err == nil || !strings.Contains(err.Error(), `cannot unset field "model"`) || strings.Contains(err.Error(), "use providers.OpenAI.model") {
		t.Fatalf("expected an unsupported-field error without an invalid hint: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != input {
		t.Fatalf("unsupported unset changed config: %v", err)
	}
}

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
	const hint = "providers.Team.GW.timeout_sec"
	err := runConfigUnset("custom_providers.team.gw.timeout_sec")
	if err == nil || !strings.Contains(err.Error(), "ambiguous") || !strings.Contains(err.Error(), "or "+hint+" to clear the field") {
		t.Fatalf("expected a field-only hint for the custom parent: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != input {
		t.Fatalf("ambiguous unset changed config: %v", err)
	}
	if err := runConfigUnset(hint); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * time.Second)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := runConfigUnset("providers.team.gw.timeout_sec"); err != nil {
		t.Fatal(err)
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(after, before) {
		t.Fatalf("idempotent unset changed file bytes: %v", err)
	}
	if after, err := os.Stat(path); err != nil || !after.ModTime().Equal(info.ModTime()) {
		t.Fatalf("idempotent unset changed file mtime: %v", err)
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
