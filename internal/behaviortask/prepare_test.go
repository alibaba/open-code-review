// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package behaviortask

import (
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/codescope"
	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/tool"
)

func TestPartialCloneObjectReads(test *testing.T) {
	input := fixture(test)
	source := input.RepoDir
	historical := git(test, source, "rev-parse", "HEAD~1:deleted.go")
	if err := os.WriteFile(filepath.Join(source, ".gitignore"), []byte("*.tmp\n"), 0600); err != nil {
		test.Fatal(err)
	}
	git(test, source, "add", ".gitignore")
	git(test, source, "commit", "-qm", "Add ignore rules")
	input.Resolution.ResolvedBase = git(test, source, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(source, "main.go"), []byte("newest value\n"), 0600); err != nil {
		test.Fatal(err)
	}
	git(test, source, "commit", "-qam", "Change main")
	input.Resolution.ResolvedHead = git(test, source, "rev-parse", "HEAD")
	git(test, source, "config", "uploadpack.allowFilter", "true")
	ignore := git(test, source, "rev-parse", "HEAD:.gitignore")
	changed := git(test, source, "rev-parse", "HEAD:main.go")
	previous := git(test, source, "rev-parse", "HEAD~1:main.go")
	dependency := git(test, source, "rev-parse", "HEAD:renamed.go")
	excluded := git(test, source, "rev-parse", "HEAD:excluded.go")
	for _, scenario := range []string{"allowed", "disabled", "disabled with cached ignore", "transport denied", "unreachable remote"} {
		test.Run(scenario, func(test *testing.T) {
			clone := filepath.Join(test.TempDir(), "partial")
			git(test, source, "clone", "-q", "--no-local", "--filter=blob:none", "--no-checkout", source, clone)
			assertMissing := func(want bool, oids ...string) {
				test.Helper()
				objects := strings.Fields(git(test, clone, "rev-list", "--objects", "--missing=print", "HEAD"))
				for _, oid := range oids {
					if slices.Contains(objects, "?"+oid) != want {
						test.Fatalf("object %s: want missing=%t", oid, want)
					}
				}
			}
			assertMissing(true, ignore, changed, previous, dependency, excluded, historical)
			var wantErr error
			if scenario != "allowed" {
				wantErr = gitcmd.ErrAnalysisGitRead
				git(test, clone, "cat-file", "blob", previous)
			}
			if scenario == "disabled with cached ignore" {
				git(test, clone, "cat-file", "blob", ignore)
			}
			switch scenario {
			case "disabled", "disabled with cached ignore":
				test.Setenv("GIT_NO_LAZY_FETCH", "true")
			case "transport denied":
				git(test, clone, "config", "protocol.file.allow", "never")
			case "unreachable remote":
				git(test, clone, "remote", "set-url", "origin", filepath.Join(clone, "private-remote-marker"))
			}
			input := input
			input.RepoDir = clone
			prepared, err := PrepareInput(test.Context(), input)
			if !errors.Is(err, wantErr) {
				test.Fatalf("preparation: %v", err)
			}
			if err != nil {
				if summary := FailureSummary(err); summary != "analysis preparation: could not read the Git comparison" {
					test.Fatalf("preparation diagnostic: %s", summary)
				}
				assertMissing(scenario != "disabled with cached ignore", ignore)
				assertMissing(true, changed)
			} else {
				if len(prepared.Diffs) != 1 || !strings.Contains(prepared.Diffs[0].Diff, "+newest value") {
					test.Fatalf("missing patch: %+v", prepared.Diffs)
				}
				assertMissing(false, ignore, changed, previous)
			}
			assertMissing(true, dependency)
			code, err := prepareCodeTools(test.Context(), prepared)
			if err != nil {
				test.Fatal(err)
			}
			read := func(side, path string) (Observation, error) {
				return code.execute(test.Context(), "file_read", map[string]any{"side": side, "file_path": path})
			}
			if obs, err := read("old", "main.go"); err != nil || !strings.Contains(obs.ReturnedContent, "new value") {
				test.Fatalf("already-local blob: %+v, %v", obs, err)
			}
			if scenario == "disabled" {
				obs, err := code.execute(test.Context(), "code_search", map[string]any{
					"side": "old", "search_text": "value", "file_patterns": []any{"main.go", "renamed.go"},
				})
				if !errors.Is(err, wantErr) || obs.ReturnedContent != "" {
					test.Fatalf("partial grep result: %+v, %v", obs, err)
				}
			}
			for _, side := range []string{"old", "new"} {
				if obs, err := read(side, "excluded.go"); err == nil || obs.ErrorClass != "unavailable" {
					test.Fatalf("excluded file: %+v, %v", obs, err)
				}
				obs, err := read(side, "renamed.go")
				if !errors.Is(err, wantErr) || (err == nil && !strings.Contains(obs.ReturnedContent, "consumer")) || (err != nil && (obs.ReturnedContent != "" || strings.Contains(err.Error(), "private-remote-marker"))) {
					test.Fatalf("%s dependency: %+v, %v", side, obs, err)
				}
			}
			assertMissing(wantErr != nil, dependency)
			assertMissing(true, excluded, historical)
			entries, err := os.ReadDir(clone)
			if err != nil || len(entries) != 1 || entries[0].Name() != ".git" {
				test.Fatalf("populated worktree: %v, %v", entries, err)
			}
		})
	}
}

