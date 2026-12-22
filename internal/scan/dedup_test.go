// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"context"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

func cmt(path, content string) model.LlmComment {
	return model.LlmComment{Path: path, Content: content}
}

func TestApplyDedupGroups_MergeAndKeep(t *testing.T) {
	originals := []model.LlmComment{
		cmt("a.go", "missing nil check"),
		cmt("b.go", "missing nil check"),
		cmt("c.go", "race on shared map"),
		cmt("d.go", "missing nil check"),
	}
	raw := `{
	  "groups": [
	    {"members": ["c-0", "c-1", "c-3"], "merged_content": "missing nil check (3 files)"},
	    {"members": ["c-2"]}
	  ]
	}`
	got, ok := applyDedupGroups(raw, originals)
	if !ok {
		t.Fatal("expected ok=true")
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 deduped comments, got %d", len(got))
	}
	if got[0].Path != "a.go" {
		t.Errorf("canonical should be members[0] = a.go, got %s", got[0].Path)
	}
	if got[0].Content != "missing nil check (3 files)" {
		t.Errorf("canonical content not merged: %q", got[0].Content)
	}
	if got[1].Path != "c.go" || got[1].Content != "race on shared map" {
		t.Errorf("singleton group should be passed through: %+v", got[1])
	}
}

func TestApplyDedupGroups_KeepCanonicalContentWhenNoMergedContent(t *testing.T) {
	originals := []model.LlmComment{
		cmt("a.go", "original A"),
		cmt("b.go", "original B"),
	}
	// Multi-member but no merged_content → keep members[0]'s original content
	raw := `{"groups": [{"members": ["c-0", "c-1"]}]}`
	got, ok := applyDedupGroups(raw, originals)
	if !ok || len(got) != 1 {
		t.Fatalf("unexpected: ok=%v len=%d", ok, len(got))
	}
	if got[0].Content != "original A" {
		t.Errorf("expected canonical's original content, got %q", got[0].Content)
	}
}

func TestApplyDedupGroups_RejectsBadShapes(t *testing.T) {
	originals := []model.LlmComment{cmt("a.go", "x"), cmt("b.go", "y")}
	cases := map[string]string{
		"empty input":   ``,
		"non-json":      `not json at all`,
		"missing id":    `{"groups": [{"members": ["c-0"]}]}`, // c-1 not covered
		"duplicate id":  `{"groups": [{"members": ["c-0", "c-0"]}, {"members": ["c-1"]}]}`,
		"unknown id":    `{"groups": [{"members": ["c-0"]}, {"members": ["c-99"]}]}`,
		"empty members": `{"groups": [{"members": []}, {"members": ["c-0", "c-1"]}]}`,
		"missing one":   `{"groups": [{"members": ["c-1"]}]}`, // c-0 missing
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, ok := applyDedupGroups(raw, originals); ok {
				t.Errorf("expected ok=false for %s, raw=%q", name, raw)
			}
		})
	}
}

func TestApplyDedupGroups_AcceptsMarkdownFences(t *testing.T) {
	originals := []model.LlmComment{cmt("a.go", "x"), cmt("b.go", "y")}
	raw := "```json\n" + `{"groups":[{"members":["c-0","c-1"],"merged_content":"merged"}]}` + "\n```"
	got, ok := applyDedupGroups(raw, originals)
	if !ok || len(got) != 1 || got[0].Content != "merged" {
		t.Errorf("expected merged single comment, ok=%v got=%+v", ok, got)
	}
}

