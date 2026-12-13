// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/pathutil"
)

var ErrWorkspaceSnapshot = errors.New("could not capture the workspace snapshot")

type WorkspaceSnapshot struct {
	Base             InputResolution
	Head             string
	Runner           *gitcmd.Runner
	redactor         *Redactor
	redactionSummary RedactionSummary
	diffs            DiffSet
	directory        string
}

func (snapshot *WorkspaceSnapshot) Diffs() []model.Diff { return slices.Clone(snapshot.diffs.Included) }

func (snapshot *WorkspaceSnapshot) RedactionSummary() RedactionSummary {
	return snapshot.redactionSummary
}

func (snapshot *WorkspaceSnapshot) SetRedactor(redactor *Redactor) {
	snapshot.redactor = redactor
	snapshot.redactionSummary = redactor.ApplyDiffs(snapshot.diffs.Included)
	snapshot.diffs = repartitionDroppedFiles(snapshot.diffs, snapshot.redactionSummary)
}

func (snapshot *WorkspaceSnapshot) Patches() []model.Diff {
	var changes []model.Diff
	snapshot.diffs.ForEachInOrder(func(change model.Diff, _ model.ExcludeReason) {
		changes = append(changes, change)
	})
	return changes
}

func (snapshot *WorkspaceSnapshot) Close() error { return os.RemoveAll(snapshot.directory) }

func CaptureWorkspace(ctx context.Context, repo string, base InputResolution, runner *gitcmd.Runner) (*WorkspaceSnapshot, error) {
	return CaptureWorkspaceWithRedactor(ctx, repo, base, runner, nil)
}

func CaptureWorkspaceWithRedactor(ctx context.Context, repo string, base InputResolution, runner *gitcmd.Runner, redactor *Redactor) (*WorkspaceSnapshot, error) {
	if _, err := NewWorkspaceProviderWithBase(repo, base, runner).ResolveWorkspaceComparison(ctx); err != nil {
		return nil, err
	}
	reader, err := runner.ForAnalysis(ctx, repo)
	if err != nil {
		return nil, err
	}
	reader = reader.WithoutLazyFetch()
	parent, err := pathutil.CanonicalPath(os.TempDir())
	if err != nil {
		return nil, err
	}
	root, err := pathutil.CanonicalPath(repo)
	if err != nil {
		return nil, err
	}
	if pathutil.WithinBase(root, parent) {
		return nil, fmt.Errorf("%w: temporary directory is inside the workspace", ErrWorkspaceSnapshot)
	}
	directory, err := os.MkdirTemp(parent, "ocr-workspace-*")
	if err != nil {
		return nil, err
	}
	snapshot := &WorkspaceSnapshot{Base: base, redactor: redactor, directory: directory}
	snapshot.Runner, err = reader.WithSnapshotStorage(ctx, directory)
	if err == nil {
		err = snapshot.capture(ctx, repo)
	}
	if err != nil {
		return nil, errors.Join(ErrWorkspaceSnapshot, err, snapshot.Close())
	}
	return snapshot, nil
}

func (snapshot *WorkspaceSnapshot) capture(ctx context.Context, repo string) error {
	runner := snapshot.Runner
	tracked, err := runner.Output(ctx, repo, "ls-files", "--stage", "--sparse", "-v", "-z")
	if err != nil {
		return err
	}
	for entry := range bytes.SplitSeq(tracked, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		indexEntry, ordinary := bytes.CutPrefix(entry, []byte("H "))
		metadata, _, ok := bytes.Cut(indexEntry, []byte{'\t'})
		if !ordinary || !ok || !bytes.HasSuffix(metadata, []byte(" 0")) || bytes.HasPrefix(metadata, []byte("160000 ")) {
			return fmt.Errorf("unsupported workspace index entry")
		}
	}
	untracked, err := runner.Output(ctx, repo, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return err
	}
	if _, err := runner.Output(ctx, repo, "add", "-u"); err != nil {
		return err
	}
	base := snapshot.Base.ResolvedBase
	if snapshot.Base.BaseIsEmpty {
		empty, err := runner.Output(ctx, repo, "hash-object", "-w", "-t", "tree", "--stdin")
		if err != nil {
			return err
		}
		base = strings.TrimSpace(string(empty))
	}
	trackedTree, tree, excluded, err := snapshot.captureAdditions(ctx, repo, base, untracked)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(snapshot.directory, "untracked")); err != nil {
		return err
	}
	args := []string{"commit-tree", tree, "-m", "Workspace snapshot"}
	if !snapshot.Base.BaseIsEmpty {
		args = append(args, "-p", snapshot.Base.ResolvedBase)
	}
	head, err := snapshot.Runner.Output(ctx, repo, args...)
	if err != nil {
		return err
	}
	snapshot.Head = strings.TrimSpace(string(head))
	return snapshot.loadDiffs(ctx, repo, base, trackedTree, tree, excluded)
}

