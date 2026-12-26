// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package update

import (
	"errors"
	"fmt"
	"syscall"
	"testing"
)

func TestErrnoIs(t *testing.T) {
	const lockViolation = syscall.Errno(33) // Windows ERROR_LOCK_VIOLATION
	if !errnoIs(lockViolation, lockViolation) {
		t.Fatal("errnoIs(raw errno) = false; want true")
	}
	if !errnoIs(fmt.Errorf("wrapped: %w", lockViolation), syscall.Errno(5), lockViolation) {
		t.Fatal("errnoIs(wrapped errno) = false; want true")
	}
	if errnoIs(syscall.Errno(5), lockViolation) {
		t.Fatal("errnoIs(ERROR_ACCESS_DENIED) = true; want false")
	}
	if errnoIs(errors.New("other"), lockViolation) {
		t.Fatal("errnoIs(non-errno error) = true; want false")
	}
	if errnoIs(nil, lockViolation) {
		t.Fatal("errnoIs(nil) = true; want false")
	}
}
