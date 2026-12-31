// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package behaviortask

import (
	"os"
	"testing"

	"github.com/alibaba/open-code-review/internal/gitcmd"
)

func TestMain(m *testing.M) {
	gitcmd.UnsetViewEnv()
	os.Exit(m.Run())
}
