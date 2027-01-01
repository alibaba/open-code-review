// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLazyFileWriter_CreatesMissingSymlinkTarget(t *testing.T) {
	for _, name := range []string{"relative", "absolute", "chained", "parent_symlink"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "target.json")
			link := filepath.Join(dir, "report.json")
			linkTarget := "target.json"
			switch name {
			case "absolute":
				linkTarget = target
			case "chained":
				if err := os.Symlink("target.json", filepath.Join(dir, "middle.json")); err != nil {
					t.Skipf("symlinks are unavailable: %v", err)
				}
				linkTarget = "middle.json"
			case "parent_symlink":
				if err := os.MkdirAll(filepath.Join(dir, "real", "inner"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join("real", "inner"), filepath.Join(dir, "alias")); err != nil {
					t.Skipf("symlinks are unavailable: %v", err)
				}
				// Keep .. after the directory symlink: cleaning it first would
				// select dir/target.json instead of dir/real/target.json.
				linkTarget = "alias" + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "target.json"
				target = filepath.Join(dir, "real", "target.json")
			}
			if err := os.Symlink(linkTarget, link); err != nil {
				t.Skipf("symlinks are unavailable: %v", err)
			}

			w, closeFn, err := resolveOutputWriter(link, "json")
			if err != nil {
				t.Fatalf("resolve: %v", err)
			}
			t.Cleanup(func() { _ = closeFn() })
			const payload = `{"status":"success"}`
			if _, err := w.Write([]byte(payload)); err != nil {
				t.Fatalf("write through dangling symlink: %v", err)
			}
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Fatalf("target became visible before close: %v", err)
			}
			if err := closeFn(); err != nil {
				t.Fatalf("close: %v", err)
			}
			got, err := os.ReadFile(target)
			if err != nil || string(got) != payload {
				t.Fatalf("target content = %q, %v; want %q", got, err, payload)
			}
			if got, err := os.Readlink(link); err != nil || got != linkTarget {
				t.Fatalf("output symlink = %q, %v; want %q", got, err, linkTarget)
			}
			if name == "chained" {
				if got, err := os.Readlink(filepath.Join(dir, "middle.json")); err != nil || got != "target.json" {
					t.Fatalf("intermediate symlink = %q, %v", got, err)
				}
			}
			if temps := outputTempFiles(t, filepath.Dir(target)); len(temps) != 0 {
				t.Fatalf("temporary files after close: %v", temps)
			}
		})
	}
}

func TestLazyFileWriter_MissingSymlinkTargetWithoutWrite(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.json")
	link := filepath.Join(dir, "report.json")
	if err := os.Symlink("target.json", link); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}
	_, closeFn, err := resolveOutputWriter(link, "json")
	if err != nil {
		t.Fatal(err)
	}
	if err := closeFn(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("target was created without a write: %v", err)
	}
	if got, err := os.Readlink(link); err != nil || got != "target.json" {
		t.Fatalf("output symlink = %q, %v", got, err)
	}
	if temps := outputTempFiles(t, dir); len(temps) != 0 {
		t.Fatalf("temporary files without a write: %v", temps)
	}
}

func TestLazyFileWriter_InvalidSymlinkTarget(t *testing.T) {
	for _, target := range []string{"missing/report.json", "report.json"} {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			link := filepath.Join(dir, "report.json")
			if err := os.Symlink(filepath.FromSlash(target), link); err != nil {
				t.Skipf("symlinks are unavailable: %v", err)
			}
			w, closeFn, err := resolveOutputWriter(link, "json")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte("report")); err == nil {
				t.Fatal("write to missing parent or cyclic link succeeded")
			}
			if err := closeFn(); err != nil {
				t.Fatal(err)
			}
			if got, err := os.Readlink(link); err != nil || got != filepath.FromSlash(target) {
				t.Fatalf("output symlink = %q, %v", got, err)
			}
			if temps := outputTempFiles(t, dir); len(temps) != 0 {
				t.Fatalf("temporary files after failed write: %v", temps)
			}
		})
	}
}
