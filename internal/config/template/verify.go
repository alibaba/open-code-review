// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package template

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

type VerifyTemplate struct {
	MainTask              LlmConversation
	MemoryCompressionTask LlmConversation
	FinalRound            LlmConversation
	MaxTokens             int
	MaxCompletionTokens   int
	MaxToolRequestTimes   int
}

func LoadVerifyForComparison(mode string) (*VerifyTemplate, error) {
	data, err := templateFS.ReadFile("verify_template.json")
	if err != nil {
		return nil, err
	}
	var manifest struct {
		Main                manifestConversation `json:"MAIN_TASK"`
		Compression         manifestConversation `json:"MEMORY_COMPRESSION_TASK"`
		Final               manifestConversation `json:"FINAL_ROUND"`
		ComparisonNotes     map[string]string    `json:"COMPARISON_NOTES"`
		MaxTokens           int                  `json:"MAX_TOKENS"`
		MaxCompletionTokens int                  `json:"MAX_COMPLETION_TOKENS"`
		MaxRounds           int                  `json:"MAX_TOOL_REQUEST_TIMES"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	tpl := &VerifyTemplate{MaxTokens: manifest.MaxTokens, MaxCompletionTokens: manifest.MaxCompletionTokens, MaxToolRequestTimes: manifest.MaxRounds}
	if tpl.MainTask, err = resolveConversation(manifest.Main); err != nil {
		return nil, err
	}
	note := manifest.ComparisonNotes[mode]
	if note == "" || len(tpl.MainTask.Messages) != 2 || strings.Count(tpl.MainTask.Messages[1].Content, "{{comparison_note}}") != 1 {
		return nil, fmt.Errorf("missing verify comparison note for %q", mode)
	}
	user := &tpl.MainTask.Messages[1]
	user.Content = strings.Replace(user.Content, "{{comparison_note}}", note, 1)
	if tpl.FinalRound, err = resolveConversation(manifest.Final); err != nil {
		return nil, err
	}
	if tpl.MemoryCompressionTask, err = resolveConversation(manifest.Compression); err != nil {
		return nil, err
	}
	return tpl, tpl.validate()
}

func (tpl *VerifyTemplate) validate() error {
	if tpl.MaxTokens <= 0 || tpl.MaxCompletionTokens <= 0 || tpl.MaxToolRequestTimes <= 0 {
		return fmt.Errorf("verify template requires positive budgets")
	}
	expected := []string{"code_search", "file_find", "file_read", "file_read_diff", "submit_verdicts"}
	compression := tpl.MemoryCompressionTask
	if len(compression.Tools)+len(compression.ToolReferences) != 0 || len(compression.Messages) != 2 || compression.Messages[0].Role != "system" || compression.Messages[1].Role != "user" || !strings.Contains(compression.Messages[1].Content, "{{context}}") {
		return fmt.Errorf("verify compression requires a tool-free conversation with history")
	}
	if !slices.Equal(slices.Sorted(slices.Values(tpl.MainTask.Tools)), expected) || !slices.Equal(tpl.FinalRound.Tools, []string{"submit_verdicts"}) || len(tpl.MainTask.ToolReferences)+len(tpl.FinalRound.ToolReferences) != 0 {
		return fmt.Errorf("verify template has invalid tool bindings")
	}
	main, final := tpl.MainTask.Messages, tpl.FinalRound.Messages
	if len(main) != 2 || main[0].Role != "system" || strings.TrimSpace(main[0].Content) == "" || main[1].Role != "user" || strings.Contains(main[0].Content, "{{") {
		return fmt.Errorf("verify requires a static system instruction and a user message")
	}
	if len(final) != 1 || final[0].Role != "user" || strings.TrimSpace(final[0].Content) == "" || strings.Contains(final[0].Content, "{{") {
		return fmt.Errorf("verify requires a static final round instruction")
	}
	remaining := main[1].Content
	for _, slot := range []string{"{{comparison_manifest}}", "{{background_context}}", "{{change_inventory}}", "{{candidates}}"} {
		if strings.Count(remaining, slot) != 1 {
			return fmt.Errorf("verify user message requires exactly one %s", slot)
		}
		remaining = strings.Replace(remaining, slot, "", 1)
	}
	if strings.Contains(remaining, "{{") {
		return fmt.Errorf("unknown placeholder in verify user message")
	}
	return nil
}
