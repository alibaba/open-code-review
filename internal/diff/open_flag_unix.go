//go:build unix

// SPDX-License-Identifier: Apache-2.0
// Copyright 2027 alibaba/open-code-review Contributors

package diff

import "golang.org/x/sys/unix"

const nonblockingOpenFlag = unix.O_NONBLOCK
