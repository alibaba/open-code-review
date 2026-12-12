// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/llm/pibridge"
)

func piConfigFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func clearLLMEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"OCR_LLM_URL", "OCR_LLM_TOKEN", "OCR_LLM_MODEL", "OCR_LLM_TIMEOUT", "OCR_LLM_EXTRA_HEADERS",
		"ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_MODEL",
	} {
		t.Setenv(key, "")
	}
}

func TestResolvePiProviderNeedsOnlyAModel(t *testing.T) {
	clearLLMEnv(t)
	path := piConfigFile(t, `{"provider":"pi:openai","model":"gpt-5.4"}`)
	ep, err := ResolveEndpoint(path)
	if err != nil {
		t.Fatalf("ResolveEndpoint: %v", err)
	}
	if ep.Provider != "pi:openai" || ep.Protocol != pibridge.Protocol || ep.Model != "gpt-5.4" {
		t.Fatalf("endpoint = %+v", ep)
	}
	if ep.Source != "Pi" || ep.URL != "" || ep.Token != "" {
		t.Fatalf("endpoint = %+v, want a Pi source with no URL or token", ep)
	}
}

func TestResolvePiProviderRequiresAModel(t *testing.T) {
	clearLLMEnv(t)
	path := piConfigFile(t, `{"provider":"pi:openai"}`)
	_, err := ResolveEndpoint(path)
	if err == nil {
		t.Fatal("ResolveEndpoint must require a model")
	}
	for _, want := range []string{"pi:openai", "requires a model", "ocr config set model"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
}

func TestResolvePiProviderFromOptions(t *testing.T) {
	clearLLMEnv(t)
	path := filepath.Join(t.TempDir(), "missing.json")
	ep, err := ResolveEndpointWithOptions(path, ResolveOptions{Provider: "pi:openai", Model: "gpt-5.4"})
	if err != nil {
		t.Fatalf("ResolveEndpointWithOptions: %v", err)
	}
	if ep.Provider != "pi:openai" || ep.Protocol != pibridge.Protocol || ep.Model != "gpt-5.4" || ep.Source != "Pi" {
		t.Fatalf("endpoint = %+v", ep)
	}

	_, err = ResolveEndpointWithOptions(path, ResolveOptions{Provider: "pi:openai"})
	if err == nil || !strings.Contains(err.Error(), "requires a model") {
		t.Fatalf("error = %v, want a model requirement", err)
	}
}

func TestResolvePiProviderRejectsInvalidIDs(t *testing.T) {
	clearLLMEnv(t)
	path := filepath.Join(t.TempDir(), "missing.json")
	_, err := ResolveEndpointWithOptions(path, ResolveOptions{Provider: "pi:-x", Model: "m"})
	if err == nil || !strings.Contains(err.Error(), "must not start") {
		t.Fatalf("error = %v, want an invalid-id error", err)
	}
}

func TestResolvePiProviderHonorsAConfiguredCustomProvider(t *testing.T) {
	clearLLMEnv(t)
	path := piConfigFile(t, `{
		"provider":"pi:openai",
		"model":"top-level",
		"custom_providers":{
			"pi:openai":{"url":"https://gateway.example/v1","protocol":"openai","api_key":"sk-gateway","model":"local-model"}
		}
	}`)
	ep, err := ResolveEndpoint(path)
	if err != nil {
		t.Fatalf("ResolveEndpoint: %v", err)
	}
	if ep.URL != "https://gateway.example/v1" || ep.Token != "sk-gateway" || ep.Model != "local-model" {
		t.Fatalf("endpoint = %+v, want the custom provider entry", ep)
	}
	if ep.Source == "Pi" || ep.Protocol == pibridge.Protocol {
		t.Fatalf("endpoint = %+v, want the native custom-provider path", ep)
	}
}

func TestResolvePiProviderBeatsEnvironment(t *testing.T) {
	clearLLMEnv(t)
	t.Setenv("OCR_LLM_URL", "https://env.example/v1")
	t.Setenv("OCR_LLM_TOKEN", "env-token")
	t.Setenv("OCR_LLM_MODEL", "env-model")
	path := piConfigFile(t, `{"provider":"pi:openai","model":"gpt-5.4"}`)

	ep, err := ResolveEndpoint(path)
	if err != nil {
		t.Fatalf("ResolveEndpoint: %v", err)
	}
	if ep.Source != "Pi" || ep.Model != "gpt-5.4" || ep.URL != "" || ep.Token != "" {
		t.Fatalf("endpoint = %+v, want the explicit Pi selection", ep)
	}
}

func TestResolvePiProviderModelOverride(t *testing.T) {
	clearLLMEnv(t)
	path := piConfigFile(t, `{"provider":"pi:openai","model":"gpt-5.4"}`)
	ep, err := ResolveEndpointWithOptions(path, ResolveOptions{Model: "gpt-5.4-mini"})
	if err != nil {
		t.Fatalf("ResolveEndpointWithOptions: %v", err)
	}
	if ep.Model != "gpt-5.4-mini" || ep.Provider != "pi:openai" {
		t.Fatalf("endpoint = %+v", ep)
	}
}
