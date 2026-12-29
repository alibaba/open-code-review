// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestParseComments(t *testing.T) {
	tests := []struct {
		name      string
		args      map[string]any
		wantCount int
		wantErr   bool
	}{
		{
			name: "valid comments array with per-item path",
			args: map[string]any{
				"comments": []any{
					map[string]any{"content": "issue 1", "existing_code": "old", "path": "main.go"},
					map[string]any{"content": "issue 2", "suggestion_code": "new", "path": "main.go"},
				},
			},
			wantCount: 2,
		},
		{
			name: "comments as JSON string",
			args: map[string]any{
				"comments": `[{"content":"from string","path":"main.go"}]`,
			},
			wantCount: 1,
		},
		{
			name: "missing path skips comment",
			args: map[string]any{
				"comments": []any{
					map[string]any{"content": "no path"},
				},
			},
			wantCount: 0,
		},
		{
			name: "missing content skips comment",
			args: map[string]any{
				"comments": []any{
					map[string]any{"existing_code": "has no content", "path": "file.go"},
				},
			},
			wantCount: 0,
		},
		{
			name:    "empty comments array returns error",
			args:    map[string]any{"comments": []any{}},
			wantErr: true,
		},
		{
			name:    "no comments key returns error",
			args:    map[string]any{},
			wantErr: true,
		},
		{
			name:    "invalid JSON string returns error",
			args:    map[string]any{"comments": "not json"},
			wantErr: true,
		},
		{
			name: "thinking field preserved",
			args: map[string]any{
				"comments": []any{
					map[string]any{"content": "c", "thinking": "my reasoning", "path": "a.go"},
				},
			},
			wantCount: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			comments, errMsg := ParseComments(tt.args)
			if tt.wantErr {
				if errMsg == "" {
					t.Error("expected error message, got empty")
				}
				return
			}
			if errMsg != "" {
				t.Fatalf("unexpected error: %s", errMsg)
			}
			if len(comments) != tt.wantCount {
				t.Errorf("len(comments) = %d, want %d", len(comments), tt.wantCount)
			}
		})
	}
}

func TestParseGroupCommentsPreservesOmittedPath(test *testing.T) {
	args := map[string]any{"comments": `[
		{"content":"omitted"},
		{"content":"explicit","path":"./a.go,b.go"},
		{"content":"invalid","path":"."},
		{"content":"empty","path":""},
		{"content":"null","path":null}
	]`}
	batch, errMsg := ParseCommentBatch(args, "a.go,b.go", true)
	if errMsg != "" || batch.Repair != nil || batch.InvalidPaths != 3 || len(batch.Comments) != 2 {
		test.Fatalf("batch=%+v error=%q", batch, errMsg)
	}
	if batch.Comments[0].Content != "omitted" || batch.Comments[0].Path != "" || batch.Comments[1].Path != "a.go,b.go" {
		test.Fatalf("unexpected paths: %+v", batch.Comments)
	}
}

func flatCommentArgs() map[string]any {
	return map[string]any{
		"path":          `.\src\a,b.go`,
		"content":       "Check the write error.",
		"existing_code": "\twrite(buf)\n",
		"category":      "bug",
		"severity":      "high",
	}
}

func TestParseComments_FlatComment(t *testing.T) {
	args := flatCommentArgs()
	args["suggestion_code"] = "return write(buf)"
	args["thinking"] = "The caller needs the error."
	original := maps.Clone(args)
	got, repair, errMsg := ParseCommentsWithPath(args, "a.go,b.go")
	if errMsg != "" || len(got) != 1 || repair == nil || !repair.WrappedSingle || repair.EscapedChars != 0 {
		t.Fatalf("comments = %+v, repair = %+v, error = %q", got, repair, errMsg)
	}
	if !maps.Equal(args, original) {
		t.Fatalf("input mutated: %+v", args)
	}
	want, errMsg := ParseComments(map[string]any{"comments": []any{original}})
	if errMsg != "" || len(want) != 1 || got[0] != want[0] || got[0].Path != "src/a,b.go" {
		t.Fatalf("flat = %+v, wrapped = %+v, error = %q", got, want, errMsg)
	}

	provider := CodeCommentProvider{Collector: NewCommentCollector()}
	result, err := provider.Execute(t.Context(), args)
	if saved := provider.Collector.Comments(); err != nil || result != CommentSucceed || len(saved) != 1 || saved[0] != got[0] {
		t.Fatalf("result = %q, err = %v, saved = %+v", result, err, saved)
	}
}