func TestAnalysisGrepMissWithTransportNotice(test *testing.T) {
	input := fixture(test)
	source := input.RepoDir
	blob := git(test, source, "rev-parse", "HEAD:main.go")
	git(test, source, "config", "uploadpack.allowFilter", "true")
	input.RepoDir = filepath.Join(test.TempDir(), "partial")
	git(test, source, "clone", "--quiet", "--no-local", "--no-checkout", "--filter=blob:none", source, input.RepoDir)
	git(test, input.RepoDir, "config", "remote.origin.uploadpack", "printf 'fixture transport notice\\n' >&2; exec git-upload-pack")
	code, err := prepareCodeTools(test.Context(), input)
	if err != nil {
		test.Fatal(err)
	}
	for _, cold := range []bool{true, false} {
		objects := strings.Fields(git(test, input.RepoDir, "rev-list", "--objects", "--missing=print", "HEAD"))
		if slices.Contains(objects, "?"+blob) != cold {
			test.Fatalf("expected cold=%t for search target", cold)
		}
		obs, err := code.execute(test.Context(), "code_search", map[string]any{"search_text": "absent-needle", "file_patterns": []any{"main.go"}})
		if err != nil || obs.ReturnedContent != tool.CodeSearchNoMatches(false) || len(obs.Locations) != 0 {
			test.Fatalf("cold=%t: %+v, %v", cold, obs, err)
		}
	}
}

func TestIgnoredRenameLeavesBlobsCold(test *testing.T) {
	input := fixture(test)
	source := input.RepoDir
	content := strings.Repeat("fixture line\n", 30)
	for name, data := range map[string]string{".gitignore": "*.tmp\n", "old.tmp": content} {
		if err := os.WriteFile(filepath.Join(source, name), []byte(data), 0600); err != nil {
			test.Fatal(err)
		}
	}
	git(test, source, "add", "-f", ".gitignore", "old.tmp")
	git(test, source, "commit", "-qm", "Add ignored file")
	input.Resolution.ResolvedBase = git(test, source, "rev-parse", "HEAD")
	git(test, source, "mv", "old.tmp", "new.tmp")
	if err := os.WriteFile(filepath.Join(source, "new.tmp"), []byte(content+"extra\n"), 0600); err != nil {
		test.Fatal(err)
	}
	git(test, source, "commit", "-qam", "Move ignored file")
	input.Resolution.ResolvedHead = git(test, source, "rev-parse", "HEAD")
	git(test, source, "config", "uploadpack.allowFilter", "true")
	input.RepoDir = filepath.Join(test.TempDir(), "partial")
	git(test, source, "clone", "--quiet", "--no-local", "--no-checkout", "--filter=blob:none", source, input.RepoDir)
	prepared, err := PrepareInput(test.Context(), input)
	if err != nil || len(prepared.Diffs) != 0 {
		test.Fatalf("ignored changes: %+v, %v", prepared.Diffs, err)
	}
	missing := strings.Fields(git(test, input.RepoDir, "rev-list", "--objects", "--missing=print", "HEAD"))
	for _, ref := range []string{"HEAD~1:old.tmp", "HEAD:new.tmp"} {
		if !slices.Contains(missing, "?"+git(test, source, "rev-parse", ref)) {
			test.Errorf("fetched ignored blob: %s", ref)
		}
	}
}

