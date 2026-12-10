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

	"golang.org/x/sys/windows"
)

func TestResolveSelector_RestrictedParent(t *testing.T) {
	var principal string
	if tokUser, err := windows.GetCurrentProcessToken().GetTokenUser(); err == nil && tokUser != nil && tokUser.User.Sid != nil {
		principal = "*" + tokUser.User.Sid.String()
	} else {
		user := os.Getenv("USERNAME")
		if user == "" {
			t.Skip("cannot determine current Windows user principal")
		}
		if domain := os.Getenv("USERDOMAIN"); domain != "" {
			principal = domain + `\` + user
		} else {
			principal = user
		}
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

	if out, err := exec.Command("icacls", parent, "/deny", principal+":(RD,RA)").CombinedOutput(); err != nil {
		t.Skipf("icacls deny failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	t.Cleanup(func() {
		_ = exec.Command("icacls", parent, "/remove:d", principal).Run()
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
