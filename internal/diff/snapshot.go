// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/encoding"
	"golang.org/x/text/transform"

	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/pathutil"
)

var ErrWorkspaceSnapshot = errors.New("could not capture the workspace snapshot")

const legacyLiveUntrackedLimit = 64 << 20

type WorkspaceSnapshot struct {
	Base              InputResolution
	Head              string
	Runner            *gitcmd.Runner
	Omitted           model.SnapshotOmissions
	diffs             DiffSet
	excludedUntracked []model.Diff
	liveParent        *liveParentInput
	gitPatchParent    bool
	directory         string
}

type liveParentInput struct {
	trackedTree string
	diffs       []model.Diff
	additions   map[string]model.Diff
	unverified  []string
}

func (snapshot *WorkspaceSnapshot) UnverifiedParentPaths() []string {
	if snapshot.liveParent == nil {
		return nil
	}
	return snapshot.liveParent.unverified
}

func (snapshot *WorkspaceSnapshot) Diffs() []model.Diff {
	return slices.Clone(snapshot.diffs.Included)
}

func (snapshot *WorkspaceSnapshot) PreviewDiffs() DiffSet {
	set := snapshot.diffs
	set.Included = snapshot.Diffs()
	set.Excluded = slices.Clone(set.Excluded)
	return set
}

func (snapshot *WorkspaceSnapshot) UseHistoricalSnapshotParent() {
	snapshot.gitPatchParent = true
}

func (snapshot *WorkspaceSnapshot) ReusableParentDiff(change model.Diff) (model.Diff, bool) {
	if snapshot != nil && snapshot.liveParent != nil && change.IsNew {
		if addition, ok := snapshot.liveParent.additions[change.NewPath]; ok {
			return addition, change.WorkspaceRegularAddition && additionBody(addition.Diff) == additionBody(change.Diff)
		}
	}
	if snapshot != nil && (snapshot.gitPatchParent || snapshot.liveParent != nil) {
		change.WorkspaceRegularAddition = false
	}
	return change, true
}

func additionBody(patch string) string {
	_, hunk, _ := strings.Cut(patch, "\n@@ ")
	_, body, _ := strings.Cut(hunk, "\n")
	return strings.TrimSuffix(strings.TrimRight(body, "\n"), "\n\\ No newline at end of file")
}

func (snapshot *WorkspaceSnapshot) ParentDiffs(changes []model.Diff) []model.Diff {
	if snapshot.liveParent != nil {
		return slices.Clone(snapshot.liveParent.diffs)
	}
	if snapshot.gitPatchParent {
		for index := range changes {
			changes[index].WorkspaceRegularAddition = false
		}
	}
	return changes
}

func (snapshot *WorkspaceSnapshot) Patches() []model.Diff {
	var changes []model.Diff
	snapshot.diffs.ForEachInOrder(func(change model.Diff, _ model.ExcludeReason) {
		changes = append(changes, change)
	})
	return append(changes, snapshot.excludedUntracked...)
}

func (snapshot *WorkspaceSnapshot) Close() error { return os.RemoveAll(snapshot.directory) }

func CaptureWorkspace(ctx context.Context, repo string, base InputResolution, runner *gitcmd.Runner) (*WorkspaceSnapshot, error) {
	return captureWorkspace(ctx, repo, base, runner, nil, false)
}

func CaptureWorkspacePreview(ctx context.Context, repo string, base InputResolution, runner *gitcmd.Runner) (*WorkspaceSnapshot, error) {
	return captureWorkspace(ctx, repo, base, runner, nil, true)
}

func CaptureWorkspaceForLiveParent(ctx context.Context, repo string, base InputResolution, runner *gitcmd.Runner) (*WorkspaceSnapshot, error) {
	return captureWorkspace(ctx, repo, base, runner, &liveParentInput{}, false)
}

