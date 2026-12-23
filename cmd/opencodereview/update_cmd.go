// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"os"

	"github.com/alibaba/open-code-review/internal/update"
	"github.com/spf13/cobra"
)

var runUpdate = update.Run

var updateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update the invoked npm or Homebrew installation",
	Long: `Update the OpenCodeReview installation that owns the invoked ocr command.

Global npm installations are updated through npm by the npm launcher, and
Homebrew installations through Homebrew. Other installation methods are left
untouched and are reported with manual update instructions.

The command waits for the package manager to finish and verifies the result
by running ` + "`ocr version`" + ` through the same entry point. It exits 0 after a verified
upgrade or when the selected channel reports that no newer version is
available, and 1 otherwise.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		exe, _ := os.Executable()
		var argv0 string
		if len(os.Args) > 0 {
			argv0 = os.Args[0]
		}
		return runUpdate(update.Options{
			Executable: exe,
			Args0:      argv0,
			Stdout:     cmd.OutOrStdout(),
			Stderr:     cmd.ErrOrStderr(),
		})
	},
}
