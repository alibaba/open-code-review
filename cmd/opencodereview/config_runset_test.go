// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"strings"
	"testing"
)

// TestRunConfigSetPersists drives runConfigSet end-to-end (HOME points at a temp
// dir) covering the success path and the API-key masking branch.
func TestRunConfigSetPersists(t *testing.T) {
	setTestHome(t, t.TempDir())

	t.Run("plain value success", func(t *testing.T) {
		out := captureStdout(t, func() {
			if err := runConfigSet("language", "zh"); err != nil {
				t.Fatalf("runConfigSet: %v", err)
			}
		})
		if !strings.Contains(out, "Set language = zh") {
			t.Errorf("stdout = %q, want confirmation", out)
		}
		configPath, err := defaultConfigPath()
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := loadOrCreateConfig(configPath)
		if err != nil {
			t.Fatalf("reload: %v", err)
		}
		if cfg.Language != "zh" {
			t.Errorf("language = %q, want zh", cfg.Language)
		}
	})

	t.Run("api key value is masked in output", func(t *testing.T) {
		out := captureStdout(t, func() {
			if err := runConfigSet("providers.openai.api_key", "sk-supersecretvalue"); err != nil {
				t.Fatalf("runConfigSet: %v", err)
			}
		})
		if strings.Contains(out, "sk-supersecretvalue") {
			t.Errorf("stdout leaks the raw API key: %q", out)
		}
		if !strings.Contains(out, "Set providers.openai.api_key") {
			t.Errorf("stdout = %q, want confirmation line", out)
		}
	})

	echoCases := []struct {
		name, key, value, want string
		secrets                []string
	}{
		{"mcp env", "mcp_servers.docs.env", `["DOCS_TOKEN=hunter2secret","REGION=eu"]`,
			`["DOCS_TOKEN=***","REGION=***"]`, []string{"hunter2secret", "eu\""}},
		{"mcp headers", "mcp_servers.docs.headers", `{"Authorization":"Bearer hunter2secret"}`,
			"Authorization=***", []string{"hunter2secret"}},
		{"llm extra headers", "llm.extra_headers", "X-Org=hunter2secret",
			"X-Org=***", []string{"hunter2secret"}},
		{"custom provider extra headers", "custom_providers.gw.extra_headers", "X-Org=hunter2secret,X-Team=blue",
			"X-Org=***,X-Team=***", []string{"hunter2secret", "blue"}},
		{"extra headers quoted comma", "llm.extra_headers", `X-Key="partA,partB=partC"`,
			"X-Key=***", []string{"partA", "partB", "partC"}},
		{"preset provider extra headers", "providers.openai.extra_headers", "X-Org=hunter2secret",
			"X-Org=***", []string{"hunter2secret"}},
	}
	for _, tc := range echoCases {
		t.Run("echo redacts "+tc.name, func(t *testing.T) {
			setTestHome(t, t.TempDir())
			if strings.HasPrefix(tc.key, "custom_providers.gw.") {
				captureStdout(t, func() {
					if err := runConfigSet("custom_providers.gw.protocol", "openai"); err != nil {
						t.Fatalf("seed protocol: %v", err)
					}
				})
			}
			out := captureStdout(t, func() {
				if err := runConfigSet(tc.key, tc.value); err != nil {
					t.Fatalf("runConfigSet: %v", err)
				}
			})
			for _, secret := range tc.secrets {
				if strings.Contains(out, secret) {
					t.Errorf("stdout leaks %q: %q", secret, out)
				}
			}
			if !strings.Contains(out, tc.want) {
				t.Errorf("stdout = %q, want it to contain %q", out, tc.want)
			}
		})
	}

	t.Run("command key stays unmasked", func(t *testing.T) {
		setTestHome(t, t.TempDir())
		out := captureStdout(t, func() {
			if err := runConfigSet("providers.openai.api_key_cmd", "pass show openai"); err != nil {
				t.Fatalf("runConfigSet: %v", err)
			}
		})
		if !strings.Contains(out, "pass show openai") {
			t.Errorf("stdout = %q, want the command echoed", out)
		}
	})

	t.Run("invalid key returns error", func(t *testing.T) {
		if err := runConfigSet("no_such_key", "x"); err == nil {
			t.Error("expected error for unknown config key")
		}
	})
}

// TestRunConfigUnsetPaths drives runConfigUnset across its dispatch branches.
func TestRunConfigUnsetPaths(t *testing.T) {
	t.Run("unset active provider clears provider and model", func(t *testing.T) {
		setTestHome(t, t.TempDir())
		configPath, err := defaultConfigPath()
		if err != nil {
			t.Fatal(err)
		}
		if err := saveConfig(configPath, &Config{Provider: "openai", Model: "gpt-4"}); err != nil {
			t.Fatalf("save: %v", err)
		}
		out := captureStdout(t, func() {
			if err := runConfigUnset("provider"); err != nil {
				t.Fatalf("runConfigUnset: %v", err)
			}
		})
		if !strings.Contains(out, "Cleared active provider") {
			t.Errorf("stdout = %q", out)
		}
		cfg, err := loadOrCreateConfig(configPath)
		if err != nil {
			t.Fatalf("reload: %v", err)
		}
		if cfg.Provider != "" || cfg.Model != "" {
			t.Errorf("provider/model not cleared: %q/%q", cfg.Provider, cfg.Model)
		}
	})

	t.Run("unset custom provider", func(t *testing.T) {
		setTestHome(t, t.TempDir())
		configPath, err := defaultConfigPath()
		if err != nil {
			t.Fatal(err)
		}
		cfg := &Config{
			CustomProviders: map[string]ProviderEntry{
				"cp": {URL: "https://x.example", Protocol: "openai"},
			},
		}
		if err := saveConfig(configPath, cfg); err != nil {
			t.Fatalf("save: %v", err)
		}
		out := captureStdout(t, func() {
			if err := runConfigUnset("custom_providers.cp"); err != nil {
				t.Fatalf("runConfigUnset: %v", err)
			}
		})
		if !strings.Contains(out, "Deleted custom provider") {
			t.Errorf("stdout = %q", out)
		}
	})

	t.Run("unset mcp server", func(t *testing.T) {
		setTestHome(t, t.TempDir())
		configPath, err := defaultConfigPath()
		if err != nil {
			t.Fatal(err)
		}
		cfg := &Config{
			MCPServers: map[string]MCPServerConfig{
				"srv": {Type: "stdio", Command: "echo"},
			},
		}
		if err := saveConfig(configPath, cfg); err != nil {
			t.Fatalf("save: %v", err)
		}
		out := captureStdout(t, func() {
			if err := runConfigUnset("mcp_servers.srv"); err != nil {
				t.Fatalf("runConfigUnset: %v", err)
			}
		})
		if !strings.Contains(out, "srv") {
			t.Errorf("stdout = %q", out)
		}
	})

	t.Run("malformed key returns error", func(t *testing.T) {
		setTestHome(t, t.TempDir())
		if err := runConfigUnset("custom_providers"); err == nil {
			t.Error("expected error for key without a name segment")
		}
	})

	t.Run("unknown prefix returns error", func(t *testing.T) {
		setTestHome(t, t.TempDir())
		if err := runConfigUnset("bogus.name"); err == nil {
			t.Error("expected error for unknown unset prefix")
		}
	})
}
