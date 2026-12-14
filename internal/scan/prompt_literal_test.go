// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

// TestRenderMessages_LiteralPlaceholdersInFileContentSurvive pins the one-pass
// expansion: a literal placeholder inside the scanned file body must render
// byte-for-byte, and the background value must not have its own placeholders
// expanded either.
func TestRenderMessages_LiteralPlaceholdersInFileContentSurvive(t *testing.T) {
	tpl := makeTemplateWithFullScan()
	a := newAgentForTest(t, tpl)
	a.currentDate = "2026-12-14 08:00:00"
	a.args.Background = "BG {{plan_guidance}} tail"

	const fileBody = "package p\n\nconst prompt = \"{{requirement_background}}\" // {{plan_guidance}}\n"
	it := model.ScanItem{Path: "p.go", Content: fileBody}
	msgs := a.renderMessages(it, "rule-text", "PLAN-1")
	if len(msgs) != 2 {
		t.Fatalf("got %d messages, want 2", len(msgs))
	}

	want := "path=p.go\n" +
		"date=2026-12-14 08:00:00\n" +
		"siblings=[" + changeFilesScanLiteral + "]\n" +
		"bg=BG {{plan_guidance}} tail\n" +
		"plan=PLAN-1\n" +
		"<content>\n" + fileBody + "\n</content>"
	if got := msgs[1].ExtractText(); got != want {
		t.Errorf("user = %q, want %q", got, want)
	}
}
