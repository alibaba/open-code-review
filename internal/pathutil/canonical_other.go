//go:build !windows

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package pathutil

import (
	"os"
	"path/filepath"
)

func canonicalPath(abs string) (string, error) {
	return filepath.EvalSymlinks(abs)
}

// VerifyFileWithinBase verifies that an already-open file still corresponds to
// a canonical non-symlink entry inside base, closing the TOCTOU window between
// path validation and opening. base must be an existing directory.
func VerifyFileWithinBase(base, expectedPath string, f *os.File) error {
	return verifyFileWithinBaseRoot(base, expectedPath, f)
}
