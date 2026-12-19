// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"os"
	"syscall"
)

const canCacheSummaries = true

func journalIdentity(f *os.File, info os.FileInfo) (identity, bool) {
	s, ok := info.Sys().(*syscall.Stat_t)
	if !ok || s == nil {
		return identity{}, false
	}
	return identity{uint64(s.Dev), s.Ino, s.Ctimespec.Nano()}, true
}