func TestAnalysisCancelColdRead(test *testing.T) {
	input := fixture(test)
	git(test, input.RepoDir, "config", "uploadpack.allowFilter", "true")
	clone := filepath.Join(test.TempDir(), "partial")
	git(test, input.RepoDir, "clone", "--quiet", "--no-local", "--no-checkout", "--filter=blob:none", input.RepoDir, clone)
	git(test, clone, "config", "http.schannelUseSSLCAInfo", "true")
	test.Setenv("GIT_ALLOW_PROTOCOL", "https")
	test.Setenv("GIT_NO_LAZY_FETCH", "false")
	test.Setenv("NO_PROXY", "127.0.0.1")
	test.Setenv("no_proxy", "127.0.0.1")
	runner, err := gitcmd.New(1).ForAnalysis(test.Context(), clone)
	if err != nil {
		test.Fatal(err)
	}
	for _, method := range []string{"output", "stream"} {
		test.Run(method, func(test *testing.T) {
			started, disconnected, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
			server := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
				close(started)
				select {
				case <-request.Context().Done():
					close(disconnected)
				case <-release:
				}
			}))
			defer server.Close()
			defer close(release)
			ca := filepath.Join(test.TempDir(), "ca.pem")
			if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
				test.Fatal(err)
			}
			test.Setenv("GIT_SSL_CAINFO", ca)
			git(test, clone, "remote", "set-url", "origin", server.URL)
			deadline, stop := context.WithTimeout(test.Context(), 15*time.Second)
			defer stop()
			ctx, cancel := context.WithCancel(deadline)
			defer cancel()
			result := make(chan error, 1)
			go func() {
				if method == "output" {
					_, err := runner.Output(ctx, clone, "show", "HEAD:main.go")
					result <- err
				} else {
					result <- runner.Stream(ctx, clone, func(stdout io.Reader) error {
						_, err := io.Copy(io.Discard, stdout)
						return err
					}, "show", "HEAD:main.go")
				}
			}()
			select {
			case <-started:
			case err := <-result:
				test.Fatalf("read exited before fetch: %v", err)
			case <-deadline.Done():
				test.Fatal("fetch never reached local remote")
			}
			cancel()
			select {
			case err := <-result:
				if !errors.Is(err, context.Canceled) {
					test.Fatal(err)
				}
			case <-deadline.Done():
				test.Fatal("canceled read did not return")
			}
			select {
			case <-disconnected:
			case <-deadline.Done():
				test.Fatal("fetch survived cancellation")
			}
			if _, err := runner.Output(deadline, clone, "rev-parse", "HEAD"); err != nil {
				test.Fatalf("cannot reuse runner after cancellation: %v", err)
			}
		})
	}
}

func TestChangeSelectionUsesHeadGitignore(test *testing.T) {
	repo := test.TempDir()
	git(test, repo, "init", "-q")
	write := func(name, content string) {
		test.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0600); err != nil {
			test.Fatal(err)
		}
	}
	for _, name := range []string{"modified.tmp", "deleted.tmp", "keep.tmp", "from.tmp", "into.go", "visible.go"} {
		write(name, name+" before\n")
	}
	write(".gitignore", "visible.go\n")
	git(test, repo, "add", "-f", ".")
	git(test, repo, "commit", "-qm", "Before")
	base := git(test, repo, "rev-parse", "HEAD")
	git(test, repo, "mv", "from.tmp", "moved.go")
	git(test, repo, "mv", "into.go", "moved.tmp")
	git(test, repo, "rm", "deleted.tmp")
	for _, name := range []string{"added.tmp", "modified.tmp", "keep.tmp", "visible.go"} {
		write(name, name+" after\n")
	}
	write(".gitignore", "*.tmp\n!keep.tmp\n")
	git(test, repo, "add", "-f", ".")
	git(test, repo, "commit", "-qm", "After")
	head := git(test, repo, "rev-parse", "HEAD")
	git(test, repo, "checkout", "-q", "--detach", base)
	write(".gitignore", "*.go\n")

	paths := func(changes []model.Diff) []string {
		var result []string
		for _, change := range changes {
			result = append(result, change.NewPath)
		}
		slices.Sort(result)
		return result
	}
	for mode, provider := range map[string]*diff.Provider{"commit": diff.NewCommitProvider(repo, head, nil), "range": diff.NewProvider(repo, base, head, nil)} {
		test.Run(mode, func(test *testing.T) {
			review, err := provider.GetDiff(test.Context())
			if err != nil {
				test.Fatal(err)
			}
			input, err := PrepareInput(test.Context(), Input{RepoDir: repo, Mode: mode, Resolution: diff.InputResolution{ResolvedBase: base, ResolvedHead: head}})
			if err != nil {
				test.Fatal(err)
			}
			want := []string{".gitignore", "keep.tmp", "moved.go", "visible.go"}
			if !slices.Equal(paths(review), want) || !slices.Equal(paths(input.Diffs), want) {
				test.Fatalf("review=%q analysis=%q want=%q", paths(review), paths(input.Diffs), want)
			}
			code, err := prepareCodeTools(test.Context(), input)
			if err != nil {
				test.Fatal(err)
			}
			observation, err := code.execute(test.Context(), "file_read", map[string]any{"file_path": "modified.tmp"})
			if err != nil || !strings.Contains(observation.ReturnedContent, "modified.tmp after") {
				test.Fatalf("ignored change unavailable as context: %+v, %v", observation, err)
			}
		})
	}
}

