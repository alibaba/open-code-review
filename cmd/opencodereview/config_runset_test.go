// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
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

	t.Run("invalid key returns error", func(t *testing.T) {
		if err := runConfigSet("no_such_key", "x"); err == nil {
			t.Error("expected error for unknown config key")
		}
	})
}

func isolatedConfigPath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("OCR_HOME", dir)
	return filepath.Join(dir, "config.json")
}

func TestRunConfigUnsetMissingFile(t *testing.T) {
	for _, tc := range []struct {
		key         string
		wantMessage string
	}{
		{"provider", "Cleared active provider and model."},
		{"max_tokens", "Cleared max_tokens; using the embedded template default."},
		{"effort", "Cleared effort; using the default medium preset."},
	} {
		t.Run(tc.key, func(t *testing.T) {
			path := isolatedConfigPath(t)
			out := captureStdout(t, func() {
				if err := runConfigUnset(tc.key); err != nil {
					t.Fatal(err)
				}
			})
			if strings.TrimSpace(out) != tc.wantMessage {
				t.Errorf("stdout = %q, want %q", out, tc.wantMessage)
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("expected a saved config: %v", err)
			}
		})
	}
	t.Run("llm.max_retries", func(t *testing.T) {
		path := isolatedConfigPath(t)
		if err := runConfigUnset("llm.max_retries"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected config file: %v", err)
		}
	})
	for _, key := range []string{
		"custom_providers.missing", "mcp_servers.missing",
		"providers.openai.timeout_sec", "custom_providers.missing.max_retries",
	} {
		t.Run(key, func(t *testing.T) {
			path := isolatedConfigPath(t)
			if err := runConfigUnset(key); err == nil || !strings.Contains(err.Error(), "not found") {
				t.Fatalf("expected not found, got %v", err)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("unexpected config file: %v", err)
			}
		})
	}
}

func TestRunConfigUnsetEffort(t *testing.T) {
	path := isolatedConfigPath(t)
	if err := saveConfig(path, &Config{Effort: "high", MaxTokens: 2048}); err != nil {
		t.Fatal(err)
	}
	if err := runConfigUnset("effort"); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadAppConfig(path)
	if err != nil || cfg == nil || cfg.Effort != "" || cfg.MaxTokens != 2048 {
		t.Fatalf("unexpected config after unset effort: %+v, err=%v", cfg, err)
	}
}

