// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/session"
)

func sameCleanPath(t *testing.T, got, want string) bool {
	t.Helper()
	g, gerr := filepath.EvalSymlinks(got)
	w, werr := filepath.EvalSymlinks(want)
	if gerr != nil || werr != nil {
		return filepath.Clean(got) == filepath.Clean(want)
	}
	return filepath.Clean(g) == filepath.Clean(w)
}

func TestResolveWorkingDirForSession_AnchorsGitSubdir(t *testing.T) {
	repo := initTestGitRepo(t)
	sub := filepath.Join(repo, "pkg", "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := resolveWorkingDirForSession(sub)
	if err != nil {
		t.Fatalf("resolveWorkingDirForSession(%q): %v", sub, err)
	}
	if !sameCleanPath(t, got, repo) {
		t.Errorf("session repo = %q, want git top-level %q", got, repo)
	}
}

func TestResolveWorkingDirForSession_KeepsPlainDir(t *testing.T) {
	dir := t.TempDir()
	got, err := resolveWorkingDirForSession(dir)
	if err != nil {
		t.Fatalf("resolveWorkingDirForSession(%q): %v", dir, err)
	}
	if !sameCleanPath(t, got, dir) {
		t.Errorf("session repo = %q, want plain directory %q", got, dir)
	}
}

func TestResolveScanSessionRepoDir(t *testing.T) {
	repo := initTestGitRepo(t)
	sub := filepath.Join(repo, "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	if got := resolveScanSessionRepoDir(sub, true); !sameCleanPath(t, got, repo) {
		t.Errorf("git scan session repo = %q, want %q", got, repo)
	}
	if got := resolveScanSessionRepoDir(sub, false); !sameCleanPath(t, got, sub) {
		t.Errorf("non-git scan session repo = %q, want %q", got, sub)
	}
}

func TestRunSessionList_FromGitSubdirFindsRepoSessions(t *testing.T) {
	t.Setenv("OCR_HOME", t.TempDir())
	repo := initTestGitRepo(t)
	sub := filepath.Join(repo, "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	reviewRepo, err := resolveWorkingDirForSession(repo)
	if err != nil {
		t.Fatal(err)
	}
	sh := session.New(reviewRepo, "main", "test-model", session.SessionOptions{ReviewMode: session.ReviewModeWorkspace})
	sh.Finalize()

	t.Chdir(sub)
	out := captureStdout(t, func() {
		if err := runSessionListCompat([]string{"--json"}); err != nil {
			t.Fatalf("runSessionListCompat: %v", err)
		}
	})
	var sessions []session.Summary
	if err := json.Unmarshal([]byte(out), &sessions); err != nil {
		t.Fatalf("decode sessions: %v (output %q)", err, out)
	}
	if len(sessions) != 1 || sessions[0].SessionID != sh.SessionID {
		t.Fatalf("sessions = %+v, want %s", sessions, sh.SessionID)
	}
}

func TestScanDirRelativeToTop(t *testing.T) {
	repo := initTestGitRepo(t)
	sub := filepath.Join(repo, "pkg", "a")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := scanDirRelativeToTop(repo); got != "" {
		t.Errorf("root scanDir = %q, want empty", got)
	}
	if got := scanDirRelativeToTop(sub); got != "pkg/a" {
		t.Errorf("subdir scanDir = %q, want pkg/a", got)
	}
}

func TestLoadScanResumeState_RejectsDifferentScanDir(t *testing.T) {
	setTestHome(t, t.TempDir())
	repo := initTestGitRepo(t)
	sh := session.New(repo, "main", "test-model", session.SessionOptions{
		ReviewMode: session.ReviewModeFullScan,
		ScanDir:    "pkg-a",
	})
	sh.RecordReviewItemDone("pkg-a/shared.go", "pkg-a/shared.go", "pkg-a/shared.go", "fp-shared", nil)
	if err := sh.Finalize(); err != nil {
		t.Fatalf("Finalize: %v", err)
	}

	if _, err := loadScanResumeState(repo, scanOptions{resume: sh.SessionID}, nil, "pkg-a"); err != nil {
		t.Fatalf("resume from same subdir: %v", err)
	}
	_, err := loadScanResumeState(repo, scanOptions{resume: sh.SessionID}, nil, "pkg-b")
	if err == nil || !strings.Contains(err.Error(), "scan directory") {
		t.Fatalf("resume from other subdir error = %v, want scan directory mismatch", err)
	}
}
