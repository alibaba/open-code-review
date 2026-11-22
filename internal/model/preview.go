// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package model

import (
	"fmt"
	"path"
)

// ExcludeReason describes why a file was excluded from review. Shared by
// both diff review (internal/agent) and full-file scan (internal/scan).
type ExcludeReason string

const MaxUntrackedFileBytes = 8 << 20

const (
	ExcludeNone        ExcludeReason = ""
	ExcludeUserRule    ExcludeReason = "user_exclude"
	ExcludeExtension   ExcludeReason = "unsupported_ext"
	ExcludeDefaultPath ExcludeReason = "default_path"
	// ExcludeSecret is a built-in credential path (for example .env or
	// id_rsa). Like provider_directory and unlike default_path, an include
	// rule cannot make the file reviewable.
	ExcludeSecret ExcludeReason = "secret_exclude"
	// ExcludeProviderDirectory is an unconditional diff-provider directory
	// exclusion (for example vendor/ or node_modules/). Unlike default_path,
	// an include rule cannot make the file reviewable.
	ExcludeProviderDirectory ExcludeReason = "provider_directory"
	// ExcludeGitignore is a repository .gitignore match. Like
	// provider_directory it is resolved before any review rule, so an include
	// rule cannot make the file reviewable. It exists so such a file is still
	// counted and named: without it a gitignored path was appended to neither
	// the reviewable nor the excluded list, and a preview reported zero files
	// with nothing to say where they had gone.
	ExcludeGitignore    ExcludeReason = "gitignore"
	ExcludeDeleted      ExcludeReason = "deleted"
	ExcludeBinary       ExcludeReason = "binary"
	ExcludeInvalidUTF8  ExcludeReason = "invalid_utf8"
	ExcludeTooLarge     ExcludeReason = "too_large"
	ExcludeSnapshotSize ExcludeReason = "snapshot_size_limit"
	// ExcludeEmpty is a scan file with no content.
	ExcludeEmpty ExcludeReason = "empty"
	// ExcludeUnchanged is a diff without a single hunk: a pure rename, a
	// mode-only change or an empty new file. Like deleted, it carries no new
	// content to review.
	ExcludeUnchanged ExcludeReason = "unchanged"
)

func (r ExcludeReason) Description() string {
	if r == ExcludeSnapshotSize {
		return fmt.Sprintf("not captured: untracked file exceeds the %d MiB capture limit", MaxUntrackedFileBytes>>20)
	}
	return string(r)
}

type SnapshotOmissions map[string]bool

func (omitted SnapshotOmissions) ReadError(name string) error {
	if len(omitted) != 0 && omitted[path.Clean(name)] {
		return fmt.Errorf("%q %s", name, ExcludeSnapshotSize.Description())
	}
	return nil
}

// IsExclusion reports whether r is one of the defined exclusion reasons.
// ExcludeNone is not: it marks a file that was selected.
func (r ExcludeReason) IsExclusion() bool {
	switch r {
	case ExcludeUserRule, ExcludeExtension, ExcludeDefaultPath, ExcludeSecret,
		ExcludeProviderDirectory, ExcludeGitignore, ExcludeDeleted, ExcludeBinary, ExcludeInvalidUTF8, ExcludeTooLarge, ExcludeSnapshotSize,
		ExcludeEmpty, ExcludeUnchanged:
		return true
	default:
		return false
	}
}

// PreviewEntry is one file's preview record (mode-agnostic).
type PreviewEntry struct {
	Path          string        `json:"path"`
	Status        string        `json:"status"`
	Insertions    int64         `json:"insertions"`
	Deletions     int64         `json:"deletions"`
	WillReview    bool          `json:"will_review"`
	ExcludeReason ExcludeReason `json:"exclude_reason,omitempty"`
}

// Preview is the full preview result, mode-agnostic so cmd/opencodereview
// can render it the same way for review and scan.
type Preview struct {
	Entries         []PreviewEntry `json:"files"`
	TotalInsertions int64          `json:"total_insertions"`
	TotalDeletions  int64          `json:"total_deletions"`
	TotalFiles      int            `json:"total_files"`
	ReviewableCount int            `json:"reviewable_count"`
	ExcludedCount   int            `json:"excluded_count"`
}
