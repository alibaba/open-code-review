// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func writeRawFixture(t *testing.T, input string) string {
	t.Helper()
	path := isolatedConfigPath(t)
	if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertRawConfig(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decodeConfigDocument(t, data), decodeConfigDocument(t, []byte(want))) {
		t.Fatalf("saved document = %s; want %s", data, want)
	}
}

func TestEditConfigPreservesRawSiblings(t *testing.T) {
	path := writeRawFixture(t, `{"llm":{"extra_body":{"seed":9007199254740993}},"telemetry":{"enabled":false},"effort":"high"}`)
	if err := runConfigUnset("effort"); err != nil {
		t.Fatal(err)
	}
	assertRawConfig(t, path, `{"llm":{"extra_body":{"seed":9007199254740993}},"telemetry":{"enabled":false}}`)
}

// Exercise both the computed typed changes and explicit writes of a Go zero
// value, where a plain before/after diff alone cannot express the user's edit.
func TestEditConfigAssignments(t *testing.T) {
	const entry = `{"extra_body":{"seed":9007199254740993},"timeout_sec":0,"models":[],"extra_headers":{},"future":null}`
	const source = `{"provider":"team.gateway","model":null,"telemetry":{"enabled":false},"llm":` + entry + `,"providers":{"openai":` + entry + `},"Custom_Providers":{"team.gateway":` + entry + `},"mcp_servers":{"a.b":{"args":[],"headers":{}}},"future":null}`
	for _, tc := range []struct {
		key, input string
		path       []string
		want       any
	}{
		{"llm.Model", "x", []string{"llm", "model"}, "x"},
		{"providers.openai.model", "x", []string{"providers", "openai", "model"}, "x"},
		{"providers.team.gateway.model", "x", []string{"Custom_Providers", "team.gateway", "model"}, "x"},
		{"model", "x", []string{"Custom_Providers", "team.gateway", "model"}, "x"},
		{"mcp_servers.a.b.tools", "[]", []string{"mcp_servers", "a.b", "tools"}, []any{}},
		{"telemetry.ContentLog", "false", []string{"telemetry", "content_logging"}, false},
		{"providers.openai.max_retries", "0", []string{"providers", "openai", "max_retries"}, json.Number("0")},
		{"llm.ExtraBody", `{"seed":9007199254740995}`, []string{"llm", "extra_body"}, map[string]any{"seed": json.Number("9007199254740995")}},
		{"custom_providers.team.gateway.extra_body", `{"seed":9007199254740999}`, []string{"Custom_Providers", "team.gateway", "extra_body"}, map[string]any{"seed": json.Number("9007199254740999")}},
	} {
		t.Run(tc.key, func(t *testing.T) {
			path := writeRawFixture(t, source)
			if err := runConfigSet(tc.key, tc.input); err != nil {
				t.Fatal(err)
			}
			expected := decodeConfigDocument(t, []byte(source))
			parent := expected
			for _, name := range tc.path[:len(tc.path)-1] {
				parent = parent[name].(map[string]any)
			}
			parent[tc.path[len(tc.path)-1]] = tc.want
			want, err := json.Marshal(expected)
			if err != nil {
				t.Fatal(err)
			}
			assertRawConfig(t, path, string(want))
		})
	}
}

func TestEditConfigIntentionalDeletions(t *testing.T) {
	const input = `{"provider":"demo","MODEL":null,"effort":"","MAX_TOKENS":0,"custom_providers":{"demo":{"future":true},"keep":{}},"mcp_servers":{"a.b":{"args":[]},"keep":{"f":null}},"telemetry":{"enabled":false}}`
	path := writeRawFixture(t, input)
	for _, key := range []string{"custom_providers.demo", "mcp_servers.a.b", "effort", "max_tokens"} {
		if err := runConfigUnset(key); err != nil {
			t.Fatal(err)
		}
	}
	if err := runConfigSet("language", "en"); err != nil {
		t.Fatal(err)
	}
	assertRawConfig(t, path, `{"custom_providers":{"keep":{}},"mcp_servers":{"keep":{"f":null}},"telemetry":{"enabled":false},"language":"en"}`)
	path = writeRawFixture(t, `{"Provider":null,"MODEL":"","future":true}`)
	if err := runConfigUnset("provider"); err != nil {
		t.Fatal(err)
	}
	assertRawConfig(t, path, `{"future":true}`)
}

