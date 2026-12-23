// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/update"
)

func TestUpdateCommandIsRegistered(t *testing.T) {
	cmd, _, err := rootCmd.Find([]string{"update"})
	if err != nil {
		t.Fatalf("rootCmd.Find(update): %v", err)
	}
	if cmd != updateCmd {
		t.Fatalf("Find(update) = %v; want updateCmd", cmd)
	}
	if updateCmd.Flags().HasFlags() {
		t.Fatal("update must not define flags in its first release")
	}
	if updateCmd.Short == "" || updateCmd.Long == "" {
		t.Fatal("update command needs short and long descriptions")
	}
}

func TestUpdateCommandRunsUpdate(t *testing.T) {
	original := runUpdate
	t.Cleanup(func() { runUpdate = original })
	var got update.Options
	called := false
	runUpdate = func(opts update.Options) error {
		called = true
		got = opts
		return nil
	}
	rootCmd.SetArgs([]string{"update"})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("Execute(update): %v", err)
	}
	if !called {
		t.Fatal("update command did not call runUpdate")
	}
	if got.Stdout == nil {
		t.Fatalf("update options are missing the output writer: %+v", got)
	}
	if got.Stderr == nil {
		t.Fatalf("update options are missing the error writer: %+v", got)
	}
	if got.Executable == "" || got.Args0 == "" {
		t.Fatalf("update options are missing the invoked executable/argv0: %+v", got)
	}
}

func TestUpdateCommandPropagatesFailure(t *testing.T) {
	original := runUpdate
	t.Cleanup(func() { runUpdate = original })
	runUpdate = func(update.Options) error { return errors.New("update failed") }
	rootCmd.SetArgs([]string{"update"})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })

	err := rootCmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "update failed") {
		t.Fatalf("Execute(update) error = %v; want update failed", err)
	}
}

func TestUpdateCommandHelp(t *testing.T) {
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetArgs([]string{"update", "--help"})
	t.Cleanup(func() {
		rootCmd.SetArgs(nil)
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
	})

	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("Execute(update --help): %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"Usage:\n  ocr update",
		"Update the OpenCodeReview installation",
		"Global npm installations",
		"Homebrew installations",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("update help missing %q:\n%s", want, text)
		}
	}
}

func TestUpdateCommandRejectsExtraArguments(t *testing.T) {
	// A previous `update --help` leaves the cobra help flag set on the command;
	// clear it so this test exercises argument validation.
	resetHelp := func() {
		if flag := updateCmd.Flags().Lookup("help"); flag != nil {
			_ = flag.Value.Set("false")
			flag.Changed = false
		}
	}
	resetHelp()
	t.Cleanup(resetHelp)

	original := runUpdate
	t.Cleanup(func() { runUpdate = original })
	called := false
	runUpdate = func(update.Options) error {
		called = true
		return nil
	}
	rootCmd.SetArgs([]string{"update", "extra"})
	t.Cleanup(func() { rootCmd.SetArgs(nil) })

	err := rootCmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("Execute(update extra) error = %v; want unknown command rejection", err)
	}
	if called {
		t.Fatal("update ran with unexpected extra arguments")
	}
}
