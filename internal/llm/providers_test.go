// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import (
	"slices"
	"sort"
	"strings"
	"testing"
)

func TestLookupProvider_KnownProviders(t *testing.T) {
	names := []string{"anthropic", "openai", "openrouter", "dashscope", "edenai", "chatgpt"}
	for _, name := range names {
		p, ok := LookupProvider(name)
		if !ok {
			t.Errorf("LookupProvider(%q) returned false, want true", name)
			continue
		}
		if p.Name != name {
			t.Errorf("LookupProvider(%q).Name = %q", name, p.Name)
		}
		if p.Protocol == "" {
			t.Errorf("LookupProvider(%q).Protocol is empty", name)
		}
		if p.BaseURL == "" {
			t.Errorf("LookupProvider(%q).BaseURL is empty", name)
		}
		if len(p.Models) == 0 && name != "chatgpt" {
			t.Errorf("LookupProvider(%q).Models is empty", name)
		}
	}
}

func TestLookupProvider_ChatGPTDetails(t *testing.T) {
	if _, ok := LookupProvider("codex"); ok {
		t.Fatal("undocumented Codex preset must not ship")
	}
	p, ok := LookupProvider("chatgpt")
	if !ok {
		t.Fatal("chatgpt preset not found")
	}
	if p.Protocol != ProtocolOpenAIResponses || p.BaseURL != "https://api.openai.com/v1" || p.EnvVar != "" || !p.ExternalAuth || !p.RequiresStreaming || !p.RejectsSamplingParams || len(p.Models) != 0 {
		t.Fatalf("unexpected chatgpt preset: %+v", p)
	}
}

func TestLookupProvider_HyTokenPlanBaseURL(t *testing.T) {
	provider, ok := LookupProvider("hy-tokenplan")
	if !ok {
		t.Fatal("hy-tokenplan preset not found")
	}
	const want = "https://tokenhub.tencentmaas.com/plan/v3"
	if provider.BaseURL != want {
		t.Errorf("hy-tokenplan BaseURL = %q, want %q", provider.BaseURL, want)
	}
}

func TestLookupProvider_MiniMaxDetails(t *testing.T) {
	tests := []struct {
		name, wantURL, wantEnvVar string
	}{
		{
			name:       "minimax",
			wantURL:    "https://api.minimax.io/v1",
			wantEnvVar: "MINIMAX_GLOBAL_API_KEY",
		},
		{
			name:       "minimax-cn",
			wantURL:    "https://api.minimaxi.com/v1",
			wantEnvVar: "MINIMAX_API_KEY",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider, ok := LookupProvider(tt.name)
			if !ok {
				t.Fatalf("LookupProvider(%q) returned false, want true", tt.name)
			}
			wantModels := []string{"MiniMax-M4", "MiniMax-M3", "MiniMax-M3.1-Flash"}
			if !slices.Equal(provider.Models, wantModels) {
				t.Errorf("LookupProvider(%q).Models = %v, want %v", tt.name, provider.Models, wantModels)
			}
			if provider.BaseURL != tt.wantURL {
				t.Errorf("LookupProvider(%q).BaseURL = %q, want %q", tt.name, provider.BaseURL, tt.wantURL)
			}
			if provider.EnvVar != tt.wantEnvVar {
				t.Errorf("LookupProvider(%q).EnvVar = %q, want %q", tt.name, provider.EnvVar, tt.wantEnvVar)
			}
		})
	}
}

