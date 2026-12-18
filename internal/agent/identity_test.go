// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

func TestCanceledEmptyWorkspaceSnapshot(t *testing.T) {
	repo := initPreviewRepo(t)
	base := diff.NewWorkspaceProvider(repo, nil).ResolveInput(t.Context())
	snapshot, err := diff.CaptureWorkspace(t.Context(), repo, base, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	review := New(Args{RepoDir: repo, WorkspaceSnapshot: snapshot, SealedInput: &base})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if preview, err := Preview(ctx, review.args); preview != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled snapshot preview: %v, %v", preview, err)
	}
	if _, err := review.Run(ctx); !errors.Is(err, context.Canceled) || review.RunManifest().TerminalState != session.StateFailed {
		t.Fatalf("canceled snapshot returned %v, state %s", err, review.RunManifest().TerminalState)
	}
}

func TestHistoricalLiveWorkspaceIdentity(t *testing.T) {
	for _, fixture := range []string{"ident", "tab", "embedded CR", "removed from index", "replaced after removal"} {
		t.Run(fixture, func(t *testing.T) {
			repo := initPreviewRepo(t)
			name, body := "sample.go", "package sample\n"
			switch fixture {
			case "ident":
				commitIn(t, repo, ".gitattributes", "*.go ident\n", "enable ident")
				body += "const Value = \"$Id: original $\"\n"
			case "tab", "embedded CR":
				if runtime.GOOS == "windows" {
					t.Skip("Windows does not allow tabs in file names")
				}
				name = "tab\tname.go"
				if fixture == "embedded CR" {
					name = "a\rb.go"
				}
			case "removed from index", "replaced after removal":
				commitIn(t, repo, name, body, "base")
				gitIn(t, repo, "rm", "--cached", name)
				if fixture == "replaced after removal" {
					body += "const Value = 3\n"
				}
			}
			path := filepath.Join(repo, name)
			if err := os.WriteFile(path, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			provider := diff.NewWorkspaceProvider(repo, nil)
			live, err := provider.GetDiff(t.Context())
			if err != nil || len(live) == 0 {
				t.Fatalf("live provider: %v, %v", live, err)
			}
			args := Args{RepoDir: repo}
			parent := &Agent{args: args}
			parent.diffs, _ = summarizeSelection(parent.selectFiles(live))
			want := parent.sourceArtifactSHA256()
			base := provider.ResolveInput(t.Context())
			snapshot, err := diff.CaptureWorkspaceForLiveParent(t.Context(), repo, base, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer snapshot.Close()
			args.WorkspaceSnapshot = snapshot
			edited := body + "// later\n"
			if fixture == "ident" {
				edited = strings.ReplaceAll(body, "original", "edited")
			}
			if err := os.WriteFile(path, []byte(edited), 0600); err != nil {
				t.Fatal(err)
			}
			identity, err := ResolveIdentity(t.Context(), args)
			if err != nil || identity.Identity.SourceArtifactSHA256 != want {
				t.Fatalf("captured parent identity = %+v, %v; want %s", identity, err, want)
			}
			changes := snapshot.Diffs()
			switch fixture {
			case "removed from index":
				if len(changes) != 0 || len(live) != 2 {
					t.Fatalf("unchanged net path: current=%v, live=%v", changes, live)
				}
			case "replaced after removal":
				if len(changes) != 1 || changes[0].IsNew || len(live) != 2 {
					t.Fatalf("live addition must not be reused for a net modification: %v", changes)
				}
				if parent, _ := snapshot.ReusableParentDiff(changes[0]); parent != changes[0] {
					t.Fatal("a net modification matched a live addition")
				}
			default:
				if len(changes) != 1 {
					t.Fatalf("unexpected changes: %v", changes)
				}
				parent, reusable := snapshot.ReusableParentDiff(changes[0])
				if reusable != (fixture != "ident") || parent.Diff != live[0].Diff || changes[0].Diff == live[0].Diff {
					t.Fatalf("historical checkpoint did not retain its own patch: %v", changes)
				}
			}
			if fixture == "ident" {
				updated, err := diff.CaptureWorkspaceForLiveParent(t.Context(), repo, base, nil)
				if err != nil {
					t.Fatal(err)
				}
				defer updated.Close()
				args.WorkspaceSnapshot = updated
				identity, err := ResolveIdentity(t.Context(), args)
				if err != nil || updated.Diffs()[0].Diff != changes[0].Diff || identity.Identity.SourceArtifactSHA256 == want {
					t.Fatalf("ident expansion edit must change only the live parent identity: %+v, %v", identity, err)
				}
				fingerprint := reviewItemFingerprint(session.ReviewModeWorkspace, live[0])
				cached := session.ResumeItem{Fingerprint: fingerprint, FilePath: name, Comments: []model.LlmComment{{Path: name, Content: "old literal"}}}
				args.WorkspaceSnapshot = snapshot
				args.Resume = &session.ResumeState{Items: map[string]session.ResumeItem{fingerprint: cached}, Manifest: &session.RunManifest{Coverage: session.Coverage{Completed: []session.CoverageItem{{Fingerprint: fingerprint}}}}}
				args.CommentCollector = tool.NewCommentCollector()
				review := &Agent{args: args}
				if dispatched := review.applyResume(changes); len(dispatched) != 1 || len(args.CommentCollector.Comments()) != 0 || review.resumeInfo.ReusedFiles != 0 {
					t.Fatalf("reused changed literal: %+v", review.resumeInfo)
				}
			}
		})
	}
}

func TestWorkspaceSelectionMeasuresGitPatch(t *testing.T) {
	repo := initPreviewRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "limit.go"), []byte(strings.Repeat("// hello world\n", 150)+"package p"), 0600); err != nil {
		t.Fatal(err)
	}
	args := capturedArgs(t, Args{RepoDir: repo})
	changes := args.WorkspaceSnapshot.Diffs()
	live, err := diff.NewWorkspaceProvider(repo, nil).GetDiff(t.Context())
	if err != nil || len(live) != 1 || len(changes) != 1 {
		t.Fatalf("expected one addition: %v, %v, %v", changes, live, err)
	}
	limit := llm.CountTokens(changes[0].Diff) - 1
	if llm.CountTokens(live[0].Diff) > limit {
		t.Fatal("fixture does not straddle the per-file limit")
	}
	for llmloop.PromptTokenLimit(args.Template.MaxTokens) < limit {
		args.Template.MaxTokens++
	}
	preview, err := Preview(t.Context(), args)
	if err != nil || len(preview.Entries) != 1 || preview.Entries[0].ExcludeReason != ExcludeTooLarge {
		t.Fatalf("preview admitted an oversized Git patch: %+v, %v", preview, err)
	}
	decision := (&Agent{args: args}).selectFiles(changes)[0]
	if decision.selected() || decision.DiffTokens != limit+1 {
		t.Fatalf("run did not measure the dispatched patch: %+v", decision)
	}
}

