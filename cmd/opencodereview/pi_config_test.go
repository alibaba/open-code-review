// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetConfigPiProviderAndModel(t *testing.T) {
	cfg := &Config{
		Provider:  "openai",
		Model:     "gpt-4",
		Providers: map[string]ProviderEntry{"openai": {Model: "gpt-4"}},
	}
	if err := setConfigValue(cfg, "provider", "pi:openai"); err != nil {
		t.Fatalf("set provider: %v", err)
	}
	if cfg.Provider != "pi:openai" {
		t.Fatalf("provider = %q", cfg.Provider)
	}
	if cfg.Model != "" {
		t.Errorf("model = %q, want it cleared when the provider changes", cfg.Model)
	}
	if _, ok := cfg.Providers["pi:openai"]; ok {
		t.Error("a Pi provider must not create a providers entry")
	}
	if _, ok := cfg.CustomProviders["pi:openai"]; ok {
		t.Error("a Pi provider must not create a custom_providers entry")
	}

	if err := setConfigValue(cfg, "model", "gpt-5.4"); err != nil {
		t.Fatalf("set model: %v", err)
	}
	if cfg.Model != "gpt-5.4" {
		t.Fatalf("model = %q, want the top-level model", cfg.Model)
	}
	if _, ok := cfg.Providers["pi:openai"]; ok {
		t.Error("selecting a model must not create a providers entry")
	}
}

func TestSetConfigReservesPiNamesForCustomProviders(t *testing.T) {
	cfg := &Config{}
	err := setConfigValue(cfg, "custom_providers.pi:openai.model", "gpt-5.4")
	if err == nil || !strings.Contains(err.Error(), "reserved for Pi providers") {
		t.Fatalf("error = %v, want the reserved-name guard", err)
	}
	if _, ok := cfg.CustomProviders["pi:openai"]; ok {
		t.Error("the reserved name must not create an entry")
	}
}

func TestSetConfigPiCollisionKeepsTheCustomProvider(t *testing.T) {
	cfg := &Config{
		Provider: "pi:openai",
		CustomProviders: map[string]ProviderEntry{
			"pi:openai": {URL: "https://gateway.example/v1", Protocol: "openai", APIKey: "sk"},
		},
	}
	if err := setConfigValue(cfg, "provider", "pi:openai"); err != nil {
		t.Fatalf("set provider: %v", err)
	}
	if err := setConfigValue(cfg, "model", "local-model"); err != nil {
		t.Fatalf("set model: %v", err)
	}
	entry := cfg.CustomProviders["pi:openai"]
	if entry.Model != "local-model" {
		t.Fatalf("custom provider model = %q, want the model stored on the entry", entry.Model)
	}
	if cfg.Model != "" {
		t.Errorf("top-level model = %q, want it untouched", cfg.Model)
	}
	if entry.APIKey != "sk" || entry.URL != "https://gateway.example/v1" {
		t.Errorf("custom provider = %+v, want its credential fields preserved", entry)
	}
}

func TestRunConfigModelPointsAtPiModels(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OCR_HOME", home)
	if err := os.WriteFile(filepath.Join(home, "config.json"), []byte(`{"provider":"pi:openai"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := runConfigModel()
	if err == nil {
		t.Fatal("runConfigModel must not open the native model picker for a Pi provider")
	}
	for _, want := range []string{"ocr pi models openai", "ocr config set model"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
}

func TestApplyCustomProviderConfigRejectsPiNames(t *testing.T) {
	err := applyCustomProviderConfig(filepath.Join(t.TempDir(), "config.json"), &Config{}, providerTUIResult{provider: "pi:openai"})
	if err == nil || !strings.Contains(err.Error(), "reserved for Pi providers") {
		t.Fatalf("error = %v, want the reserved-name guard", err)
	}
}

func TestApplyCustomProviderConfigCannotClaimPiNamespaceOnRename(t *testing.T) {
	cfg := &Config{CustomProviders: map[string]ProviderEntry{
		"legacy": {URL: "https://gateway.example/v1", Protocol: "openai", APIKey: "k"},
	}}
	err := applyCustomProviderConfig(filepath.Join(t.TempDir(), "config.json"), cfg, providerTUIResult{
		provider: "pi:openai",
		isEdit:   true,
		model:    "gpt-5.4",
	})
	if err == nil || !strings.Contains(err.Error(), "reserved for Pi providers") {
		t.Fatalf("error = %v, want the reserved-name guard", err)
	}
}

func TestApplyCustomProviderConfigEditsAnExistingPiNamedProvider(t *testing.T) {
	cfg := &Config{
		Provider: "pi:openai",
		CustomProviders: map[string]ProviderEntry{
			"pi:openai": {URL: "https://gateway.example/v1", Protocol: "openai", APIKey: "old"},
		},
	}
	err := applyCustomProviderConfig(filepath.Join(t.TempDir(), "config.json"), cfg, providerTUIResult{
		provider: "pi:openai",
		isEdit:   true,
		model:    "local-model",
		apiKey:   "new",
	})
	if err != nil {
		t.Fatalf("applyCustomProviderConfig: %v", err)
	}
	entry := cfg.CustomProviders["pi:openai"]
	if entry.APIKey != "new" || entry.Model != "local-model" {
		t.Fatalf("entry = %+v, want the edited fields", entry)
	}
}

func TestPiModelsRejectsInvalidProviderIDs(t *testing.T) {
	err := piModelsCmd.RunE(piModelsCmd, []string{"-x"})
	if err == nil || !strings.Contains(err.Error(), "must not start") {
		t.Fatalf("error = %v, want an invalid-id error", err)
	}
}
