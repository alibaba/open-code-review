// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package behaviortask

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/tool"
)

var revisionPattern = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
var numberedLine = regexp.MustCompile(`^(\d+)\|`)

type codeTools struct {
	runner     *gitcmd.Runner
	registry   *tool.Registry
	comparison Comparison
	allowed    map[string]map[string]bool
	omitted    model.SnapshotOmissions
	diffs      map[string]model.Diff
	scope      []diff.Change
}

func prepareCodeTools(ctx context.Context, input Input) (*codeTools, error) {
	resolution := input.Resolution
	comparison := input.Comparison()
	var gitRunner *gitcmd.Runner
	if snapshot := input.Snapshot; snapshot != nil {
		if input.Mode != "workspace" || snapshot.Base != resolution || snapshot.Runner == nil {
			return nil, fmt.Errorf("workspace comparison does not match the captured input")
		}
		gitRunner = snapshot.Runner
	} else {
		if input.Mode != "commit" && input.Mode != "range" {
			return nil, fmt.Errorf("behavior requires a workspace snapshot or resolved commit or range comparison")
		}
		var err error
		gitRunner, err = input.GitRunner.ForAnalysis(ctx, input.RepoDir)
		if err != nil {
			return nil, err
		}
	}
	if !revisionPattern.MatchString(comparison.Head) || (!resolution.BaseIsEmpty && !revisionPattern.MatchString(resolution.ResolvedBase)) ||
		(resolution.BaseIsEmpty && (input.Mode == "range" || resolution.ResolvedBase != "")) {
		return nil, fmt.Errorf("behavior requires resolved comparison endpoints")
	}
	if input.Mode == "commit" {
		actual, err := diff.NewCommitProvider(input.RepoDir, resolution.ResolvedHead, gitRunner).ResolveCommitComparison(ctx)
		if err != nil {
			return nil, err
		}
		if actual.ResolvedBase != resolution.ResolvedBase || actual.BaseIsEmpty != resolution.BaseIsEmpty {
			return nil, fmt.Errorf("commit comparison does not match the resolved parent or empty tree")
		}
	}
	comparison.ID = contentHash(fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%t", comparison.Repository, comparison.Mode, comparison.Old, comparison.Head, comparison.BaseIsEmpty))
	current := tool.RevisionReader(input.RepoDir, comparison.Head, gitRunner)
	previous := tool.RevisionReader(input.RepoDir, comparison.Old, gitRunner)
	access, err := tool.NewComparisonCodeAccess(current, previous)
	if err != nil {
		return nil, err
	}
	result := &codeTools{runner: gitRunner, registry: tool.NewRegistry(), comparison: comparison,
		allowed: map[string]map[string]bool{}, diffs: map[string]model.Diff{}, scope: []diff.Change{}}
	filter := &rules.FileFilter{Exclude: input.ExcludePatterns}
	if input.Snapshot != nil && len(input.Snapshot.Omitted) != 0 {
		result.omitted = maps.Clone(input.Snapshot.Omitted)
		maps.DeleteFunc(result.omitted, func(name string, _ bool) bool { return !diff.InventoryPathAllowed(name, filter) })
	}
	for side, reader := range map[string]tool.FileReader{"old": previous, "new": current} {
		result.allowed[side] = map[string]bool{}
		if reader.Mode == tool.ModeEmpty {
			continue
		}
		if _, err := gitRunner.Output(ctx, input.RepoDir, "cat-file", "-e", reader.Ref+"^{commit}"); err != nil {
			return nil, fmt.Errorf("%s revision is not an available commit: %w", side, err)
		}
		result.allowed[side], err = diff.RevisionInventoryPaths(ctx, input.RepoDir, reader.Ref, gitRunner, filter)
		if err != nil {
			return nil, fmt.Errorf("list %s revision: %w", side, err)
		}
	}
	diffMap := map[string]string{}
	for _, changed := range input.Diffs {
		entry := diff.DescribeChange(changed, result.allowed["old"][changed.OldPath], result.allowed["new"][changed.NewPath])
		if result.omitted[entry.NewPath] {
			entry.ExcludedReason = model.ExcludeSnapshotSize.Description()
		} else if entry.ExcludedReason == "" {
			key := changed.NewPath
			if changed.IsDeleted {
				key = changed.OldPath
			}
			if _, exists := diffMap[key]; exists {
				return nil, fmt.Errorf("duplicate diff path %q", key)
			}
			diffMap[key] = changed.Diff
			result.diffs[key] = changed
		}
		result.scope = append(result.scope, entry)
	}
	result.registry.Register(&tool.FileReadProvider{Access: access})
	result.registry.Register(&tool.CodeSearchProvider{Access: access})
	patches := tool.NewFileReadDiff(tool.NewDiffMap(diffMap))
	patches.Omitted = result.omitted
	result.registry.Register(patches)
	result.registry.Freeze()
	return result, nil
}

func (code *codeTools) allowsChange(change model.Diff) bool {
	return (change.IsNew || code.allowed["old"][change.OldPath]) && (change.IsDeleted || code.allowed["new"][change.NewPath])
}

func (code *codeTools) execute(ctx context.Context, name string, args map[string]any) (Observation, error) {
	side, _ := args["side"].(string)
	if side == "" {
		side = "new"
	}
	observation := Observation{ToolName: name, Arguments: args, SourceKind: "code", Side: side, Revision: code.comparison.Head, Locations: []Location{}}
	if side == "old" {
		observation.Revision = code.comparison.Old
	}
	if name == "file_read_diff" {
		observation.Side = ""
		observation.Revision = ""
	}
	if name == "file_read" {
		filePath, _ := args["file_path"].(string)
		if !code.allowed[side][filePath] {
			observation.ErrorClass = "unavailable"
			if side == "new" {
				if err := code.omitted.ReadError(filePath); err != nil {
					return observation, err
				}
			}
			return observation, fmt.Errorf("file is unavailable in the authorized %s scope", side)
		}
	}
	if name == "file_find" {
		if err := ctx.Err(); err != nil {
			return observation, err
		}
		paths := slices.Sorted(maps.Keys(code.allowed[side]))
		query, _ := args["query_name"].(string)
		sensitive, _ := args["case_sensitive"].(bool)
		matches, err := tool.MatchFileNames(ctx, paths, query, sensitive, 101, func(filePath string) bool { return code.allowed[side][filePath] })
		if err != nil {
			return observation, err
		}
		if len(matches) > 100 {
			observation.Truncated = true
			observation.Continuation = "Narrow query_name to see more authorized files."
			matches = matches[:100]
		}
		observation.ReturnedContent = strings.Join(matches, "\n")
		if len(matches) == 0 {
			observation.ReturnedContent = "No authorized files returned."
		}
		return observation, nil
	}
	provider, ok := code.registry.Get(name)
	if !ok {
		return observation, fmt.Errorf("tool is unavailable")
	}
	var content string
	var err error
	var hasExcerpts bool
	if name == "code_search" {
		content, hasExcerpts, err = code.search(ctx, provider, args, side)
	} else {
		content, err = provider.Execute(ctx, args)
	}
	if errors.Is(err, gitcmd.ErrAnalysisGitRead) {
		return observation, gitcmd.ErrAnalysisGitRead
	}
	observation.ReturnedContent = content
	if err != nil {
		return observation, err
	}
	if !utf8.ValidString(content) {
		observation.ErrorClass = "unsupported_encoding"
		return observation, fmt.Errorf("non-UTF-8 code output is unavailable")
	}
	if strings.HasPrefix(content, "Error:") || strings.Contains(content, "\nError:") || strings.Contains(content, "\nWarning:") {
		observation.ErrorClass = "tool_error"
	}
	if name == "file_read" {
		headers := strings.SplitN(stripSide(content), "\n", 4)
		observation.Truncated = len(headers) > 1 && headers[1] == "IS_TRUNCATED: true"
	} else if name == "code_search" {
		observation.Truncated = strings.HasPrefix(stripSide(content), "Note: Showing the first ")
	}
	if observation.Truncated {
		observation.Continuation = "Narrow the line range or file_patterns and read again."
	}
	if hasExcerpts {
		observation.Truncated = true
		observation.Continuation = strings.TrimSpace(observation.Continuation + " " + tool.SearchExcerptHint)
	}
	if name == "file_read" || name == "code_search" {
		filePath, _ := args["file_path"].(string)
		for line := range strings.SplitSeq(stripSide(content), "\n") {
			if name == "code_search" && strings.HasPrefix(line, "File: ") {
				filePath = strings.TrimPrefix(line, "File: ")
			}
			match := numberedLine.FindStringSubmatch(line)
			if match == nil || !code.allowed[side][filePath] {
				continue
			}
			number, _ := strconv.Atoi(match[1])
			observation.Locations = append(observation.Locations, Location{Side: side, Revision: observation.Revision, Path: filePath, StartLine: number, EndLine: number})
		}
	}
	if name == "file_read_diff" {
		paths, _ := args["path_array"].([]any)
		for _, rawPath := range paths {
			filePath, _ := rawPath.(string)
			changed, exists := code.diffs[filePath]
			if !exists {
				continue
			}
			for _, hunk := range diff.HunkRanges(changed.Diff) {
				if hunk.OldCount > 0 {
					observation.Locations = append(observation.Locations, Location{"old", code.comparison.Old, changed.OldPath, hunk.OldStart, hunk.OldStart + hunk.OldCount - 1})
				}
				if hunk.NewCount > 0 {
					observation.Locations = append(observation.Locations, Location{"new", code.comparison.Head, changed.NewPath, hunk.NewStart, hunk.NewStart + hunk.NewCount - 1})
				}
			}
		}
	}
	return observation, nil
}

func stripSide(content string) string {
	if strings.HasPrefix(content, "SIDE: old\n") {
		parts := strings.SplitN(content, "\n", 3)
		if len(parts) == 3 {
			return parts[2]
		}
	}
	return content
}
