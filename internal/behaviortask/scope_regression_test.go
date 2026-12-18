// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package behaviortask

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/codescope"
	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/tool"
	"github.com/alibaba/open-code-review/internal/verifytask"
)

func rangeInventories(t *testing.T, input Input) (verify, analysis []diff.Change) {
	t.Helper()
	prepared, err := PrepareInput(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	behavior, err := prepareCodeTools(t.Context(), prepared)
	if err != nil {
		t.Fatal(err)
	}
	set, err := diff.NewProvider(input.RepoDir, input.Resolution.ResolvedBase, input.Resolution.ResolvedHead, nil).GetDiffSet(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	comparison, err := verifytask.PrepareComparison(t.Context(), codescope.Input{
		RepoDir: input.RepoDir, Mode: tool.ModeRange, Resolution: input.Resolution,
		Filter: &rules.FileFilter{Exclude: input.ExcludePatterns},
	}, set)
	if err != nil {
		t.Fatal(err)
	}
	return comparison.Inventory, behavior.scope
}

func TestBehaviorAndVerifyChangeInventory(t *testing.T) {
	input := fixture(t)
	if err := os.Mkdir(filepath.Join(input.RepoDir, "vendor"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{".env": "changed\n", "excluded.go": "excluded\n", "vendor/dep.go": "dependency\n", "vendor/ignored.go": "ignored dependency\n", "image.bin": "\x00data", "ignored.go": "ignored\n", ".gitignore": "ignored.go\n"} {
		if err := os.WriteFile(filepath.Join(input.RepoDir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, input.RepoDir, "add", "-f", ".")
	git(t, input.RepoDir, "commit", "-qm", "Include metadata-only changes")
	input.Resolution.ResolvedHead = git(t, input.RepoDir, "rev-parse", "HEAD")
	verify, analysis := rangeInventories(t, input)
	if !slices.Equal(verify, analysis) {
		t.Fatalf("Verify: %+v\nAnalysis: %+v", verify, analysis)
	}
	var excluded []string
	for _, entry := range verify {
		if entry.NewPath == "ignored.go" {
			t.Fatal("gitignored entry in inventory")
		}
		if entry.ExcludedReason != "" {
			excluded = append(excluded, entry.NewPath)
		}
	}
	if !slices.Equal(excluded, []string{".env", "excluded.go", "image.bin", "vendor/dep.go"}) {
		t.Fatalf("metadata-only entries: %v", excluded)
	}
}

func TestRangeInventoriesWithEditedRenameAndExcludedAddition(t *testing.T) {
	repo := t.TempDir()
	git(t, repo, "init", "-q")
	content := strings.Repeat("unchanged line\n", 30)
	if err := os.WriteFile(filepath.Join(repo, "old.go"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "Before rename")
	base := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "mv", "old.go", "new.go")
	for name, data := range map[string]string{"new.go": content + "edited line\n", "extra.go": "unrelated addition\n"} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "Edit and rename alongside an addition")
	head := git(t, repo, "rev-parse", "HEAD")
	input := Input{RepoDir: repo, Mode: "range", Resolution: diff.InputResolution{ResolvedBase: base, ResolvedHead: head}}
	added := diff.Change{OldPath: "extra.go", NewPath: "extra.go", Added: true}
	renamed := diff.Change{OldPath: "old.go", NewPath: "new.go", Renamed: true}
	verify, analysis := rangeInventories(t, input)
	if !slices.Equal(verify, []diff.Change{added, renamed}) || !slices.Equal(verify, analysis) {
		t.Fatalf("without exclusions: Verify: %+v\nAnalysis: %+v", verify, analysis)
	}

	input.ExcludePatterns = []string{"extra.go"}
	verify, analysis = rangeInventories(t, input)
	added.ExcludedReason = "path is outside the authorized code scope"
	wantAnalysis := []diff.Change{
		added,
		{OldPath: "new.go", NewPath: "new.go", Added: true},
		{OldPath: "old.go", NewPath: "old.go", Deleted: true},
	}
	if !slices.Equal(verify, []diff.Change{added, renamed}) || !slices.Equal(analysis, wantAnalysis) {
		t.Fatalf("with exclusion: Verify: %+v\nAnalysis: %+v", verify, analysis)
	}
}

func TestPreparePreservesInventoryAcrossRenameLimit(test *testing.T) {
	repo := test.TempDir()
	git(test, repo, "init", "-q")
	git(test, repo, "config", "diff.renameLimit", "1")
	if err := os.Mkdir(filepath.Join(repo, "vendor"), 0700); err != nil {
		test.Fatal(err)
	}
	for _, source := range []string{"alpha-old.go", "vendor/beta-old.go"} {
		var content strings.Builder
		for index := range 30 {
			fmt.Fprintf(&content, "%s distinctive payload number %d\n", source, index)
		}
		if err := os.WriteFile(filepath.Join(repo, source), []byte(content.String()), 0600); err != nil {
			test.Fatal(err)
		}
	}
	git(test, repo, "add", ".")
	git(test, repo, "commit", "-qm", "Before renames")
	base := git(test, repo, "rev-parse", "HEAD")
	for oldPath, newPath := range map[string]string{"alpha-old.go": "alpha-new.go", "vendor/beta-old.go": "vendor/beta-new.go"} {
		git(test, repo, "mv", oldPath, newPath)
		content, err := os.ReadFile(filepath.Join(repo, newPath))
		if err != nil {
			test.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, newPath), append(content, []byte("One new line\n")...), 0600); err != nil {
			test.Fatal(err)
		}
	}
	git(test, repo, "add", ".")
	git(test, repo, "commit", "-qm", "After renames")
	head := git(test, repo, "rev-parse", "HEAD")
	test.Logf("global inventory: %s", git(test, repo, "diff", "--find-renames", "--name-status", base, head))
	test.Logf("scoped inventory: %s", git(test, repo, "diff", "--find-renames", "--name-status", base, head, "--", "alpha-old.go", "alpha-new.go"))
	input := Input{RepoDir: repo, Mode: "range", Resolution: diff.InputResolution{ResolvedBase: base, ResolvedHead: head}}
	prepared, err := PrepareInput(test.Context(), input)
	if err != nil {
		test.Fatalf("valid range must remain analyzable: %v", err)
	}
	for _, changed := range prepared.Diffs {
		if changed.IsRenamed || !changed.IsNew && !changed.IsDeleted {
			test.Fatalf("inventory status changed: %+v", changed)
		}
		if strings.HasPrefix(changed.NewPath, "vendor/") && changed.Diff != "" {
			test.Fatal("excluded diff was loaded")
		}
	}
}

func TestFileFindPreservesWhitespacePaths(test *testing.T) {
	for _, filePath := range []string{" leading.go", "trailing.go "} {
		test.Run(filePath, func(test *testing.T) {
			input := fixture(test)
			blob := git(test, input.RepoDir, "rev-parse", "HEAD:main.go")
			entries := git(test, input.RepoDir, "ls-tree", "HEAD")
			command := exec.Command("git", "mktree")
			command.Dir = input.RepoDir
			command.Stdin = strings.NewReader(entries + fmt.Sprintf("\n100644 blob %s\t%s\n", blob, filePath))
			tree, err := command.CombinedOutput()
			if err != nil {
				test.Fatalf("tree fixture: %s: %v", tree, err)
			}
			input.Resolution.ResolvedHead = git(test, input.RepoDir, "commit-tree", strings.TrimSpace(string(tree)), "-p", input.Resolution.ResolvedHead, "-m", "Add whitespace path")
			code, err := prepareCodeTools(test.Context(), input)
			if err != nil {
				test.Fatal(err)
			}
			arguments := map[string]any{"query_name": strings.TrimSpace(filePath)}
			observation, err := code.execute(test.Context(), "file_find", arguments)
			if err != nil {
				test.Fatal(err)
			}
			if observation.ReturnedContent != filePath {
				test.Fatalf("authorized path must preserve whitespace: got %q, want %q", observation.ReturnedContent, filePath)
			}
		})
	}
}

func TestInvalidUTF8PathIsMetadataOnly(test *testing.T) {
	name := "source-" + string([]byte{0xff}) + ".go"
	input := fixture(test)
	blob := git(test, input.RepoDir, "rev-parse", "HEAD:main.go")
	command := exec.Command("git", "mktree", "-z")
	command.Dir = input.RepoDir
	command.Stdin = strings.NewReader("100644 blob " + blob + "\t" + name + "\x00")
	tree, err := command.Output()
	if err != nil {
		test.Fatal(err)
	}
	input.Resolution.ResolvedHead = git(test, input.RepoDir, "commit-tree", strings.TrimSpace(string(tree)), "-p", input.Resolution.ResolvedHead, "-m", "Unaddressable file name")
	prepared, err := PrepareInput(test.Context(), input)
	if err != nil {
		test.Fatal(err)
	}
	code, err := prepareCodeTools(test.Context(), prepared)
	if err != nil {
		test.Fatal(err)
	}
	if code.Allows("new", name) {
		test.Fatal("invalid name is in tool scope")
	}
	for _, change := range code.scope {
		if change.NewPath == name && change.ExcludedReason != "" {
			return
		}
	}
	test.Fatal("missing excluded metadata")
}
