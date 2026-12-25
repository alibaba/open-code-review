// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestProviderNamePickers(t *testing.T) {
	isolateLLMConnectionTest(t)
	for _, tc := range []struct {
		active, saved, other string
		custom               bool
	}{
		{"OPENAI", "OpenAI", "", false},
		{"OpenAI", "OpenAI", "openai", false},
		{"MY-GATEWAY", "My-Gateway", "", true},
		{"My-Gateway", "My-Gateway", "my-gateway", true},
	} {
		t.Run(tc.active, func(t *testing.T) {
			path := isolatedConfigPath(t)
			cfg := &Config{Provider: tc.active}
			entries := cfg.ensureProviderSection(tc.saved)
			const endpoint = "https://one.invalid/Gateway"
			entries[tc.saved] = ProviderEntry{
				Model: "Model-A", Models: []string{"Model-A", "Model-B"},
				URL: endpoint, APIKey: "dummy-a", Protocol: "openai",
			}
			if tc.other != "" {
				entries[tc.other] = ProviderEntry{Model: "Other", URL: "https://two.invalid", APIKey: "dummy-b"}
			}
			size := len(entries)
			picker, err := modelConfigForProvider(cfg, path)
			if err != nil {
				t.Fatal(err)
			}
			models := newModelTUIConfig(picker)
			if models.providerName != tc.saved || models.selectedModel() != "Model-A" || !strings.Contains(models.View().Content, endpoint) {
				t.Fatalf("wrong model picker selection: %q %q", models.providerName, models.selectedModel())
			}
			if !tc.custom && models.provider.Name != "openai" {
				t.Fatal("lost preset identity")
			}
			m := newProviderTUI(cfg, path)
			if !strings.Contains(m.View().Content, "Model-A") {
				t.Fatal("active model missing from provider list")
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("opening a picker wrote config")
			}
			if err := models.persistAddedModelName("Added"); err != nil {
				t.Fatal(err)
			}
			m = newProviderTUI(cfg, path)
			enter := func() {
				next, _ := m.Update(enterKey())
				m = next.(providerTUIModel)
			}
			enter()
			if m.step != stepModel || m.selectedModelFromState() != "Model-A" || !slices.Contains(m.models(), "Added") {
				t.Fatalf("wrong model list: %v", m.models())
			}
			m.modelIdx = slices.Index(m.models(), "Model-B")
			if m.modelIdx < 0 {
				t.Fatal("saved model missing")
			}
			enter()
			if !m.apiKeyMasked || m.apiKeyOriginal != "dummy-a" {
				t.Fatal("wrong credential selected")
			}
			enter()
			if !m.confirmed || m.result().provider != tc.saved {
				t.Fatalf("wrong provider selected: %q", m.result().provider)
			}
			apply := applyOfficialProviderConfig
			if tc.custom {
				apply = applyCustomProviderConfig
			}
			if err := apply(path, cfg, m.result()); err != nil {
				t.Fatal(err)
			}
			saved, err := LoadAppConfig(path)
			if err != nil {
				t.Fatal(err)
			}
			entries = saved.ensureProviderSection(tc.saved)
			got := entries[tc.saved]
			if saved.Provider != tc.saved || len(entries) != size || got.Model != "Model-B" || got.URL != endpoint || got.APIKey != "dummy-a" || !slices.Contains(got.Models, "Added") {
				t.Fatal("picker wrote to the wrong entry")
			}
			if tc.other != "" && entries[tc.other].Model != "Other" {
				t.Fatal("picker changed the other spelling")
			}
		})
	}
}

func TestProviderNamePickerAmbiguity(t *testing.T) {
	path := isolatedConfigPath(t)
	cfg := &Config{Provider: "OPENAI", Providers: map[string]ProviderEntry{
		"OpenAI": {APIKey: "dummy-secret"}, "openai": {APIKey: "different-secret"},
	}}
	if _, err := modelConfigForProvider(cfg, path); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("model picker did not reject ambiguity: %v", err)
	}
	m := newProviderTUI(cfg, path)
	next, _ := m.Update(enterKey())
	m = next.(providerTUIModel)
	if m.step != stepProvider || m.apiKeyOriginal != "" || !strings.Contains(m.View().Content, `["OpenAI" "openai"]`) {
		t.Fatal("provider picker should show the conflict before opening a model or credential")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("ambiguous selection wrote config")
	}
}

func TestProviderNameCustomFormCollisions(t *testing.T) {
	for _, name := range []string{"MY-GATEWAY", "OpenAI"} {
		t.Run(name, func(t *testing.T) {
			path := isolatedConfigPath(t)
			cfg := &Config{Provider: "other", CustomProviders: map[string]ProviderEntry{"My-Gateway": {}, "Other": {}}}
			m := newProviderTUI(cfg, path)
			m.enterEditCustomProvider()
			m.cpNameInput.SetValue(name)
			if err := m.applyEditCustomProviderSave(); err == nil {
				t.Fatal("rename accepted a conflicting or reserved name")
			}
			m.editingCustom, m.creatingCustom, m.editTargetName = false, true, ""
			next, _ := m.applyCreateCustomProvider()
			if next.(providerTUIModel).formError == "" || len(cfg.CustomProviders) != 2 {
				t.Fatal("creation accepted a conflicting or reserved name")
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("failed edit wrote config")
			}
		})
	}
}