func (snapshot *WorkspaceSnapshot) captureAdditions(ctx context.Context, repo, base string, untracked []byte) (string, string, []model.Diff, error) {
	runner := snapshot.Runner
	stage := filepath.Join(snapshot.directory, "untracked")
	writeTree := func(paths *bytes.Buffer) (string, error) {
		if paths.Len() != 0 {
			if _, err := runner.OutputWithInput(ctx, repo, paths, "--work-tree="+stage, "update-index", "--add", "-z", "--stdin"); err != nil {
				return "", err
			}
		}
		tree, err := runner.Output(ctx, repo, "write-tree")
		return strings.TrimSpace(string(tree)), err
	}
	var restored, added bytes.Buffer
	if len(untracked) == 0 {
		tree, err := writeTree(&restored)
		return tree, tree, nil, err
	}
	removed, err := runner.Output(ctx, repo, "diff", "--cached", "--no-renames", "--diff-filter=D", "--name-only", "-z", "--end-of-options", base, "--")
	if err != nil {
		return "", "", nil, err
	}
	basePaths := map[string]bool{}
	for name := range strings.SplitSeq(string(removed), "\x00") {
		basePaths[name] = true
	}
	if err := os.Mkdir(stage, 0700); err != nil {
		return "", "", nil, err
	}
	destination, err := os.OpenRoot(stage)
	if err != nil {
		return "", "", nil, err
	}
	defer destination.Close()
	directories := map[string]bool{".": true}
	root, err := os.OpenRoot(repo)
	if err != nil {
		return "", "", nil, err
	}
	defer root.Close()
	var excluded []model.Diff
	for name := range strings.SplitSeq(string(untracked), "\x00") {
		if name == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return "", "", nil, err
		}
		if err := stageUntracked(root, destination, directories, name, maxUntrackedFileSize); err != nil {
			return "", "", nil, err
		}
		paths := &added
		if basePaths[name] {
			paths = &restored
		} else if isProviderDirExcluded(name) {
			excluded = append(excluded, model.Diff{OldPath: name, NewPath: name, IsNew: true})
		}
		paths.WriteString(name)
		paths.WriteByte(0)
	}
	trackedTree, err := writeTree(&restored)
	if err != nil || added.Len() == 0 {
		return trackedTree, trackedTree, nil, err
	}
	tree, err := writeTree(&added)
	return trackedTree, tree, excluded, err
}

func makeStageDirectory(destination *os.Root, directories map[string]bool, path string) error {
	if directories[path] {
		return nil
	}
	if err := makeStageDirectory(destination, directories, filepath.Dir(path)); err != nil {
		return err
	}
	if err := destination.Mkdir(path, 0700); err != nil {
		return err
	}
	directories[path] = true
	return nil
}

