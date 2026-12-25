// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestParseHunks_SingleHunk(t *testing.T) {
	raw := `diff --git a/pkg/example/handler.go b/pkg/example/handler.go
--- a/pkg/example/handler.go
+++ b/pkg/example/handler.go
@@ -10,7 +10,7 @@ func HandleRequest(w http.ResponseWriter, r *http.Request) {
     ctx := r.Context()
-    log.Print("handling request")
+    log.Printf("handling request: %s", r.URL.Path)
     err := process(ctx)`

	hunks := ParseHunks(raw)

	if len(hunks) != 1 {
		t.Fatalf("expected 1 hunk, got %d", len(hunks))
	}
	h := hunks[0]
	if h.OldStart != 10 || h.OldCount != 7 {
		t.Errorf("OldStart/OldCount: expected 10,7 got %d,%d", h.OldStart, h.OldCount)
	}
	if h.NewStart != 10 || h.NewCount != 7 {
		t.Errorf("NewStart/NewCount: expected 10,7 got %d,%d", h.NewStart, h.NewCount)
	}
	if len(h.Lines) != 4 {
		t.Fatalf("expected 4 lines, got %d", len(h.Lines))
	}

	expected := []HunkLineType{HunkContext, HunkDeleted, HunkAdded, HunkContext}
	for i, lt := range expected {
		if h.Lines[i].Type != lt {
			t.Errorf("line[%d]: type %d expected %d", i, h.Lines[i].Type, lt)
		}
	}
}

func TestParseHunks_MultipleHunks(t *testing.T) {
	raw := `diff --git a/pkg/example/handler.go b/pkg/example/handler.go
--- a/pkg/example/handler.go
+++ b/pkg/example/handler.go
@@ -10,3 +10,3 @@ func foo() {
     a := 1
-    b := 2
+    b := 3
     c := 4
@@ -25,6 +25,8 @@ func bar() {
     if err != nil {
         return err
     }
+    log.Print("ok")
+    log.Print("done")
     return nil`

	hunks := ParseHunks(raw)
	if len(hunks) != 2 {
		t.Fatalf("expected 2 hunks, got %d", len(hunks))
	}

	h1 := hunks[0]
	if h1.OldStart != 10 || h1.NewStart != 10 {
		t.Errorf("hunk 0: OldStart=%d NewStart=%d", h1.OldStart, h1.NewStart)
	}

	h2 := hunks[1]
	if h2.OldStart != 25 || h2.NewStart != 25 {
		t.Errorf("hunk 1: OldStart=%d NewStart=%d", h2.OldStart, h2.NewStart)
	}
	if h2.OldCount != 6 || h2.NewCount != 8 {
		t.Errorf("hunk 1 counts: OldCount=%d NewCount=%d", h2.OldCount, h2.NewCount)
	}
}

func TestParseHunks_NoNewlineMarker(t *testing.T) {
	raw := `@@ -1,2 +1,2 @@
-    old line
\ No newline at end of file
+    new line`

	hunks := ParseHunks(raw)
	if len(hunks) != 1 {
		t.Fatalf("expected 1 hunk, got %d", len(hunks))
	}
	if len(hunks[0].Lines) != 2 {
		t.Errorf("expected 2 lines (excluding no-newline marker), got %d", len(hunks[0].Lines))
	}
}

func TestParseHunks_EmptyInput(t *testing.T) {
	hunks := ParseHunks("")
	if len(hunks) != 0 {
		t.Errorf("expected 0 hunks, got %d", len(hunks))
	}
}

func TestParseHunks_NewFileAllAdditions(t *testing.T) {
	raw := `diff --git a/pkg/new.go b/pkg/new.go
new file mode 100644
--- /dev/null
+++ b/pkg/new.go
@@ -0,0 +1,3 @@
+package pkg
+
+func New() {}`

	hunks := ParseHunks(raw)
	if len(hunks) != 1 {
		t.Fatalf("expected 1 hunk, got %d", len(hunks))
	}
	h := hunks[0]
	for _, l := range h.Lines {
		if l.Type != HunkAdded {
			t.Errorf("expected all lines to be HunkAdded, got %d", l.Type)
		}
	}
}