func TestHistoricalLiveWorkspaceOmissions(t *testing.T) {
	repo := initPreviewRepo(t)
	provider := diff.NewWorkspaceProvider(repo, nil)
	base := provider.ResolveInput(t.Context())
	path := filepath.Join(repo, "extra.go")
	if err := os.WriteFile(path, []byte(strings.Repeat("// text\n", (9<<20)/8)), 0600); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int64{9 << 20, 64 << 20, (64 << 20) + 1} {
		if err := os.Truncate(path, size); err != nil {
			t.Fatal(err)
		}
		snapshot, err := diff.CaptureWorkspaceForLiveParent(t.Context(), repo, base, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer snapshot.Close()
		args := Args{RepoDir: repo, WorkspaceSnapshot: snapshot}
		_, err = ResolveIdentity(t.Context(), args)
		if (err != nil) != (size <= 64<<20) || (err != nil && !strings.Contains(err.Error(), "extra.go")) {
			t.Fatalf("size %d: %v", size, err)
		}
		args.FileFilter = &rules.FileFilter{Exclude: []string{"extra.go"}}
		if _, err := ResolveIdentity(t.Context(), args); err != nil {
			t.Fatalf("static exclusion for size %d: %v", size, err)
		}
	}
}

// initIdentityRepo builds a workspace with two reviewable files, one the
// extension rules drop, and one large enough for the token filter to drop.
func initIdentityRepo(t *testing.T) string {
	t.Helper()
	dir := initPreviewRepo(t)
	for name, content := range map[string]string{
		"main.go":   "package main\n\nfunc main() {}\n",
		"keep.go":   "package main\n\nfunc keep() {}\n",
		"notes.xyz": "not a reviewable extension\n",
		"huge.go":   "package main\n\n// " + strings.Repeat("filler ", 4000) + "\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func capturedArgs(t *testing.T, args Args) Args {
	t.Helper()
	base := args.SealedInput
	if base == nil {
		var err error
		base, err = ResolveComparisonInput(t.Context(), args)
		if err != nil {
			t.Fatal(err)
		}
	}
	snapshot, err := diff.CaptureWorkspace(t.Context(), args.RepoDir, *base, args.GitRunner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = snapshot.Close() })
	args.SealedInput, args.WorkspaceSnapshot = base, snapshot
	return args
}

func identityArgs(t *testing.T, dir string, maxTokens int) Args {
	return capturedArgs(t, Args{RepoDir: dir, Template: template.Template{MaxTokens: maxTokens}})
}

// TestResolveIdentityMatchesRunPath is the assertion the whole resume check rests
// on: the digest resolved before a run must equal the digest that run records.
//
// source_artifact_sha256 is computed from the sealed selected set, which is what
// selectFiles retains — not every parsed diff. A pre-flight that skipped either
// of its gates, static or size, would produce a value no run ever writes, and
// every resume comparison would then fail against a parent manifest for a reason
// that has nothing to do with the input having changed. The checks below prove
// both gates really do move the digest, so this equality is load-bearing rather
// than coincidental.
func TestResolveIdentityMatchesRunPath(t *testing.T) {
	dir := initIdentityRepo(t)
	args := identityArgs(t, dir, 4000)

	// Replay the review path in Run's order and take the digest
	// applyInputIdentity would hand the manifest builder.
	run := &Agent{args: args}
	if _, err := run.loadDiffs(context.Background()); err != nil {
		t.Fatalf("loadDiffs: %v", err)
	}
	raw := run.diffs
	rawDigest := run.sourceArtifactSHA256()

	// A zero ceiling disables the size gate, isolating the static gates' share.
	run.args.Template.MaxTokens = 0
	run.diffs, _ = summarizeSelection(run.selectFiles(raw))
	afterExtDigest := run.sourceArtifactSHA256()
	afterExtCount := len(run.diffs)

	run.args.Template.MaxTokens = args.Template.MaxTokens
	run.diffs, _ = summarizeSelection(run.selectFiles(raw))
	want := run.sourceArtifactSHA256()

	if afterExtCount >= len(raw) || len(run.diffs) >= afterExtCount {
		t.Fatalf("fixture must exercise both gates, got raw=%d ext=%d large=%d",
			len(raw), afterExtCount, len(run.diffs))
	}
	if rawDigest == afterExtDigest || afterExtDigest == want {
		t.Fatal("both gates must move the digest, otherwise this test proves nothing")
	}

	sealed, err := ResolveIdentity(context.Background(), args)
	if err != nil {
		t.Fatalf("ResolveIdentity: %v", err)
	}
	got := sealed.Identity
	if got.SourceArtifactSHA256 != want {
		t.Errorf("source_artifact_sha256 drifted between the two entry points:\n pre-flight = %s\n run path   = %s",
			got.SourceArtifactSHA256, want)
	}
	if got.Mode == "" {
		t.Error("mode is mandatory in the manifest and must never resolve empty")
	}
	if len(got.SourceArtifactSHA256) != 64 || len(got.RuleConfigSHA256) != 64 {
		t.Errorf("digests must be 64 hex chars, got %d and %d",
			len(got.SourceArtifactSHA256), len(got.RuleConfigSHA256))
	}
}

func TestResolveIdentityTracksConfigChanges(t *testing.T) {
	dir := initIdentityRepo(t)

	baseSealed, err := ResolveIdentity(context.Background(), identityArgs(t, dir, 4000))
	if err != nil {
		t.Fatalf("ResolveIdentity: %v", err)
	}
	base := baseSealed.Identity

	t.Run("is deterministic", func(t *testing.T) {
		again, err := ResolveIdentity(context.Background(), identityArgs(t, dir, 4000))
		if err != nil {
			t.Fatalf("ResolveIdentity: %v", err)
		}
		if again.Identity != base {
			t.Errorf("identity is not deterministic:\n%+v\n%+v", again.Identity, base)
		}
	})

	t.Run("an exclude that drops a file moves both digests", func(t *testing.T) {
		args := identityArgs(t, dir, 4000)
		args.FileFilter = &rules.FileFilter{Exclude: []string{"keep.go"}}
		sealed, err := ResolveIdentity(context.Background(), args)
		if err != nil {
			t.Fatalf("ResolveIdentity: %v", err)
		}
		got := sealed.Identity
		if got.RuleConfigSHA256 == base.RuleConfigSHA256 {
			t.Error("rule_config_sha256 must move when the file filter changes")
		}
		if got.SourceArtifactSHA256 == base.SourceArtifactSHA256 {
			t.Error("source_artifact_sha256 must move when a selected file disappears")
		}
	})

	t.Run("an exclude that matches nothing moves only the rule digest", func(t *testing.T) {
		// This is why the resume check compares source_artifact before
		// rule_config: a filter change that really dropped files is reported as
		// the input change it caused, and only a filter change with no effect on
		// the selected set falls through to the unattributable rule digest.
		args := identityArgs(t, dir, 4000)
		args.FileFilter = &rules.FileFilter{Exclude: []string{"no/such/path/**"}}
		sealed, err := ResolveIdentity(context.Background(), args)
		if err != nil {
			t.Fatalf("ResolveIdentity: %v", err)
		}
		got := sealed.Identity
		if got.SourceArtifactSHA256 != base.SourceArtifactSHA256 {
			t.Error("the selected set did not change, so source_artifact_sha256 must not either")
		}
		if got.RuleConfigSHA256 == base.RuleConfigSHA256 {
			t.Error("rule_config_sha256 must still move")
		}
	})

	t.Run("max tokens moves the input identity", func(t *testing.T) {
		// max_tokens feeds the size gate, so raising it admits files the parent
		// run had dropped. The input identity changes even though no file did, and
		// the resume is rejected as an input change.
		sealed, err := ResolveIdentity(context.Background(), identityArgs(t, dir, 4_000_000))
		if err != nil {
			t.Fatalf("ResolveIdentity: %v", err)
		}
		got := sealed.Identity
		if got.SourceArtifactSHA256 == base.SourceArtifactSHA256 {
			t.Error("a higher token ceiling admits huge.go and must move source_artifact_sha256")
		}
		if got.RuleConfigSHA256 != base.RuleConfigSHA256 {
			t.Error("max_tokens is not part of the rule configuration")
		}
	})
}

func TestResolveInputBeforeDiffCommit(t *testing.T) {
	dir := sealRepo(t)
	gitIn(t, dir, "remote", "add", "origin", "https://example.com/org/repo.git")
	sealed, err := ResolveIdentity(context.Background(), Args{RepoDir: dir, Commit: "HEAD"})
	if err != nil {
		t.Fatalf("ResolveIdentity: %v", err)
	}
	if sealed.Resolution.ResolvedHead == "" {
		t.Fatalf("commit resolve must freeze its head, got %+v", sealed.Resolution)
	}
	if sealed.Identity.RepositorySHA256 == "" {
		t.Fatal("resolved identity must include the repository identity")
	}
}

func TestResolveInputBeforeDiffRejectsInvalidRefs(t *testing.T) {
	dir := sealRepo(t)
	for _, tc := range []struct {
		name string
		args Args
	}{
		{"commit", Args{RepoDir: dir, Commit: "missing"}},
		{"range from", Args{RepoDir: dir, From: "missing", To: "feature"}},
		{"range to", Args{RepoDir: dir, From: "main", To: "missing"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ResolveIdentity(context.Background(), tc.args); err == nil {
				t.Fatal("unresolvable ref must fail before loading the diff")
			}
		})
	}
}