func TestEditConfigCasesAndRepeatedSections(t *testing.T) {
	tests := []struct{ name, key, input, source, want string }{
		{"split sections", "providers.openai.model", "new", `{"providers":{"openai":{"MODEL":null,"future":0}},"Providers":{"anthropic":{}},"p":1,"p":2}`, `{"providers":{"openai":{"MODEL":"new","future":0}},"Providers":{"anthropic":{}},"p":1,"p":2}`},
		{"map reset", "providers.openai.model", "new", `{"providers":{"old":{"future":0}},"Providers":null}`, `{"providers":{"old":{"future":0}},"Providers":null,"providers":{"openai":{"model":"new"}}}`},
		{"literal map keys", "providers.Team.a.model", "new", `{"Custom_Providers":{"Team.a":{"m":1},"team.a":{"m":2}},"custom_providers":{"Team\u002ea":{"MODEL":null,"future":1.2300}}}`, `{"Custom_Providers":{"Team.a":{"m":1},"team.a":{"m":2}},"custom_providers":{"Team\u002ea":{"MODEL":"new","future":1.2300}}}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := writeRawFixture(t, tc.source)
			if err := runConfigSet(tc.key, tc.input); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var compact bytes.Buffer
			if err = json.Compact(&compact, got); err != nil || compact.String() != tc.want {
				t.Fatalf("got %s; want %s; err=%v", compact.String(), tc.want, err)
			}
		})
	}
}

func TestEditConfigTUIRenameAndRepeatedSaves(t *testing.T) {
	const src = `{"provider":"old","model":null,"custom_providers":{"old":{"protocol":"openai","model":"one","models":["one"],"retry_codes":[],"extra_headers":{},"timeout_sec":0,"extra_body":{"seed":9007199254740993},"future":null}},"telemetry":{"enabled":false}}`
	path := writeRawFixture(t, src)
	cfg, err := loadOrCreateConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	p := newProviderTUI(cfg, path)
	p.activeTab, p.editingCustom, p.editTargetName = tabCustom, true, "old"
	p.cpProtocolIdx = 1
	p.cpNameInput.SetValue("new")
	if err := p.applyEditCustomProviderSave(); err != nil {
		t.Fatal(err)
	}
	m := newModelTUIConfig(modelTUIConfig{ExistingCfg: cfg, ConfigPath: path, ProviderName: "new", IsCustom: true})
	if err := m.persistAddedModelName("two"); err != nil {
		t.Fatal(err)
	}
	m.configPath = unwritableConfigPath(t)
	if err := m.persistAddedModelName("not-saved"); err == nil {
		t.Fatal("expected failed save")
	}
	m.configPath = path
	if err := m.persistAddedModelName("three"); err != nil {
		t.Fatal(err)
	}
	assertRawConfig(t, path, `{"provider":"new","custom_providers":{"new":{"protocol":"openai","model":"one","models":["one","two","three"],"retry_codes":[],"extra_headers":{},"timeout_sec":0,"extra_body":{"seed":9007199254740993},"future":null}},"telemetry":{"enabled":false}}`)
}

func TestEditConfigFailedProviderChangeIsNotSavedLater(t *testing.T) {
	const src = `{"provider":"one","custom_providers":{"one":{"model":"a","future":[],"extra_body":{"seed":9007199254740993}}},"telemetry":{"enabled":false}}`
	for _, change := range []string{"delete", "create"} {
		t.Run(change, func(t *testing.T) {
			path := writeRawFixture(t, src)
			cfg, err := loadOrCreateConfig(path)
			if err != nil {
				t.Fatal(err)
			}
			p := newProviderTUI(cfg, unwritableConfigPath(t))
			p.activeTab = tabCustom
			if change == "delete" {
				p.confirmingDelete, p.deleteTargetIdx, p.deleteTargetName = true, 0, "one"
				out, _ := p.updateDeleteConfirm("y")
				p = out.(providerTUIModel)
			} else {
				p.creatingCustom = true
				p.cpNameInput.SetValue("not-saved")
				p.cpProtocolIdx = 1
				out, _ := p.applyCreateCustomProvider()
				p = out.(providerTUIModel)
			}
			if p.formError == "" || p.savedInSession {
				t.Fatal("expected failed change")
			}
			cfg.Language = "en"
			if err := saveConfig(path, cfg); err != nil {
				t.Fatal(err)
			}
			assertRawConfig(t, path, `{"language":"en","provider":"one","custom_providers":{"one":{"model":"a","future":[],"extra_body":{"seed":9007199254740993}}},"telemetry":{"enabled":false}}`)
		})
	}
}

func TestEditConfigManualModeClearsEvenEmptySelection(t *testing.T) {
	path := writeRawFixture(t, `{"PROVIDER":"","model":null,"telemetry":{"enabled":false}}`)
	cfg, err := loadOrCreateConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := applyManualConfig(path, cfg, providerTUIResult{url: "http://127.0.0.1:1", protocol: "openai", model: "demo"}); err != nil {
		t.Fatal(err)
	}
	assertRawConfig(t, path, `{"llm":{"url":"http://127.0.0.1:1","model":"demo","use_anthropic":false,"protocol":"openai"},"telemetry":{"enabled":false}}`)
}

// Go's JSON tag matching uses Unicode simple case folding (not ToLower).
func TestEditConfigFoldedSectionAcrossSaves(t *testing.T) {
	const source = `{"cu\u017ftom_providers":{"keep":{"model":"original","opaque":9007199254740993},"target":{"model":"before","retry_codes":[]}}}`
	path := writeRawFixture(t, source)
	if err := runConfigSet("custom_providers.target.model", "after"); err != nil {
		t.Fatal(err)
	}
	after := `{"cu\u017ftom_providers":{"keep":{"model":"original","opaque":9007199254740993},"target":{"model":"after","retry_codes":[]}}}`
	assertRawConfig(t, path, after)
	cfg, err := loadOrCreateConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	entry := cfg.CustomProviders["target"]
	entry.Model = "latest"
	cfg.CustomProviders["target"] = entry
	if err := saveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Language = "en"
	if err := saveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	assertRawConfig(t, path, `{"cu\u017ftom_providers":{"keep":{"model":"original","opaque":9007199254740993},"target":{"model":"latest","retry_codes":[]}},"language":"en"}`)
}

func TestEditConfigLastEntryAfterMapReset(t *testing.T) {
	path := writeRawFixture(t, `{"custom_providers":{"keep":{"opaque":9007199254740993}},"CUSTOM_PROVIDERS":null,"Custom_Providers":{"old":{}}}`)
	if err := runConfigUnset("custom_providers.old"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, data); err != nil {
		t.Fatal(err)
	}
	const want = `{"custom_providers":{"keep":{"opaque":9007199254740993}},"CUSTOM_PROVIDERS":null}`
	if compact.String() != want {
		t.Fatalf("saved %s; want %s", compact.String(), want)
	}
	cfg, err := loadOrCreateConfig(path)
	if err != nil || cfg.CustomProviders != nil {
		t.Fatalf("reset entries reappeared: %v %v", cfg.CustomProviders, err)
	}
}
func TestEditConfigRollbackRemembersMissingProvider(t *testing.T) {
	for _, wizard := range []string{"provider", "model"} {
		t.Run(wizard, func(t *testing.T) {
			path := writeRawFixture(t, `{"provider":"openai","telemetry":{"enabled":false}}`)
			cfg, err := loadOrCreateConfig(path)
			if err != nil {
				t.Fatal(err)
			}
			bad := unwritableConfigPath(t)
			if wizard == "provider" {
				p := newProviderTUI(cfg, bad)
				p.activeTab = tabOfficial
				for i, entry := range p.providers {
					if entry.Name == "openai" {
						p.officialIdx = i
						break
					}
				}
				if ok, err := p.persistCustomModelName("not-saved"); ok || err == nil {
					t.Fatal("expected save to fail")
				}
			} else {
				m := newModelTUIConfig(modelTUIConfig{ExistingCfg: cfg, ConfigPath: bad, ProviderName: "openai"})
				if err := m.persistAddedModelName("not-saved"); err == nil {
					t.Fatal("expected save to fail")
				}
			}
			cfg.Language = "en"
			if err := saveConfig(path, cfg); err != nil {
				t.Fatal(err)
			}
			assertRawConfig(t, path, `{"language":"en","provider":"openai","telemetry":{"enabled":false}}`)
		})
	}
}
func TestEditConfigAmbientClearsShadowedMembers(t *testing.T) {
	path := writeRawFixture(t, `{"custom_providers":{"p":{"protocol":"openai","model":"one","models":["one"],"url":"http://example.invalid","URL":"","api_key":"fixture","API_KEY":"","auth_header":"original","Auth_Header":null,"future":null}}}`)
	cfg, err := loadOrCreateConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	m := newProviderTUI(cfg, path)
	m.activeTab = tabCustom
	m.enterEditCustomProvider()
	m.cpProtocolIdx = cpProtocolIndex("anthropic-bedrock")
	if err := m.applyEditCustomProviderSave(); err != nil {
		t.Fatal(err)
	}
	assertRawConfig(t, path, `{"custom_providers":{"p":{"model":"one","models":["one"],"protocol":"anthropic-bedrock","future":null}}}`)
}
