// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package gitcmd

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	UnsetViewEnv()
	os.Exit(m.Run())
}