func TestLookupProvider_StepFunDetails(t *testing.T) {
	wantModels := []string{"step-5", "step-5-preview", "step-3.7-flash", "step-3.5-flash"}
	tests := []struct {
		name, wantURL, wantEnvVar string
	}{
		{
			name:       "stepfun-cn",
			wantURL:    "https://api.stepfun.com/v1",
			wantEnvVar: "STEPFUN_API_KEY",
		},
		{
			name:       "stepfun-global",
			wantURL:    "https://api.stepfun.ai/v1",
			wantEnvVar: "STEPFUN_GLOBAL_API_KEY",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider, ok := LookupProvider(tt.name)
			if !ok {
				t.Fatalf("LookupProvider(%q) returned false, want true", tt.name)
			}
			if provider.Protocol != ProtocolOpenAIChatCompletions {
				t.Errorf("LookupProvider(%q).Protocol = %q, want %q", tt.name, provider.Protocol, ProtocolOpenAIChatCompletions)
			}
			if provider.BaseURL != tt.wantURL {
				t.Errorf("LookupProvider(%q).BaseURL = %q, want %q", tt.name, provider.BaseURL, tt.wantURL)
			}
			if provider.EnvVar != tt.wantEnvVar {
				t.Errorf("LookupProvider(%q).EnvVar = %q, want %q", tt.name, provider.EnvVar, tt.wantEnvVar)
			}
			if !slices.Equal(provider.Models, wantModels) {
				t.Errorf("LookupProvider(%q).Models = %v, want %v", tt.name, provider.Models, wantModels)
			}
		})
	}
}

func TestMiniMaxSuggestedModels(t *testing.T) {
	for _, provider := range ListProviders() {
		for _, model := range provider.Models {
			if !strings.HasPrefix(strings.ToLower(model), "minimax-") {
				continue
			}
			if !slices.Contains([]string{"minimax-m4", "minimax-m3", "minimax-m3.1-flash"}, strings.ToLower(model)) {
				t.Errorf("provider %q suggests legacy MiniMax model %q", provider.Name, model)
			}
		}
	}
	for _, name := range []string{"tencent-tokenhub", "ollama-cloud"} {
		provider, _ := LookupProvider(name)
		if !ModelListContains(provider.Models, "minimax-m3.1-flash") {
			t.Errorf("provider %q is missing its M3.1 Flash route", name)
		}
	}
}

func TestLookupProvider_Unknown(t *testing.T) {
	_, ok := LookupProvider("nonexistent-provider")
	if ok {
		t.Error("LookupProvider(nonexistent) returned true, want false")
	}
}

func TestListProviders_Order(t *testing.T) {
	providers := ListProviders()
	if len(providers) < 3 {
		t.Fatalf("expected at least 3 providers, got %d", len(providers))
	}
	expected := []string{"anthropic", "baidu-qianfan", "bedrock", "chatgpt", "dashscope", "dashscope-tokenplan", "deepseek", "edenai", "gemini", "hy-tokenplan", "iflytek", "kimi", "kimi-global", "litellm", "mimo", "minimax", "minimax-cn", "mistral", "novita", "ollama-cloud", "openai", "openai-responses", "openrouter", "qwen-cloud", "siliconflow", "siliconflow-cn", "stepfun-cn", "stepfun-global", "tencent-tokenhub", "volcengine", "xai", "z-ai", "z-ai-coding"}
	if len(providers) != len(expected) {
		t.Fatalf("expected %d providers, got %d", len(expected), len(providers))
	}
	for i, name := range expected {
		if providers[i].Name != name {
			t.Errorf("providers[%d].Name = %q, want %q", i, providers[i].Name, name)
		}
	}
}

func TestListProviders_ReturnsCopy(t *testing.T) {
	p1 := ListProviders()
	p1[0].Name = "mutated"

	p2 := ListProviders()
	if p2[0].Name == "mutated" {
		t.Error("ListProviders returns a reference to the registry, should return a copy")
	}
}

func TestLookupProvider_ReturnsCopyOfModels(t *testing.T) {
	p1, _ := LookupProvider("anthropic")
	p1.Models[0] = "mutated"

	p2, _ := LookupProvider("anthropic")
	if p2.Models[0] == "mutated" {
		t.Error("LookupProvider returns a reference to Models slice, should return a copy")
	}
}

