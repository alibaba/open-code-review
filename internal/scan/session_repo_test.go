// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"os"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
)

func TestNewAgent_UsesSessionRepoDirForPersistedSession(t *testing.T) {
	t.Setenv("OCR_HOME", t.TempDir())
	scanDir := t.TempDir()
	sessionRepo := t.TempDir()

	a := NewAgent(Args{
		RepoDir:        scanDir,
		SessionRepoDir: sessionRepo,
		Template:       makeTemplateWithFullScan(),
	})
	defer func() {
		if a.Session() != nil {
			a.Session().Finalize()
		}
	}()

	if a.Session() == nil {
		t.Fatal("NewAgent did not create a session")
	}
	if a.Session().RepoDir != sessionRepo {
		t.Fatalf("session RepoDir = %q, want %q", a.Session().RepoDir, sessionRepo)
	}
	path, err := session.SessionFilePath(sessionRepo, a.Session().SessionID)
	if err != nil {
		t.Fatalf("SessionFilePath: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("session file not stored under SessionRepoDir: %v", err)
	}
}

func TestAgent_SubdirScanUsesSessionRelativePaths(t *testing.T) {
	a := &Agent{args: Args{ScanDir: "pkg-a"}}
	if got := a.sessionPath("shared.go"); got != "pkg-a/shared.go" {
		t.Fatalf("sessionPath = %q, want pkg-a/shared.go", got)
	}
	if got := a.localPath("pkg-a/shared.go"); got != "shared.go" {
		t.Fatalf("localPath = %q, want shared.go", got)
	}
	in := []model.LlmComment{{Path: "shared.go", Content: "x"}}
	got := a.sessionComments(in)
	if len(got) != 1 || got[0].Path != "pkg-a/shared.go" {
		t.Fatalf("sessionComments = %+v", got)
	}
	if in[0].Path != "shared.go" {
		t.Fatalf("sessionComments mutated input: %+v", in)
	}
	back := a.localComments(got)
	if len(back) != 1 || back[0].Path != "shared.go" {
		t.Fatalf("localComments = %+v", back)
	}
	it := model.ScanItem{Path: "shared.go", Content: "package p\n"}
	fpA := a.fingerprintForItem(it)
	b := &Agent{args: Args{ScanDir: "pkg-b"}}
	fpB := b.fingerprintForItem(it)
	if fpA == fpB {
		t.Fatalf("fingerprint must include scan directory: %s", fpA)
	}
	root := &Agent{}
	if got := root.sessionPath("shared.go"); got != "shared.go" {
		t.Fatalf("root sessionPath = %q, want shared.go", got)
	}
	if got := root.fingerprintForItem(it); got != scanItemFingerprint(it) {
		t.Fatalf("root fingerprint must match plain fingerprint")
	}
}
