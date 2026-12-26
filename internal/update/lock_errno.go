// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package update

import (
	"errors"
	"syscall"
)

// errnoIs reports whether err is, or wraps, one of the given errno values.
// Lock contention is compared by errno value so the platform mappings can be
// unit-tested on every OS.
func errnoIs(err error, targets ...syscall.Errno) bool {
	if err == nil {
		return false
	}
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	for _, target := range targets {
		if errno == target {
			return true
		}
	}
	return false
}
