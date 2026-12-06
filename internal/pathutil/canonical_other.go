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
// a canonical path inside base, closing the TOCTOU window between path
// validation and opening.
func VerifyFileWithinBase(base, expectedPath string, f *os.File) error {
	if f == nil {
		return os.ErrInvalid
	}
	openInfo, err := f.Stat()
	if err != nil {
		return err
	}
	recheck, err := CanonicalPath(expectedPath)
	if err != nil {
		return err
	}
	if !WithinBase(base, recheck) {
		return ErrOutsideBase
	}
	pathInfo, err := os.Lstat(recheck)
	if err != nil {
		return err
	}
	if !os.SameFile(openInfo, pathInfo) {
		return ErrOutsideBase
	}
	return nil
}
