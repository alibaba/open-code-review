// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package rules

import "github.com/alibaba/open-code-review/internal/gitcmd"

func (c *composedResolver) WithWorkspaceSnapshot(head string, runner *gitcmd.Runner) LoadedResolver {
	system := *c.system
	system.ref, system.runner = head, runner
	bound := *c
	bound.system = &system
	return &bound
}
