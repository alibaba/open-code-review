// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/model"
)

func TestLoadSelectedContent(t *testing.T) {
	repo := initBareRepo(t)
	runGitTest(t, repo, "config", "core.autocrlf", "false")
	var changes []model.Diff
	var want []string
	add := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		changes = append(changes, model.Diff{NewPath: name})
		want = append(want, body)
	}
	add("first.go", strings.Repeat("// first\n", 16000))
	changes = append(changes, model.Diff{NewPath: "absent.go"}, model.Diff{NewPath: "first.go", IsDeleted: true}, model.Diff{NewPath: "first.go", IsBinary: true})
	want = append(want, "", "", "")
	add("empty.go", "")
	add("with spaces \u4e2d.go", "// CRLF\r\n// no final LF")
	if runtime.GOOS != "windows" {
		add("line\nbreak.go", "// separate read\n")
	}
	// Cross a batch boundary with distinct contents to catch slot reuse errors.
	for i := range 66 {
		add(fmt.Sprintf("part%d.go", i), fmt.Sprintf("const Value = %d\n", i))
	}
	runGitTest(t, repo, "add", ".")
	runGitTest(t, repo, "commit", "-qm", "target")
	head := gitOut(t, repo, "rev-parse", "HEAD")
	writeCommit(t, repo, "first.go", "package later\n", "advance HEAD")
	if err := os.WriteFile(filepath.Join(repo, "absent.go"), []byte("workspace only"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if err := LoadSelectedContent(ctx, repo, head, changes, gitcmd.New(1)); err != nil {
		t.Fatal(err)
	}
	for i, d := range changes {
		if d.ContentUnavailable != (d.NewPath == "absent.go") {
			t.Errorf("item %d %q: unexpected lookup state", i, d.NewPath)
		}
		if d.NewFileContent != want[i] {
			t.Errorf("item %d %q: unexpected content (%d bytes, want %d)", i, d.NewPath, len(d.NewFileContent), len(want[i]))
		}
	}
}

func TestLoadSelectedContentCancellationAndRevision(t *testing.T) {
	changes := []model.Diff{{NewPath: "main.go"}}
	if err := LoadSelectedContent(t.Context(), t.TempDir(), "HEAD", changes, nil); err == nil {
		t.Fatal("accepted moving revision")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := LoadSelectedContent(ctx, t.TempDir(), strings.Repeat("a", 40), changes, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if err := loadSelectedContent(t.Context(), t.TempDir(), strings.Repeat("a", 40), changes, nil, 0); err != nil {
		t.Fatalf("optional full-file timeout failed the review: %v", err)
	}
	if !changes[0].ContentUnavailable {
		t.Fatal("unrequested content treated as an empty file")
	}
}

func TestSnapshotContentAfterReadFailure(t *testing.T) {
	repo := initBareRepo(t)
	writeCommit(t, repo, "first.go", "first", "initial")
	writeCommit(t, repo, "last.go", "last", "target")
	snapshot := WorkspaceSnapshot{Head: gitOut(t, repo, "rev-parse", "HEAD"), Runner: gitcmd.New(1)}
	files := []model.Diff{
		{NewPath: "first.go", ContentUnavailable: true},
		{NewPath: "missing.go", NewFileContent: "old"},
		{NewPath: "last.go", NewFileContent: "old"},
	}
	if err := snapshot.LoadSelectedContent(t.Context(), repo, files); err == nil {
		t.Fatal("missing snapshot blob did not fail the review input")
	}
	if files[0].ContentUnavailable || files[0].NewFileContent != "first" {
		t.Errorf("first read: %+v", files[0])
	}
	for _, file := range files[1:] {
		if !file.ContentUnavailable || file.NewFileContent != "" {
			t.Errorf("unread file retained content: %+v", file)
		}
	}
	if err := snapshot.LoadSelectedContent(t.Context(), repo, files[2:]); err != nil {
		t.Fatal(err)
	}
	if files[2].ContentUnavailable || files[2].NewFileContent != "last" {
		t.Errorf("retry: %+v", files[2])
	}
}

func TestLoadSelectedContentFallback(t *testing.T) {
	repo := initBareRepo(t)
	if err := os.Mkdir(filepath.Join(repo, "dir"), 0700); err != nil {
		t.Fatal(err)
	}
	writeCommit(t, repo, "first.go", "first", "initial")
	writeCommit(t, repo, "dir/last.go", "historical", "target")
	head := gitOut(t, repo, "rev-parse", "HEAD")
	writeCommit(t, repo, "dir/last.go", "later", "advance HEAD")
	// Asking for a tree gives an unexpected object type between two regular blobs.
	changes := []model.Diff{{NewPath: "first.go"}, {NewPath: "dir"}, {NewPath: "dir/last.go"}}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if err := LoadSelectedContent(ctx, repo, head, changes, gitcmd.New(1)); err != nil {
		t.Fatal(err)
	}
	if changes[0].ContentUnavailable || changes[2].ContentUnavailable || changes[0].NewFileContent != "first" || changes[2].NewFileContent != "historical" {
		t.Fatalf("lost a valid item or retried against the wrong commit: %+v", changes)
	}
}

func TestReadBatchMissingAndFraming(t *testing.T) {
	head := strings.Repeat("b", 64)
	first := head + " blob 4\na\n\x00b\n"
	missing := head + ":missing file.go missing\n"
	last := head + " blob 0\n\n"
	ds := []*model.Diff{
		{NewPath: "a.go", ContentUnavailable: true},
		{NewPath: "missing file.go", ContentUnavailable: true},
		{NewPath: "z.go", ContentUnavailable: true},
	}
	if err := readBatch(strings.NewReader(first+missing+last), head, ds); err != nil {
		t.Fatal(err)
	}
	if ds[0].ContentUnavailable || !ds[1].ContentUnavailable || ds[2].ContentUnavailable || ds[0].NewFileContent != "a\n\x00b" || ds[2].NewFileContent != "" {
		t.Fatal("missing and empty files were not distinguished")
	}
	for name, body := range map[string]string{
		"wrong object type":   head + " tree 0\n\n",
		"missing size":        head + " blob\n",
		"short content":       head + " blob 4\nabc",
		"wrong separator":     head + " blob 1\nx!",
		"incomplete header":   head + " blob 4",
		"unexpected response": first + last,
	} {
		t.Run(name, func(t *testing.T) {
			if err := readBatch(strings.NewReader(body), head, ds[:1]); err == nil {
				t.Fatal("accepted invalid response")
			}
		})
	}
}

func TestBatchDeadlinePreservesCommentLocation(t *testing.T) {
	head := strings.Repeat("a", 40)
	files := []model.Diff{
		{NewPath: "a.go", Diff: "@@ -10 +10 @@\n-old\n+new", ContentUnavailable: true},
		{NewPath: "b.go", Diff: "@@ -1 +1 @@\n-return y\n+return x", ContentUnavailable: true},
	}
	batch := []*model.Diff{&files[0], &files[1]}
	stream := head + " blob 19\npackage p\nreturn x\n\n" + head + " blob 9\nreturn x\n"
	// The second body arrived without its delimiter when the deadline fired.
	if err := readBatch(strings.NewReader(stream), head, batch); err == nil {
		t.Fatal("accepted an incomplete frame")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	finishBatch(ctx, "", head, batch, nil, ctx.Err())
	if !files[1].ContentUnavailable || files[1].NewFileContent != "" {
		t.Fatal("published incomplete content")
	}
	cm := model.LlmComment{Path: "a.go", ExistingCode: "return x"}
	if !ResolveComment(&cm, &files[0]) || cm.StartLine != 2 || files[0].ContentUnavailable {
		t.Fatalf("lost the match in the first file: %+v", cm)
	}
	// A protocol error must invalidate the whole batch even if retries cannot run.
	finishBatch(ctx, "", head, batch, nil, errors.New("malformed header"))
	if !files[0].ContentUnavailable || files[0].NewFileContent != "" {
		t.Fatal("retained suspect content")
	}
}

func TestRelocateRequiresUnambiguousContent(t *testing.T) {
	files := []model.Diff{
		{NewPath: "a.go"},
		{NewPath: "b.go", Diff: "@@ -1 +1 @@\n-return y\n+return x"},
		{NewPath: "c.go"},
	}
	cm := model.LlmComment{Path: "a.go", ExistingCode: "return x"}
	for _, i := range []int{0, 2} {
		files[i].ContentUnavailable = true
		if _, ok := RelocateAcrossFiles(&cm, files); ok || cm.Path != "a.go" || cm.StartLine != 0 {
			t.Fatalf("moved comment despite unread %s: %+v", files[i].NewPath, cm)
		}
		files[i].ContentUnavailable = false
	}
	// A positive hunk match still counts if that file alone lacks full content.
	files[1].ContentUnavailable = true
	if path, ok := RelocateAcrossFiles(&cm, files); !ok || path != "b.go" || cm.StartLine != 1 {
		t.Fatalf("known empty files blocked a unique match: %+v", cm)
	}
}