func captureWorkspace(ctx context.Context, repo string, base InputResolution, runner *gitcmd.Runner, liveParent *liveParentInput, preview bool) (*WorkspaceSnapshot, error) {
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
	snapshot := &WorkspaceSnapshot{Base: base, directory: directory, liveParent: liveParent}
	snapshot.Runner, err = reader.WithSnapshotStorage(ctx, directory)
	if err == nil {
		err = snapshot.capture(ctx, repo, preview)
	}
	if err != nil {
		return nil, errors.Join(ErrWorkspaceSnapshot, err, snapshot.Close())
	}
	return snapshot, nil
}

func (snapshot *WorkspaceSnapshot) capture(ctx context.Context, repo string, preview bool) error {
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
		metadata, name, ok := bytes.Cut(indexEntry, []byte{'\t'})
		if bytes.HasPrefix(metadata, []byte("160000 ")) {
			return fmt.Errorf("cannot capture submodule %q", name)
		}
		if !ordinary || !ok || !bytes.HasSuffix(metadata, []byte(" 0")) {
			return fmt.Errorf("unsupported workspace index entry %q (check for conflicts, skip-worktree or assume-unchanged flags)", name)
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
	if parent := snapshot.liveParent; parent != nil {
		tracked, err := runner.Output(ctx, repo, "write-tree")
		if err != nil {
			return err
		}
		parent.trackedTree = strings.TrimSpace(string(tracked))
	}
	trackedTree, tree, excluded, err := snapshot.captureAdditions(ctx, repo, base, untracked, preview)
	if err != nil {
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
	if snapshot.liveParent != nil {
		if err := snapshot.loadLiveParent(ctx, repo, base, untracked); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(filepath.Join(snapshot.directory, "untracked")); err != nil {
		return err
	}
	return snapshot.loadDiffs(ctx, repo, base, trackedTree, tree, excluded)
}

func (snapshot *WorkspaceSnapshot) captureAdditions(ctx context.Context, repo, base string, untracked []byte, preview bool) (string, string, []model.Diff, error) {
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
	nestedRepos := make(map[string]bool)
	for name := range strings.SplitSeq(string(untracked), "\x00") {
		if name == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return "", "", nil, err
		}
		entry, nested := strings.CutSuffix(name, "/")
		path := filepath.FromSlash(entry)
		if !filepath.IsLocal(path) {
			return "", "", nil, fmt.Errorf("invalid untracked workspace path %q", name)
		}
		info, err := root.Lstat(path)
		if err != nil {
			return "", "", nil, err
		}
		if nested {
			if !info.IsDir() {
				return "", "", nil, fmt.Errorf("nested repository changed during capture: %q", entry)
			}
			if basePaths[entry] {
				return "", "", nil, fmt.Errorf("nested repository replaces a base path: %q", entry)
			}
			nestedRepos[entry] = true
			continue
		}
		attributes := filepath.Base(path) == ".gitattributes"
		switch {
		case !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0:
			err = errors.New("unsupported untracked workspace entry")
		case info.Mode().IsRegular() && info.Size() > model.MaxUntrackedFileBytes:
			err = errWorkspaceFileTooLarge
		case preview && !basePaths[name] && !attributes && isProviderDirExcluded(name):
			continue
		default:
			err = stageUntracked(root, destination, directories, path, info)
		}
		if err != nil {
			if err == errWorkspaceFileTooLarge && !basePaths[name] && !attributes {
				if snapshot.Omitted == nil {
					snapshot.Omitted = make(model.SnapshotOmissions)
				}
				snapshot.Omitted[name] = true
				if snapshot.liveParent != nil && info.Size() <= legacyLiveUntrackedLimit && !isProviderDirExcluded(name) {
					snapshot.liveParent.unverified = append(snapshot.liveParent.unverified, name)
				}
				continue
			}
			return "", "", nil, fmt.Errorf("capture untracked file %q: %w", name, err)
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
	if (len(snapshot.Omitted) > 0 || len(nestedRepos) > 0) && !snapshot.Base.BaseIsEmpty {
		dirs, err := runner.Output(ctx, repo, "ls-tree", "-rdz", "--name-only", "--end-of-options", base)
		if err != nil {
			return "", "", nil, err
		}
		for dir := range bytes.SplitSeq(dirs, []byte{0}) {
			if nestedRepos[string(dir)] {
				return "", "", nil, fmt.Errorf("nested repository replaces a base path: %q", dir)
			}
			if snapshot.Omitted[string(dir)] {
				return "", "", nil, fmt.Errorf("capture untracked file %q: %w", dir, errWorkspaceFileTooLarge)
			}
		}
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

func stageUntracked(root, destination *os.Root, directories map[string]bool, path string, info os.FileInfo) error {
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
	file, err := openUntrackedFile(root, path, info)
	if err != nil {
		return err
	}
	copyFile, err := destination.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600|info.Mode().Perm()&0100)
	if err != nil {
		return errors.Join(err, file.Close())
	}
	copyErr := copyBounded(copyFile, file, model.MaxUntrackedFileBytes)
	if err := errors.Join(copyFile.Close(), file.Close()); err != nil {
		return errors.Join(copyErr, err)
	}
	if copyErr == errWorkspaceFileTooLarge {
		if err := destination.Remove(path); err != nil {
			return errors.Join(copyErr, err)
		}
	}
	return copyErr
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
	if err != nil {
		return err
	}
	if written > limit {
		return errWorkspaceFileTooLarge
	}
	return nil
}

func (snapshot *WorkspaceSnapshot) treePatch(ctx context.Context, repo, old, next, renameMode string, paths ...string) ([]byte, error) {
	runner := snapshot.Runner.WithAttributeSource(snapshot.Head)
	args := []string{"-c", "core.quotepath=false", "diff", "--no-ext-diff", "--no-textconv", renameMode, "--src-prefix=a/", "--dst-prefix=b/", "--no-color", fmt.Sprintf("-U%d", DiffContextLines), "--end-of-options", old, next, "--"}
	return runner.Output(ctx, repo, append(args, paths...)...)
}

func (snapshot *WorkspaceSnapshot) loadLiveParent(ctx context.Context, repo, base string, untracked []byte) error {
	parent := snapshot.liveParent
	tracked, err := snapshot.treePatch(ctx, repo, base, parent.trackedTree, "--find-renames")
	if err != nil {
		return err
	}
	changes := ParsePatch(string(tracked))
	trackedCount := len(changes)
	parent.additions = make(map[string]model.Diff)
	stage := filepath.Join(snapshot.directory, "untracked")
	for name := range strings.SplitSeq(string(untracked), "\x00") {
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == "" || strings.HasSuffix(name, "/") || isProviderDirExcluded(name) {
			continue
		}
		if last := len(changes) - 1; last >= 0 {
			changes[last].Diff = strings.TrimSuffix(changes[last].Diff, "\n")
		}
		if snapshot.Omitted[name] {
			changes = append(changes, model.Diff{OldPath: name, NewPath: name, IsNew: true})
			continue
		}
		var patch string
		if strings.Contains(name, "\n") || strings.HasSuffix(name, "\r") {
			quoted, err := snapshot.treePatch(ctx, repo, parent.trackedTree, snapshot.Head, "--no-renames", ":(top,literal)"+name)
			if err != nil {
				return err
			}
			patch = string(quoted)
		} else {
			content, err := readWorkspaceFileForDiffWithLimit(stage, name, model.MaxUntrackedFileBytes)
			if err != nil {
				return err
			}
			patch = legacyUntrackedFilePatch(name, content)
		}
		added := parsePatch(patch, "\n\n")
		changes = append(changes, added...)
	}
	for index, change := range changes {
		if change.IsDeleted {
			changes[index].NewPath = "/dev/null"
		} else if index >= trackedCount && change.IsNew {
			parent.additions[change.NewPath] = change
		}
	}
	parent.diffs = partitionDiffs(changes, GitignorePatterns{}).Included
	return ctx.Err()
}

func (snapshot *WorkspaceSnapshot) loadDiffs(ctx context.Context, repo, base, trackedTree, tree string, excluded []model.Diff) error {
	readChanges := func(old, next, renameMode string, paths ...string) ([]model.Diff, error) {
		patch, err := snapshot.treePatch(ctx, repo, old, next, renameMode, paths...)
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
	snapshot.excludedUntracked = excluded
	snapshot.diffs = partitionDiffs(changes, GitignorePatterns{})
	for _, name := range slices.Sorted(maps.Keys(snapshot.Omitted)) {
		snapshot.diffs.Included = append(snapshot.diffs.Included, model.Diff{NewPath: name, OldPath: name, IsNew: true})
	}
	for index := range snapshot.diffs.Excluded {
		snapshot.diffs.Excluded[index].Diff = ""
	}
	var edits []*model.Diff
	for index := range snapshot.diffs.Included {
		change := &snapshot.diffs.Included[index]
		if change.IsNew && !change.IsBinary {
			_, headers, _ := strings.Cut(change.Diff, "\n")
			mode, _, _ := strings.Cut(headers, "\n")
			change.WorkspaceRegularAddition = mode == "new file mode 100644" || mode == "new file mode 100755"
		}
		if change.IsDeleted {
			change.NewPath = "/dev/null"
		}
		checkDiffUTF8(change)
		if !change.IsNew && !change.IsDeleted && !change.IsBinary && !change.InvalidUTF8 {
			edits = append(edits, change)
		}
	}
	if len(edits) == 0 {
		return ctx.Err()
	}
	// Edits can hide invalid bytes outside the patch. Validate the frozen
	// blobs in one pass without retaining their contents before selection.
	var requests bytes.Buffer
	for _, edit := range edits {
		requests.WriteString(snapshot.Head + ":" + edit.NewPath)
		requests.WriteByte(0)
	}
	return snapshot.Runner.StreamWithInput(ctx, repo, &requests, func(source io.Reader) error {
		r := bufio.NewReader(source)
		for _, edit := range edits {
			valid, err := readBatchBlobUTF8(r)
			if err != nil {
				return err
			}
			if !valid {
				edit.InvalidUTF8 = true
				edit.Diff = ""
			}
		}
		return nil
	}, "cat-file", "--batch=%(objecttype) %(objectsize)", "-z")
}

func readBatchBlobUTF8(r *bufio.Reader) (bool, error) {
	header, err := r.ReadSlice('\n')
	if err != nil {
		return false, err
	}
	sizeText, blob := strings.CutPrefix(string(header[:len(header)-1]), "blob ")
	size, err := strconv.ParseInt(sizeText, 10, 64)
	if !blob || err != nil || size < 0 {
		return false, gitcmd.ErrAnalysisGitRead
	}
	body := &io.LimitedReader{R: r, N: size}
	_, err = io.Copy(io.Discard, transform.NewReader(body, encoding.UTF8Validator))
	valid := err == nil
	if errors.Is(err, encoding.ErrInvalidUTF8) {
		// Drain the rest of this blob so the next header stays aligned.
		_, err = io.Copy(io.Discard, body)
	}
	if err != nil {
		return false, err
	}
	if body.N != 0 {
		return false, io.ErrUnexpectedEOF
	}
	separator, err := r.ReadByte()
	if err != nil || separator != '\n' {
		return false, gitcmd.ErrAnalysisGitRead
	}
	return valid, nil
}

func (snapshot *WorkspaceSnapshot) LoadSelectedContent(ctx context.Context, repo string, changes []model.Diff) error {
	for index := range changes {
		change := &changes[index]
		if change.IsDeleted || change.IsBinary || IsHeaderOnly(change.Diff) {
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
		change.NewFileContent = content.String()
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
				old.NewMode = change.NewMode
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
