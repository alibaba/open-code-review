//go:build !linux && !darwin && !windows

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import "os"

const canCacheSummaries = false

func journalIdentity(f *os.File, info os.FileInfo) (identity, bool) {
	return identity{}, false
}