func TestBuildDedupCommentsJSON_IncludesIDsAndKeyFields(t *testing.T) {
	cs := []model.LlmComment{
		{Path: "a.go", Content: "first", ExistingCode: "x := nil"},
		{Path: "b.go", Content: "second"},
	}
	got := buildDedupCommentsJSON(cs)
	for _, want := range []string{
		`"id":"c-0"`,
		`"id":"c-1"`,
		`"path":"a.go"`,
		`"content":"first"`,
		`"existing_code":"x := nil"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in payload: %s", want, got)
		}
	}
	// existing_code omitted when empty
	if strings.Contains(got, `"existing_code":""`) {
		t.Errorf("empty existing_code should be omitted, got: %s", got)
	}
}

// defaultScanDedupTemplate loads the embedded default scan template so the
// dedup gate is exercised against the shipped DEDUP_MIN_COMMENTS default,
// not a hand-set value.
func defaultScanDedupTemplate(t *testing.T) *template.ScanTemplate {
	t.Helper()
	tpl, err := template.LoadScanDefault()
	if err != nil {
		t.Fatalf("LoadScanDefault: %v", err)
	}
	return tpl
}

// TestMaybeRunDedup_DefaultTemplateRunsOnTwoCommentBatch pins the upstream
// issue #2389 regression: one batch can carry two findings for the same root
// cause, and with the shipped default (DEDUP_MIN_COMMENTS = 2, matching
// maybeRunDedup's own unset fallback) the DEDUP_TASK pass must run on that
// batch instead of skipping it and letting both duplicates reach the report.
func TestMaybeRunDedup_DefaultTemplateRunsOnTwoCommentBatch(t *testing.T) {
	tpl := defaultScanDedupTemplate(t)
	merged := `{"groups":[{"members":["c-0","c-1"],"merged_content":"one rollover finding"}]}`
	client := &fakeScanClient{
		responses: []*llm.ChatResponse{{
			Choices: []llm.Choice{{Message: llm.ResponseMessage{Content: &merged}}},
			Usage:   &llm.UsageInfo{PromptTokens: 80, CompletionTokens: 30},
		}},
	}

	collector := tool.NewCommentCollector()
	collector.Add(model.LlmComment{Path: "meters.py", StartLine: 42, Content: "counter wraps from 999 to 0; abs diff misses the rollover"})
	collector.Add(model.LlmComment{Path: "meters.py", StartLine: 42, Content: "already confirmed: the same counter wraparound is miscounted"})

	a := NewAgent(Args{
		Template:         *tpl,
		LLMClient:        client,
		Model:            "test",
		CommentCollector: collector,
		Tools:            tool.NewRegistry(),
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})

	a.maybeRunDedup(context.Background(), 0, 0)

	if client.calls != 1 {
		t.Fatalf("DEDUP_TASK should run on a 2-comment batch with the default template (DedupMinComments=%d), llm calls=%d", tpl.DedupMinComments, client.calls)
	}
	comments := collector.Comments()
	if len(comments) != 1 {
		t.Fatalf("expected the two near-duplicates merged into 1 comment, got %d", len(comments))
	}
	if comments[0].Content != "one rollover finding" {
		t.Errorf("merged content = %q, want %q", comments[0].Content, "one rollover finding")
	}
}

// TestMaybeRunDedup_DefaultTemplateSingleCommentStillSkips guards the other
// side of the threshold: a single-finding batch must not pay the extra
// dedup LLM call (1 < 2).
func TestMaybeRunDedup_DefaultTemplateSingleCommentStillSkips(t *testing.T) {
	tpl := defaultScanDedupTemplate(t)
	client := &fakeScanClient{}
	collector := tool.NewCommentCollector()
	collector.Add(model.LlmComment{Path: "a.go", Content: "only finding"})

	a := NewAgent(Args{
		Template:         *tpl,
		LLMClient:        client,
		Model:            "test",
		CommentCollector: collector,
		Tools:            tool.NewRegistry(),
		Session: session.New(t.TempDir(), "main", "test", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})

	a.maybeRunDedup(context.Background(), 0, 0)
	if client.calls != 0 {
		t.Errorf("single-finding batch should skip the dedup call (1 < DedupMinComments=%d), got %d calls", tpl.DedupMinComments, client.calls)
	}
	if len(collector.Comments()) != 1 {
		t.Errorf("comments should be unchanged, got %d", len(collector.Comments()))
	}
}
