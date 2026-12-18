// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/spf13/cobra"
)

func writeCompletionConfig(t *testing.T, json string) {
	dir := t.TempDir()
	t.Setenv("OCR_HOME", dir)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(json), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
}

func newCompletionCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "x"}
	var model, provider string
	addModelFlag(cmd, &model)
	addProviderFlag(cmd, &provider)
	return cmd
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func TestCompleteModels(t *testing.T) {
	t.Run("no provider selected yields nothing", func(t *testing.T) {
		writeCompletionConfig(t, "{}")
		comps, directive := completeModels(newCompletionCmd(), nil, "")
		if comps != nil {
			t.Errorf("expected nil completions, got %v", comps)
		}
		if directive != cobra.ShellCompDirectiveNoFileComp {
			t.Errorf("directive = %v, want NoFileComp", directive)
		}
	})

	t.Run("missing config still completes built-in providers", func(t *testing.T) {
		cmd := newCompletionCmd()
		if err := cmd.Flags().Set("provider", "anthropic"); err != nil {
			t.Fatalf("set provider: %v", err)
		}
		comps, directive := completeModels(cmd, nil, "")
		want, ok := llm.LookupProvider("anthropic")
		if !ok {
			t.Fatal("anthropic preset missing")
		}
		if len(comps) == 0 || comps[0] != want.Models[0] {
			t.Errorf("comps = %v, want preset models starting with %q", comps, want.Models[0])
		}
		if directive != cobra.ShellCompDirectiveNoFileComp {
			t.Errorf("directive = %v, want NoFileComp", directive)
		}
	})

	t.Run("config provider is the fallback", func(t *testing.T) {
		writeCompletionConfig(t, "{\"provider\": \"anthropic\"}")
		comps, _ := completeModels(newCompletionCmd(), nil, "")
		want, ok := llm.LookupProvider("anthropic")
		if !ok || len(comps) == 0 || comps[0] != want.Models[0] {
			t.Errorf("comps = %v, want preset models for anthropic", comps)
		}
	})

	t.Run("preset completion merges configured models", func(t *testing.T) {
		writeCompletionConfig(t, "{"+
			"\"provider\": \"anthropic\","+
			"\"providers\": {\"anthropic\": {\"models\": [\"my-extra-model\", \"claude-opus-5-5\"]}}"+
			"}")
		comps, _ := completeModels(newCompletionCmd(), nil, "")
		if !contains(comps, "my-extra-model") {
			t.Errorf("configured model missing from %v", comps)
		}
		want, ok := llm.LookupProvider("anthropic")
		if !ok || want.Models[0] != comps[0] {
			t.Errorf("preset models should come first: %v", comps)
		}
		seen := map[string]int{}
		for _, m := range comps {
			seen[m] = seen[m] + 1
		}
		if seen["claude-opus-5-5"] != 1 {
			t.Errorf("duplicate model in %v", comps)
		}
	})

	t.Run("custom provider models are suggested", func(t *testing.T) {
		writeCompletionConfig(t, "{"+
			"\"provider\": \"my-gateway\","+
			"\"custom_providers\": {\"my-gateway\": {\"models\": [\"llama-3-70b\"]}}"+
			"}")
		comps, _ := completeModels(newCompletionCmd(), nil, "")
		if len(comps) != 1 || comps[0] != "llama-3-70b" {
			t.Errorf("comps = %v, want [llama-3-70b]", comps)
		}
	})

	t.Run("custom provider without models yields nothing", func(t *testing.T) {
		writeCompletionConfig(t, "{"+
			"\"provider\": \"my-gateway\","+
			"\"custom_providers\": {\"my-gateway\": {\"url\": \"https://gw.example.com\"}}"+
			"}")
		comps, _ := completeModels(newCompletionCmd(), nil, "")
		if comps != nil {
			t.Errorf("expected nil completions, got %v", comps)
		}
	})

	t.Run("unknown provider yields nothing", func(t *testing.T) {
		cmd := newCompletionCmd()
		if err := cmd.Flags().Set("provider", "no-such-provider"); err != nil {
			t.Fatalf("set provider: %v", err)
		}
		comps, _ := completeModels(cmd, nil, "")
		if comps != nil {
			t.Errorf("expected nil completions, got %v", comps)
		}
	})
}

func TestCompleteProviders(t *testing.T) {
	writeCompletionConfig(t, "{"+
		"\"custom_providers\": {\"my-gateway\": {\"url\": \"https://gw.example.com\"}}"+
		"}")
	comps, directive := completeProviders(newCompletionCmd(), nil, "")
	if directive != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("directive = %v, want NoFileComp", directive)
	}
	for _, p := range llm.ListProviders() {
		if !contains(comps, p.Name) {
			t.Errorf("built-in provider %q missing from %v", p.Name, comps)
		}
	}
	if !contains(comps, "my-gateway") {
		t.Errorf("custom provider missing from %v", comps)
	}
}
