// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"os"
	"strings"
	"testing"
)

func TestRunConfigUnsetLoadErrors(t *testing.T) {
	path := isolatedConfigPath(t)
	const invalid = "{not valid json"
	if err := os.WriteFile(path, []byte(invalid), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"provider", "max_tokens", "effort", "timeout", "custom_providers.any", "mcp_servers.any",
		"llm.timeout_sec", "providers.openai.max_retries", "custom_providers.any.extra_body",
	} {
		t.Run(key, func(t *testing.T) {
			if err := runConfigUnset(key); err == nil || !strings.HasPrefix(err.Error(), "load config: parse config: ") {
				t.Fatalf("expected load error, got %v", err)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != invalid {
				t.Fatalf("config changed: %s, err=%v", data, err)
			}
		})
	}
}

func TestRunConfigUnsetRejectsInvalidFieldPathsWithoutWriting(t *testing.T) {
	const original = `{"llm":{"max_retries":0},"providers":{"openai":{}},"custom_providers":{"gateway":{}}}`
	for _, tc := range []struct{ key, want string }{
		{"llm.model", "cannot unset field"},
		{"llm.extra_headers.X-Test", "cannot unset field"},
		{"providers.openai.api_key", "cannot unset field"},
		{"custom_providers.gateway.unknown", "cannot unset field"},
		{"custom_providers.missing.gateway", `custom provider "missing.gateway" not found`},
		{"providers.anthropic.max_retries", `provider "anthropic" not found`},
		{"custom_providers.missing.timeout_sec", `custom provider "missing.timeout_sec" not found`},
		{"custom_providers.openai.max_retries", "use providers.openai.max_retries"},
		{"providers..timeout_sec", "invalid provider key"},
		{"custom_providers.gateway.", "invalid provider key"},
		{"providers.team..gateway.max_retries", "invalid provider name"},
		{"provider.model", "invalid unset key"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			path := isolatedConfigPath(t)
			if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := runConfigUnset(tc.key); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != original {
				t.Fatalf("config changed: %s, err=%v", data, err)
			}
		})
	}
}

func TestRunConfigUnsetReadError(t *testing.T) {
	path := isolatedConfigPath(t)
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	_, readErr := os.ReadFile(path)
	if readErr == nil {
		t.Fatal("expected reading a directory to fail")
	}
	if err := runConfigUnset("provider"); err == nil || err.Error() != "load config: "+readErr.Error() {
		t.Errorf("unexpected read error: %v", err)
	}
}

func TestRunConfigUnsetMissingDottedProvider(t *testing.T) {
	path := isolatedConfigPath(t)
	if err := saveConfig(path, &Config{CustomProviders: map[string]ProviderEntry{"team.timeout_sec": {}}}); err != nil {
		t.Fatal(err)
	}
	const key = "custom_providers.team.timeout_sec"
	if err := runConfigUnset(key); err != nil {
		t.Fatal(err)
	}
	if err := runConfigUnset(key); err == nil || err.Error() != `custom provider "team.timeout_sec" not found` {
		t.Errorf("expected missing whole provider, got %v", err)
	}
}
