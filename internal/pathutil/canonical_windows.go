//go:build windows

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package pathutil

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

const (
	fileNameNormalized = 0x0
	volumeNameDOS      = 0x0
	maxPathRetries     = 8
	maxFinalPathUTF16  = 1 << 20
)

// canonicalPath resolves symlinks, junctions, volume aliases, and casing via a
// kernel file handle instead of filepath.EvalSymlinks, which invokes
// FindFirstFileW on every ancestor and fails in sandboxes that deny ancestor
// directory listing.
func canonicalPath(abs string) (string, error) {
	ptr, err := windows.UTF16PtrFromString(extendedWinPath(abs))
	if err != nil {
		return "", &os.PathError{Op: "canonicalpath", Path: abs, Err: err}
	}

	h, err := windows.CreateFile(
		ptr,
		windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if err != nil {
		return "", &os.PathError{Op: "canonicalpath", Path: abs, Err: err}
	}
	defer windows.CloseHandle(h)

	if !isDiskHandle(h) {
		return "", &os.PathError{Op: "canonicalpath", Path: abs, Err: windows.ERROR_INVALID_FUNCTION}
	}

	finalPath, err := finalPathFromHandle(h)
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_FUNCTION) || errors.Is(err, windows.ERROR_NOT_SUPPORTED) {
			return filepath.EvalSymlinks(abs)
		}
		return "", &os.PathError{Op: "canonicalpath", Path: abs, Err: err}
	}
	return finalPath, nil
}

func isDiskHandle(h windows.Handle) bool {
	fileType, err := windows.GetFileType(h)
	return err == nil && fileType == windows.FILE_TYPE_DISK
}

// VerifyFileWithinBase verifies that an already-open file handle resolves
// inside base, closing the TOCTOU window between path validation and opening.
// base must be an existing directory.
func VerifyFileWithinBase(base, expectedPath string, f *os.File) error {
	if f == nil {
		return os.ErrInvalid
	}
	raw, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var (
		actual  string
		ctrlErr error
		isDisk  bool
	)
	if err := raw.Control(func(fd uintptr) {
		h := windows.Handle(fd)
		isDisk = isDiskHandle(h)
		if !isDisk {
			return
		}
		actual, ctrlErr = finalPathFromHandle(h)
	}); err != nil {
		return err
	}
	if !isDisk {
		return &os.PathError{Op: "verify", Path: expectedPath, Err: windows.ERROR_INVALID_FUNCTION}
	}
	if ctrlErr != nil {
		if errors.Is(ctrlErr, windows.ERROR_INVALID_FUNCTION) || errors.Is(ctrlErr, windows.ERROR_NOT_SUPPORTED) {
			return verifyFileWithinBaseRoot(base, expectedPath, f)
		}
		return &os.PathError{Op: "verify", Path: expectedPath, Err: ctrlErr}
	}
	canonBase, err := CanonicalPath(base)
	if err != nil {
		return err
	}
	if !WithinBase(canonBase, actual) {
		return ErrOutsideBase
	}
	return nil
}

func finalPathFromHandle(h windows.Handle) (string, error) {
	buf := make([]uint16, windows.MAX_PATH+1)
	for range maxPathRetries {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), fileNameNormalized|volumeNameDOS)
		if err != nil {
			return "", err
		}
		if n < uint32(len(buf)) {
			return normalizeFinalPath(windows.UTF16ToString(buf[:n])), nil
		}
		if n >= maxFinalPathUTF16 {
			return "", windows.ERROR_INSUFFICIENT_BUFFER
		}
		buf = make([]uint16, n+1)
	}
	return "", windows.ERROR_INSUFFICIENT_BUFFER
}

func normalizeFinalPath(s string) string {
	if rest, ok := strings.CutPrefix(s, `\\?\`); ok {
		if len(rest) >= 4 && strings.EqualFold(rest[:4], `UNC\`) {
			return `\\` + rest[4:]
		}
		if hasDrivePrefix(rest) {
			return upperDrivePrefix(rest)
		}
		return s
	}
	if hasDrivePrefix(s) {
		return upperDrivePrefix(s)
	}
	return s
}

func hasDrivePrefix(s string) bool {
	if len(s) < 3 || s[1] != ':' || s[2] != '\\' {
		return false
	}
	c := s[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func upperDrivePrefix(s string) string {
	if s[0] >= 'a' && s[0] <= 'z' {
		return strings.ToUpper(s[:1]) + s[1:]
	}
	return s
}

func extendedWinPath(abs string) string {
	if len(abs) < 248 ||
		strings.HasPrefix(abs, `\\?\`) ||
		strings.HasPrefix(abs, `\\.\`) ||
		strings.HasPrefix(abs, `\??\`) {
		return abs
	}
	if strings.HasPrefix(abs, `\\`) {
		return `\\?\UNC\` + abs[2:]
	}
	return `\\?\` + abs
}
