// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package behaviortask

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/alibaba/open-code-review/internal/codescope"
	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/tool"
)

var numberedLine = regexp.MustCompile(`^(\d+)\|`)

type codeTools struct {
	*codescope.Tools
	comparison Comparison
	scope      []diff.Change
}

func prepareCodeTools(ctx context.Context, input Input) (*codeTools, error) {
	var mode tool.ReviewMode
	switch input.Mode {
	case "workspace":
		if input.Snapshot == nil {
			return nil, fmt.Errorf("behavior requires a workspace snapshot or resolved commit or range comparison")
		}
		mode = tool.ModeWorkspace
	case "commit":
		mode = tool.ModeCommit
	case "range":
		mode = tool.ModeRange
	default:
		return nil, fmt.Errorf("unknown behavior comparison mode: %q", input.Mode)
	}
	comparison := input.Comparison()
	comparison.ID = contentHash(fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%t", comparison.Repository, comparison.Mode, comparison.Old, comparison.Head, comparison.BaseIsEmpty))
	filter := &rules.FileFilter{Exclude: input.ExcludePatterns}
	paths, err := codescope.New(ctx, codescope.Input{
		RepoDir: input.RepoDir, Mode: mode, Resolution: input.Resolution,
		Snapshot: input.Snapshot, GitRunner: input.GitRunner, Filter: filter,
	})
	if err != nil {
		return nil, err
	}
	tools, err := paths.Tools(input.Diffs)
	if err != nil {
		return nil, err
	}
	result := &codeTools{Tools: tools, comparison: comparison, scope: make([]diff.Change, 0, len(input.Diffs))}
	for _, change := range input.Diffs {
		result.scope = append(result.scope, paths.Describe(change))
	}
	return result, nil
}

func (code *codeTools) allowsChange(change model.Diff) bool {
	return (change.IsNew || code.Allows("old", change.OldPath)) && (change.IsDeleted || code.Allows("new", change.NewPath))
}

func (code *codeTools) execute(ctx context.Context, name string, args map[string]any) (Observation, error) {
	result, err := code.Execute(ctx, name, args)
	return code.observe(name, args, result, err)
}

func (code *codeTools) observe(name string, args map[string]any, result codescope.Result, err error) (Observation, error) {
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
	if result.Unavailable {
		observation.ErrorClass = "unavailable"
	}
	content := result.Content
	if errors.Is(err, gitcmd.ErrAnalysisGitRead) {
		return observation, gitcmd.ErrAnalysisGitRead
	}
	observation.ReturnedContent = content
	if err != nil {
		return observation, err
	}
	if name == "file_find" {
		observation.Truncated = result.Truncated
		if observation.Truncated {
			observation.Continuation = "Narrow query_name to see more authorized files."
		}
		return observation, nil
	}
	if !utf8.ValidString(content) {
		observation.ErrorClass = "unsupported_encoding"
		return observation, fmt.Errorf("non-UTF-8 code output is unavailable")
	}
	if strings.HasPrefix(content, "Error:") || strings.Contains(content, "\nError:") || strings.Contains(content, "\nWarning:") {
		observation.ErrorClass = "tool_error"
	}
	if name == "file_read" {
		headers := strings.SplitN(codescope.StripSide(content), "\n", 4)
		observation.Truncated = len(headers) > 1 && headers[1] == "IS_TRUNCATED: true"
	} else if name == "code_search" {
		observation.Truncated = strings.HasPrefix(codescope.StripSide(content), "Note: Showing the first ")
	}
	if observation.Truncated {
		observation.Continuation = "Narrow the line range or file_patterns and read again."
	}
	if result.HasExcerpts {
		observation.Truncated = true
		observation.Continuation = strings.TrimSpace(observation.Continuation + " " + tool.SearchExcerptHint)
	}
	if name == "file_read" || name == "code_search" {
		filePath, _ := args["file_path"].(string)
		for line := range strings.SplitSeq(codescope.StripSide(content), "\n") {
			if name == "code_search" && strings.HasPrefix(line, "File: ") {
				filePath = strings.TrimPrefix(line, "File: ")
			}
			match := numberedLine.FindStringSubmatch(line)
			if match == nil || !code.Allows(side, filePath) {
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
			changed, exists := code.Diffs[filePath]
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
