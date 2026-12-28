// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"strings"
	"testing"
)

func TestNewDiffMap_DefensiveCopy(t *testing.T) {
	orig := map[string]string{"a.go": "diff a"}
	dm := NewDiffMap(orig)
	orig["a.go"] = "mutated"
	if v, _ := dm.Get("a.go"); v != "diff a" {
		t.Error("NewDiffMap should make a defensive copy")
	}
}

func TestDiffMap_Get(t *testing.T) {
	dm := NewDiffMap(map[string]string{"x.go": "content"})

	v, ok := dm.Get("x.go")
	if !ok || v != "content" {
		t.Errorf("Get(x.go) = %q, %v; want 'content', true", v, ok)
	}

	_, ok = dm.Get("missing.go")
	if ok {
		t.Error("Get(missing.go) should return false")
	}
}

func TestFileReadDiffProvider_Execute(t *testing.T) {
	dm := NewDiffMap(map[string]string{
		"a.go": "@@ -1 +1 @@\n-old\n+new",
		"b.go": "@@ -5 +5 @@\n-foo\n+bar",
	})
	p := NewFileReadDiff(dm)

	tests := []struct {
		name    string
		args    map[string]any
		wantSub string
		wantErr string
	}{
		{
			name:    "single existing path",
			args:    map[string]any{"path_array": []any{"a.go"}},
			wantSub: "==== FILE: a.go ====",
		},
		{
			name:    "multiple paths",
			args:    map[string]any{"path_array": []any{"a.go", "b.go"}},
			wantSub: "==== FILE: b.go ====",
		},
		{
			name:    "missing path",
			args:    map[string]any{"path_array": []any{"missing.go"}},
			wantErr: "Error: diff not found",
		},
		{
			name:    "empty path_array",
			args:    map[string]any{"path_array": []any{}},
			wantErr: "Error: no files found",
		},
		{
			name:    "nil path_array",
			args:    map[string]any{},
			wantErr: "Error: no files found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := p.Execute(context.Background(), tt.args)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantErr != "" {
				if !strings.Contains(got, tt.wantErr) {
					t.Errorf("got %q, want containing %q", got, tt.wantErr)
				}
				return
			}
			if !strings.Contains(got, tt.wantSub) {
				t.Errorf("got %q, want containing %q", got, tt.wantSub)
			}
		})
	}
}

func TestFileReadDiffProvider_SetDiffMap(t *testing.T) {
	p := NewFileReadDiff(NewDiffMap(map[string]string{"old.go": "v1"}))
	p.SetDiffMap(NewDiffMap(map[string]string{"new.go": "v2"}))

	got, _ := p.Execute(context.Background(), map[string]any{"path_array": []any{"new.go"}})
	if !strings.Contains(got, "new.go") {
		t.Errorf("SetDiffMap not applied: %q", got)
	}
}

func TestFileReadDiffPreservesOrdinaryOutput(t *testing.T) {
	patch := "@@ -1,10001 +1,10001 @@\n" + strings.Repeat(" "+strings.Repeat("x", 110)+"\n", 10000) +
		"-old\n+" + strings.Repeat("a", 2048) + "\n"
	provider := NewFileReadDiff(NewDiffMap(map[string]string{"a.go": patch, "empty.go": ""}))
	got, err := provider.Execute(context.Background(), map[string]any{"path_array": []any{"a.go", "empty.go"}})
	want := "==== FILE: a.go ====\n" + patch + "\n==== FILE: empty.go ====\n\n"
	if err != nil || got != want {
		t.Fatalf("ordinary output changed: got %d bytes, want %d, err: %v", len(got), len(want), err)
	}
}

func TestFileReadDiffTruncatesOnlyLongSourceLines(t *testing.T) {
	prefix := strings.Repeat("x", 2048)
	header := "--- a/a.js\n+++ b/a.js\n@@ -1,2 +1,2 @@\n"
	patch := header + "-" + prefix + strings.Repeat("a", 1<<20) + "\n+" + prefix[:2047] + "\u20ac!\n " + prefix + "b"
	other := "@@ -1 +1 @@\n-old\n+new\n\\ No newline at end of file"
	provider := NewFileReadDiff(NewDiffMap(map[string]string{"a.js": patch, "b.go": other}))
	got, err := provider.Execute(context.Background(), map[string]any{"path_array": []any{"a.js", "b.go"}})
	if err != nil {
		t.Fatal(err)
	}
	want := "==== FILE: a.js ====\n" + header +
		"-" + prefix + " …[line truncated, 1048576 more bytes omitted]\n" +
		"+" + prefix[:2047] + " …[line truncated, 4 more bytes omitted]\n" +
		" " + prefix + " …[line truncated, 1 more bytes omitted]\n" +
		"==== FILE: b.go ====\n" + other + "\n\nNote: " + DiffExcerptHint + "\n"
	if got != want {
		t.Fatalf("unexpected excerpt output (%d bytes): %.7000q", len(got), got)
	}
}

func TestFileReadDiffDistinguishesHeadersFromHunkContent(t *testing.T) {
	path := strings.Repeat("path/", 500) + "file.go"
	header := "--- a/" + path + "\n+++ b/" + path + "\n@@ -1 +1 @@\n"
	provider := NewFileReadDiff(NewDiffMap(map[string]string{path: header + "--- a/" + path + "\n+++ b/" + path}))
	got, err := provider.Execute(context.Background(), map[string]any{"path_array": []any{path, "missing.go"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "==== FILE: "+path+" ====\n"+header) || strings.Count(got, "[line truncated,") != 2 ||
		!strings.Contains(got, "Error: diff not found for: missing.go\n") || strings.Count(got, DiffExcerptHint) != 1 {
		t.Fatal("expected intact file headers, two truncated source lines, the missing path and one hint")
	}
}

func TestFileReadDiffPreservesTypeChangeHeaders(test *testing.T) {
	path := strings.Repeat("path/", 500) + "file.go"
	header := "diff --git a/" + path + " b/" + path + "\n"
	patch := header + "deleted file mode 120000\n--- a/" + path + "\n+++ /dev/null\n" +
		"@@ -1 +0,0 @@\n-target.go\n\\ No newline at end of file\n" +
		header + "new file mode 100644\n--- /dev/null\n+++ b/" + path + "\n@@ -0,0 +1 @@\n+package main"
	provider := NewFileReadDiff(NewDiffMap(map[string]string{path: patch}))
	got, truncated := provider.Render(map[string]any{"path_array": []any{path}})
	if truncated || got != "==== FILE: "+path+" ====\n"+patch+"\n" {
		test.Fatal("expected both file headers of the type change to remain intact without truncation")
	}
}

func TestFileReadDiffProvider_Tool(t *testing.T) {
	p := NewFileReadDiff(NewDiffMap(nil))
	if p.Tool() != FileReadDiff {
		t.Errorf("Tool() = %v, want FileReadDiff", p.Tool())
	}
}