func TestExactPathspecsRespectArgumentBudget(test *testing.T) {
	groups := [][]string{{"parent", "parent/keep"}}
	for index := range 1000 {
		groups = append(groups, []string{fmt.Sprintf("parent/sibling-[%d]", index)})
	}
	batches, err := codescope.PathBatches(groups, exactFilePathspec)
	if err != nil || len(batches) < 2 {
		test.Fatalf("batches=%d err=%v", len(batches), err)
	}
	for _, args := range batches {
		if len(strings.Join(args, "\x00"))+1 > codescope.PathBytes {
			test.Fatal("oversized Git argument list")
		}
	}
}

func TestPrepareRejectsWorkspace(test *testing.T) {
	input := Input{Mode: "workspace", Resolution: diff.InputResolution{ResolvedBase: strings.Repeat("a", 40)}}
	if _, err := PrepareInput(test.Context(), input); err == nil || !strings.Contains(err.Error(), "commit or range") {
		test.Fatalf("expected unsupported comparison, got %v", err)
	}
}

func TestPrepareSnapshotScope(test *testing.T) {
	input := fixture(test)
	repo := input.RepoDir
	if err := os.Mkdir(filepath.Join(repo, "vendor"), 0700); err != nil {
		test.Fatal(err)
	}
	write := func(name, content string) {
		test.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0600); err != nil {
			test.Fatal(err)
		}
	}
	write("vendor/lib.go", "before\n")
	git(test, repo, "add", "vendor/lib.go")
	git(test, repo, "commit", "-qm", "Track dependency")
	for _, name := range []string{"vendor/lib.go", "vendor/new.go", ".env", "excluded.go", "main.go"} {
		write(name, "captured content\n")
	}
	write("binary.go", "\x00binary")
	write("oversized.go", "")
	if err := os.Truncate(filepath.Join(repo, "oversized.go"), model.MaxUntrackedFileBytes+1); err != nil {
		test.Fatal(err)
	}
	input.Resolution = diff.NewWorkspaceProvider(repo, nil).ResolveInput(test.Context())
	snapshot, err := diff.CaptureWorkspace(test.Context(), repo, input.Resolution, nil)
	if err != nil {
		test.Fatal(err)
	}
	defer snapshot.Close()
	input.Mode, input.Snapshot = "workspace", snapshot
	prepared, err := PrepareInput(test.Context(), input)
	if err != nil {
		test.Fatal(err)
	}
	code, err := prepareCodeTools(test.Context(), prepared)
	if err != nil {
		test.Fatal(err)
	}
	if len(code.scope) != 7 || len(code.Diffs) != 1 || code.Diffs["main.go"].Diff == "" {
		test.Fatalf("incorrect snapshot scope: %+v", code.scope)
	}
	if err := os.Remove(filepath.Join(repo, "main.go")); err != nil {
		test.Fatal(err)
	}
	filter := &rules.FileFilter{Exclude: input.ExcludePatterns}
	paths, err := codescope.New(test.Context(), codescope.Input{RepoDir: repo, Mode: tool.ModeWorkspace, Resolution: input.Resolution, Filter: filter, Snapshot: snapshot})
	if err != nil {
		test.Fatal(err)
	}
	verify := snapshot.PreviewDiffs().ChangeInventory(snapshot, paths.Describe)
	if !slices.Equal(verify, code.scope) {
		test.Fatalf("Verify: %+v\nBehavior: %+v", verify, code.scope)
	}
	for _, change := range prepared.Diffs {
		if change.NewFileContent != "" || (change.Diff != "") != (change.NewPath == "main.go") {
			test.Fatalf("unscoped prepared input for %s", change.NewPath)
		}
	}
	reader := tool.RevisionReader(repo, snapshot.Head, snapshot.Runner)
	if content, err := reader.Read(test.Context(), "vendor/new.go"); err != nil || content != "captured content\n" {
		test.Fatalf("review dependency read: %q, %v", content, err)
	}
	for _, change := range code.scope {
		if (change.ExcludedReason == "") != (change.NewPath == "main.go") {
			test.Fatalf("wrong exclusion: %+v", change)
		}
	}
}

