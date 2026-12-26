// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package gitcmd

import "os"

// UnsetViewEnv removes the environment variables that ForAnalysis refuses to
// reproduce a Git view under: the GIT_* view overrides in viewEnvKeys, plus
// GIT_CONFIG_COUNT.
//
// Host shells often export them for legitimate reasons — Docker bind mounts
// use GIT_CONFIG_COUNT for safe.directory, CI jobs carry credentials through
// GIT_CONFIG_* — and every subprocess a test spawns inherits them, so any
// test that exercises analysis would fail with UnsupportedViewError for a
// condition unrelated to the code under test. Call it from TestMain before
// m.Run(); per-test t.Setenv calls still override afterwards.
func UnsetViewEnv() {
	for _, key := range viewEnvKeys {
		_ = os.Unsetenv(key)
	}
	// ForAnalysis ignores an empty or "0" count, but a count inherited from
	// the host shell still makes git itself read extra config entries, so it
	// has to go regardless of its value.
	_ = os.Unsetenv("GIT_CONFIG_COUNT")
}
