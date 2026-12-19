// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package gitcmd

import (
	"fmt"
	"os"
	"strconv"
)

// RepairInheritedConfigEnv drops an indexed Git configuration whose keys were
// stripped from the environment. DeepSeek Harness removes credential-shaped
// names such as GIT_CONFIG_KEY_0 while retaining GIT_CONFIG_COUNT, and Git
// rejects that incomplete index before it can open a repository.
func RepairInheritedConfigEnv() error {
	countValue, ok := os.LookupEnv("GIT_CONFIG_COUNT")
	if !ok {
		return nil
	}
	count, err := strconv.Atoi(countValue)
	if err != nil || count <= 0 {
		return nil
	}
	for index := 0; index < count; index++ {
		if _, ok := os.LookupEnv("GIT_CONFIG_KEY_" + strconv.Itoa(index)); !ok {
			if err := os.Unsetenv("GIT_CONFIG_COUNT"); err != nil {
				return fmt.Errorf("repair inherited Git config environment: %w", err)
			}
			return nil
		}
	}
	return nil
}
