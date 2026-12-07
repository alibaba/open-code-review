// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"context"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/model"
)

type PatchInput struct {
	Target string
	Set    DiffSet
}

func LoadPatchInput(ctx context.Context, repo, target, filename string, runner *gitcmd.Runner) (*PatchInput, error) {
	raw, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("read review patch: %w", err)
	}
	diffs, err := validatePatch(ctx, repo, target, string(raw), runner)
	if err != nil {
		return nil, err
	}
	var patterns GitignorePatterns
	if len(diffs) > 0 {
		patterns, err = LoadGitignoreAtRef(ctx, repo, target, runner)
		if err != nil {
			return nil, err
		}
	}
	return &PatchInput{Target: target, Set: partitionDiffs(diffs, patterns)}, nil
}

var patchMetadata = regexp.MustCompile(`^(index [[:xdigit:]]+\.\.[[:xdigit:]]+( [0-7]{6})?|(old mode|new mode|new file mode|deleted file mode) [0-7]{6}|(dis)?similarity index (100|[0-9]{1,2})%)$`)

func validatePatch(ctx context.Context, repo, target, raw string, runner *gitcmd.Runner) ([]model.Diff, error) {
	if raw == "" {
		return nil, nil
	}
	if !strings.HasSuffix(raw, "\n") || strings.ContainsRune(raw, 0) {
		return nil, fmt.Errorf("review patch: incomplete or invalid input")
	}
	lines := strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	var diffs []model.Diff
	seen := make(map[string]bool)
	for len(lines) > 0 {
		if !strings.HasPrefix(lines[0], "diff --git ") {
			return nil, fmt.Errorf("review patch: expected a Git unified diff file header")
		}
		n := slices.IndexFunc(lines[1:], func(line string) bool { return strings.HasPrefix(line, "diff --git ") }) + 1
		if n == 0 {
			n = len(lines)
		}
		d, err := validatePatchSection(ctx, repo, target, lines[:n], runner)
		if err != nil {
			return nil, fmt.Errorf("review patch (%s): %w", lines[0], err)
		}
		path := d.NewPath
		if d.IsDeleted {
			path = d.OldPath
		}
		if seen[path] {
			return nil, fmt.Errorf("review patch: duplicate file section for %q", path)
		}
		seen[path] = true
		diffs = append(diffs, d)
		lines = lines[n:]
	}
	return diffs, nil
}

func validatePatchSection(ctx context.Context, repo, target string, section []string, runner *gitcmd.Runner) (model.Diff, error) {
	d := model.Diff{Diff: strings.Join(section, "\n")}
	oldPath, newPath, ok := parseDiffHeaderLine(section[0])
	if !ok {
		return d, fmt.Errorf("invalid file header")
	}
	body := section[1:]
	var movedFrom, movedTo, moveKind string
	metadata := make(map[string]string)
	var binaryMarker string
	for len(body) > 0 && !strings.HasPrefix(body[0], "--- ") {
		line := body[0]
		kind, value, _ := strings.Cut(line, " ")
		switch {
		case patchMetadata.MatchString(line):
			key := kind
			if kind != "index" {
				key, value = line[:strings.LastIndexByte(line, ' ')], line[strings.LastIndexByte(line, ' ')+1:]
			}
			if metadata[key] != "" {
				return d, fmt.Errorf("duplicate %s header", key)
			}
			metadata[key] = value
		case kind == "rename" || kind == "copy":
			side, name, _ := strings.Cut(value, " ")
			if moveKind != "" && moveKind != kind {
				return d, fmt.Errorf("inconsistent rename or copy headers")
			}
			moveKind = kind
			name = unquoteRenamePath(name)
			switch {
			case side == "from" && movedFrom == "":
				movedFrom = name
			case side == "to" && movedTo == "":
				movedTo = name
			default:
				return d, fmt.Errorf("invalid rename or copy header")
			}
		case binaryRe.MatchString(line) && strings.HasSuffix(line, " differ") && len(body) == 1:
			binaryMarker = strings.TrimSuffix(strings.TrimPrefix(line, "Binary files "), " differ")
			d.IsBinary = true
		default:
			return d, fmt.Errorf("unsupported or invalid file section")
		}
		body = body[1:]
	}
	d.IsNew = metadata["new file mode"] != ""
	d.IsDeleted = metadata["deleted file mode"] != ""
	oldMode, newMode := metadata["old mode"], metadata["new mode"]
	if (oldMode == "") != (newMode == "") || (oldMode != "" && (oldMode == newMode || d.IsNew || d.IsDeleted)) {
		return d, fmt.Errorf("inconsistent file mode headers")
	}
	if moveKind != "" {
		if movedFrom == "" || movedTo == "" || movedFrom == movedTo || d.IsNew || d.IsDeleted ||
			((movedFrom != oldPath || movedTo != newPath) && section[0] != "diff --git a/"+movedFrom+" b/"+movedTo) {
			return d, fmt.Errorf("inconsistent rename or copy paths")
		}
		oldPath, newPath = movedFrom, movedTo
		d.IsRenamed = moveKind == "rename"
	} else if oldPath != newPath {
		return d, fmt.Errorf("file header paths differ without a rename or copy")
	}
	if !validPatchPath(oldPath) || !validPatchPath(newPath) || (d.IsNew && d.IsDeleted) {
		return d, fmt.Errorf("invalid file paths or modes")
	}
	d.OldPath, d.NewPath = oldPath, newPath
	if len(body) > 0 {
		if len(body) < 3 {
			return d, fmt.Errorf("expected paired file markers and a hunk")
		}
		oldMarker, newMarker := "a/"+oldPath, "b/"+newPath
		if d.IsNew || body[0] == "--- /dev/null" {
			d.IsNew, oldMarker = true, "/dev/null"
		}
		if d.IsDeleted || body[1] == "+++ /dev/null" {
			d.IsDeleted, newMarker = true, "/dev/null"
		}
		if (d.IsNew && d.IsDeleted) || (moveKind != "" && (d.IsNew || d.IsDeleted)) ||
			!matchPatchMarker(body[0], "--- ", oldMarker) || !matchPatchMarker(body[1], "+++ ", newMarker) {
			return d, fmt.Errorf("file markers do not match the file header")
		}
		body = body[2:]
	} else if !d.IsBinary && !d.IsNew && !d.IsDeleted && newMode == "" && moveKind == "" {
		return d, fmt.Errorf("file section has no changes")
	}
	if d.IsBinary {
		oldMarker, newMarker := "a/"+oldPath, "b/"+newPath
		if d.IsNew {
			oldMarker = "/dev/null"
		}
		if d.IsDeleted {
			newMarker = "/dev/null"
		}
		match := false
		for i := range binaryMarker {
			if strings.HasPrefix(binaryMarker[i:], " and ") && matchPatchMarker(binaryMarker[:i], "", oldMarker) && matchPatchMarker(binaryMarker[i+5:], "", newMarker) {
				match = true
				break
			}
		}
		if !match {
			return d, fmt.Errorf("binary paths do not match the file header")
		}
	}
	entry, err := runner.Output(ctx, repo, "--literal-pathspecs", "ls-tree", "-z", target, "--", newPath)
	if err != nil {
		return d, fmt.Errorf("look up target path: %w", err)
	}
	if d.IsDeleted {
		if len(entry) != 0 {
			return d, fmt.Errorf("deleted path is still present in target commit")
		}
		d.NewPath = "/dev/null"
	} else {
		if len(entry) == 0 {
			return d, fmt.Errorf("file is absent from target commit")
		}
		if !d.IsBinary {
			blob, err := runner.Output(ctx, repo, "cat-file", "blob", target+":"+newPath)
			if err != nil {
				return d, fmt.Errorf("read target file: %w", err)
			}
			d.NewFileContent = string(blob)
			if d.IsNew && len(body) == 0 && len(blob) != 0 {
				return d, fmt.Errorf("non-empty new file has no hunks")
			}
		}
	}
	err = validatePatchHunks(&d, body)
	return d, err
}