func TestPrepareFixedInput(test *testing.T) {
	input := fixture(test)
	if err := os.WriteFile(filepath.Join(input.RepoDir, "added.go"), []byte("new source\n"), 0600); err != nil {
		test.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(input.RepoDir, ".env"), []byte("NEW SECRET\n"), 0600); err != nil {
		test.Fatal(err)
	}
	git(test, input.RepoDir, "add", ".")
	git(test, input.RepoDir, "commit", "-qm", "Add source and secret")
	input.Resolution.ResolvedHead = git(test, input.RepoDir, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(input.RepoDir, ".gitattributes"), []byte("added.go -diff\n"), 0600); err != nil {
		test.Fatal(err)
	}
	prepared, err := PrepareInput(test.Context(), input)
	if err != nil {
		test.Fatal(err)
	}
	code, err := prepareCodeTools(test.Context(), prepared)
	if err != nil {
		test.Fatal(err)
	}
	if len(prepared.Diffs) != 5 || len(code.Diffs) != 4 {
		test.Fatalf("changes=%+v visible=%d", prepared.Diffs, len(code.Diffs))
	}
	for _, changed := range prepared.Diffs {
		if changed.NewFileContent != "" {
			test.Fatalf("retained full contents of %s", changed.NewPath)
		}
		if changed.NewPath == ".env" && changed.Diff != "" {
			test.Fatal("secret diff was loaded")
		}
		if changed.NewPath != ".env" && changed.Diff == "" {
			test.Fatalf("missing diff: %+v", changed)
		}
	}
	if !code.Diffs["added.go"].IsNew || !code.Diffs["deleted.go"].IsDeleted || !code.Diffs["renamed.go"].IsRenamed {
		test.Fatalf("change kinds: %+v", code.Diffs)
	}
	input.Resolution.ResolvedHead = strings.Repeat("f", 40)
	if _, err := PrepareInput(test.Context(), input); err == nil {
		test.Fatal("missing revision accepted")
	}
	ctx, cancel := context.WithCancel(test.Context())
	cancel()
	if _, err := PrepareInput(ctx, prepared); err == nil {
		test.Fatal("canceled prepare succeeded")
	}
}

func TestPatchPathSelectionIsExactAcrossTreeShapes(test *testing.T) {
	repo := test.TempDir()
	git(test, repo, "init", "-q")
	if err := os.WriteFile(filepath.Join(repo, "item"), []byte("before\n"), 0600); err != nil {
		test.Fatal(err)
	}
	git(test, repo, "add", ".")
	git(test, repo, "commit", "-qm", "Flat item")
	git(test, repo, "rm", "item")
	if err := os.Mkdir(filepath.Join(repo, "item"), 0700); err != nil {
		test.Fatal(err)
	}
	for _, name := range []string{"first", "second", "[ab]", "a"} {
		if err := os.WriteFile(filepath.Join(repo, "item", name), []byte(name), 0600); err != nil {
			test.Fatal(err)
		}
	}
	git(test, repo, "add", ".")
	git(test, repo, "commit", "-qm", "Nested items")
	for _, paths := range [][]string{{"item"}, {"item", "item/first"}, {"item/[ab]"}} {
		var batch []string
		for _, name := range paths {
			batch = append(batch, exactFilePathspec(name))
		}
		args := []string{"diff", "--name-only", "--no-renames", "HEAD~1", "HEAD", "--"}
		got := git(test, repo, append(args, batch...)...)
		if got != strings.Join(paths, "\n") {
			test.Fatalf("selected %v, got %q", paths, got)
		}
	}
}

