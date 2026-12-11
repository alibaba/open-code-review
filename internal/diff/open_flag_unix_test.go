//go:build unix

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

func TestSnapshotOpensVerifiedFilesWithoutBlocking(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.WriteFile("regular", []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := root.Stat("regular")
	if err != nil {
		t.Fatal(err)
	}
	file, err := openUntrackedFile(root, "regular", info)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	flags, err := unix.FcntlInt(file.Fd(), unix.F_GETFL, 0)
	if err != nil || flags&unix.O_NONBLOCK == 0 {
		t.Fatalf("nonblocking open flags = %d, %v", flags, err)
	}
	if err := root.WriteFile("another", nil, 0600); err != nil {
		t.Fatal(err)
	}
	if file, err := openUntrackedFile(root, "another", info); err == nil {
		file.Close()
		t.Fatal("accepted a different file")
	}
}
