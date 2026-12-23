// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package model

// Diff represents a single file change in a git diff.
type Diff struct {
	OldPath                  string `json:"old_path"`
	NewPath                  string `json:"new_path"`
	Diff                     string `json:"diff"`
	WorkspaceRegularAddition bool   `json:"-"`
	NewFileContent           string `json:"new_file_content"`
	ContentUnavailable       bool   `json:"-"` // A failed lookup cannot rule out a match outside the diff.
	IsBinary                 bool   `json:"is_binary"`
	IsDeleted                bool   `json:"is_deleted"`
	IsNew                    bool   `json:"is_new"`
	IsRenamed                bool   `json:"is_renamed"`
	Insertions               int64  `json:"insertions"`
	Deletions                int64  `json:"deletions"`
}
