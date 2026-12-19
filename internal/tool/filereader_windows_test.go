//go:build windows

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func denyParentACL(t *testing.T, target string) {
	t.Helper()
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
	cmd := exec.Command("icacls", target, "/deny", principal+":(RD,RA)")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("icacls deny failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	t.Cleanup(func() {
		_ = exec.Command("icacls", target, "/remove:d", principal).Run()
	})
}

func TestFileReader_RestrictedParentAndJunctions(t *testing.T) {
	tmp := t.TempDir()
	parent := filepath.Join(tmp, "RestrictedParent")
	repoDir := filepath.Join(parent, "Repo")
	subDir := filepath.Join(repoDir, "pkg")
	outsideDir := filepath.Join(tmp, "Outside")

	for _, d := range []string{subDir, outsideDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(subDir, "main.go"), []byte("package pkg\nfunc F() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideDir, "secret.txt"), []byte("TOP_SECRET\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(repoDir, "junc-escape"), outsideDir).CombinedOutput(); err != nil {
		t.Skipf("mklink /J failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}

	denyParentACL(t, parent)

	fr := &FileReader{
		RepoDir: repoDir,
		Mode:    ModeWorkspace,
	}

	content, err := fr.Read(context.Background(), "pkg/main.go")
	if err != nil {
		t.Fatalf("Read(pkg/main.go) under restricted parent: %v", err)
	}
	if !strings.Contains(content, "package pkg") {
		t.Fatalf("Read content = %q, want package pkg", content)
	}

	if _, err := fr.Read(context.Background(), "junc-escape/secret.txt"); err == nil || !strings.Contains(err.Error(), "outside repository") {
		t.Fatalf("Read(junc-escape/secret.txt) error = %v, want outside-repository error", err)
	}

	if _, err := fr.Read(context.Background(), "pkg/missing.go"); err == nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Read(pkg/missing.go) error = %v, want os.ErrNotExist", err)
	}

	if _, err := fr.Read(context.Background(), "junc-escape/missing.txt"); err == nil || !strings.Contains(err.Error(), "outside repository") {
		t.Fatalf("Read(junc-escape/missing.txt) error = %v, want outside-repository error", err)
	}
}