func TestPrepareRootAndEmptyRange(test *testing.T) {
	input := fixture(test)
	input.Mode = "commit"
	input.Resolution = diff.InputResolution{ResolvedHead: input.Resolution.ResolvedBase, BaseIsEmpty: true}
	prepared, err := PrepareInput(test.Context(), input)
	if err != nil {
		test.Fatal(err)
	}
	for _, changed := range prepared.Diffs {
		if !changed.IsNew {
			test.Fatalf("root change: %+v", changed)
		}
	}
	input.Mode = "range"
	input.Resolution = diff.InputResolution{ResolvedBase: input.Resolution.ResolvedHead, ResolvedHead: input.Resolution.ResolvedHead}
	prepared, err = PrepareInput(test.Context(), input)
	if err != nil || len(prepared.Diffs) != 0 {
		test.Fatalf("empty diff: %+v %v", prepared, err)
	}
}

func TestPrepareRenameExclusion(test *testing.T) {
	input := fixture(test)
	input.ExcludePatterns = []string{"**/consumer.go"}
	prepared, err := PrepareInput(test.Context(), input)
	if err != nil {
		test.Fatal(err)
	}
	code, err := prepareCodeTools(test.Context(), prepared)
	if err != nil {
		test.Fatal(err)
	}
	for _, changed := range code.scope {
		if changed.Renamed && changed.ExcludedReason == "" {
			test.Fatalf("rename bypassed old exclusion: %+v", changed)
		}
	}
}

func TestTrackedCredentialScopes(test *testing.T) {
	input := fixture(test)
	names := []string{".git-credentials", "home/.Docker/config.json"}
	const marker = "scope-fixture-marker"
	for _, name := range names {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(input.RepoDir, name)), 0700); err != nil {
			test.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(input.RepoDir, name), []byte(marker), 0600); err != nil {
			test.Fatal(err)
		}
		git(test, input.RepoDir, "add", "-f", name)
	}
	git(test, input.RepoDir, "commit", "-qm", "Add scope fixture")
	input.Resolution.ResolvedBase = git(test, input.RepoDir, "rev-parse", "HEAD")
	git(test, input.RepoDir, "commit", "--allow-empty", "-qm", "Keep fixture unchanged")
	input.Resolution.ResolvedHead = git(test, input.RepoDir, "rev-parse", "HEAD")
	prepared, err := PrepareInput(test.Context(), input)
	if err != nil || len(prepared.Diffs) != 0 {
		test.Fatalf("unchanged scope: %+v %v", prepared.Diffs, err)
	}
	code, err := prepareCodeTools(test.Context(), prepared)
	if err != nil {
		test.Fatal(err)
	}
	for _, side := range []string{"old", "new"} {
		for _, name := range names {
			found, err := code.execute(test.Context(), "file_find", map[string]any{"side": side, "query_name": filepath.Base(name)})
			if err != nil || strings.Contains(found.ReturnedContent, name) {
				test.Fatalf("credential enumeration: %+v %v", found, err)
			}
			if _, err := code.execute(test.Context(), "file_read", map[string]any{"side": side, "file_path": name}); err == nil {
				test.Fatalf("%s side allowed a credential path", side)
			}
		}
		found, err := code.execute(test.Context(), "code_search", map[string]any{"side": side, "search_text": marker})
		if err != nil || !strings.Contains(found.ReturnedContent, "No matches found") || strings.Contains(found.ReturnedContent, marker) {
			test.Fatalf("%s search: %+v %v", side, found, err)
		}
	}
}

func TestParseInventory(test *testing.T) {
	for _, raw := range []string{"M\x00", "\x00path\x00", "R100\x00old\x00", "X\x00path\x00"} {
		if _, err := parseInventory(raw); err == nil {
			test.Fatalf("accepted %q", raw)
		}
	}
	if changes, err := parseInventory("T\x00space name\x00"); err != nil || len(changes) != 1 || changes[0].NewPath != "space name" {
		test.Fatalf("inventory: %+v %v", changes, err)
	}
}
