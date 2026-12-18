// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package verifytask

import (
	"fmt"
	"strings"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

func (comparison Comparison) modeName() string {
	switch comparison.Mode {
	case tool.ModeWorkspace:
		return session.ReviewModeWorkspace
	case tool.ModeCommit:
		return session.ReviewModeCommit
	case tool.ModeRange:
		return session.ReviewModeRange
	default:
		return ""
	}
}

type candidate struct {
	ID           string `json:"id"`
	Path         string `json:"path"`
	Content      string `json:"content"`
	ExistingCode string `json:"existing_code,omitempty"`
	StartLine    int    `json:"start_line"`
	EndLine      int    `json:"end_line"`
}

func newCandidates(comments []model.LlmComment) ([]candidate, error) {
	candidates := make([]candidate, len(comments))
	for index, comment := range comments {
		if comment.Path == "" || strings.TrimSpace(comment.Content) == "" {
			return nil, fmt.Errorf("comments[%d] requires path and content", index)
		}
		candidates[index] = candidate{
			ID: fmt.Sprintf("c%d", index), Path: comment.Path, Content: comment.Content,
			ExistingCode: comment.ExistingCode, StartLine: comment.StartLine, EndLine: comment.EndLine,
		}
	}
	return candidates, nil
}

const maxOpeningFiles = 100

func prioritizeChanges(changes []diff.Change, candidates []candidate) []diff.Change {
	anchors := make(map[string]bool, len(candidates))
	for _, item := range candidates {
		anchors[item.Path] = true
	}
	ordered := make([]diff.Change, 0, min(len(changes), maxOpeningFiles))
	for _, matches := range []bool{true, false} {
		for _, change := range changes {
			if (anchors[change.OldPath] || anchors[change.NewPath]) == matches {
				ordered = append(ordered, change)
				if len(ordered) == maxOpeningFiles {
					return ordered
				}
			}
		}
	}
	return ordered
}

type changeInventory struct {
	Total   int           `json:"total"`
	Omitted int           `json:"omitted"`
	Files   []diff.Change `json:"files"`
}
