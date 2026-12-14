// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestParentCommands_UnknownSubcommand verifies that parent commands which
// previously silently printed help and exited 0 now return a non-zero exit
// code with a clear "unknown command" error when given an unrecognized
// subcommand. This is consistent with the root command and leaf commands.
//
// See: https://github.com/alibaba/open-code-review/issues/641
func TestParentCommands_UnknownSubcommand(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string // substring expected in error message
	}{
		{"session", []string{"session", "bogus"}, "unknown command"},
		{"sessions alias", []string{"sessions", "bogus"}, "unknown command"},
		{"config", []string{"config", "bogus"}, "unknown command"},
		{"auth", []string{"auth", "bogus"}, "unknown command"},
		{"delegate", []string{"delegate", "bogus"}, "unknown command"},
		{"delegate alias", []string{"d", "bogus"}, "unknown command"},
		{"llm", []string{"llm", "bogus"}, "unknown command"},
		{"rules", []string{"rules", "bogus"}, "unknown command"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := rootCmd
			root.SetArgs(tt.args)
			t.Cleanup(func() { root.SetArgs(nil) })

			err := root.Execute()
			if err == nil {
				t.Fatalf("expected error for args %v, got nil", tt.args)
			}
			got := err.Error()
			if !strings.Contains(got, tt.want) {
				t.Errorf("expected error containing %q, got %q", tt.want, got)
			}
		})
	}
}

func executeHelp(t *testing.T, args ...string) string {
	t.Helper()
	target, remaining, err := rootCmd.Find(args)
	if err != nil || len(remaining) != 0 {
		t.Fatalf("Find(%v): remaining=%v, err=%v", args, remaining, err)
	}
	target.InitDefaultHelpFlag()
	help := target.Flags().Lookup("help")
	value, changed := help.Value.String(), help.Changed
	var output bytes.Buffer
	oldOut := target.OutOrStdout()
	if oldOut != target.OutOrStderr() {
		oldOut = nil
	}
	target.SetOut(&output)
	rootCmd.SetArgs(append(args, "--help"))
	t.Cleanup(func() {
		rootCmd.SetArgs(nil)
		target.SetOut(oldOut)
		if err := help.Value.Set(value); err != nil {
			t.Errorf("restore help: %v", err)
		}
		help.Changed = changed
	})
	executed, err := rootCmd.ExecuteC()
	if err != nil || executed != target || !strings.Contains(output.String(), target.CommandPath()) {
		t.Fatalf("help for %v: command=%v, err=%v, output=%q", args, executed, err, output.String())
	}
	return output.String()
}

// TestParentCommands_KnownSubcommandStillWorks ensures that adding RunE to
// parent commands does not break legitimate subcommand routing.
func TestParentCommands_KnownSubcommandStillWorks(t *testing.T) {
	// We cannot actually invoke llm test or config provider without a real
	// config, but we can verify that the subcommand tree resolves correctly by
	// using the help flag, which is handled by Cobra before RunE.
	commands := []string{
		"session list", "session show", "config set", "config provider",
		"auth login", "auth status", "auth logout", "delegate preview", "delegate rule",
		"llm test", "llm providers", "rules check",
	}

	for _, command := range commands {
		t.Run(command+" help", func(t *testing.T) {
			executeHelp(t, strings.Fields(command)...)
		})
	}
}

// TestParentCommands_NoArgsPrintsHelp verifies that invoking a parent
// command with no arguments still prints help and exits 0 (RunE returns
// cmd.Help() which is nil).
func TestParentCommands_NoArgsPrintsHelp(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"session no args", []string{"session"}},
		{"config no args", []string{"config"}},
		{"auth no args", []string{"auth"}},
		{"delegate no args", []string{"delegate"}},
		{"llm no args", []string{"llm"}},
		{"rules no args", []string{"rules"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := rootCmd
			root.SetArgs(tt.args)
			t.Cleanup(func() { root.SetArgs(nil) })
			err := root.Execute()
			if err != nil {
				t.Fatalf("expected nil error when parent command has no args (help), got %v", err)
			}
		})
	}
}
