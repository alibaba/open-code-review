// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/llm"
)

func TestGeneratedProvidersUpToDate(t *testing.T) {
	path := filepath.Join("..", "..", "..", "extensions", "frontend", "src", "shared", "providers.generated.ts")
	kotlinPath := filepath.Join("..", "..", "..", "extensions", "idea", "src", "main", "kotlin", "com", "alibaba", "opencodereview", "idea", "services", "ProviderNames.generated.kt")
	docsPath := filepath.Join("..", "..", "..", "pages", "src", "content", "docs", "generated", "providers.json")
	if err := check(path, kotlinPath, docsPath); err != nil {
		t.Fatal(err)
	}
}

func TestRenderDocsUsesOnlyTableMetadata(t *testing.T) {
	providers := []llm.Provider{
		{Name: "alpha", Protocol: "openai", BaseURL: "https://example.com", EnvVar: "ALPHA_KEY",
			DisplayName: "Alpha", AuthHeader: "Authorization", Models: []string{"model-a"}},
		{Name: "bedrock", Protocol: "anthropic-bedrock", AmbientAuth: true},
		{Name: "chatgpt", Protocol: "openai-responses", BaseURL: "https://api.openai.com/v1", ExternalAuth: true},
	}
	data, err := renderDocs(providers)
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]string
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	want := []map[string]string{
		{"name": "alpha", "protocol": "openai", "baseUrl": "https://example.com", "envVar": "ALPHA_KEY", "auth": "apiKey"},
		{"name": "bedrock", "protocol": "anthropic-bedrock", "baseUrl": "", "envVar": "", "auth": "ambient"},
		{"name": "chatgpt", "protocol": "openai-responses", "baseUrl": "https://api.openai.com/v1", "envVar": "", "auth": "external"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("docs providers = %#v, want %#v", got, want)
	}
	providers[0].Models = []string{"model-b"}
	again, err := renderDocs(providers)
	if err != nil || !bytes.Equal(data, again) {
		t.Fatalf("model-only change affected docs: %v", err)
	}
}

func TestRenderPreservesMetadataAndModelOrder(t *testing.T) {
	providers := []llm.Provider{
		{
			Name: "example", DisplayName: "Quoted \"name\" <with> & characters",
			Protocol: llm.ProtocolAnthropic, BaseURL: "https://example.com/v1",
			AuthHeader: "x-api-key", EnvVar: "EXAMPLE_API_KEY",
			Models: []string{"z-default", "a-model", "quote\"slash\\newline\n"},
		},
		{
			Name: "ambient", DisplayName: "Ambient credentials",
			Protocol: llm.ProtocolAnthropicBedrock, AmbientAuth: true,
		},
		{
			Name: "responses", Protocol: llm.ProtocolOpenAIResponses,
			Models: []string{"responses-model"},
		},
	}
	data, err := render(providers)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("\r")) {
		t.Fatal("generated output must use LF line endings")
	}
	var got []map[string]any
	if err := json.Unmarshal(bytes.TrimSuffix(bytes.TrimPrefix(data, []byte(header)), []byte(";\n")), &got); err != nil {
		t.Fatalf("generated payload must be valid JSON: %v", err)
	}
	want := []map[string]any{
		{
			"name": "example", "displayName": "Quoted \"name\" <with> & characters",
			"protocol": "anthropic", "baseUrl": "https://example.com/v1",
			"authHeader": "x-api-key", "envVar": "EXAMPLE_API_KEY",
			"models": []any{"z-default", "a-model", "quote\"slash\\newline\n"},
		},
		{
			"name": "ambient", "displayName": "Ambient credentials",
			"protocol": "anthropic-bedrock", "baseUrl": "", "envVar": "",
			"ambientAuth": true, "models": []any{},
		},
		{
			"name": "responses", "displayName": "", "protocol": "openai-responses",
			"baseUrl": "", "envVar": "", "models": []any{"responses-model"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("generated metadata = %#v, want %#v", got, want)
	}
}

func TestGenerateRequiresOutput(t *testing.T) {
	for _, paths := range [][2]string{{"", "providers.kt"}, {"providers.ts", ""}} {
		err := generate(paths[0], paths[1], "")
		if err == nil || !strings.Contains(err.Error(), "-output") || !strings.Contains(err.Error(), "-kotlin-output") || !strings.Contains(err.Error(), "go generate ./internal/llm") {
			t.Fatalf("expected the required flags and regeneration command in the error, got %v", err)
		}
	}
}

func TestRenderRejectsDuplicateModels(t *testing.T) {
	for _, models := range [][]string{{"duplicate", "duplicate"}, {"duplicate", "other", "duplicate"}} {
		data, err := render([]llm.Provider{{Name: "example", Models: models}})
		if err == nil || !strings.Contains(err.Error(), `provider "example" has duplicate model "duplicate"`) {
			t.Fatalf("expected provider and duplicate model in the error, got %v", err)
		}
		if data != nil {
			t.Fatal("invalid registry must not produce an artifact")
		}
	}
	if _, err := render([]llm.Provider{
		{Name: "first", Models: []string{"shared-model"}},
		{Name: "second", Models: []string{"shared-model"}},
	}); err != nil {
		t.Fatalf("different providers may offer the same model: %v", err)
	}
}

func TestGenerate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "providers.ts")
	kotlinPath := filepath.Join(dir, "providers.kt")
	docsPath := filepath.Join(dir, "generated", "providers.json")
	if err := generate(path, kotlinPath, docsPath); err != nil {
		t.Fatal(err)
	}
	first := make(map[string][]byte)
	for _, artifact := range []string{path, kotlinPath, docsPath} {
		data, err := os.ReadFile(artifact)
		if err != nil {
			t.Fatal(err)
		}
		first[artifact] = data
	}
	if err := generate(path, kotlinPath, docsPath); err != nil {
		t.Fatal(err)
	}
	for artifact, data := range first {
		second, err := os.ReadFile(artifact)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, second) {
			t.Fatalf("generating twice must produce identical bytes for %s", artifact)
		}
	}
	if err := check(path, kotlinPath, docsPath); err != nil {
		t.Fatal(err)
	}
	if err := generate(t.TempDir(), kotlinPath, docsPath); err == nil || !strings.Contains(err.Error(), "write provider presets") {
		t.Fatalf("expected a contextual write error, got %v", err)
	}
	if err := generate(path, t.TempDir(), docsPath); err == nil || !strings.Contains(err.Error(), "write Kotlin provider names") {
		t.Fatalf("expected a contextual Kotlin write error, got %v", err)
	}
}
