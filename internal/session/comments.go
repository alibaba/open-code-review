// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"encoding/json"

	"github.com/alibaba/open-code-review/internal/model"
)

// LoadComments replays one session's JSONL and returns every review comment
// recorded in it, in file-completion order. It mirrors resume replay
// semantics: a later checkpoint for the same fingerprint supersedes the
// earlier one, and a subsequent review_item_failed drops it. Comments that
// were persisted without a path inherit the record's file path.
func LoadComments(repoDir, sessionID string) ([]model.LlmComment, error) {
	path, err := SessionFilePath(repoDir, sessionID)
	if err != nil {
		return nil, err
	}
	var replay commentReplay
	if err := walkSessionFile(path, replay.apply); err != nil {
		return nil, err
	}
	return replay.Comments(), nil
}

// LoadForComparison reads status and findings in one pass so a review cannot
// finalize between separate reads of its journal.
func LoadForComparison(repoDir, sessionID string) (*Summary, *CheckpointComments[model.LlmComment], error) {
	path, err := SessionFilePath(repoDir, sessionID)
	if err != nil {
		return nil, nil, err
	}
	var replay commentReplay
	summary, err := readSummary(path, sessionID, repoDir, replay.apply)
	if err != nil {
		return nil, nil, err
	}
	return summary, &replay.CheckpointComments, nil
}

type commentReplay struct {
	CheckpointComments[model.LlmComment]
}

func (r *commentReplay) apply(rec summaryRecord) {
	switch rec.Type {
	case "review_item_done", "review_item_reused":
		var comments []model.LlmComment
		if len(rec.Comments) > 0 {
			if err := json.Unmarshal(rec.Comments, &comments); err != nil {
				return
			}
		}
		filePath := rec.FilePath
		if filePath == "" {
			filePath = rec.NewPath
		}
		for i := range comments {
			if comments[i].Path == "" {
				comments[i].Path = filePath
			}
		}
		r.Record(rec.Fingerprint, rec.OldPath, filePath, comments)
	case "review_item_failed":
		r.Fail(rec.Fingerprint)
	}
}

// CheckpointComments keeps the latest comments per fingerprint in first-seen
// order. The CLI and Viewer decode different comment types from the same log.
type CheckpointComments[T any] struct {
	groups        []checkpointGroup[T]
	byFingerprint map[string]int
}

type checkpointGroup[T any] struct {
	oldPath, path string
	comments      []T
}

func (r *CheckpointComments[T]) Record(fingerprint, oldPath, path string, comments []T) {
	group := checkpointGroup[T]{oldPath: oldPath, path: path, comments: comments}
	if fingerprint != "" {
		if i, ok := r.byFingerprint[fingerprint]; ok {
			r.groups[i] = group
			return
		}
		if r.byFingerprint == nil {
			r.byFingerprint = make(map[string]int)
		}
		r.byFingerprint[fingerprint] = len(r.groups)
	}
	r.groups = append(r.groups, group)
}

func (r *CheckpointComments[T]) Fail(fingerprint string) {
	if i, ok := r.byFingerprint[fingerprint]; ok {
		r.groups[i] = checkpointGroup[T]{}
	}
}

func (r *CheckpointComments[T]) Comments() []T {
	var out []T
	for _, group := range r.groups {
		out = append(out, group.comments...)
	}
	return out
}