func TestParseComments_FlatCommentRejectsIncompleteOrAmbiguousArgs(t *testing.T) {
	checkRejected := func(args map[string]any) {
		t.Helper()
		comments, repair, errMsg := ParseCommentsWithPath(args, "a.go,b.go")
		if len(comments) != 0 || repair != nil || errMsg == "" {
			t.Errorf("args = %#v: comments = %+v, repair = %+v, error = %q", args, comments, repair, errMsg)
		}
	}
	for field := range flatCommentArgs() {
		args := flatCommentArgs()
		delete(args, field)
		checkRejected(args)
		for _, value := range []any{nil, 42, " \t\n"} {
			args[field] = value
			checkRejected(args)
		}
	}
	for field, values := range map[string][]any{
		"path": {
			"./", "/", "src/..", "../other.go", "a\x00.go", "bad\x00/../a.go",
			"/src/a.go", "/../../src/a.go", `\src\a.go`, `\\server\share\a.go`, "//server/share/a.go",
			`C:\src\a.go`, "d:/src/a.go", "C:/../a.go", "./C:/src/a.go", `dir\..\d:\src\a.go`,
			`C:src\a.go`, "C:", "./C:src/a.go", "d:src/a.go", "dir/../e:src/a.go",
		},
		"category":        {"correctness"},
		"severity":        {"info"},
		"suggestion_code": {true},
		"findings":        {"extra", []any{flatCommentArgs()}},
		"comments":        {nil, []any{}, flatCommentArgs(), "not json", "[]"},
	} {
		for _, value := range values {
			args := flatCommentArgs()
			args[field] = value
			checkRejected(args)
		}
	}
}

func TestParseComments_ExplicitBatchTakesPrecedence(t *testing.T) {
	args := flatCommentArgs()
	args["comments"] = []any{
		map[string]any{"content": "batch only"},
		map[string]any{"content": "legacy path", "path": "/src/a.go"},
	}
	got, repair, errMsg := ParseCommentsWithPath(args, "fallback.go")
	want := []model.LlmComment{
		{Content: "batch only", Path: "fallback.go"},
		{Content: "legacy path", Path: "src/a.go"},
	}
	if errMsg != "" || repair != nil || !slices.Equal(got, want) {
		t.Fatalf("comments = %+v, repair = %+v, error = %q", got, repair, errMsg)
	}
}

func TestParseComments_Fields(t *testing.T) {
	args := map[string]any{
		"comments": []any{
			map[string]any{
				"content":         "fix null check",
				"existing_code":   "if (x == null)",
				"suggestion_code": "if (x === null)",
				"thinking":        "strict equality is safer",
				"path":            "src/app.ts",
			},
		},
	}
	comments, errMsg := ParseComments(args)
	if errMsg != "" {
		t.Fatal(errMsg)
	}
	if len(comments) != 1 {
		t.Fatal("expected 1 comment")
	}
	c := comments[0]
	if c.Path != "src/app.ts" {
		t.Errorf("Path = %q", c.Path)
	}
	if c.Content != "fix null check" {
		t.Errorf("Content = %q", c.Content)
	}
	if c.ExistingCode != "if (x == null)" {
		t.Errorf("ExistingCode = %q", c.ExistingCode)
	}
	if c.SuggestionCode != "if (x === null)" {
		t.Errorf("SuggestionCode = %q", c.SuggestionCode)
	}
	if c.Thinking != "strict equality is safer" {
		t.Errorf("Thinking = %q", c.Thinking)
	}
}

