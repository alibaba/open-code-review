//go:build windows

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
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

func TestReadWorkspaceFileForDiff_RestrictedParentAndJunctions(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(subDir, "main.go"), []byte("package pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideDir, "secret.txt"), []byte("TOP_SECRET\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(repoDir, "junc-pkg"), subDir).CombinedOutput(); err != nil {
		t.Skipf("mklink /J internal failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(repoDir, "junc-escape"), outsideDir).CombinedOutput(); err != nil {
		t.Skipf("mklink /J external failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}

	denyParentACL(t, parent)

	got, err := readWorkspaceFileForDiff(repoDir, "pkg/main.go")
	if err != nil {
		t.Fatalf("readWorkspaceFileForDiff(pkg/main.go) under restricted parent: %v", err)
	}
	if string(got) != "package pkg\n" {
		t.Fatalf("content = %q, want %q", got, "package pkg\n")
	}

	gotInternal, err := readWorkspaceFileForDiff(repoDir, "junc-pkg/main.go")
	if err != nil {
		t.Fatalf("readWorkspaceFileForDiff(junc-pkg/main.go) under restricted parent: %v", err)
	}
	if string(gotInternal) != "package pkg\n" {
		t.Fatalf("internal junction content = %q, want %q", gotInternal, "package pkg\n")
	}

	_, err = readWorkspaceFileForDiff(repoDir, "junc-escape/secret.txt")
	if err == nil {
		t.Fatal("expected external junction read to be rejected")
	}
	if !strings.Contains(err.Error(), "outside repository") {
		t.Fatalf("external junction error = %q, want outside-repository message", err)
	}
}
