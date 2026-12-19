// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/agent"
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/spf13/cobra"
)

// Cmd-layer tests for shallow-clone ref handling (#634). The pure validation
// step performs no network access; recovery is opt-in via --auto-fetch and
// lives in the diff provider reached through agent.ResolveComparisonInput.

func runGitFixture(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git -C %s %v: %v\n%s", dir, args, err, out)
	}
	return strings.TrimSpace(string(out))
}

type shallowFixture struct {
	upstreamDir string
	cloneDir    string
	mainBranch  string
	mergeBase   string
	mainTip     string
	featureTip  string
}

func newShallowFixture(t *testing.T) *shallowFixture {
	t.Helper()
	up := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test User"},
		{"config", "commit.gpgsign", "false"},
	} {
		runGitFixture(t, up, args...)
	}
	write := func(name, content, msg string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(up, name), []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		runGitFixture(t, up, "add", name)
		runGitFixture(t, up, "commit", "-q", "-m", msg)
	}
	write("f.txt", "c1\n", "c1")
	write("f.txt", "c1\nc2\n", "c2")
	write("f.txt", "c1\nc2\nc3\n", "c3")
	mainBranch := runGitFixture(t, up, "rev-parse", "--abbrev-ref", "HEAD")
	runGitFixture(t, up, "checkout", "-q", "-b", "feature")
	write("feat.txt", "feat1\n", "feat1")
	write("feat.txt", "feat1\nfeat2\n", "feat2")
	featureTip := runGitFixture(t, up, "rev-parse", "HEAD")
	runGitFixture(t, up, "checkout", "-q", mainBranch)
	write("f.txt", "c1\nc2\nc3\nc4\n", "c4")
	write("f.txt", "c1\nc2\nc3\nc4\nc5\n", "c5")
	mainTip := runGitFixture(t, up, "rev-parse", "HEAD")
	mergeBase := runGitFixture(t, up, "merge-base", mainBranch, "feature")

	clone := filepath.Join(t.TempDir(), "clone")
	parent := t.TempDir()
	cmd := exec.Command("git", "-C", parent, "clone", "-q", "--depth", "1", "--single-branch", "--branch", "feature", "file://"+up, clone)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("shallow clone: %v\n%s", err, out)
	}
	return &shallowFixture{
		upstreamDir: up,
		cloneDir:    clone,
		mainBranch:  mainBranch,
		mergeBase:   mergeBase,
		mainTip:     mainTip,
		featureTip:  featureTip,
	}
}

func TestValidateReviewRefsShallowIsPureLocalOnly(t *testing.T) {
	fx := newShallowFixture(t)
	opts := reviewOptions{from: fx.mainBranch, to: fx.featureTip}

	err := validateReviewRefs(fx.cloneDir, opts)
	if err == nil {
		t.Fatal("validateReviewRefs must not recover missing refs; expected today's local error")
	}
	want := fmt.Sprintf("--from value %q is not a valid commit ref", fx.mainBranch)
	if !strings.HasPrefix(err.Error(), want) {
		t.Errorf("error = %q, want prefix %q", err, want)
	}
	if opts.from != fx.mainBranch || opts.to != fx.featureTip {
		t.Errorf("pure validation mutated options: %+v", opts)
	}
	if out, err := exec.Command("git", "-C", fx.cloneDir, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+fx.mainBranch).Output(); err == nil {
		t.Errorf("pure validation fetched remote ref: %s", out)
	}
}

func TestValidateReviewRefsShallowLocalRefsStillValid(t *testing.T) {
	fx := newShallowFixture(t)
	opts := reviewOptions{from: fx.featureTip, to: "HEAD"}
	if err := validateReviewRefs(fx.cloneDir, opts); err != nil {
		t.Fatalf("locally resolvable refs in shallow clone: %v", err)
	}
}

func TestValidateReviewRefSyntaxStillRejectsInjection(t *testing.T) {
	err := validateReviewRefSyntax(reviewOptions{commit: "-O./pwn.sh"})
	if err == nil || !strings.Contains(err.Error(), "must not start with '-'") {
		t.Fatalf("expected option-like ref rejection, got %v", err)
	}
}

func TestAutoFetchRecoversShallowRange(t *testing.T) {
	fx := newShallowFixture(t)
	resolved, err := agent.ResolveComparisonInput(context.Background(), agent.Args{
		RepoDir:   fx.cloneDir,
		From:      fx.mainBranch,
		To:        fx.featureTip,
		GitRunner: gitcmd.New(2),
		AutoFetch: true,
	})
	if err != nil {
		t.Fatalf("ResolveComparisonInput with AutoFetch: %v", err)
	}
	if resolved.ResolvedBase != fx.mergeBase {
		t.Errorf("ResolvedBase = %q, want merge-base %q", resolved.ResolvedBase, fx.mergeBase)
	}
	if resolved.ResolvedHead != fx.featureTip {
		t.Errorf("ResolvedHead = %q, want feature tip %q", resolved.ResolvedHead, fx.featureTip)
	}
}

func TestAutoFetchRecoversOriginPrefixedFrom(t *testing.T) {
	fx := newShallowFixture(t)
	resolved, err := agent.ResolveComparisonInput(context.Background(), agent.Args{
		RepoDir:   fx.cloneDir,
		From:      "origin/" + fx.mainBranch,
		To:        fx.featureTip,
		GitRunner: gitcmd.New(2),
		AutoFetch: true,
	})
	if err != nil {
		t.Fatalf("ResolveComparisonInput with origin/ spelling: %v", err)
	}
	if resolved.ResolvedBase != fx.mergeBase {
		t.Errorf("ResolvedBase = %q, want merge-base %q", resolved.ResolvedBase, fx.mergeBase)
	}
}

