// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"os"
	"testing"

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
