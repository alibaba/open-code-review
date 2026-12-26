//go:build windows

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package update

import (
	"os"

	"golang.org/x/sys/windows"
)

func tryLock(f *os.File) (bool, error) {
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
	// LockFileEx returns the contention code as a syscall.Errno; compare the
	// errno value instead of relying on syscall.Errno.Is, which only knows the
	// os.Err* sentinels.
	if errnoIs(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return err == nil, err
}

// tryUnlock releases the byte-range lock acquired by tryLock. Windows does not
// release LockFileEx ranges on CloseHandle, so the lock must be released with
// an explicit UnlockFileEx before the handle is closed.
func tryUnlock(f *os.File) error {
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, &windows.Overlapped{})
}
