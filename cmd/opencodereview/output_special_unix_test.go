// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func makeOutputPipe(t *testing.T, path string) os.FileInfo {
	t.Helper()
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("create named pipe: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestOutputSpecialTargets(t *testing.T) {
	for _, name := range []string{"direct", "symlink"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "target")
			before := makeOutputPipe(t, target)
			path := target
			if name == "symlink" {
				path = filepath.Join(dir, "report")
				if err := os.Symlink("target", path); err != nil {
					t.Fatal(err)
				}
			}
			_, closeFn, err := resolveOutputWriter(path, "json")
			if closeFn != nil {
				if closeErr := closeFn(); closeErr != nil {
					t.Fatal(closeErr)
				}
			}
			if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "regular file") {
				t.Errorf("expected a diagnostic for the special output path, got %v", err)
			}
			after, err := os.Stat(target)
			if err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() {
				t.Fatalf("special target changed: before=%v after=%v err=%v", before, after, err)
			}
			if temps := outputTempFiles(t, dir); len(temps) != 0 {
				t.Fatalf("unexpected output temporary files: %v", temps)
			}
		})
	}
}

func TestOutputSpecialTargetBeforeWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "target")
	w, closeFn, err := resolveOutputWriter(path, "json")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = closeFn() })
	before := makeOutputPipe(t, path)
	n, err := w.Write([]byte(`{"status":"success"}`))
	if n != 0 || err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Errorf("write to a special output target returned (%d, %v)", n, err)
	}
	if err := writeOutError(w); err == nil {
		t.Error("deferred output error was not retained")
	}
	if err := closeFn(); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() {
		t.Fatalf("special target changed: before=%v after=%v err=%v", before, after, err)
	}
	if temps := outputTempFiles(t, dir); len(temps) != 0 {
		t.Fatalf("unexpected output temporary files: %v", temps)
	}
}