func TestParseHunks_MergedTypeChange(t *testing.T) {
	patch := `diff --git a/a.go b/a.go
deleted file mode 120000
--- a/a.go
+++ /dev/null
@@ -1 +0,0 @@
-target
\ No newline at end of file
diff --git a/a.go b/a.go
new file mode 100644
--- /dev/null
+++ b/a.go
@@ -0,0 +1,2 @@
+package main
+func F() {}`

	merged := mergeTypeChanges(ParsePatch(patch))
	if len(merged) != 1 {
		t.Fatalf("expected 1 merged diff, got %d", len(merged))
	}

	hunks := ParseHunks(merged[0].Diff)
	ranges := HunkRanges(merged[0].Diff)
	if len(hunks) != 2 || len(hunks) != len(ranges) {
		t.Fatalf("ParseHunks returned %d hunk(s), HunkRanges returned %d; want 2", len(hunks), len(ranges))
	}

	del := hunks[0]
	if del.OldStart != 1 || del.OldCount != 1 || del.NewStart != 0 || del.NewCount != 0 {
		t.Fatalf("deleted hunk header = %+v, want -1,1 +0,0", del)
	}
	if len(del.Lines) != 1 || del.Lines[0] != (HunkLine{Type: HunkDeleted, Content: "target"}) {
		t.Fatalf("deleted hunk lines = %+v, want single deleted target line", del.Lines)
	}

	add := hunks[1]
	if add.OldStart != 0 || add.OldCount != 0 || add.NewStart != 1 || add.NewCount != 2 {
		t.Fatalf("added hunk header = %+v, want -0,0 +1,2", add)
	}
	wantAdded := []HunkLine{
		{Type: HunkAdded, Content: "package main"},
		{Type: HunkAdded, Content: "func F() {}"},
	}
	if len(add.Lines) != len(wantAdded) || add.Lines[0] != wantAdded[0] || add.Lines[1] != wantAdded[1] {
		t.Fatalf("added hunk lines = %+v, want %+v", add.Lines, wantAdded)
	}

	cm := &model.LlmComment{Path: "a.go", ExistingCode: "func F() {}"}
	if !ResolveComment(cm, &merged[0]) {
		t.Fatal("expected ResolveComment to match added line in merged type-change diff")
	}
	if cm.StartLine != 2 || cm.EndLine != 2 {
		t.Fatalf("resolved range = %d..%d, want 2..2", cm.StartLine, cm.EndLine)
	}

	oldCm := &model.LlmComment{Path: "a.go", ExistingCode: "target"}
	if !ResolveComment(oldCm, &merged[0]) {
		t.Fatal("expected ResolveComment to match deleted line in merged type-change diff")
	}
	if oldCm.StartLine != 1 || oldCm.EndLine != 1 {
		t.Fatalf("deleted resolved range = %d..%d, want 1..1", oldCm.StartLine, oldCm.EndLine)
	}
}

func TestParseHunks_MergedTypeChangeWithEmptyFirstSection(t *testing.T) {
	raw := `diff --git a/a.go b/a.go
deleted file mode 100644
Binary files a/a.go and /dev/null differ
diff --git a/a.go b/a.go
new file mode 100644
--- /dev/null
+++ b/a.go
@@ -0,0 +1,2 @@
+package main
+func F() {}`

	hunks := ParseHunks(raw)
	if len(hunks) != 1 {
		t.Fatalf("expected 1 hunk from second section, got %d", len(hunks))
	}
	if len(hunks[0].Lines) != 2 || hunks[0].Lines[1] != (HunkLine{Type: HunkAdded, Content: "func F() {}"}) {
		t.Fatalf("unexpected lines: %+v", hunks[0].Lines)
	}
}

func TestParseHunks_MergedTypeChangeCRLF(t *testing.T) {
	lf := `diff --git a/a.go b/a.go
deleted file mode 120000
--- a/a.go
+++ /dev/null
@@ -1 +0,0 @@
-target
\ No newline at end of file
diff --git a/a.go b/a.go
new file mode 100644
--- /dev/null
+++ b/a.go
@@ -0,0 +1,2 @@
+package main
+func F() {}`
	crlf := strings.ReplaceAll(lf, "\n", "\r\n")

	hunks := ParseHunks(crlf)
	if len(hunks) != 2 {
		t.Fatalf("expected 2 hunks for CRLF merged type change, got %d", len(hunks))
	}
	if hunks[1].Lines[1].Content != "func F() {}" {
		t.Fatalf("unexpected CRLF line content %q", hunks[1].Lines[1].Content)
	}
}

