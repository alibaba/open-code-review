// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"os"
	"reflect"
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
		{" OpenAI ", "OpenAI", "openai", false},
		{" OpenAI ", " OpenAI ", "openai", false},
		{"MY-GATEWAY", "My-Gateway", "", true},
		{"My-Gateway", "My-Gateway", "my-gateway", true},
		{" My-Gateway ", " My-Gateway ", "My-Gateway", true},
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

func TestProviderNameReservedCustomSelection(t *testing.T) {
	path := isolatedConfigPath(t)
	cfg := &Config{Provider: "openai", Model: "Keep",
		Providers:       map[string]ProviderEntry{"openai": {}},
		CustomProviders: map[string]ProviderEntry{"openai": {Models: []string{"Keep"}}},
	}
	m := newProviderTUI(cfg, path)
	m.activeTab = tabCustom
	next, _ := m.handleEnter()
	m = next.(providerTUIModel)
	if m.step != stepProvider || !strings.Contains(m.formError, "reserved") || !strings.Contains(m.formError, "rename") {
		t.Fatalf("expected a rename prompt before model edits: step=%v error=%q", m.step, m.formError)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("reserved selection wrote config")
	}
}

func TestHandleCustomFormEnter_ProviderNameValidation(t *testing.T) {
	for _, tc := range []struct {
		label, name, target string
		keys                []string
		wantError           []string
		nilConfig           bool
	}{
		{label: "empty", wantError: []string{"name", "required"}},
		{label: "whitespace", name: "   ", wantError: []string{"invalid provider name"}},
		{label: "padded", name: " Gateway", wantError: []string{"invalid provider name", "whitespace"}},
		{label: "empty segment", name: "Gateway..v2", wantError: []string{"invalid provider name"}},
		{label: "padded segment", name: "Gateway. v2", wantError: []string{"invalid provider name", "whitespace"}},
		{label: "reserved", name: "OpenAI", wantError: []string{"reserved", "openai", "different"}},
		{label: "one collision", name: "MY-GATEWAY", keys: []string{"My-Gateway"}, wantError: []string{`["My-Gateway"]`, "different"}},
		{label: "three sorted collisions", name: "gAtEwAy", keys: []string{"gateway", "Gateway", "GATEWAY"}, wantError: []string{`["GATEWAY" "Gateway" "gateway"]`, "different"}},
		{label: "exact collision still lists siblings", name: "Gateway", keys: []string{"gateway", "Gateway", "GATEWAY"}, wantError: []string{`["GATEWAY" "Gateway" "gateway"]`}},
		{label: "case-only self edit", name: "MY-GATEWAY", target: "My-Gateway", keys: []string{"My-Gateway"}},
		{label: "unchanged self edit", name: "My-Gateway", target: "My-Gateway", keys: []string{"My-Gateway"}},
		{label: "unchanged edit with sibling", name: "My-Gateway", target: "My-Gateway", keys: []string{"My-Gateway", "my-gateway"}},
		{label: "unchanged legacy padding", name: " Gateway ", target: " Gateway ", keys: []string{" Gateway ", "Gateway"}},
		{label: "case-only edit with sibling", name: "MY-GATEWAY", target: "My-Gateway", keys: []string{"My-Gateway", "my-gateway"}, wantError: []string{`["my-gateway"]`}},
		{label: "reserved unchanged edit", name: "OpenAI", target: "OpenAI", keys: []string{"OpenAI"}, wantError: []string{"reserved", "different"}},
		{label: "reserved provider renamed", name: "Gateway", target: "OpenAI", keys: []string{"OpenAI"}},
		{label: "nil config valid", name: "Gateway", nilConfig: true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			path := isolatedConfigPath(t)
			cfg := &Config{Provider: "Other", Model: "Other-Model", CustomProviders: map[string]ProviderEntry{}}
			for _, key := range tc.keys {
				cfg.CustomProviders[key] = ProviderEntry{APIKey: "dummy-secret", APIKeyCmd: "dummy-secret-command", Model: "Saved"}
			}
			before := cloneCustomProvidersMap(cfg.CustomProviders)
			m := newProviderTUI(cfg, path)
			if tc.nilConfig {
				cfg, m.existingCfg = nil, nil
			}
			m.activeTab = tabCustom
			m.creatingCustom = tc.target == ""
			m.editingCustom = tc.target != ""
			m.editTargetName = tc.target
			m.cpNameInput.SetValue(tc.name)
			m.cpNameInput.Focus()
			next, _ := m.handleCustomFormEnter()
			m = next.(providerTUIModel)
			if len(tc.wantError) == 0 {
				if m.cpStep != cpStepProtocol || m.formError != "" || m.cpNameInput.Focused() {
					t.Fatalf("valid name did not advance: step=%v error=%q", m.cpStep, m.formError)
				}
			} else {
				if m.cpStep != cpStepName || !m.cpNameInput.Focused() {
					t.Fatalf("invalid name lost focus: step=%v error=%q", m.cpStep, m.formError)
				}
				for _, fragment := range tc.wantError {
					if !strings.Contains(m.formError, fragment) {
						t.Errorf("error %q does not contain %q", m.formError, fragment)
					}
				}
				if strings.Contains(m.formError, "dummy-secret") || strings.Contains(m.View().Content, "dummy-secret") {
					t.Fatal("name validation exposed credentials")
				}
			}
			if cfg != nil && (cfg.Provider != "Other" || cfg.Model != "Other-Model" || !reflect.DeepEqual(cfg.CustomProviders, before)) {
				t.Fatal("name entry changed configuration")
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("name entry wrote configuration")
			}
		})
	}
}