func TestLookupProvider_PreservesModelOrder(t *testing.T) {
	p, ok := LookupProvider("anthropic")
	if !ok {
		t.Fatal("anthropic not found")
	}
	expected := []string{
		"claude-fable-5-2",
		"claude-fable-5-1",
		"claude-opus-5-5",
		"claude-opus-5",
		"claude-sonnet-5-5",
		"claude-sonnet-5",
		"claude-haiku-5-5",
		"claude-haiku-4-5-20251001",
	}
	if len(p.Models) != len(expected) {
		t.Fatalf("expected %d models, got %d", len(expected), len(p.Models))
	}
	for i, model := range expected {
		if p.Models[i] != model {
			t.Errorf("Models[%d] = %q, want %q", i, p.Models[i], model)
		}
	}
}

func TestListProviders_ReturnsSortedProviders(t *testing.T) {
	providers := ListProviders()
	names := make([]string, len(providers))
	for i, p := range providers {
		names[i] = p.Name
	}
	if !sort.StringsAreSorted(names) {
		t.Errorf("providers are not sorted: %v", names)
	}
}

func TestLookupProvider_AnthropicDetails(t *testing.T) {
	p, ok := LookupProvider("anthropic")
	if !ok {
		t.Fatal("anthropic not found")
	}
	if p.Protocol != "anthropic" {
		t.Errorf("Protocol = %q, want %q", p.Protocol, "anthropic")
	}
	if p.AuthHeader != "x-api-key" {
		t.Errorf("AuthHeader = %q, want %q", p.AuthHeader, "x-api-key")
	}
	if p.EnvVar != "ANTHROPIC_API_KEY" {
		t.Errorf("EnvVar = %q, want %q", p.EnvVar, "ANTHROPIC_API_KEY")
	}
}

func TestLookupProvider_OpenAIDetails(t *testing.T) {
	p, ok := LookupProvider("openai")
	if !ok {
		t.Fatal("openai not found")
	}
	if p.Protocol != ProtocolOpenAIChatCompletions {
		t.Errorf("Protocol = %q, want %q", p.Protocol, ProtocolOpenAIChatCompletions)
	}
	if p.AuthHeader != "" {
		t.Errorf("AuthHeader = %q, want empty", p.AuthHeader)
	}
	expectedModels := []string{
		"gpt-5.5",
		"gpt-5.4",
	}
	if len(p.Models) != len(expectedModels) {
		t.Fatalf("Models length = %d, want %d", len(p.Models), len(expectedModels))
	}
	for i, model := range expectedModels {
		if p.Models[i] != model {
			t.Errorf("Models[%d] = %q, want %q", i, p.Models[i], model)
		}
	}
}

func TestLookupProvider_QwenCloudDetails(t *testing.T) {
	p, ok := LookupProvider("qwen-cloud")
	if !ok {
		t.Fatal("qwen-cloud not found")
	}
	if p.Protocol != ProtocolOpenAIChatCompletions {
		t.Errorf("Protocol = %q, want %q", p.Protocol, ProtocolOpenAIChatCompletions)
	}
	if p.BaseURL != "https://token-plan.maas.qwencloudapi.com/compatible-mode/v1" {
		t.Errorf("BaseURL = %q, want current QwenCloud Token Plan endpoint", p.BaseURL)
	}
	if p.EnvVar != "QWEN_CLOUD_API_KEY" {
		t.Errorf("EnvVar = %q, want %q", p.EnvVar, "QWEN_CLOUD_API_KEY")
	}
	expectedModels := []string{
		"qwen4-max",
		"qwen3.8-max",
		"qwen3.8-flash",
		"qwen3.7-plus",
		"deepseek-v4.1-flash-1017",
		"deepseek-v4-pro",
		"deepseek-v4-pro-0813",
		"deepseek-v4-flash-0731",
		"glm-5.3",
		"glm-5.2",
	}
	if !slices.Equal(p.Models, expectedModels) {
		t.Errorf("Models = %v, want %v", p.Models, expectedModels)
	}
}

