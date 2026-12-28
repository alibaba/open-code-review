// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"testing"

	"github.com/spf13/pflag"
)

// The npm launcher in bin/ocr.js skips only --color before or after `update`.
// A new persistent root flag accepted before a subcommand would make
// `ocr <flag> update` bypass the launcher's npm update handling, so keep this
// contract in sync with classifyUpdateInvocation.
func TestRootPersistentFlagsContract(t *testing.T) {
	var names []string
	rootCmd.PersistentFlags().VisitAll(func(flag *pflag.Flag) {
		names = append(names, flag.Name)
	})
	if len(names) != 1 || names[0] != "color" {
		t.Fatalf("root persistent flags = %v; update bin/ocr.js classifyUpdateInvocation to skip any new global flag", names)
	}
}
