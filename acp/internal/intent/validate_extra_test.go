// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package intent

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestGitRepoRejectsEmptyRef(t *testing.T) {
	if err := (GitRepo{}).ResolveCommit(context.Background(), ""); err == nil {
		t.Fatal("expected empty ref error")
	}
}

func TestGitRepoResolvesHead(t *testing.T) {
	dir := t.TempDir()
	localVars, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range strings.Fields(string(localVars)) {
		if _, set := os.LookupEnv(key); set {
			t.Setenv(key, "")
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, args := range [][]string{
		{"init"},
		{"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "maintenance.auto=false", "commit", "--allow-empty", "-m", "initial"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
	}
	repo := GitRepo{Dir: dir}
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_VALUE_0", "false")
	t.Setenv("GIT_CONFIG_KEY_0", "")
	if err := os.Unsetenv("GIT_CONFIG_KEY_0"); err != nil {
		t.Fatal(err)
	}
	if err := repo.ResolveCommit(t.Context(), "HEAD"); err != nil {
		t.Fatal(err)
	}
	if err := repo.ResolveCommit(t.Context(), "HEAD~1"); err == nil {
		t.Fatal("initial commit unexpectedly has a parent")
	}
}
