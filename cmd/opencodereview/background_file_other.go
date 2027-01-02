// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

//go:build !unix

package main

import "os"

func openBackgroundFile(path string) (*os.File, error) {
	return os.Open(path)
}
