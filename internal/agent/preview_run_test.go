// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

func initPreviewRepo(t *testing.T) string {
	t.Helper()
	// A temporary OCR home keeps any session these tests open out of the real
	// one; git resolves its global config independently of HOME, so neutralize
	// that too or a developer's signing directive fails the fixture commit.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)

	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("init")
	run("config", "user.email", "t@t")
	run("config", "user.name", "t")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# r\n"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	// Committed so a test can delete it and exercise the deletion gate.
	if err := os.WriteFile(filepath.Join(dir, "gone.go"), []byte("package gone\n"), 0o644); err != nil {
		t.Fatalf("write gone.go: %v", err)
	}
	run("add", ".")
	run("commit", "-m", "init")
	return dir
}

// TestPreview exercises Agent.Preview against a real workspace diff so the
// full preview-building path (loadDiffs + whyExcluded + entry assembly) runs.
func TestPreview(t *testing.T) {
	dir := initPreviewRepo(t)

	// A reviewable Go file and an excluded binary-ish/extension file.
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("write main.go: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "data.bin"), []byte{0x00, 0x01, 0x02}, 0o644); err != nil {
		t.Fatalf("write data.bin: %v", err)
	}

	a := New(Args{RepoDir: dir})
	preview, err := a.preview(context.Background())
	if err != nil {
		t.Fatalf("Preview error: %v", err)
	}
	if preview.TotalFiles == 0 {
		t.Fatal("Preview reported zero files despite workspace changes")
	}
	if preview.ReviewableCount == 0 {
		t.Error("expected at least one reviewable entry (main.go)")
	}
	if len(preview.Entries) != preview.TotalFiles {
		t.Errorf("entries=%d totalFiles=%d, want equal", len(preview.Entries), preview.TotalFiles)
	}
}

// Tracked vendor files count toward Git diff totals even when excluded from review.
func TestPreviewShowsProviderExcludedVendorDiff(t *testing.T) {
	dir := initPreviewRepo(t)

	path := filepath.Join(dir, "vendor", "pkg", "keep.go")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create vendor directory: %v", err)
	}
	if err := os.WriteFile(path, []byte("package pkg\n\nconst Version = 1\n"), 0o644); err != nil {
		t.Fatalf("write vendor file: %v", err)
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("add", "vendor/pkg/keep.go")
	run("commit", "-m", "add tracked vendor file")
	if err := os.WriteFile(path, []byte("package pkg\n\nconst Version = 2\n"), 0o644); err != nil {
		t.Fatalf("modify vendor file: %v", err)
	}

	preview, err := Preview(context.Background(), Args{RepoDir: dir})
	if err != nil {
		t.Fatalf("Preview error: %v", err)
	}
	if preview.TotalFiles != 1 {
		t.Fatalf("total_files = %d, want 1; entries = %+v", preview.TotalFiles, preview.Entries)
	}
	if preview.ExcludedCount != 1 || preview.ReviewableCount != 0 {
		t.Fatalf("counts = excluded:%d reviewable:%d, want excluded:1 reviewable:0", preview.ExcludedCount, preview.ReviewableCount)
	}
	if len(preview.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(preview.Entries))
	}
	entry := preview.Entries[0]
	if entry.Path != "vendor/pkg/keep.go" || entry.WillReview || entry.ExcludeReason != ExcludeProviderDirectory {
		t.Errorf("entry = %+v, want vendor/pkg/keep.go excluded as provider_directory", entry)
	}
}

// Untracked files in these directories are dropped before a diff exists.
func TestPreviewOmitsUntrackedProviderDirFile(t *testing.T) {
	dir := initPreviewRepo(t)

	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("write main.go: %v", err)
	}
	// target/ is a provider directory but, unlike vendor/, is not in this
	// fixture's .gitignore — so git reports it as untracked rather than ignored.
	if err := os.MkdirAll(filepath.Join(dir, "target"), 0o755); err != nil {
		t.Fatalf("create target directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "target", "demo.go"), []byte("package main\n\nfunc demo() {}\n"), 0o644); err != nil {
		t.Fatalf("write target/demo.go: %v", err)
	}

	preview, err := Preview(context.Background(), Args{RepoDir: dir})
	if err != nil {
		t.Fatalf("Preview error: %v", err)
	}
	for _, e := range preview.Entries {
		if strings.HasPrefix(e.Path, "target/") {
			t.Fatalf("entry %+v: untracked provider-directory files are not previewed", e)
		}
	}
	if preview.TotalFiles != 1 || preview.TotalInsertions != 1 {
		t.Fatalf("totals = %d file(s) +%d, want 1 file +1 (main.go only); entries = %+v",
			preview.TotalFiles, preview.TotalInsertions, preview.Entries)
	}
}

