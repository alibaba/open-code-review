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
	"time"
)

func TestLoadBackgroundFile_RejectsFIFOWithoutBlocking(t *testing.T) {
	fifoPath := filepath.Join(t.TempDir(), "pipe.md")
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := loadBackgroundFile(fifoPath)
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected an error for a FIFO background file, got nil")
		}
		if !strings.Contains(err.Error(), "regular file") {
			t.Errorf("error = %q, want it to mention 'regular file'", err)
		}
	case <-time.After(2 * time.Second):
		// Unblock the blocked open in the failing-before-fix case so test teardown
		// does not leak a goroutine.
		if w, err := os.OpenFile(fifoPath, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			_ = w.Close()
		}
		t.Fatal("loadBackgroundFile blocked on FIFO instead of rejecting it immediately")
	}
}

func TestLoadBackgroundFile_RejectsCharDevice(t *testing.T) {
	if _, err := os.Stat("/dev/null"); err != nil {
		t.Skip("/dev/null not available")
	}
	_, err := loadBackgroundFile("/dev/null")
	if err == nil {
		t.Fatal("expected an error for a character device, got nil")
	}
	if !strings.Contains(err.Error(), "regular file") {
		t.Errorf("error = %q, want it to mention 'regular file'", err)
	}
}

func TestLoadBackgroundFile_Symlinks(t *testing.T) {
	dir := t.TempDir()

	// Symlink to a regular file must still work.
	regularPath := filepath.Join(dir, "real.md")
	if err := os.WriteFile(regularPath, []byte("Symlinked background."), 0o600); err != nil {
		t.Fatalf("write regular file: %v", err)
	}
	linkToRegular := filepath.Join(dir, "link-regular.md")
	if err := os.Symlink(regularPath, linkToRegular); err != nil {
		t.Fatalf("symlink regular: %v", err)
	}
	got, err := loadBackgroundFile(linkToRegular)
	if err != nil {
		t.Fatalf("expected symlink to regular file to succeed, got: %v", err)
	}
	if !strings.Contains(got, "Symlinked background.") {
		t.Errorf("unexpected content from symlink: %q", got)
	}

	// Symlink to a FIFO must be rejected immediately without blocking.
	fifoPath := filepath.Join(dir, "pipe.md")
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}
	linkToFIFO := filepath.Join(dir, "link-fifo.md")
	if err := os.Symlink(fifoPath, linkToFIFO); err != nil {
		t.Fatalf("symlink fifo: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := loadBackgroundFile(linkToFIFO)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "regular file") {
			t.Errorf("symlink to FIFO error = %v, want 'regular file' error", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("loadBackgroundFile blocked on symlink to FIFO")
	}
}