func TestLookupProvider_OpenRouterDetails(t *testing.T) {
	p, ok := LookupProvider("openrouter")
	if !ok {
		t.Fatal("openrouter not found")
	}
	if p.Protocol != ProtocolOpenAIChatCompletions {
		t.Errorf("Protocol = %q, want %q", p.Protocol, ProtocolOpenAIChatCompletions)
	}
	if p.BaseURL != "https://openrouter.ai/api/v1" {
		t.Errorf("BaseURL = %q, want %q", p.BaseURL, "https://openrouter.ai/api/v1")
	}
	if p.EnvVar != "OPENROUTER_API_KEY" {
		t.Errorf("EnvVar = %q, want %q", p.EnvVar, "OPENROUTER_API_KEY")
	}
}

func TestLookupProvider_DeepSeekFlash(t *testing.T) {
	p, ok := LookupProvider("deepseek")
	if !ok {
		t.Fatal("deepseek not found")
	}
	if !ModelListContains(p.Models, "deepseek-flash") {
		t.Error(`deepseek models do not contain "deepseek-flash"`)
	}
}

func TestLookupProvider_OpenAIResponsesDetails(t *testing.T) {
	const expectedEnvVar = "OPENAI_RESPONSES_API_KEY"

	p, ok := LookupProvider("openai-responses")
	if !ok {
		t.Fatal("openai-responses not found")
	}
	if p.Protocol != ProtocolOpenAIResponses {
		t.Errorf("Protocol = %q, want %q", p.Protocol, ProtocolOpenAIResponses)
	}
	if p.BaseURL != "https://api.openai.com/v1" {
		t.Errorf("BaseURL = %q, want %q", p.BaseURL, "https://api.openai.com/v1")
	}
	if p.EnvVar != expectedEnvVar {
		t.Errorf("EnvVar = %q, want %q", p.EnvVar, expectedEnvVar)
	}
	if p.AuthHeader != "" {
		t.Errorf("AuthHeader = %q, want empty (OpenAI-compatible uses Bearer by default)", p.AuthHeader)
	}
	expectedModels := []string{
		"gpt-6.2-astra",
		"gpt-6-astra",
		"gpt-6.2-sol",
		"gpt-6.1-sol",
		"gpt-6.1-terra",
		"gpt-5.6-terra",
		"gpt-6-luna",
		"gpt-5.6-luna",
	}
	if len(p.Models) != len(expectedModels) {
		t.Fatalf("Models length = %d, want %d", len(p.Models), len(expectedModels))
	}
	for i, model := range expectedModels {
		if p.Models[i] != model {
			t.Errorf("Models[%d] = %q, want %q", i, p.Models[i], model)
		}
	}
}

func TestOpenAIToolCallingModelsUseResponses(t *testing.T) {
	for _, provider := range ListProviders() {
		if provider.BaseURL != "https://api.openai.com/v1" || provider.Protocol != ProtocolOpenAIChatCompletions {
			continue
		}
		for _, model := range provider.Models {
			if strings.HasPrefix(model, "gpt-6") || strings.HasPrefix(model, "gpt-5.6") {
				t.Errorf("provider %q suggests %q over Chat Completions, but OCR tool calls require Responses", provider.Name, model)
			}
		}
	}
}

func TestGatewaySuggestionsStayShort(t *testing.T) {
	for _, name := range []string{"openrouter", "edenai", "litellm", "ollama-cloud", "novita", "siliconflow", "siliconflow-cn"} {
		provider, ok := LookupProvider(name)
		if !ok {
			t.Fatalf("provider %q not found", name)
		}
		if len(provider.Models) > 6 {
			t.Errorf("provider %q suggests %d models, want at most 6", name, len(provider.Models))
		}
	}
}

func TestDashScopeQwenTransitions(t *testing.T) {
	for _, tc := range []struct {
		provider string
		want     []string
	}{
		{"dashscope", []string{"qwen4-max", "qwen3.8-max", "qwen3.7-plus", "qwen3.8-flash", "qwen3.7-flash"}},
		{"dashscope-tokenplan", []string{"qwen4-max", "qwen3.8-max", "qwen3.7-plus", "qwen3.8-flash"}},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			provider, ok := LookupProvider(tc.provider)
			if !ok {
				t.Fatalf("provider %q not found", tc.provider)
			}
			var qwenModels []string
			for _, model := range provider.Models {
				if strings.HasPrefix(model, "qwen") {
					qwenModels = append(qwenModels, model)
				}
			}
			if !slices.Equal(qwenModels, tc.want) {
				t.Errorf("Qwen suggestions = %v, want %v", qwenModels, tc.want)
			}
		})
	}
}