// TestParseComments_CategorySeverity verifies the structured category and severity
// fields are read off each comment object when present, and left zero-valued when
// absent (older/less-capable models that omit them still produce valid comments).
func TestParseComments_CategorySeverity(t *testing.T) {
	t.Run("parsed when present", func(t *testing.T) {
		args := map[string]any{
			"comments": []any{
				map[string]any{
					"content":       "Potential nil pointer dereference.",
					"existing_code": "x := *p",
					"category":      "bug",
					"severity":      "high",
					"path":          "main.go",
				},
			},
		}
		comments, errMsg := ParseComments(args)
		if errMsg != "" {
			t.Fatalf("unexpected error message: %s", errMsg)
		}
		if len(comments) != 1 {
			t.Fatalf("expected 1 comment, got %d", len(comments))
		}
		if got := comments[0].Category; got != "bug" {
			t.Errorf("category = %q, want %q", got, "bug")
		}
		if got := comments[0].Severity; got != "high" {
			t.Errorf("severity = %q, want %q", got, "high")
		}
	})

	t.Run("zero-valued when absent", func(t *testing.T) {
		args := map[string]any{
			"comments": []any{
				map[string]any{
					"content":       "Consider renaming for clarity.",
					"existing_code": "a := 1",
					"path":          "main.go",
				},
			},
		}
		comments, errMsg := ParseComments(args)
		if errMsg != "" {
			t.Fatalf("unexpected error message: %s", errMsg)
		}
		if len(comments) != 1 {
			t.Fatalf("expected 1 comment, got %d", len(comments))
		}
		if comments[0].Category != "" {
			t.Errorf("category = %q, want empty", comments[0].Category)
		}
		if comments[0].Severity != "" {
			t.Errorf("severity = %q, want empty", comments[0].Severity)
		}
	})

	t.Run("normalizes casing", func(t *testing.T) {
		args := map[string]any{
			"comments": []any{
				map[string]any{
					"content":       "Potential nil pointer dereference.",
					"existing_code": "x := *p",
					"category":      "Security",
					"severity":      "Critical",
					"path":          "main.go",
				},
			},
		}
		comments, errMsg := ParseComments(args)
		if errMsg != "" {
			t.Fatalf("unexpected error message: %s", errMsg)
		}
		if len(comments) != 1 {
			t.Fatalf("expected 1 comment, got %d", len(comments))
		}
		if got := comments[0].Category; got != "security" {
			t.Errorf("category = %q, want %q", got, "security")
		}
		if got := comments[0].Severity; got != "critical" {
			t.Errorf("severity = %q, want %q", got, "critical")
		}
	})
}

func TestParseComments_CategorySeveritySchemaDrift(t *testing.T) {
	args := map[string]any{
		"comments": []any{
			map[string]any{
				"content":       "Use the canonical metadata fallback.",
				"existing_code": "value := compute()",
				"category":      "correctness",
				"severity":      "info",
				"path":          "main.go",
			},
		},
	}

	comments, errMsg := ParseComments(args)
	if errMsg != "" {
		t.Fatalf("unexpected error message: %s", errMsg)
	}
	if len(comments) != 1 {
		t.Fatalf("expected 1 comment, got %d", len(comments))
	}
	if got := comments[0].Category; got != "other" {
		t.Errorf("category = %q, want %q", got, "other")
	}
	if got := comments[0].Severity; got != "low" {
		t.Errorf("severity = %q, want %q", got, "low")
	}
	if got := comments[0].Content; got != "Use the canonical metadata fallback." {
		t.Errorf("content = %q", got)
	}
}

// TestLlmComment_JSONCategorySeverity verifies category and severity serialize as
// flat siblings alongside content when set, and are omitted entirely when empty so
// existing JSON consumers are unaffected.
func TestLlmComment_JSONCategorySeverity(t *testing.T) {
	t.Run("omitted when empty", func(t *testing.T) {
		b, err := json.Marshal(model.LlmComment{Path: "main.go", Content: "no metadata"})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		out := string(b)
		if strings.Contains(out, "category") {
			t.Errorf("expected no category key, got %s", out)
		}
		if strings.Contains(out, "severity") {
			t.Errorf("expected no severity key, got %s", out)
		}
	})

	t.Run("serialized when set", func(t *testing.T) {
		b, err := json.Marshal(model.LlmComment{
			Path:     "main.go",
			Content:  "sql injection",
			Category: "security",
			Severity: "critical",
		})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		out := string(b)
		if !strings.Contains(out, `"category":"security"`) {
			t.Errorf("expected category in output, got %s", out)
		}
		if !strings.Contains(out, `"severity":"critical"`) {
			t.Errorf("expected severity in output, got %s", out)
		}
	})
}

