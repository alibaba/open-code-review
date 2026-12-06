//go:build windows

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveSelector_RestrictedParent(t *testing.T) {
	user := os.Getenv("USERNAME")
	if user == "" {
		t.Skip("USERNAME environment variable is not set")
	}

	tmp := t.TempDir()
	parent := filepath.Join(tmp, "RestrictedParent")
	repoDir := filepath.Join(parent, "Repo")
	pkgDir := filepath.Join(repoDir, "pkg")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "main.go"), []byte("package pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if out, err := exec.Command("icacls", parent, "/deny", user+":(RD,RA)").CombinedOutput(); err != nil {
		t.Skipf("icacls deny failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	t.Cleanup(func() {
		_ = exec.Command("icacls", parent, "/remove:d", user).Run()
	})

	p := &Provider{repoDir: repoDir}
	got, err := p.resolveSelector("PKG/MAIN.GO")
	if err != nil {
		t.Fatalf("resolveSelector under restricted parent: %v", err)
	}
	if got != "pkg/main.go" {
		t.Fatalf("resolveSelector = %q, want %q", got, "pkg/main.go")
	}
}