// Preview order should match `git diff --name-only` even for excluded files.
func TestPreviewKeepsChangesetOrder(t *testing.T) {
	dir := initPreviewRepo(t)
	paths := []string{"a.go", "target/mid.go", "z.go"}
	write := func(content string) {
		t.Helper()
		for _, p := range paths {
			full := filepath.Join(dir, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatalf("create directory for %s: %v", p, err)
			}
			if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
				t.Fatalf("write %s: %v", p, err)
			}
		}
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	write("package p\n")
	run("add", ".")
	run("commit", "-m", "add files")
	write("package p\n\nconst V = 2\n")

	cmd := exec.Command("git", "-C", dir, "diff", "--name-only")
	nameOut, err := cmd.Output()
	if err != nil {
		t.Fatalf("git diff --name-only: %v", err)
	}
	want := strings.Split(strings.TrimSpace(string(nameOut)), "\n")
	if !slices.Equal(want, paths) {
		t.Fatalf("git changeset order = %v, fixture paths = %v", want, paths)
	}

	preview, err := Preview(context.Background(), Args{RepoDir: dir})
	if err != nil {
		t.Fatalf("Preview error: %v", err)
	}
	got := make([]string, 0, len(preview.Entries))
	for _, e := range preview.Entries {
		got = append(got, e.Path)
	}
	if !slices.Equal(got, want) {
		t.Errorf("entry order = %v, want changeset order %v", got, want)
	}

	var byPath = make(map[string]DiffPreviewEntry, len(preview.Entries))
	for _, e := range preview.Entries {
		byPath[e.Path] = e
	}
	if e := byPath["target/mid.go"]; e.ExcludeReason != ExcludeProviderDirectory || e.WillReview {
		t.Errorf("target/mid.go = %+v, want provider_directory", e)
	}

	// Same encoding the CLI uses in outputPreviewJSON.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(preview); err != nil {
		t.Fatalf("encode preview JSON: %v", err)
	}
	var decoded DiffPreview
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("decode preview JSON: %v\n%s", err, buf.String())
	}
	jsonPaths := make([]string, 0, len(decoded.Entries))
	for _, e := range decoded.Entries {
		jsonPaths = append(jsonPaths, e.Path)
	}
	if !slices.Equal(jsonPaths, want) {
		t.Errorf("JSON files order = %v, want changeset order %v\n%s", jsonPaths, want, buf.String())
	}
	if len(decoded.Entries) != len(want) {
		t.Errorf("JSON files count = %d, want %d", len(decoded.Entries), len(want))
	}
}

