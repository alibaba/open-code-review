//go:build !windows

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package update

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func tryLock(f *os.File) (bool, error) {
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errnoIs(err, syscall.EWOULDBLOCK, syscall.EAGAIN) {
		return false, nil
	}
	return err == nil, err
}

// tryUnlock releases the advisory lock acquired by tryLock. Closing the file
// would also release it; unlocking explicitly keeps the cleanup path the same
// on every platform.
func tryUnlock(f *os.File) error {
	return unix.Flock(int(f.Fd()), unix.LOCK_UN)
}
