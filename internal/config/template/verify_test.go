// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package template

import (
	"slices"
	"strings"
	"testing"
)

func TestVerifyTemplateIsolation(t *testing.T) {
	review, err := LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	behavior, err := LoadBehaviorDefault()
	if err != nil {
		t.Fatal(err)
	}
	scan, err := LoadScanDefault()
	if err != nil {
		t.Fatal(err)
	}
	for _, other := range []LlmConversation{review.MainTask, behavior.MainTask, scan.MainTask} {
		if slices.Contains(other.Tools, "submit_verdicts") {
			t.Fatal("verify tool leaked into another task")
		}
	}
}

func TestVerifyTemplateValidation(t *testing.T) {
	for _, mutate := range []func(*VerifyTemplate){
		func(tpl *VerifyTemplate) { tpl.MainTask.Tools[0] = "code_comment" },
		func(tpl *VerifyTemplate) { tpl.FinalRound.Tools = tpl.MainTask.Tools },
		func(tpl *VerifyTemplate) { tpl.MainTask.ToolReferences = []string{"task_done"} },
		func(tpl *VerifyTemplate) { tpl.MainTask.Messages[0].Content = "{{candidates}}" },
		func(tpl *VerifyTemplate) { tpl.MainTask.Messages[1].Content = "no input" },
		func(tpl *VerifyTemplate) { tpl.MainTask.Messages[1].Content += " {{unknown}}" },
		func(tpl *VerifyTemplate) { tpl.MainTask.Messages[1].Content += " {{background_context}}" },
		func(tpl *VerifyTemplate) {
			tpl.MainTask.Messages[1].Content = strings.ReplaceAll(tpl.MainTask.Messages[1].Content, "{{change_inventory}}", "")
		},
		func(tpl *VerifyTemplate) { tpl.FinalRound.Messages[0].Content += " {{comparison_manifest}}" },
		func(tpl *VerifyTemplate) { tpl.FinalRound.Messages = nil },
		func(tpl *VerifyTemplate) { tpl.MemoryCompressionTask.Messages = nil },
		func(tpl *VerifyTemplate) { tpl.MaxTokens = 0 },
		func(tpl *VerifyTemplate) { tpl.MaxCompletionTokens = 0 },
		func(tpl *VerifyTemplate) { tpl.MaxToolRequestTimes = 0 },
	} {
		tpl, err := LoadVerifyForComparison("range")
		if err != nil {
			t.Fatal(err)
		}
		mutate(tpl)
		if err := tpl.validate(); err == nil {
			t.Fatal("accepted invalid verify template")
		}
	}
}

func TestVerifyComparisonNotes(t *testing.T) {
	for mode, want := range map[string]string{
		"range":  "`old` is the resolved merge base of the supplied refs; `new` is the pinned target commit.",
		"commit": "first parent", "workspace": "uncommitted changes",
	} {
		tpl, err := LoadVerifyForComparison(mode)
		if err != nil || !strings.Contains(tpl.MainTask.Messages[1].Content, want) {
			t.Fatalf("%s comparison: %v", mode, err)
		}
	}
	if _, err := LoadVerifyForComparison("unknown"); err == nil {
		t.Fatal("accepted unknown comparison")
	}
}