// TestPreviewMarksOversizedDiffTooLarge pins that preview applies the per-file
// diff-size ceiling the real run applies before dispatch, and reports it under
// its own reason rather than silently listing the file as reviewable.
func TestPreviewMarksOversizedDiffTooLarge(t *testing.T) {
	dir := initPreviewRepo(t)

	if err := os.WriteFile(filepath.Join(dir, "small.go"), []byte("package small\n"), 0o644); err != nil {
		t.Fatalf("write small.go: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "huge.go"), []byte(strings.Repeat("token ", 500)), 0o644); err != nil {
		t.Fatalf("write huge.go: %v", err)
	}

	// MaxTokens=100 puts the per-file ceiling at 80 tokens: small.go stays well
	// under it, huge.go is far over.
	preview, err := Preview(context.Background(), Args{
		RepoDir:  dir,
		Template: template.Template{MaxTokens: 100},
	})
	if err != nil {
		t.Fatalf("Preview error: %v", err)
	}

	reasons := make(map[string]ExcludeReason, len(preview.Entries))
	willReview := make(map[string]bool, len(preview.Entries))
	for _, e := range preview.Entries {
		reasons[e.Path] = e.ExcludeReason
		willReview[e.Path] = e.WillReview
	}

	if !willReview["small.go"] {
		t.Errorf("small.go should be reviewable, got exclude_reason=%q", reasons["small.go"])
	}
	if willReview["huge.go"] {
		t.Error("huge.go exceeds the per-file token ceiling and must not be listed as reviewable")
	}
	if reasons["huge.go"] != ExcludeTooLarge {
		t.Errorf("huge.go exclude_reason = %q, want %q", reasons["huge.go"], ExcludeTooLarge)
	}
}

// Mix selection outcomes to expose any filter applied only in preview or
// only in a fresh run. Budget and resume decisions happen after selection.
func TestPreviewMatchesRunSelectedCoverage(t *testing.T) {
	dir := initPreviewRepo(t)

	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	write("main.go", "package main\n")
	write("notes.md", "# notes\n")
	write("legacy.go", "// \xc4\xe3\xba\xc3\n")
	write("huge.go", strings.Repeat("token ", 2000))
	if err := os.Remove(filepath.Join(dir, "gone.go")); err != nil {
		t.Fatalf("remove gone.go: %v", err)
	}

	// The ceiling lands at 800 tokens: huge.go is over it, main.go's rendered
	// prompt stays far under, so only the size gate separates the two.
	args := Args{
		RepoDir:   dir,
		LLMClient: manifestFlowClient{},
		Model:     "fake",
		Template: template.Template{
			MaxTokens:           1000,
			MaxToolRequestTimes: 5,
			MainTask: template.LlmConversation{
				Messages: []template.ChatMessage{{Role: "user", Content: "Review {{current_file_path}} {{diff}}"}},
			},
		},
		MainToolDefs: []llm.ToolDef{{
			Type:     "function",
			Function: llm.FunctionDef{Name: "task_done", Description: "finish the review"},
		}},
	}

	preview, err := Preview(context.Background(), args)
	if err != nil {
		t.Fatalf("Preview error: %v", err)
	}
	var previewed []string
	byPath := make(map[string]DiffPreviewEntry, len(preview.Entries))
	for _, e := range preview.Entries {
		byPath[e.Path] = e
		if e.WillReview {
			previewed = append(previewed, e.Path)
		}
	}
	if !slices.Equal(previewed, []string{"main.go"}) {
		t.Fatalf("preview will_review = %v, want [main.go]; entries = %+v", previewed, preview.Entries)
	}
	// Pin the fixture itself: the comparison below is only meaningful while each
	// exclusion path is actually represented.
	for path, want := range map[string]ExcludeReason{
		"notes.md":  ExcludeExtension,
		"legacy.go": model.ExcludeInvalidUTF8,
		"gone.go":   ExcludeDeleted,
		"huge.go":   ExcludeTooLarge,
	} {
		if got := byPath[path].ExcludeReason; got != want {
			t.Fatalf("%s exclude_reason = %q, want %q", path, got, want)
		}
	}

	a := New(capturedArgs(t, args))
	if _, err := a.Run(context.Background()); err != nil {
		t.Fatalf("Run error: %v", err)
	}
	manifest := a.RunManifest()
	if manifest == nil {
		t.Fatal("expected a frozen run manifest")
	}
	var selected []string
	for _, item := range manifest.Coverage.Selected {
		selected = append(selected, item.Path)
	}

	slices.Sort(previewed)
	slices.Sort(selected)
	if !slices.Equal(previewed, selected) {
		t.Errorf("preview will_review = %v but the run selected %v", previewed, selected)
	}

	// The files preview reported as excluded reach the manifest with the same
	// reason, and they leave the selected-set outcome alone.
	excluded := make(map[string]ExcludeReason, len(manifest.Coverage.Excluded))
	for _, item := range manifest.Coverage.Excluded {
		excluded[item.Path] = item.ExcludeReason
	}
	if len(excluded) != 4 {
		t.Errorf("run excluded = %v, want notes.md, gone.go, huge.go and legacy.go", excluded)
	}
	for path, got := range excluded {
		if want := byPath[path].ExcludeReason; got != want {
			t.Errorf("%s: run exclude_reason = %q, preview = %q", path, got, want)
		}
	}
	if manifest.TerminalState != session.StateComplete {
		t.Errorf("terminal_state = %q, want complete with only excluded files left out", manifest.TerminalState)
	}
}

// TestPreviewEmptyEntriesNotNil pins that a clean workspace still yields a
// non-nil Entries slice, so JSON output marshals `"files":[]` instead of
// `"files":null`. Scan preview already guarantees this; review must agree.
func TestPreviewEmptyEntriesNotNil(t *testing.T) {
	dir := initPreviewRepo(t)

	a := New(Args{RepoDir: dir})
	preview, err := a.preview(context.Background())
	if err != nil {
		t.Fatalf("Preview error: %v", err)
	}
	if preview.TotalFiles != 0 {
		t.Fatalf("expected a clean workspace, got %d file(s)", preview.TotalFiles)
	}
	if preview.Entries == nil {
		t.Error("Entries is nil; JSON output would emit \"files\":null")
	}
}

func TestPreviewCommitRequiresVisibleParent(t *testing.T) {
	repo := initPreviewRepo(t)
	gitIn(t, repo, "tag", "root")
	commitIn(t, repo, "gone.go", "package gone\nconst Value = 1\n", "edit")
	shallow := t.TempDir()
	gitIn(t, repo, "-c", "protocol.file.allow=always", "clone", "--no-local", "--depth=1", "--no-tags", ".", shallow)

	args := Args{RepoDir: shallow, Commit: "HEAD"}
	checkBoundary := func() {
		t.Helper()
		preview, err := Preview(t.Context(), args)
		if err == nil || !strings.Contains(err.Error(), "parent") || preview != nil {
			t.Errorf("shallow commit preview = %+v, %v; want a parent error and no preview", preview, err)
		}
	}
	checkBoundary()

	// Fetching the parent object alone leaves HEAD at the shallow boundary.
	gitIn(t, shallow, "-c", "protocol.file.allow=always", "fetch", "--depth=1", "origin", "tag", "root")
	checkBoundary()
	root, err := Preview(t.Context(), Args{RepoDir: shallow, Commit: "root"})
	if err != nil || root == nil || root.TotalFiles != 2 || root.TotalInsertions != 2 {
		t.Fatalf("root commit preview = %+v, %v", root, err)
	}

	gitIn(t, shallow, "-c", "protocol.file.allow=always", "fetch", "--unshallow", "origin")
	preview, err := Preview(t.Context(), args)
	if err != nil || preview == nil || len(preview.Entries) != 1 || preview.Entries[0].Path != "gone.go" || preview.Entries[0].Status != "modified" {
		t.Fatalf("deepened commit preview = %+v, %v", preview, err)
	}
}

// TestPreviewReportsGitignoredTrackedFile checks that a tracked file the
// repository's .gitignore matches is reported as excluded. If it were dropped
// from both of partitionDiffs' slices, a changeset that .gitignore covers
// entirely would preview as total_files 0, reviewable 0, excluded 0, which is
// the same output as a commit that changed nothing.
//
// The .gitignore here is written AFTER the file is committed, because git
// applies ignore rules only to untracked paths: the file stays tracked, git
// diff still emits it, and OCR is the only layer that drops it.
//
// Commit mode, because workspace mode does not apply .gitignore to tracked
// changes at all.
func TestPreviewReportsGitignoredTrackedFile(t *testing.T) {
	dir := initPreviewRepo(t)

	path := filepath.Join(dir, "generated.go")
	if err := os.WriteFile(path, []byte("package main\n\nconst Gen = 1\n"), 0o644); err != nil {
		t.Fatalf("write generated file: %v", err)
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("add", "generated.go")
	run("commit", "-m", "add tracked generated file")
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("generated.go\n"), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}
	run("add", ".gitignore")
	run("commit", "-m", "ignore it after the fact")
	if err := os.WriteFile(path, []byte("package main\n\nconst Gen = 2\n"), 0o644); err != nil {
		t.Fatalf("modify generated file: %v", err)
	}
	run("add", "-u")
	run("commit", "-m", "edit the tracked generated file")

	preview, err := Preview(context.Background(), Args{RepoDir: dir, Commit: "HEAD"})
	if err != nil {
		t.Fatalf("Preview error: %v", err)
	}
	if preview.TotalFiles != 1 {
		t.Fatalf("total_files = %d, want 1; the file git reports as changed must be accounted for; entries = %+v", preview.TotalFiles, preview.Entries)
	}
	if preview.ExcludedCount != 1 || preview.ReviewableCount != 0 {
		t.Fatalf("counts = excluded:%d reviewable:%d, want excluded:1 reviewable:0", preview.ExcludedCount, preview.ReviewableCount)
	}
	if len(preview.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(preview.Entries))
	}
	entry := preview.Entries[0]
	if entry.Path != "generated.go" || entry.WillReview || entry.ExcludeReason != ExcludeGitignore {
		t.Errorf("entry = %+v, want generated.go excluded as gitignore", entry)
	}
}

