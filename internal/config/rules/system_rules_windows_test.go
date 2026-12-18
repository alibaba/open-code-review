//go:build windows

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package rules

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/pathutil"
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

func TestLoadProjectRule_RestrictedParentAndJunctionConfinement(t *testing.T) {
	tmp := t.TempDir()
	parent := filepath.Join(tmp, "RestrictedParent")
	repoDir := filepath.Join(parent, "Repo")
	cfgDir := filepath.Join(repoDir, ".opencodereview")
	docsDir := filepath.Join(repoDir, "docs")
	outsideDir := filepath.Join(tmp, "Outside")

	for _, d := range []string{cfgDir, docsDir, outsideDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(docsDir, "go.md"), []byte("internal go rule\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideDir, "secret.md"), []byte("OUTSIDE SECRET\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	juncEscape := filepath.Join(repoDir, "escape")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", juncEscape, outsideDir).CombinedOutput(); err != nil {
		t.Skipf("mklink /J failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}

	cfgData, err := json.Marshal(ProjectRule{
		Rules: []ProjectRuleEntry{
			{Path: "**/*.go", Rule: "docs/go.md"},
			{Path: "**/*.ts", Rule: "escape/secret.md"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "rule.json"), cfgData, 0o644); err != nil {
		t.Fatal(err)
	}

	denyParentACL(t, parent)

	pr, err := loadProjectRule(repoDir, false)
	if err != nil {
		t.Fatalf("loadProjectRule failed under restricted parent: %v", err)
	}
	if pr == nil || len(pr.Rules) != 2 {
		t.Fatalf("expected 2 project rules, got %+v", pr)
	}
	if pr.Rules[0].Rule != "internal go rule" {
		t.Errorf("in-repo rule = %q, want %q", pr.Rules[0].Rule, "internal go rule")
	}
	if pr.Rules[1].Rule != "" {
		t.Errorf("external junction rule must be blocked, got %q", pr.Rules[1].Rule)
	}

	if _, err := loadProjectRule(repoDir, true); !errors.Is(err, pathutil.ErrOutsideBase) {
		t.Errorf("strict loadProjectRule error = %v, want ErrOutsideBase", err)
	}
}