func TestZAISuggestedModels(t *testing.T) {
	provider, ok := LookupProvider("z-ai")
	if !ok {
		t.Fatal("z-ai provider not found")
	}
	want := []string{"glm-5.4", "glm-5.3", "glm-5.3-flash", "glm-4.7-flash", "glm-5.3-flashx", "glm-4.7-flashx"}
	if !slices.Equal(provider.Models, want) {
		t.Errorf("z-ai suggestions = %v, want %v", provider.Models, want)
	}
}

func TestLookupProvider_OllamaCloudDetails(t *testing.T) {
	p, ok := LookupProvider("ollama-cloud")
	if !ok {
		t.Fatal("ollama-cloud not found")
	}
	if p.Protocol != ProtocolOpenAIChatCompletions {
		t.Errorf("Protocol = %q, want %q", p.Protocol, ProtocolOpenAIChatCompletions)
	}
	if p.BaseURL != "https://ollama.com/v1" {
		t.Errorf("BaseURL = %q, want %q", p.BaseURL, "https://ollama.com/v1")
	}
	if p.EnvVar != "OLLAMA_API_KEY" {
		t.Errorf("EnvVar = %q, want %q", p.EnvVar, "OLLAMA_API_KEY")
	}
	if p.AuthHeader != "" {
		t.Errorf("AuthHeader = %q, want empty (OpenAI-compatible uses Bearer by default)", p.AuthHeader)
	}
	// Suggested models are a subset of the live /v1/models catalog.
	expectedModels := []string{
		"deepseek-v4.1-flash",
		"deepseek-v4-pro:0813",
		"kimi-k3.1-pro",
		"glm-5.3-flash",
		"minimax-m3.1-flash",
		"mistral-large-4",
	}
	if len(p.Models) != len(expectedModels) {
		t.Fatalf("Models length = %d, want %d", len(p.Models), len(expectedModels))
	}
	for i, model := range expectedModels {
		if p.Models[i] != model {
			t.Errorf("Models[%d] = %q, want %q", i, p.Models[i], model)
		}
	}
}

func TestLookupProvider_LiteLLMDetails(t *testing.T) {
	p, ok := LookupProvider("litellm")
	if !ok {
		t.Fatal("litellm not found")
	}
	if p.DisplayName != "LiteLLM AI Gateway" {
		t.Errorf("DisplayName = %q, want %q", p.DisplayName, "LiteLLM AI Gateway")
	}
	if p.Protocol != ProtocolOpenAIChatCompletions {
		t.Errorf("Protocol = %q, want %q", p.Protocol, ProtocolOpenAIChatCompletions)
	}
	if p.BaseURL != "http://localhost:4000/v1" {
		t.Errorf("BaseURL = %q, want %q", p.BaseURL, "http://localhost:4000/v1")
	}
	if p.EnvVar != "LITELLM_API_KEY" {
		t.Errorf("EnvVar = %q, want %q", p.EnvVar, "LITELLM_API_KEY")
	}
	if p.AuthHeader != "" {
		t.Errorf("AuthHeader = %q, want empty (OpenAI-compatible uses Bearer by default)", p.AuthHeader)
	}
	// LiteLLM uses provider/model format for routing to backing providers.
	expectedModels := []string{
		"anthropic/claude-sonnet-5-5",
		"openai/gpt-5.5",
		"vertex_ai/gemini-4-neon",
		"mistral/mistral-large-latest",
		"deepseek/deepseek-flash",
	}
	if len(p.Models) != len(expectedModels) {
		t.Fatalf("Models length = %d, want %d", len(p.Models), len(expectedModels))
	}
	for i, model := range expectedModels {
		if p.Models[i] != model {
			t.Errorf("Models[%d] = %q, want %q", i, p.Models[i], model)
		}
	}
}

