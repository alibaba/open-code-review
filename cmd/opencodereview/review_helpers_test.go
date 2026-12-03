// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

func runPreview(cc *commonContext, opts reviewOptions, out io.Writer) error {
	return runPreviewContext(context.Background(), cc, opts, out)
}

func TestRunPreview(t *testing.T) {
	freshOCRHome(t)
	dir := initTestGitRepo(t)
	gitCommitFile(t, dir, "x.go", "package x\n", "add x")
	cc, err := loadCommonContext(dir, "", "", 0, 0, true)
	if err != nil {
		t.Fatalf("loadCommonContext: %v", err)
	}
	silenceStdout(t, func() {
		if err := runPreview(cc, reviewOptions{commit: "HEAD"}, os.Stdout); err != nil {
			t.Fatalf("runPreview error: %v", err)
		}
	})
}

func TestRunPreviewJSONFormat(t *testing.T) {
	freshOCRHome(t)
	dir := initTestGitRepo(t)
	gitCommitFile(t, dir, "main.go", "package main\n", "add main")
	gitCommitFile(t, dir, "notes.md", "# notes\n", "add notes")
	cc, err := loadCommonContext(dir, "", "", 0, 0, true)
	if err != nil {
		t.Fatalf("loadCommonContext: %v", err)
	}

	out := captureStdout(t, func() {
		if err := runPreview(cc, reviewOptions{commit: "HEAD", outputFormat: "json"}, os.Stdout); err != nil {
			t.Errorf("runPreview error: %v", err)
		}
	})

	got := decodeSinglePreviewJSON(t, out)
	if got.TotalFiles != 1 {
		t.Fatalf("total_files = %d, want 1 (HEAD adds notes.md only)", got.TotalFiles)
	}
	if got.Entries[0].Path != "notes.md" {
		t.Errorf("path = %q, want notes.md", got.Entries[0].Path)
	}
	if got.Entries[0].WillReview {
		t.Error("notes.md should be excluded by the extension allowlist")
	}
	if got.Entries[0].ExcludeReason != model.ExcludeExtension {
		t.Errorf("exclude_reason = %q, want %q", got.Entries[0].ExcludeReason, model.ExcludeExtension)
	}
}