func TestHandleCustomFormEnter_FinalNameValidationFocus(t *testing.T) {
	for _, tc := range []struct {
		label, name, target string
		keys                []string
		wantError           string
	}{
		{"invalid rename", "Gateway..v2", "Old", []string{"Old"}, "invalid provider name"},
		{"case collision", "Gateway", "Old", []string{"Old", "Gateway", "gateway"}, `["Gateway" "gateway"]`},
		{"rename to sibling", "gateway", "Gateway", []string{"Gateway", "gateway"}, `["gateway"]`},
		{"reserved unchanged edit", "OpenAI", "OpenAI", []string{"OpenAI"}, "reserved"},
		{"reserved create", "OpenAI", "", nil, "reserved"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			path := isolatedConfigPath(t)
			cfg := &Config{CustomProviders: map[string]ProviderEntry{}}
			for _, key := range tc.keys {
				cfg.CustomProviders[key] = ProviderEntry{Model: "Saved", APIKey: "dummy-secret"}
			}
			before := cloneCustomProvidersMap(cfg.CustomProviders)
			m := newProviderTUI(cfg, path)
			m.activeTab = tabCustom
			m.editingCustom, m.creatingCustom = tc.target != "", tc.target == ""
			m.editTargetName = tc.target
			m.cpNameInput.SetValue(tc.name)
			m.cpStep = cpStepAuthHeader
			m.cpAuthInput.Focus()
			next, _ := m.handleCustomFormEnter()
			m = next.(providerTUIModel)
			if m.cpStep != cpStepName || !m.cpNameInput.Focused() || m.cpAuthInput.Focused() {
				t.Errorf("final name error did not return focus: step=%v error=%q", m.cpStep, m.formError)
			}
			if !strings.Contains(m.formError, tc.wantError) || strings.Contains(m.formError, "dummy-secret") {
				t.Errorf("wrong final name error: %q", m.formError)
			}
			if m.savedInSession || m.confirmed || !reflect.DeepEqual(cfg.CustomProviders, before) {
				t.Fatal("invalid final name changed configuration")
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("invalid final name wrote configuration")
			}
		})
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
