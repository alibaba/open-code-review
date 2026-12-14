// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package verifytask

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/tool"
)

func TestVerifyRequiresPreparedComparison(t *testing.T) {
	base, head := strings.Repeat("a", 40), strings.Repeat("b", 64)
	for _, test := range []struct {
		name         string
		mode         tool.ReviewMode
		base, head   string
		empty, valid bool
	}{
		{"range", tool.ModeRange, base, base, false, true},
		{"sha256 commit", tool.ModeCommit, head, head, false, true},
		{"root commit", tool.ModeCommit, "", head, true, true},
		{"workspace", tool.ModeWorkspace, base, "", false, true},
		{"unborn", tool.ModeWorkspace, "", "", true, true},
		{"missing snapshot", tool.ModeWorkspace, base, "", false, false},
		{"unknown mode", tool.ModeEmpty, base, head, false, false},
		{"moving base", tool.ModeRange, "main", head, false, false},
		{"missing head", tool.ModeCommit, base, "", false, false},
		{"moving head", tool.ModeRange, base, "HEAD", false, false},
		{"range without base", tool.ModeRange, "", head, true, false},
		{"ambiguous base", tool.ModeCommit, base, head, true, false},
		{"workspace with head", tool.ModeWorkspace, base, head, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			comparison := Comparison{Mode: test.mode, Resolution: diff.InputResolution{ResolvedBase: test.base, ResolvedHead: test.head, BaseIsEmpty: test.empty}}
			if test.mode == tool.ModeWorkspace && test.name != "missing snapshot" {
				comparison.Snapshot = &diff.WorkspaceSnapshot{Base: comparison.Resolution, Head: head, Runner: gitcmd.New(1)}
			}
			if err := tool.ValidateComparison(comparison.Mode, comparison.Resolution, comparison.Snapshot); (err == nil) != test.valid {
				t.Fatalf("valid=%t, err=%v", test.valid, err)
			}
		})
	}
}

func TestVerifyCandidates(t *testing.T) {
	for _, comment := range []model.LlmComment{{Content: "missing path"}, {Path: "f", Content: " "}} {
		if _, err := newCandidates([]model.LlmComment{comment}); err == nil {
			t.Errorf("accepted %+v", comment)
		}
	}
	comments := []model.LlmComment{{Path: "f", Content: "claim", Thinking: "private"}}
	items, err := newCandidates(comments)
	if err != nil {
		t.Fatal(err)
	}
	prompt, _ := json.Marshal(items)
	if strings.Contains(string(prompt), "private") || comments[0].Thinking != "private" || !strings.Contains(string(prompt), `"id":"c0"`) {
		t.Fatal(string(prompt))
	}
}