func TestAutoFetchOffDoesNotRecover(t *testing.T) {
	fx := newShallowFixture(t)
	_, err := agent.ResolveComparisonInput(context.Background(), agent.Args{
		RepoDir:   fx.cloneDir,
		From:      fx.mainBranch,
		To:        fx.featureTip,
		GitRunner: gitcmd.New(2),
	})
	if err == nil {
		t.Fatal("expected local-only failure without AutoFetch")
	}
	if out, err := exec.Command("git", "-C", fx.cloneDir, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+fx.mainBranch).Output(); err == nil {
		t.Errorf("default path fetched remote ref: %s", out)
	}
}

func TestAutoFetchNoRemoteKeepsError(t *testing.T) {
	fx := newShallowFixture(t)
	runGitFixture(t, fx.cloneDir, "remote", "remove", "origin")
	_, err := agent.ResolveComparisonInput(context.Background(), agent.Args{
		RepoDir:   fx.cloneDir,
		From:      fx.mainBranch,
		To:        fx.featureTip,
		GitRunner: gitcmd.New(2),
		AutoFetch: true,
	})
	if err == nil {
		t.Fatal("expected failure without an origin remote")
	}
}

func TestAutoFetchUnreachableOriginKeepsError(t *testing.T) {
	fx := newShallowFixture(t)
	runGitFixture(t, fx.cloneDir, "remote", "set-url", "origin", "file:///ocr-634-nonexistent-origin")
	_, err := agent.ResolveComparisonInput(context.Background(), agent.Args{
		RepoDir:   fx.cloneDir,
		From:      fx.mainBranch,
		To:        fx.featureTip,
		GitRunner: gitcmd.New(2),
		AutoFetch: true,
	})
	if err == nil {
		t.Fatal("expected failure with an unreachable origin")
	}
}

func TestAutoFetchCommitModeRecoversParent(t *testing.T) {
	fx := newShallowFixture(t)
	parent := runGitFixture(t, fx.upstreamDir, "rev-parse", fx.mainTip+"^")
	resolved, err := agent.ResolveComparisonInput(context.Background(), agent.Args{
		RepoDir:   fx.cloneDir,
		Commit:    fx.mainTip,
		GitRunner: gitcmd.New(2),
		AutoFetch: true,
	})
	if err != nil {
		t.Fatalf("ResolveComparisonInput commit AutoFetch: %v", err)
	}
	if resolved.ResolvedHead != fx.mainTip || resolved.ResolvedBase != parent {
		t.Errorf("resolution = %+v, want head %s base %s", resolved, fx.mainTip, parent)
	}
}

func TestReviewAutoFetchFlagDefaultsOff(t *testing.T) {
	cmd := &cobra.Command{Use: "review"}
	var opts reviewOptions
	registerReviewFlags(cmd, &opts)
	f := cmd.Flags().Lookup("auto-fetch")
	if f == nil {
		t.Fatal("--auto-fetch flag is not registered")
	}
	if f.DefValue != "false" || opts.autoFetch {
		t.Fatalf("--auto-fetch default = %q / %v, want false", f.DefValue, opts.autoFetch)
	}
	if err := cmd.Flags().Parse([]string{"--auto-fetch"}); err != nil {
		t.Fatalf("parse --auto-fetch: %v", err)
	}
	if !opts.autoFetch {
		t.Fatal("--auto-fetch did not set opts.autoFetch")
	}
}

func TestAutoFetchRecoversBareToBranch(t *testing.T) {
	fx := newShallowFixture(t)
	resolved, err := agent.ResolveComparisonInput(context.Background(), agent.Args{
		RepoDir:   fx.cloneDir,
		From:      fx.featureTip,
		To:        fx.mainBranch,
		GitRunner: gitcmd.New(2),
		AutoFetch: true,
	})
	if err != nil {
		t.Fatalf("ResolveComparisonInput bare --to: %v", err)
	}
	if resolved.ResolvedHead != fx.mainTip || resolved.ResolvedBase != fx.mergeBase {
		t.Errorf("resolution = %+v, want head %s base %s", resolved, fx.mainTip, fx.mergeBase)
	}
}

func TestAutoFetchRecoversBareCommitBranch(t *testing.T) {
	fx := newShallowFixture(t)
	parent := runGitFixture(t, fx.upstreamDir, "rev-parse", fx.mainTip+"^")
	resolved, err := agent.ResolveComparisonInput(context.Background(), agent.Args{
		RepoDir:   fx.cloneDir,
		Commit:    fx.mainBranch,
		GitRunner: gitcmd.New(2),
		AutoFetch: true,
	})
	if err != nil {
		t.Fatalf("ResolveComparisonInput bare --commit: %v", err)
	}
	if resolved.ResolvedHead != fx.mainTip || resolved.ResolvedBase != parent {
		t.Errorf("resolution = %+v, want head %s base %s", resolved, fx.mainTip, parent)
	}
}

func TestRefreshRecoveredCommitBackground(t *testing.T) {
	fx := newShallowFixture(t)
	resolution, err := agent.ResolveComparisonInput(context.Background(), agent.Args{
		RepoDir:   fx.cloneDir,
		Commit:    fx.mainTip,
		GitRunner: gitcmd.New(2),
		AutoFetch: true,
	})
	if err != nil {
		t.Fatalf("ResolveComparisonInput: %v", err)
	}
	opts := reviewOptions{commit: fx.mainTip, autoFetch: true}
	refreshRecoveredCommitBackground(fx.cloneDir, &opts, resolution)
	if opts.background != "c5" {
		t.Errorf("background = %q, want recovered commit message %q", opts.background, "c5")
	}
}
