// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package rules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/alibaba/open-code-review/internal/gitcmd"
)

const maxRuleFileSize = 512 * 1024

func (c *composedResolver) WithWorkspaceSnapshot(ctx context.Context, head string, runner *gitcmd.Runner) (LoadedResolver, *FileFilter, error) {
	system := *c.system
	system.ref, system.runner = head, runner
	bound := *c
	bound.system = &system
	read := snapshotRules{repo: system.repoDir, head: head, runner: runner}
	data, err := read.file(ctx, ".opencodereview/rule.json", false)
	switch {
	case errors.Is(err, fs.ErrNotExist) && c.project == nil:
		bound.project = nil
	case err != nil:
		return nil, nil, fmt.Errorf("read project rule from workspace snapshot: %w", err)
	default:
		var project ProjectRule
		if err := json.Unmarshal(data, &project); err != nil {
			return nil, nil, fmt.Errorf("unmarshal snapshot project rule: %w", err)
		}
		for index := range project.Rules {
			entry := &project.Rules[index]
			if looksLikeFilePath(entry.Rule) {
				content, err := read.file(ctx, entry.Rule, true)
				if err != nil {
					return nil, nil, fmt.Errorf("read snapshot project rule %q: %w", entry.Rule, err)
				}
				entry.Rule = strings.TrimRight(string(content), "\n")
			}
		}
		bound.project = &project
	}
	bound.redactRules = buildRedactRules(bound.custom, bound.project, bound.global)
	return &bound, buildFileFilter(bound.custom, bound.project, bound.global), nil
}

type snapshotRules struct {
	repo, head string
	runner     *gitcmd.Runner
}

func (s snapshotRules) file(ctx context.Context, name string, reference bool) ([]byte, error) {
	if filepath.IsAbs(name) {
		rel, err := filepath.Rel(s.repo, name)
		if err != nil {
			return nil, err
		}
		name = rel
	}
	name = filepath.Clean(name)
	if !filepath.IsLocal(name) || name == "." {
		return nil, fmt.Errorf("rule path is outside the workspace")
	}
	var parents []string
	parts := strings.Split(filepath.ToSlash(name), "/")
	for links := 0; len(parts) > 0; {
		part := parts[0]
		parts = parts[1:]
		switch part {
		case ".", "":
			continue
		case "..":
			if len(parents) == 0 {
				return nil, fmt.Errorf("rule link is outside the workspace")
			}
			parents = parents[:len(parents)-1]
			continue
		}
		path := strings.Join(append(parents, part), "/")
		metadata, err := s.runner.Output(ctx, s.repo, "--literal-pathspecs", "ls-tree", "--full-tree", "--format=%(objectmode) %(objectname) %(objectsize)", "--end-of-options", s.head, "--", path)
		if err != nil {
			return nil, err
		}
		if len(metadata) == 0 {
			return nil, fs.ErrNotExist
		}
		fields := strings.Fields(string(metadata))
		if len(fields) != 3 {
			return nil, fmt.Errorf("invalid snapshot tree entry")
		}
		switch fields[0] {
		case "040000":
			parents = append(parents, part)
			continue
		case "100644", "100755":
			if len(parts) != 0 {
				return nil, fmt.Errorf("rule path parent is not a directory")
			}
			if reference {
				size, err := strconv.ParseInt(fields[2], 10, 64)
				if err != nil || size < 0 || size > maxRuleFileSize || !allowedRuleExts[strings.ToLower(filepath.Ext(path))] {
					return nil, fmt.Errorf("unsupported rule file size or extension")
				}
			}
			return s.runner.Output(ctx, s.repo, "cat-file", "blob", fields[1])
		case "120000":
			links++
			if links > 40 {
				return nil, fmt.Errorf("too many rule symlinks")
			}
			link, err := s.runner.Output(ctx, s.repo, "cat-file", "blob", fields[1])
			if err != nil {
				return nil, err
			}
			target := filepath.ToSlash(string(link))
			if strings.HasPrefix(target, "/") || filepath.VolumeName(target) != "" {
				return nil, fmt.Errorf("absolute rule link cannot be resolved in the snapshot")
			}
			parts = append(strings.Split(target, "/"), parts...)
		default:
			return nil, fmt.Errorf("unsupported snapshot rule entry")
		}
	}
	return nil, fmt.Errorf("expected a regular rule file")
}