// TestRunConfigUnsetPaths drives runConfigUnset across its dispatch branches.
func TestRunConfigUnsetPaths(t *testing.T) {
	t.Run("unset active provider clears provider and model", func(t *testing.T) {
		configPath := isolatedConfigPath(t)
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
		configPath := isolatedConfigPath(t)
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
		configPath := isolatedConfigPath(t)
		cfg := &Config{
			MCPServers: map[string]MCPServerConfig{
				"srv.local": {Type: "stdio", Command: "echo"},
			},
		}
		if err := saveConfig(configPath, cfg); err != nil {
			t.Fatalf("save: %v", err)
		}
		out := captureStdout(t, func() {
			if err := runConfigUnset("mcp_servers.srv.local"); err != nil {
				t.Fatalf("runConfigUnset: %v", err)
			}
		})
		if !strings.Contains(out, "srv.local") {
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

func decodeConfigDocument(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestRunConfigUnsetAuxiliaryFields(t *testing.T) {
	const entry = `{
		"model":"test", "protocol":"openai", "timeout_sec":600, "max_retries":0,
		"extra_headers":{"X-Test":"dummy"}, "extra_body":{"temperature":0.2,"seed":9007199254740993},
		"retry_codes":[403], "future_field":{"keep":true},"extra_option":null
	}`
	const input = `{
		"provider":"team.gateway", "model":"fallback", "future_top_level":42, "telemetry":{"enabled":false},
		"llm":` + entry + `,
		"providers":{"openai":` + entry + `},
		"custom_providers":{"team.gateway":` + entry + `}
	}`
	for _, target := range [][]string{{"llm"}, {"providers", "openai"}, {"custom_providers", "team.gateway"}} {
		for _, field := range auxiliaryProviderFields {
			key := strings.Join(target, ".") + "." + field
			t.Run(key, func(t *testing.T) {
				path := isolatedConfigPath(t)
				if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
					t.Fatal(err)
				}
				want := decodeConfigDocument(t, []byte(input))
				section := want
				for _, part := range target {
					section = section[part].(map[string]any)
				}
				if _, exists := section[field]; !exists {
					t.Fatalf("missing fixture for %s", key)
				}
				delete(section, field)
				for attempt := 1; attempt <= 2; attempt++ {
					if err := runConfigUnset(key); err != nil {
						t.Fatal(err)
					}
					data, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					got := decodeConfigDocument(t, data)
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("attempt %d: want only %s removed, got %s", attempt, key, data)
					}
				}
			})
		}
	}
}

func TestUnsetDottedCustomProviderNames(t *testing.T) {
	const base = "team.gateway"
	const longer = base + ".timeout_sec"
	for _, tc := range []struct {
		key     string
		deleted string
	}{
		{"custom_providers." + base, base},
		{"custom_providers." + longer, longer},
		{"providers." + longer, ""},
	} {
		t.Run(tc.key, func(t *testing.T) {
			path := isolatedConfigPath(t)
			cfg := &Config{CustomProviders: map[string]ProviderEntry{
				base: {TimeoutSec: 120}, longer: {TimeoutSec: 240},
			}}
			if err := saveConfig(path, cfg); err != nil {
				t.Fatal(err)
			}
			stderr := captureConfigStderr(t, func() {
				if err := runConfigUnset(tc.key); err != nil {
					t.Fatal(err)
				}
			})
			if stderr != "" {
				t.Errorf("unexpected warning: %s", stderr)
			}
			if tc.deleted != "" {
				delete(cfg.CustomProviders, tc.deleted)
			} else {
				cfg.CustomProviders[base] = ProviderEntry{}
			}
			want, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil || !reflect.DeepEqual(decodeConfigDocument(t, got), decodeConfigDocument(t, want)) {
				t.Errorf("got %s, want %s, err=%v", got, want, err)
			}
		})
	}
}

func TestRunConfigUnsetLastFieldKeepsActiveEntry(t *testing.T) {
	path := isolatedConfigPath(t)
	cfg := &Config{
		Provider: "gateway",
		Model:    "fallback",
		CustomProviders: map[string]ProviderEntry{
			"gateway": {ExtraHeaders: map[string]string{"X-Test": "dummy"}},
		},
	}
	if err := saveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	var stdout string
	var err error
	stderr := captureConfigStderr(t, func() {
		stdout = captureStdout(t, func() {
			err = runConfigUnset("custom_providers.gateway.extra_headers")
		})
	})
	if err != nil || stdout != "Cleared custom_providers.gateway.extra_headers.\n" || stderr != "" {
		t.Fatalf("stdout=%q stderr=%q err=%v", stdout, stderr, err)
	}
	loaded, err := LoadAppConfig(path)
	if err != nil || loaded == nil {
		t.Fatalf("load config: %v", err)
	}
	if entry, ok := loaded.CustomProviders["gateway"]; !ok || entry.ExtraHeaders != nil || loaded.Provider != "gateway" || loaded.Model != "fallback" {
		t.Fatalf("unexpected config: %+v", loaded)
	}
}

func TestRunConfigUnsetAbsentFieldDoesNotRewrite(t *testing.T) {
	const input = `{"providers":{"openai":{"extra_body":{"seed":9007199254740993}}},"custom_providers":{"team.gateway":{}},"telemetry":{"enabled":false}}`
	for _, key := range []string{"llm.max_retries", "providers.openai.timeout_sec", "custom_providers.team.gateway.retry_codes"} {
		t.Run(key, func(t *testing.T) {
			path := isolatedConfigPath(t)
			if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := runConfigUnset(key); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != input {
				t.Fatalf("unexpected rewrite: %s, err=%v", got, err)
			}
		})
	}
}

func TestRunConfigUnsetExplicitEmptyValues(t *testing.T) {
	for _, tc := range []struct{ field, value string }{
		{"max_retries", "null"}, {"timeout_sec", "0"}, {"extra_body", "{}"},
		{"extra_headers", "{}"}, {"retry_codes", "[]"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			path := isolatedConfigPath(t)
			input := fmt.Sprintf(`{"Custom_Providers":{
				"Team.a":{"model":"test", "models":[], %q:%s},
				"team.a":{"max_retries":0}
			}}`, strings.ToUpper(tc.field), tc.value)
			if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := runConfigUnset("providers.Team.a." + tc.field); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			want := `{"Custom_Providers":{"Team.a":{"model":"test","models":[]},"team.a":{"max_retries":0}}}`
			if !reflect.DeepEqual(decodeConfigDocument(t, data), decodeConfigDocument(t, []byte(want))) {
				t.Fatalf("wrong field removed: %s", data)
			}
		})
	}
}

func TestRunConfigUnsetPreservesMemberOrderAndDuplicates(t *testing.T) {
	const splitProviders = `{"providers":{"openai":{"timeout_sec":30}},"providers":{"anthropic":{}},"llm":{"max_retries":1}}`
	for _, tc := range []struct {
		name, key, input, want string
	}{
		{
			"active provider uses the last matching spelling", "llm.timeout_sec",
			`{"provider":"openai","Provider":"anthropic","llm":{"timeout_sec":30}}`,
			`{"provider":"openai","Provider":"anthropic","llm":{}}`,
		},
		{
			"unrelated provider sections", "llm.max_retries", splitProviders,
			`{"providers":{"openai":{"timeout_sec":30}},"providers":{"anthropic":{}},"llm":{}}`,
		},
		{
			"target in the first provider section", "providers.openai.timeout_sec", splitProviders,
			`{"providers":{"openai":{}},"providers":{"anthropic":{}},"llm":{"max_retries":1}}`,
		},
		{
			"all target spellings but not nested fields", "llm.max_retries",
			`{"llm":{"max_retries":1,"extra_body":{"max_retries":9},"MAX_RETRIES":2,"max_retries":0}}`,
			`{"llm":{"extra_body":{"max_retries":9}}}`,
		},
		{
			"literal dotted names and repeated sections", "providers.Team.a.timeout_sec",
			`{"custom_providers":{"Team.a":{"timeout_sec":3},"team.a":{"timeout_sec":4}},"Custom_Providers":{"Team.a":{"TIMEOUT_SEC":5,"model":"test"}}}`,
			`{"custom_providers":{"Team.a":{},"team.a":{"timeout_sec":4}},"Custom_Providers":{"Team.a":{"model":"test"}}}`,
		},
		{
			"escaped names and raw values", "providers.team.gateway.max_retries",
			`{ "custom_providers" : { "team\u002egateway" : {
				"seed":9007199254740993 , "\u006dax_retries":0 , "other":[null,false,1.2300]
			} } }`,
			`{"custom_providers":{"team\u002egateway":{"seed":9007199254740993,"other":[null,false,1.2300]}}}`,
		},
		{
			"null section alongside an object", "llm.retry_codes",
			`{"llm":null,"LLM":{"retry_codes":[403],"model":"test"}}`,
			`{"llm":null,"LLM":{"model":"test"}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := isolatedConfigPath(t)
			if err := os.WriteFile(path, []byte(tc.input), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := runConfigUnset(tc.key); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			// Decoding into a map would hide both reordered and duplicate keys.
			var got bytes.Buffer
			if err := json.Compact(&got, data); err != nil {
				t.Fatal(err)
			}
			if got.String() != tc.want {
				t.Fatalf("got %s, want %s", got.String(), tc.want)
			}
		})
	}
}