func TestParseHunks_StopsAtDifferentFileHeader(t *testing.T) {
	t.Run("after first file hunk", func(t *testing.T) {
		raw := `diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1 +1 @@
-old
+new
diff --git a/b.go b/b.go
--- a/b.go
+++ b/b.go
@@ -1 +1 @@
-otherOld
+otherNew`

		hunks := ParseHunks(raw)
		if len(hunks) != 1 {
			t.Fatalf("expected 1 hunk, got %d", len(hunks))
		}
		if hunks[0].Lines[1].Content != "new" {
			t.Fatalf("unexpected first file hunk content: %+v", hunks[0].Lines)
		}
	})

	t.Run("after header-only first file", func(t *testing.T) {
		raw := `diff --git a/a.bin b/a.bin
Binary files a/a.bin and b/a.bin differ
diff --git a/b.go b/b.go
--- a/b.go
+++ b/b.go
@@ -1 +1 @@
-otherOld
+otherNew`

		hunks := ParseHunks(raw)
		if len(hunks) != 0 {
			t.Fatalf("expected 0 hunks for header-only first file, got %d", len(hunks))
		}
	})

	t.Run("after bare hunk without file header", func(t *testing.T) {
		raw := `@@ -1 +1 @@
-old
+new
diff --git a/b.go b/b.go
--- a/b.go
+++ b/b.go
@@ -1 +1 @@
-otherOld
+otherNew`

		hunks := ParseHunks(raw)
		if len(hunks) != 1 {
			t.Fatalf("expected 1 hunk, got %d", len(hunks))
		}
	})
}

func TestParseHunks_MergedTypeChangeQuotedAndUnquotedHeaders(t *testing.T) {
	raw := "diff --git \"a/caf\\303\\251.go\" \"b/caf\\303\\251.go\"\n" +
		"deleted file mode 120000\n" +
		"--- \"a/caf\\303\\251.go\"\n" +
		"+++ /dev/null\n" +
		"@@ -1 +0,0 @@\n" +
		"-target\n" +
		"diff --git a/caf\xc3\xa9.go b/caf\xc3\xa9.go\n" +
		"new file mode 100644\n" +
		"--- /dev/null\n" +
		"+++ b/caf\xc3\xa9.go\n" +
		"@@ -0,0 +1,2 @@\n" +
		"+package main\n" +
		"+func F() {}"

	hunks := ParseHunks(raw)
	if len(hunks) != 2 {
		t.Fatalf("expected 2 hunks across quoted/unquoted same-file headers, got %d", len(hunks))
	}
	if len(hunks[1].Lines) != 2 || hunks[1].Lines[1] != (HunkLine{Type: HunkAdded, Content: "func F() {}"}) {
		t.Fatalf("unexpected second hunk lines: %+v", hunks[1].Lines)
	}
}

func TestResolveComment_MergedTypeChangePrefersNewSideWithNewFileContent(t *testing.T) {
	patch := `diff --git a/paths.txt b/paths.txt
deleted file mode 120000
--- a/paths.txt
+++ /dev/null
@@ -1 +0,0 @@
-vendor/list.txt
\ No newline at end of file
diff --git a/paths.txt b/paths.txt
new file mode 100644
--- /dev/null
+++ b/paths.txt
@@ -0,0 +1,3 @@
+# paths
+src/util.go
+vendor/list.txt`

	merged := mergeTypeChanges(ParsePatch(patch))
	if len(merged) != 1 {
		t.Fatalf("expected 1 merged diff, got %d", len(merged))
	}
	merged[0].NewFileContent = "# paths\nsrc/util.go\nvendor/list.txt\n"

	cm := &model.LlmComment{Path: "paths.txt", ExistingCode: "vendor/list.txt"}
	if !ResolveComment(cm, &merged[0]) {
		t.Fatal("expected ResolveComment to resolve repeated old symlink target in replacement file")
	}
	if cm.StartLine != 3 || cm.EndLine != 3 {
		t.Fatalf("resolved range = %d..%d, want 3..3", cm.StartLine, cm.EndLine)
	}

	other := &model.LlmComment{Path: "paths.txt", ExistingCode: "src/util.go"}
	if !ResolveComment(other, &merged[0]) {
		t.Fatal("expected ResolveComment to resolve non-overlapping replacement line")
	}
	if other.StartLine != 2 || other.EndLine != 2 {
		t.Fatalf("non-overlapping resolved range = %d..%d, want 2..2", other.StartLine, other.EndLine)
	}
}
