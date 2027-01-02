// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

//go:build unix

package main

import (
	"os"
	"syscall"
)

// openBackgroundFile opens path non-blockingly so a named pipe (FIFO) cannot
// hang the CLI before f.Stat rejects non-regular files.
func openBackgroundFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