func TestReviewPreviewReincludedDirectory(t *testing.T) {
	freshOCRHome(t)
	repo := initTestGitRepo(t)
	gitCommitFile(t, repo, ".gitignore", "/*/\n!/src/\n", "ignore all directories except src")
	for _, dir := range []string{"src", "other"} {
		if err := os.Mkdir(filepath.Join(repo, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, dir, "a.go"), []byte("package fixture\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	source := model.PreviewEntry{Path: "src/a.go", Status: "added", Insertions: 1, WillReview: true}
	check := func(t *testing.T, want []model.PreviewEntry, args ...string) {
		t.Helper()
		preview := previewJSON(t, repo, args...)
		if !slices.Equal(preview.Entries, want) {
			t.Errorf("preview entries = %+v, want %+v", preview.Entries, want)
		}
	}
	t.Run("untracked", func(t *testing.T) { check(t, []model.PreviewEntry{source}) })
	gitIn(t, repo, "add", "src/a.go")
	gitIn(t, repo, "add", "-f", "other/a.go")
	gitIn(t, repo, "commit", "-qm", "add both files")
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("*\n!*/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tracked := []model.PreviewEntry{{Path: "other/a.go", Status: "added", Insertions: 1, ExcludeReason: model.ExcludeGitignore}, source}
	t.Run("commit", func(t *testing.T) { check(t, tracked, "--commit", "HEAD") })
	t.Run("range", func(t *testing.T) { check(t, tracked, "--from", "HEAD~1", "--to", "HEAD") })
}

func TestReviewPreviewNestedGitignore(t *testing.T) {
	freshOCRHome(t)
	repo := initTestGitRepo(t)
	gitCommitFile(t, repo, ".gitignore", "generated\n", "ignore generated paths")
	writeRulesCheckTestFile(t, repo, "pkg/.gitignore", "!generated/\n")
	gitIn(t, repo, "add", "pkg/.gitignore")
	gitIn(t, repo, "commit", "-qm", "allow package sources")
	for _, name := range []string{"pkg/generated/a.go", "generated/ignored.go", "vendor/blocked.go"} {
		writeRulesCheckTestFile(t, repo, name, "package fixture\n")
	}
	preview := previewJSON(t, repo)
	if len(preview.Entries) != 1 || preview.Entries[0].Path != "pkg/generated/a.go" || !preview.Entries[0].WillReview {
		t.Errorf("preview entries = %+v, want only pkg/generated/a.go", preview.Entries)
	}
}

func TestReviewPreviewGitignorePatternSyntax(t *testing.T) {
	freshOCRHome(t)
	repo := initTestGitRepo(t)
	rules := []string{"build[!0-9]", "src/", "/*,*/", "!{src,lib}/", "pkg/[!/]x.go", `old\/gen/*.go`, "file[![:digit:]].go", "build*//", `**\/keep.go`}
	gitCommitFile(t, repo, ".gitignore", strings.Join(rules, "\n")+"\n", "set ignore rules")
	for _, name := range []string{
		"build1/a.go", "buildX/a.go", "src/a.go", "{src,lib}/a.go", "pkg/ax.go", "old/gen/a.go",
		"file1.go", "fileX.go", "build-output/test.go", "keep.go", "deep/keep.go", "deep/sub/keep.go",
	} {
		writeRulesCheckTestFile(t, repo, name, "package fixture\n")
	}
	visible, err := runGitCmdStdout(repo, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSuffix(string(visible), "\x00"), "\x00")
	gitIn(t, repo, "add", "-f", ".")
	gitIn(t, repo, "commit", "-qm", "commit both ignored and visible paths")
	for _, args := range [][]string{{"--commit", "HEAD"}, {"--from", "HEAD~1", "--to", "HEAD"}} {
		var got []string
		for _, entry := range previewJSON(t, repo, args...).Entries {
			if entry.WillReview {
				got = append(got, entry.Path)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("preview %v = %q, git lists %q", args, got, want)
		}
	}
}

// TestRunPreviewJSON_ProviderDirectoryKeepsChangesetOrder pins issue #1236:
// JSON files from the CLI preview path include provider-directory entries in
// Git changeset order, not prepended.
func TestRunPreviewJSON_ProviderDirectoryKeepsChangesetOrder(t *testing.T) {
	freshOCRHome(t)
	dir := initTestGitRepo(t)
	if err := os.MkdirAll(filepath.Join(dir, "target"), 0o755); err != nil {
		t.Fatalf("mkdir target: %v", err)
	}
	gitCommitFile(t, dir, "a.go", "package p\n", "add a")
	gitCommitFile(t, dir, filepath.Join("target", "mid.go"), "package p\n", "add target")
	gitCommitFile(t, dir, "z.go", "package p\n", "add z")
	for _, p := range []string{"a.go", filepath.Join("target", "mid.go"), "z.go"} {
		if err := os.WriteFile(filepath.Join(dir, p), []byte("package p\n\nconst V = 2\n"), 0o644); err != nil {
			t.Fatalf("modify %s: %v", p, err)
		}
	}

	cc, err := loadCommonContext(dir, "", "", 0, 0, true)
	if err != nil {
		t.Fatalf("loadCommonContext: %v", err)
	}
	out := captureStdout(t, func() {
		if err := runPreview(cc, reviewOptions{outputFormat: "json"}, os.Stdout); err != nil {
			t.Errorf("runPreview error: %v", err)
		}
	})
	got := decodeSinglePreviewJSON(t, out)
	want := []string{"a.go", "target/mid.go", "z.go"}
	if len(got.Entries) != len(want) {
		t.Fatalf("files = %d, want %d: %+v", len(got.Entries), len(want), got.Entries)
	}
	for i, path := range want {
		if got.Entries[i].Path != path {
			t.Errorf("files[%d].path = %q, want %q", i, got.Entries[i].Path, path)
		}
	}
	if got.Entries[1].ExcludeReason != model.ExcludeProviderDirectory || got.Entries[1].WillReview {
		t.Errorf("target/mid.go = %+v, want provider_directory", got.Entries[1])
	}
}

// TestRunPreviewAppliesResolvedMaxTokens pins that the preview path resolves
// the per-file token ceiling and hands it to selection: without it the template
// default reaches the agent as zero, the size gate never runs, and preview
// reports a file the review would drop before dispatch (#782). It also pins
// that resolving the limit needs no provider — this test configures no
// endpoint and no API key.
func TestRunPreviewAppliesResolvedMaxTokens(t *testing.T) {
	// A ceiling of 100 max_tokens means 80 usable, well under huge.go's diff,
	// whichever of the two sources supplies it.
	tests := []struct {
		name        string
		savedTokens int
		opts        reviewOptions
	}{
		{
			name: "cli override",
			opts: reviewOptions{commit: "HEAD", outputFormat: "json", maxTokens: 100},
		},
		{
			name:        "saved app config",
			savedTokens: 100,
			opts:        reviewOptions{commit: "HEAD", outputFormat: "json"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := freshOCRHome(t)
			if tt.savedTokens > 0 {
				writeAppConfigMaxTokens(t, home, tt.savedTokens)
			}

			dir := initTestGitRepo(t)
			gitCommitFile(t, dir, "huge.go", strings.Repeat("token ", 500), "add huge")
			cc, err := loadCommonContext(dir, "", "", 0, 0, true)
			if err != nil {
				t.Fatalf("loadCommonContext: %v", err)
			}

			out := captureStdout(t, func() {
				if err := runPreview(cc, tt.opts, os.Stdout); err != nil {
					t.Errorf("runPreview error: %v", err)
				}
			})

			got := decodeSinglePreviewJSON(t, out)
			if len(got.Entries) != 1 {
				t.Fatalf("entries = %d, want 1", len(got.Entries))
			}
			if got.Entries[0].WillReview {
				t.Error("huge.go exceeds the resolved token ceiling and must not be listed as reviewable")
			}
			if got.Entries[0].ExcludeReason != model.ExcludeTooLarge {
				t.Errorf("exclude_reason = %q, want %q", got.Entries[0].ExcludeReason, model.ExcludeTooLarge)
			}
			if got.ReviewableCount != 0 || got.ExcludedCount != 1 {
				t.Errorf("reviewable=%d excluded=%d, want 0/1", got.ReviewableCount, got.ExcludedCount)
			}
		})
	}
}

// TestPreviewMaxTokensMatchesRun pins the one input preview and the run do not
// share: the per-file token ceiling. Both resolve it through the same
// resolveMaxTokens over the same default config path — the run at
// review_cmd.go's resolveMaxTokens call, preview through previewMaxTokens, which
// builds no LLM runtime. Comparing previewMaxTokens against a direct
// resolveMaxTokens over that config reproduces the run's exact resolution
// without an agent.New seam: it calls the same production function the run does.
func TestPreviewMaxTokensMatchesRun(t *testing.T) {
	tests := []struct {
		name        string
		savedTokens int
		cliTokens   int
	}{
		{name: "template default"},
		{name: "saved app config", savedTokens: 4096},
		{name: "cli override", cliTokens: 2048},
		{name: "cli override beats saved app config", savedTokens: 4096, cliTokens: 2048},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := freshOCRHome(t)
			if tt.savedTokens > 0 {
				writeAppConfigMaxTokens(t, home, tt.savedTokens)
			}

			dir := initTestGitRepo(t)
			cc, err := loadCommonContext(dir, "", "", 0, 0, true)
			if err != nil {
				t.Fatalf("loadCommonContext: %v", err)
			}

			// What the run applies: review_cmd.go resolves max_tokens with exactly
			// this resolveMaxTokens call over the app config at the default path,
			// then hands the result to agent.New.
			cfgPath, err := defaultConfigPath()
			if err != nil {
				t.Fatalf("defaultConfigPath: %v", err)
			}
			appCfg, err := LoadAppConfig(cfgPath)
			if err != nil {
				t.Fatalf("LoadAppConfig: %v", err)
			}
			applied, err := resolveMaxTokens(cc.Template.MaxTokens, appCfg, tt.cliTokens)
			if err != nil {
				t.Fatalf("resolveMaxTokens: %v", err)
			}

			got, err := previewMaxTokens(cc.Template.MaxTokens, tt.cliTokens)
			if err != nil {
				t.Fatalf("previewMaxTokens: %v", err)
			}
			if got != applied {
				t.Errorf("previewMaxTokens = %d, but the run resolves %d", got, applied)
			}
			// Agreeing on the template default would pass the check above without
			// exercising the source this case configures.
			configured := tt.savedTokens > 0 || tt.cliTokens > 0
			if configured && got == cc.Template.MaxTokens && applied == cc.Template.MaxTokens {
				t.Error("fixture proves nothing: neither path saw the configured limit")
			}
		})
	}
}

func writeAppConfigMaxTokens(t *testing.T, home string, maxTokens int) {
	t.Helper()
	dir := filepath.Join(home, ".opencodereview")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create OCR home: %v", err)
	}
	body := fmt.Sprintf(`{"max_tokens":%d}`, maxTokens)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(body), 0o600); err != nil {
		t.Fatalf("write app config: %v", err)
	}
}

// TestRunPreviewCreatesNoSession pins that previewing never opens session
// persistence. Building the agent with agent.New auto-created a session, which
// left an unfinalized (and usually empty) JSONL file under the OCR home even
// though preview never runs or finalizes a review.
func TestRunPreviewCreatesNoSession(t *testing.T) {
	home := freshOCRHome(t)

	dir := initTestGitRepo(t)
	gitCommitFile(t, dir, "x.go", "package x\n", "add x")
	cc, err := loadCommonContext(dir, "", "", 0, 0, true)
	if err != nil {
		t.Fatalf("loadCommonContext: %v", err)
	}
	silenceStdout(t, func() {
		if err := runPreview(cc, reviewOptions{commit: "HEAD"}, os.Stdout); err != nil {
			t.Fatalf("runPreview error: %v", err)
		}
	})

	assertNoSessionStore(t, home)
}

func TestLoadReviewResumeState(t *testing.T) {
	setTestHome(t, t.TempDir())
	dir := initTestGitRepo(t)

	t.Run("empty resume returns nil", func(t *testing.T) {
		state, err := loadReviewResumeState(dir, reviewOptions{})
		if err != nil || state != nil {
			t.Errorf("got state=%v err=%v, want nil,nil", state, err)
		}
	})

	t.Run("workspace resume loads session", func(t *testing.T) {
		id := writeWorkspaceResumeSession(t, dir, "main.go")
		state, err := loadReviewResumeState(dir, reviewOptions{resume: id})
		if err != nil {
			t.Fatalf("workspace resume must load, got: %v", err)
		}
		if state == nil || state.ReviewMode != session.ReviewModeWorkspace {
			t.Fatalf("state = %+v, want a workspace session", state)
		}
	})

	t.Run("missing session load fails", func(t *testing.T) {
		_, err := loadReviewResumeState(dir, reviewOptions{resume: "does-not-exist", commit: "HEAD"})
		if err == nil {
			t.Fatal("expected error loading nonexistent resume session")
		}
	})
}

func TestInitMCPClients(t *testing.T) {
	ctx := context.Background()
	reg := tool.NewRegistry()

	t.Run("nil config", func(t *testing.T) {
		if got := initMCPClients(ctx, nil, reg, "/tmp", "v"); got != nil {
			t.Errorf("got %v, want nil", got)
		}
	})

	t.Run("empty servers", func(t *testing.T) {
		if got := initMCPClients(ctx, &Config{}, reg, "/tmp", "v"); got != nil {
			t.Errorf("got %v, want nil", got)
		}
	})

	t.Run("remote without url skipped", func(t *testing.T) {
		cfg := &Config{MCPServers: map[string]MCPServerConfig{
			"r": {Type: "remote"},
		}}
		if got := initMCPClients(ctx, cfg, reg, "/tmp", "v"); len(got) != 0 {
			t.Errorf("got %d clients, want 0", len(got))
		}
	})

	t.Run("stdio without command skipped", func(t *testing.T) {
		cfg := &Config{MCPServers: map[string]MCPServerConfig{
			"s": {Type: "stdio"},
		}}
		if got := initMCPClients(ctx, cfg, reg, "/tmp", "v"); len(got) != 0 {
			t.Errorf("got %d clients, want 0", len(got))
		}
	})
}