func TestReviewSkippedInvalidUTF8(t *testing.T) {
	dir := initPreviewRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "legacy.go"), []byte("// \xff\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := tool.NewRegistry()
	reader := tool.NewFileReadDiff(tool.NewDiffMap(nil))
	reg.Register(reader)
	a := New(capturedArgs(t, Args{RepoDir: dir, Tools: reg}))
	comments, err := a.Run(t.Context())
	if err != nil || len(comments) != 0 {
		t.Fatalf("Run returned %v, %v", comments, err)
	}
	m := a.RunManifest()
	if m.TerminalState != session.StateSkipped || len(m.Coverage.Selected) != 0 || len(m.Coverage.Excluded) != 1 || m.Coverage.Excluded[0].ExcludeReason != model.ExcludeInvalidUTF8 {
		t.Fatalf("unexpected manifest: %+v", m)
	}
	got, err := reader.Execute(t.Context(), map[string]any{"path_array": []any{"legacy.go"}})
	if err != nil || !strings.Contains(got, "diff not found for: legacy.go") {
		t.Fatalf("file_read_diff: %q, %v", got, err)
	}
	w := a.Warnings()
	if len(w) != 1 || w[0].Type != "invalid_utf8" || w[0].File != "legacy.go" {
		t.Fatalf("unexpected warnings: %+v", w)
	}
}