func TestLookupProvider_MistralDetails(t *testing.T) {
	p, ok := LookupProvider("mistral")
	if !ok {
		t.Fatal("mistral not found")
	}
	if p.DisplayName != "Mistral AI" {
		t.Errorf("DisplayName = %q, want %q", p.DisplayName, "Mistral AI")
	}
	if p.Protocol != ProtocolOpenAIChatCompletions {
		t.Errorf("Protocol = %q, want %q", p.Protocol, ProtocolOpenAIChatCompletions)
	}
	if p.BaseURL != "https://api.mistral.ai/v1" {
		t.Errorf("BaseURL = %q, want %q", p.BaseURL, "https://api.mistral.ai/v1")
	}
	if p.EnvVar != "MISTRAL_API_KEY" {
		t.Errorf("EnvVar = %q, want %q", p.EnvVar, "MISTRAL_API_KEY")
	}
	if p.AuthHeader != "" {
		t.Errorf("AuthHeader = %q, want empty (OpenAI-compatible uses Bearer by default)", p.AuthHeader)
	}
	expectedModels := []string{
		"mistral-large-latest",
		"mistral-small-latest",
		"ministral-14b-latest",
		"zai-glm-5-3",
	}
	if len(p.Models) != len(expectedModels) {
		t.Fatalf("Models length = %d, want %d", len(p.Models), len(expectedModels))
	}
	for i, model := range expectedModels {
		if p.Models[i] != model {
			t.Errorf("Models[%d] = %q, want %q", i, p.Models[i], model)
		}
	}
}

func TestLookupProvider_XAIDetails(t *testing.T) {
	p, ok := LookupProvider("xai")
	if !ok {
		t.Fatal("xai not found")
	}
	if p.DisplayName != "xAI Grok API" {
		t.Errorf("DisplayName = %q, want %q", p.DisplayName, "xAI Grok API")
	}
	if p.Protocol != ProtocolOpenAIChatCompletions {
		t.Errorf("Protocol = %q, want %q", p.Protocol, ProtocolOpenAIChatCompletions)
	}
	if p.BaseURL != "https://api.x.ai/v1" {
		t.Errorf("BaseURL = %q, want %q", p.BaseURL, "https://api.x.ai/v1")
	}
	if p.EnvVar != "XAI_API_KEY" {
		t.Errorf("EnvVar = %q, want %q", p.EnvVar, "XAI_API_KEY")
	}
	if p.AuthHeader != "" {
		t.Errorf("AuthHeader = %q, want empty (OpenAI-compatible uses Bearer by default)", p.AuthHeader)
	}
	expectedModels := []string{
		"grok-4.7",
		"grok-4.6",
	}
	if len(p.Models) != len(expectedModels) {
		t.Fatalf("Models length = %d, want %d", len(p.Models), len(expectedModels))
	}
	for i, model := range expectedModels {
		if p.Models[i] != model {
			t.Errorf("Models[%d] = %q, want %q", i, p.Models[i], model)
		}
	}
}

// TestProviders_AllProtocolsCanonical verifies every registry entry uses a
// canonical protocol constant — no stale "openai" / "anthropic" literals that
// would bypass NormalizeProtocol downstream.
func TestProviders_AllProtocolsCanonical(t *testing.T) {
	// Delegates to ValidateProtocol rather than re-listing the canonical names,
	// so adding a protocol does not silently leave this assertion behind.
	for _, p := range ListProviders() {
		if NormalizeProtocol(p.Protocol) != p.Protocol {
			t.Errorf("provider %q Protocol %q is not in canonical form", p.Name, p.Protocol)
		}
		if err := ValidateProtocol(p.Protocol); err != nil {
			t.Errorf("provider %q has non-canonical Protocol %q: %v", p.Name, p.Protocol, err)
		}
	}
}