func stageUntracked(root, destination *os.Root, directories map[string]bool, name string, limit int64) error {
	path := filepath.FromSlash(name)
	if !filepath.IsLocal(path) {
		return fmt.Errorf("invalid untracked workspace path")
	}
	info, err := root.Lstat(path)
	if err != nil {
		return err
	}
	if err := makeStageDirectory(destination, directories, filepath.Dir(path)); err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		link, err := root.Readlink(path)
		if err != nil {
			return err
		}
		return destination.Symlink(link, path)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("unsupported untracked workspace entry")
	}
	if info.Size() > limit {
		return errWorkspaceFileTooLarge
	}
	file, err := openUntrackedFile(root, path, info)
	if err != nil {
		return err
	}
	defer file.Close()
	copyFile, err := destination.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600|info.Mode().Perm()&0100)
	if err != nil {
		return err
	}
	return errors.Join(copyBounded(copyFile, file, limit), copyFile.Close())
}

func openUntrackedFile(root *os.Root, path string, expected os.FileInfo) (*os.File, error) {
	file, err := root.OpenFile(path, os.O_RDONLY|nonblockingOpenFlag, 0)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(expected, opened) {
		return nil, errors.Join(errors.New("untracked file changed during capture"), err, file.Close())
	}
	return file, nil
}

func copyBounded(destination io.Writer, source io.Reader, limit int64) error {
	written, err := io.Copy(destination, io.LimitReader(source, limit+1))
	if written > limit {
		return errWorkspaceFileTooLarge
	}
	return err
}

func (snapshot *WorkspaceSnapshot) loadDiffs(ctx context.Context, repo, base, trackedTree, tree string, excluded []model.Diff) error {
	runner := snapshot.Runner.WithAttributeSource(snapshot.Head)
	readChanges := func(old, next, renameMode string, paths ...string) ([]model.Diff, error) {
		args := []string{"-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", renameMode, "--src-prefix=a/", "--dst-prefix=b/", "--no-color", fmt.Sprintf("-U%d", DiffContextLines), "--end-of-options", old, next, "--"}
		patch, err := runner.Output(ctx, repo, append(args, paths...)...)
		if err != nil {
			return nil, err
		}
		return mergeTypeChanges(ParsePatch(string(patch))), nil
	}
	changes, err := readChanges(base, trackedTree, "--find-renames")
	if err != nil {
		return err
	}
	if trackedTree != tree {
		var paths []string
		for _, prefix := range providerDirIgnoreDirs {
			paths = append(paths, ":(top,exclude,literal)"+strings.TrimSuffix(prefix, "/"))
		}
		added, err := readChanges(trackedTree, tree, "--no-renames", paths...)
		if err != nil {
			return err
		}
		changes = append(changes, added...)
	}
	snapshot.redactionSummary = snapshot.redactor.ApplyDiffs(changes)
	snapshot.diffs = partitionDiffs(append(changes, excluded...), GitignorePatterns{}, snapshot.redactionSummary)
	for index := range snapshot.diffs.Excluded {
		snapshot.diffs.Excluded[index].Diff = ""
	}
	for index := range snapshot.diffs.Included {
		change := &snapshot.diffs.Included[index]
		if change.IsDeleted {
			change.NewPath = "/dev/null"
		}
	}
	return ctx.Err()
}

func (snapshot *WorkspaceSnapshot) LoadSelectedContent(ctx context.Context, repo string, changes []model.Diff) error {
	for index := range changes {
		change := &changes[index]
		if change.IsDeleted || change.IsBinary {
			continue
		}
		var content strings.Builder
		err := snapshot.Runner.Stream(ctx, repo, func(source io.Reader) error {
			_, err := io.Copy(&content, source)
			return err
		}, "cat-file", "blob", "--end-of-options", snapshot.Head+":"+change.NewPath)
		if err != nil {
			return err
		}
		change.NewFileContent = snapshot.redactor.RedactContent(change.NewPath, content.String())
	}
	return ctx.Err()
}

func mergeTypeChanges(changes []model.Diff) []model.Diff {
	result := changes[:0]
	for _, change := range changes {
		if change.IsNew && len(result) > 0 {
			old := &result[len(result)-1]
			if old.IsDeleted && old.OldPath == change.NewPath {
				old.IsDeleted = false
				old.Diff += "\n" + change.Diff
				old.Insertions = change.Insertions
				old.IsBinary = old.IsBinary || change.IsBinary
				continue
			}
		}
		result = append(result, change)
	}
	return result
}