func TestCodeCommentProvider_Execute(t *testing.T) {
	t.Run("adds comments to collector", func(t *testing.T) {
		collector := NewCommentCollector()
		p := &CodeCommentProvider{Collector: collector}
		result, err := p.Execute(context.Background(), map[string]any{
			"comments": []any{
				map[string]any{"content": "issue 1", "path": "main.go"},
				map[string]any{"content": "issue 2", "path": "main.go"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if result != CommentSucceed {
			t.Errorf("result = %q, want %q", result, CommentSucceed)
		}
		if len(collector.Comments()) != 2 {
			t.Errorf("collector has %d comments, want 2", len(collector.Comments()))
		}
	})

	t.Run("all entries dropped returns error message", func(t *testing.T) {
		collector := NewCommentCollector()
		p := &CodeCommentProvider{Collector: collector}
		result, err := p.Execute(context.Background(), map[string]any{
			"comments": []any{
				map[string]any{"path": "main.go", "message": "nil dereference"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if result != CommentNoneUsableMsg {
			t.Errorf("result = %q, want %q", result, CommentNoneUsableMsg)
		}
		if len(collector.Comments()) != 0 {
			t.Errorf("collector has %d comments, want 0", len(collector.Comments()))
		}
	})

	t.Run("partially dropped batch still succeeds", func(t *testing.T) {
		collector := NewCommentCollector()
		p := &CodeCommentProvider{Collector: collector}
		result, err := p.Execute(context.Background(), map[string]any{
			"comments": []any{
				map[string]any{"content": "real finding", "path": "main.go"},
				map[string]any{"path": "main.go", "message": "dropped: no content"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if result != CommentSucceed {
			t.Errorf("result = %q, want %q", result, CommentSucceed)
		}
		if len(collector.Comments()) != 1 {
			t.Errorf("collector has %d comments, want 1", len(collector.Comments()))
		}
	})

	t.Run("nil collector returns error message", func(t *testing.T) {
		p := &CodeCommentProvider{Collector: nil}
		result, err := p.Execute(context.Background(), map[string]any{
			"comments": []any{map[string]any{"content": "x", "path": "main.go"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if result == CommentSucceed {
			t.Error("expected error message for nil collector")
		}
	})

	t.Run("invalid args returns error message", func(t *testing.T) {
		collector := NewCommentCollector()
		p := &CodeCommentProvider{Collector: collector}
		result, err := p.Execute(context.Background(), map[string]any{})
		if err != nil {
			t.Fatal(err)
		}
		if result == CommentSucceed {
			t.Error("expected error message for empty args")
		}
	})

	t.Run("tool type is CodeComment", func(t *testing.T) {
		p := &CodeCommentProvider{}
		if p.Tool() != CodeComment {
			t.Errorf("Tool() = %v, want CodeComment", p.Tool())
		}
	})
}

func TestParseComments_NormalizePath(t *testing.T) {
	args := map[string]any{
		"comments": []any{
			map[string]any{"path": `pkg\util.go`, "content": "fix 1"},
			map[string]any{"path": `./pkg/util.go`, "content": "fix 2"},
			map[string]any{"path": `pkg/sub//util.go`, "content": "fix 3"},
		},
	}
	comments, errMsg := ParseComments(args)
	if errMsg != "" || len(comments) != 3 {
		t.Fatalf("ParseComments failed: err=%q len=%d", errMsg, len(comments))
	}
	for i, want := range []string{"pkg/util.go", "pkg/util.go", "pkg/sub/util.go"} {
		if comments[i].Path != want {
			t.Errorf("comment[%d].Path = %q, want %q", i, comments[i].Path, want)
		}
	}
}