func validPatchPath(path string) bool {
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") || strings.ContainsRune(part, 0) {
			return false
		}
	}
	return true
}

func matchPatchMarker(line, prefix, path string) bool {
	value, ok := strings.CutPrefix(line, prefix)
	if !ok {
		return false
	}
	value = strings.TrimSuffix(value, "\t")
	if strings.HasPrefix(value, `"`) {
		name, rest, ok := unquoteGitPath(value)
		return ok && rest == "" && name == path
	}
	return value == path
}

func validatePatchHunks(d *model.Diff, lines []string) error {
	target := strings.Split(d.NewFileContent, "\n")
	targetLines := len(target)
	if target[targetLines-1] == "" {
		targetLines--
	}
	oldEnd, newEnd := 0, 0
	oldEOF := false
	for len(lines) > 0 {
		header := lines[0]
		match := hunkHeaderRe.FindStringSubmatch(header)
		if match == nil || (len(header) > len(match[0]) && header[len(match[0])] != ' ') {
			return fmt.Errorf("expected a unified diff hunk header")
		}
		h, _ := hunkHeader(header)
		for _, field := range match[1:] {
			if field != "" {
				if _, err := strconv.Atoi(field); err != nil {
					return fmt.Errorf("invalid coordinates in %s", header)
				}
			}
		}
		old, new := h.OldStart, h.NewStart
		if h.OldCount > 0 {
			old--
		}
		if h.NewCount > 0 {
			new--
		}
		if old < oldEnd || new < newEnd || new > targetLines || h.NewCount > targetLines-new || h.OldCount > len(lines)-1 || h.OldCount > math.MaxInt-old ||
			(d.IsNew && (old != 0 || h.OldCount != 0)) || (d.IsDeleted && (new != 0 || h.NewCount != 0)) {
			return fmt.Errorf("invalid coordinates in %s", header)
		}
		oldEnd, newEnd = old+h.OldCount, new+h.NewCount
		lines = lines[1:]
		changed := false
		for old < oldEnd || new < newEnd {
			if len(lines) == 0 || len(lines[0]) == 0 {
				return fmt.Errorf("incomplete hunk %s", header)
			}
			line := lines[0]
			lines = lines[1:]
			missingLF := len(lines) > 0 && lines[0] == `\ No newline at end of file`
			if missingLF {
				lines = lines[1:]
			}
			switch line[0] {
			case ' ', '+', '-':
			default:
				return fmt.Errorf("invalid line in hunk %s", header)
			}
			if line[0] != '-' {
				if new >= newEnd {
					return fmt.Errorf("new-side line count does not match %s", header)
				}
				if target[new] != line[1:] || missingLF != (new == len(target)-1) {
					return fmt.Errorf("target content differs at line %d (%s)", new+1, header)
				}
				new++
			}
			if line[0] != '+' {
				if old >= oldEnd || oldEOF {
					return fmt.Errorf("invalid old-side line in %s", header)
				}
				oldEOF = missingLF
				old++
			}
			switch line[0] {
			case '+':
				d.Insertions++
				changed = true
			case '-':
				d.Deletions++
				changed = true
			}
		}
		if !changed {
			return fmt.Errorf("hunk has no changes: %s", header)
		}
	}
	return nil
}
