// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
)

func TestHistoricalPreviewAndReview(t *testing.T) {
	repo := initPreviewRepo(t)
	gitIn(t, repo, "config", "core.autocrlf", "false")
	const name = "amount \u8ba1.go"
	const anchor = "const OutsideHunk = 11"
	prefix := "package p\n" + anchor + "\nconst Other = 3\n" + strings.Repeat("// unchanged\n", 8)
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, path), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(name, prefix+"const Value = 1\n")
	write("before.go", "package p\nconst Moved = 42\n")
	commitIn(t, repo, ".gitignore", "ignored.go\n", "base")
	gitIn(t, repo, "tag", "base")
	gitIn(t, repo, "mv", "before.go", "moved.go")
	gitIn(t, repo, "rm", "gone.go")
	const tail = "const Value = 2"
	write(name, prefix+tail)
	write("ignored.go", "package ignored\n")
	gitIn(t, repo, "add", "-f", "ignored.go")
	write("binary.go", "\x00data")
	write("empty.go", "")
	commitIn(t, repo, "notes.md", "# out of scope\n", "review target")
	gitIn(t, repo, "tag", "target")
	commitIn(t, repo, name, "package later\n", "advance HEAD")
	write(name, "package workspace\n")
	write(".gitignore", name+"\n")

	for _, args := range []Args{{Commit: "target"}, {From: "base", To: "target"}} {
		args.RepoDir, args.GitRunner = repo, gitcmd.New(1)
		t.Run(reviewModeString(args.From, args.To, args.Commit), func(t *testing.T) {
			trace := filepath.Join(t.TempDir(), "events.json")
			t.Setenv("GIT_TRACE2_EVENT", filepath.ToSlash(trace))
			preview, err := Preview(t.Context(), args)
			if err != nil {
				t.Fatal(err)
			}
			want := []DiffPreviewEntry{
				{Path: name, Status: "modified", Insertions: 1, Deletions: 1, WillReview: true},
				{Path: "binary.go", Status: "binary", ExcludeReason: ExcludeBinary},
				{Path: "empty.go", Status: "added", WillReview: true},
				{Path: "gone.go", Status: "deleted", Deletions: 1, ExcludeReason: ExcludeDeleted},
				{Path: "ignored.go", Status: "added", Insertions: 1, ExcludeReason: ExcludeGitignore},
				{Path: "moved.go", Status: "renamed", WillReview: true},
				{Path: "notes.md", Status: "added", Insertions: 1, ExcludeReason: ExcludeExtension},
			}
			if !slices.Equal(preview.Entries, want) || preview.TotalInsertions != 3 || preview.TotalDeletions != 2 || preview.TotalFiles != 7 || preview.ReviewableCount != 3 || preview.ExcludedCount != 4 {
				t.Fatalf("preview = %+v, want entries %+v", preview, want)
			}
			sealed, err := ResolveIdentity(t.Context(), args)
			if err != nil {
				t.Fatal(err)
			}
			assertFileReads(t, trace, sealed.Resolution.ResolvedHead, 0)

			args.SealedInput = &sealed.Resolution
			args.LLMClient = manifestFlowClient{}
			args.Model = "fake"
			args.Template = template.Template{
				MaxTokens:           100000,
				MaxToolRequestTimes: 5,
				MainTask:            template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "Review {{diffs}}"}}},
			}
			args.MainToolDefs = []llm.ToolDef{{Type: "function", Function: llm.FunctionDef{Name: "task_done"}}}
			a := New(args)
			if _, err := a.Run(t.Context()); err != nil {
				t.Fatal(err)
			}
			assertFileReads(t, trace, sealed.Resolution.ResolvedHead, 1)
			if a.runIdentity() != sealed.Identity {
				t.Fatal("review identity changed after loading file contents")
			}
			if m := a.RunManifest(); m == nil || len(m.Coverage.Completed) != 3 {
				t.Fatalf("unexpected manifest: %+v", m)
			}
			target := a.findDiff(name)
			if target == nil || strings.Contains(target.Diff, anchor) || target.NewFileContent != prefix+tail {
				t.Fatalf("wrong historical file or anchor inside patch: %+v", target)
			}
			comment := model.LlmComment{Path: "moved.go", ExistingCode: anchor}
			path, found := diff.RelocateAcrossFiles(&comment, a.Diffs())
			if !found || path != name || comment.StartLine != 2 || comment.EndLine != 2 {
				t.Fatalf("cross-file fallback: path %q, found %v, comment %+v", path, found, comment)
			}
		})
	}
}

func TestHistoricalReadsAcrossBatchBoundary(t *testing.T) {
	repo := initPreviewRepo(t)
	files := make([]model.Diff, 65)
	for i := range files {
		name := fmt.Sprintf("part%d.go", i)
		files[i].NewPath = name
		if err := os.WriteFile(filepath.Join(repo, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-m", "two batches")
	runner := gitcmd.New(1)
	input, err := ResolveComparisonInput(t.Context(), Args{RepoDir: repo, Commit: "HEAD", GitRunner: runner})
	if err != nil {
		t.Fatal(err)
	}
	trace := filepath.Join(t.TempDir(), "events.json")
	t.Setenv("GIT_TRACE2_EVENT", filepath.ToSlash(trace))
	if err := diff.LoadSelectedContent(t.Context(), repo, input.ResolvedHead, files, runner); err != nil {
		t.Fatal(err)
	}
	assertFileReads(t, trace, input.ResolvedHead, 2)
	for _, file := range files {
		if file.ContentUnavailable || file.NewFileContent != file.NewPath {
			t.Fatalf("unexpected batch result: %+v", file)
		}
	}
}

// Count actual Git operations so slow hosts do not make the assertion flaky.
func assertFileReads(t *testing.T, path, head string, wantBatches int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	starts, batches := 0, 0
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		var event struct {
			Event string
			Argv  []string
		}
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatal(err)
		}
		if event.Event != "start" {
			continue
		}
		starts++
		for _, arg := range event.Argv {
			if arg == "--batch" {
				batches++
			}
			if strings.HasPrefix(arg, head+":") || strings.HasPrefix(arg, "target:") {
				t.Errorf("unexpected individual file read: %q", event.Argv)
			}
		}
	}
	if starts == 0 {
		t.Fatal("Git trace captured no commands")
	}
	if batches != wantBatches {
		t.Errorf("got %d batch reads, want %d", batches, wantBatches)
	}
}
