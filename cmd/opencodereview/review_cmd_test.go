// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/session"
	"github.com/spf13/cobra"
)

func TestReviewTimeoutFlag(t *testing.T) {
	for _, args := range [][]string{nil, {"--review-timeout", "0"}} {
		opts, err := parseReviewFlags(args)
		if err != nil || opts.reviewTimeout != 0 {
			t.Fatalf("%v: timeout = %v, err = %v", args, opts.reviewTimeout, err)
		}
	}
	opts, err := parseReviewFlags([]string{"--review-timeout", "2m30s", "--timeout", "0"})
	if err != nil || opts.reviewTimeout != 150*time.Second || opts.concurrentTaskTimeout != 0 {
		t.Fatalf("review timeout = %v, task timeout = %d, err = %v", opts.reviewTimeout, opts.concurrentTaskTimeout, err)
	}
	for _, value := range []string{"-1s", "30"} {
		if _, err := parseReviewFlags([]string{"--review-timeout", value}); err == nil || !strings.Contains(err.Error(), "--review-timeout") {
			t.Errorf("--review-timeout %s: %v", value, err)
		}
	}
}

func TestReviewTimeoutDuringInput(t *testing.T) {
	repo := retryTestRepo(t)
	startFakeLLM(t, newFakeLLM())
	out, _, err := runReviewCapturingBoth(t, repo, "json", "--review-timeout", "1ns")
	var got jsonOutput
	if err == nil || json.Unmarshal([]byte(out), &got) != nil || got.Manifest == nil || got.Manifest.RunFailure == nil || got.Manifest.RunFailure.Classification != session.RunFailureTimeout {
		t.Fatalf("expected a run timeout, got %s (%v)", out, err)
	}
}

func startBlockedReview(t *testing.T, block func(*fakeLLM, []byte) bool) {
	t.Helper()
	server := newFakeLLM()
	startFakeLLM(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		if block(server, body) {
			select {
			case <-r.Context().Done():
			case <-time.After(10 * time.Second):
				t.Error("review deadline did not cancel the active request")
			}
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		server.ServeHTTP(w, r)
	}))
}

func TestReviewTimeoutPreservesCompletedCoverage(t *testing.T) {
	repo := retryTestRepo(t)
	var calls atomic.Int32
	startBlockedReview(t, func(server *fakeLLM, body []byte) bool {
		return server.fileOf(body) != "unknown" && calls.Add(1) == 2
	})
	out, stderr, err := runReviewCapturingBoth(t, repo, "json", "--concurrency", "1", "--review-timeout", "2s")
	if !errors.Is(err, context.DeadlineExceeded) || calls.Load() != 2 {
		t.Fatalf("calls = %d, err = %v, stderr = %s", calls.Load(), err, stderr)
	}
	var got jsonOutput
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Manifest == nil || got.Manifest.TerminalState != session.StatePartial {
		t.Fatalf("expected a partial report, got %s (%v)", out, err)
	}
	coverage := got.Manifest.Coverage
	if len(coverage.Completed) != 1 || len(coverage.Failed) != len(markers)-1 {
		t.Fatalf("unexpected coverage: %+v", coverage)
	}
	for _, item := range coverage.Failed {
		if item.Classification != session.FailureTimeout || item.Reason != "review deadline exceeded" {
			t.Errorf("unexpected timeout for %s: %+v", item.Path, item)
		}
	}
}

func TestReviewTimeoutWhileAnalysisStillRunning(t *testing.T) {
	repo := retryTestRepo(t)
	startBlockedReview(t, func(_ *fakeLLM, body []byte) bool {
		return bytes.Contains(body, []byte("submit_analysis"))
	})
	out, _, err := runReviewCapturingBoth(t, repo, "json", "--analysis", "--review-timeout", "2s", "--timeout", "0")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline error, got %v", err)
	}
	var got jsonOutput
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Manifest == nil || got.Manifest.TerminalState != session.StateComplete || got.AnalysisMeta == nil || got.AnalysisMeta.Status != "failed" {
		t.Fatalf("expected a completed review and interrupted analysis, got %s (%v)", out, err)
	}
}

func TestReviewPlanningOptIn(test *testing.T) {
	for _, scenario := range []struct {
		name     string
		lines    int
		args     []string
		wantPlan bool
	}{
		{"default", 60, nil, false},
		{"high effort", 60, []string{"--effort", "high"}, false},
		{"opt in", 60, []string{"--plan"}, true},
		{"low effort", 60, []string{"--effort", "low", "--plan"}, true},
		{"small change", 1, []string{"--plan"}, false},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			repo, _ := initRepoWithCommit(test, "base")
			source := "package example\n" + strings.Repeat("var _ = 1\n", scenario.lines)
			if err := os.WriteFile(filepath.Join(repo, "example.go"), []byte(source), 0o600); err != nil {
				test.Fatal(err)
			}
			retryTestGit(test, repo, "add", "example.go")
			retryTestGit(test, repo, "commit", "-qm", "change")

			server := newFakeLLM()
			var planCalls, mainCalls atomic.Int32
			startFakeLLM(test, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				body, err := io.ReadAll(request.Body)
				if err != nil {
					test.Error(err)
					return
				}
				if !bytes.Contains(body, []byte(`"tools"`)) {
					planCalls.Add(1)
				} else if mainCalls.Add(1) == 1 {
					if bytes.Contains(body, []byte("### Review Plan")) != scenario.wantPlan ||
						bytes.Contains(body, []byte("plan: read the diff, then call task_done")) != scenario.wantPlan {
						test.Errorf("unexpected planning guidance in first review request, want plan: %t", scenario.wantPlan)
					}
				}
				request.Body = io.NopCloser(bytes.NewReader(body))
				server.ServeHTTP(writer, request)
			}))
			if _, stderr, err := runReviewCapturingBoth(test, repo, "json", scenario.args...); err != nil {
				test.Fatalf("review failed: %v\n%s", err, stderr)
			}
			if mainCalls.Load() == 0 || (planCalls.Load() > 0) != scenario.wantPlan {
				test.Fatalf("main calls = %d, plan calls = %d, want plan: %t", mainCalls.Load(), planCalls.Load(), scenario.wantPlan)
			}
		})
	}
}

func TestCommandsRejectToolsOverride(t *testing.T) {
	for _, command := range []string{"review", "scan"} {
		for _, args := range [][]string{
			{"--tools", "custom-tools.json"},
			{"--tools=custom-tools.json"},
			{"--tools="},
			{"--preview", "--tools", "custom-tools.json"},
			{"--preview", "--tools=custom-tools.json"},
		} {
			t.Run(command+"/"+strings.Join(args, " "), func(t *testing.T) {
				var err error
				if command == "review" {
					_, err = parseReviewFlags(args)
				} else {
					_, err = parseScanFlags(args)
				}
				if err == nil || !strings.Contains(err.Error(), "unknown flag: --tools") {
					t.Fatalf("got %v, want unknown tools flag", err)
				}
			})
		}
	}
}

func TestCommandsToolFlags(t *testing.T) {
	for _, command := range []string{"review", "scan"} {
		t.Run(command, func(t *testing.T) {
			cmd := &cobra.Command{Use: command}
			if command == "review" {
				registerReviewFlags(cmd, &reviewOptions{})
			} else {
				registerScanFlags(cmd, &scanOptions{})
			}
			if cmd.Flags().Lookup("tools") != nil || strings.Contains(cmd.Flags().FlagUsages(), "--tools") {
				t.Fatal("removed tools override is still advertised")
			}
			if cmd.Flags().Lookup("max-tools") == nil {
				t.Fatal("tool round budget flag must remain available")
			}
		})
	}
}

func TestResolveReviewMaxTools(t *testing.T) {
	tests := []struct {
		name            string
		templateDefault int
		cliValue        int
		want            int
	}{
		{name: "template default", templateDefault: 100, cliValue: 0, want: 100},
		{name: "minimum override", templateDefault: 100, cliValue: 50, want: 50},
		{name: "lower override", templateDefault: 100, cliValue: 75, want: 75},
		{name: "equal override", templateDefault: 100, cliValue: 100, want: 100},
		{name: "higher override", templateDefault: 100, cliValue: 125, want: 125},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveMaxTools(tt.templateDefault, tt.cliValue); got != tt.want {
				t.Errorf("resolveMaxTools() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestValidateReviewRefsRejectsOptionLikeCommit(t *testing.T) {
	err := validateReviewRefs(t.TempDir(), reviewOptions{commit: "-O./pwn.sh"})
	if err == nil {
		t.Fatal("expected option-like --commit ref to be rejected")
	}
	if !strings.Contains(err.Error(), "--commit") || !strings.Contains(err.Error(), "must not start with '-'") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestReviewResultErrorUsesManifestTerminalState(t *testing.T) {
	for _, state := range []session.TerminalState{session.StateComplete, session.StateSkipped} {
		if err := reviewResultError(nil, &session.RunManifest{TerminalState: state}); err != nil {
			t.Errorf("state %q returned error: %v", state, err)
		}
	}
	timeoutPartial := &session.RunManifest{
		TerminalState: session.StatePartial,
		Coverage: session.Coverage{
			Selected:  []session.CoverageItem{{ItemID: "a"}, {ItemID: "b"}},
			Completed: []session.CoverageItem{{ItemID: "a"}},
			Failed:    []session.CoverageItem{{ItemID: "b", Classification: session.FailureTimeout}},
		},
	}
	if err := reviewResultError(nil, timeoutPartial); err == nil ||
		!strings.Contains(err.Error(), "1 of 2 selected item(s) failed") {
		t.Fatalf("partial timeout must produce a process error with item counts: %v", err)
	}
	providerPartial := *timeoutPartial
	providerPartial.Coverage.Failed = []session.CoverageItem{{ItemID: "b", Classification: session.FailureProvider}}
	if err := reviewResultError(nil, &providerPartial); err == nil {
		t.Fatal("partial provider failure must produce a process error")
	}
	if err := reviewResultError(nil, &session.RunManifest{TerminalState: session.StateFailed}); err == nil {
		t.Fatal("failed manifest must produce a process error")
	}
	err := reviewResultError(nil, &session.RunManifest{
		TerminalState: session.StateFailed,
		RunFailure:    &session.RunFailure{Classification: session.RunFailureInput, Reason: "diff resolution failed"},
	})
	if err == nil || !strings.Contains(err.Error(), string(session.RunFailureInput)) || !strings.Contains(err.Error(), "diff resolution failed") {
		t.Fatalf("run failure detail missing from error: %v", err)
	}
	err = reviewResultError(nil, &session.RunManifest{
		TerminalState: session.StateFailed,
		Coverage: session.Coverage{
			Selected: []session.CoverageItem{{ItemID: "a"}, {ItemID: "b"}},
			Failed:   []session.CoverageItem{{ItemID: "a"}, {ItemID: "b"}},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "2 of 2 selected item(s) failed") {
		t.Fatalf("failed item counts missing from error: %v", err)
	}
	// A controlled budget stop records no run_failure. It is the one partial
	// outcome that remains successful when anything was covered.
	budgetPartial := &session.RunManifest{
		TerminalState: session.StatePartial,
		Coverage: session.Coverage{
			Selected:  []session.CoverageItem{{ItemID: "a"}, {ItemID: "b"}},
			Completed: []session.CoverageItem{{ItemID: "a"}},
			Failed:    []session.CoverageItem{{ItemID: "b", Classification: session.FailureBudget}},
		},
	}
	if err := reviewResultError(nil, budgetPartial); err != nil {
		t.Fatalf("budget stop with usable coverage must not produce a process error: %v", err)
	}
	mixedPartial := *budgetPartial
	mixedPartial.Coverage.Failed = append(mixedPartial.Coverage.Failed,
		session.CoverageItem{ItemID: "c", Classification: session.FailureTimeout})
	mixedPartial.Coverage.Selected = append(mixedPartial.Coverage.Selected,
		session.CoverageItem{ItemID: "c"})
	if err := reviewResultError(nil, &mixedPartial); err == nil {
		t.Fatal("a timeout must make mixed budget coverage exit non-zero")
	}
	// When the cap stopped the run before any file completed, every selected item
	// is failed(budget): no usable coverage, so it must exit non-zero even though
	// no run_failure was recorded. This boundary is deliberate, not incidental —
	// one covered item is the difference between exit 0 and exit non-zero.
	budgetAllFailed := &session.RunManifest{
		TerminalState: session.StateFailed,
		Coverage: session.Coverage{
			Selected: []session.CoverageItem{{ItemID: "a"}, {ItemID: "b"}},
			Failed: []session.CoverageItem{
				{ItemID: "a", Classification: session.FailureBudget},
				{ItemID: "b", Classification: session.FailureBudget},
			},
		},
	}
	if err := reviewResultError(nil, budgetAllFailed); err == nil ||
		!strings.Contains(err.Error(), "2 of 2 selected item(s) failed") {
		t.Fatalf("budget stop that covered nothing must produce a process error: %v", err)
	}
	want := errors.New("dispatch failed")
	if err := reviewResultError(want, budgetPartial); !errors.Is(err, want) {
		t.Fatalf("run error not preserved: %v", err)
	}
}

func TestValidateReviewRefsRejectsOptionLikeRangeRef(t *testing.T) {
	err := validateReviewRefs(t.TempDir(), reviewOptions{to: "-O./pwn.sh"})
	if err == nil {
		t.Fatal("expected option-like --to ref to be rejected")
	}
	if !strings.Contains(err.Error(), "--to") || !strings.Contains(err.Error(), "must not start with '-'") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseReviewFlagsRejectsToWithoutFrom(t *testing.T) {
	_, err := parseReviewFlags([]string{"--to", "HEAD"})
	if err == nil {
		t.Fatal("expected --to without --from to fail")
	}
	if !strings.Contains(err.Error(), "--from is required when --to is specified") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseReviewFlagsFromWithoutToDefaultsToHead(t *testing.T) {
	opts, err := parseReviewFlags([]string{"--from", "main"})
	if err != nil {
		t.Fatalf("--from without --to must be accepted: %v", err)
	}
	if opts.from != "main" || opts.to != "HEAD" {
		t.Fatalf("from = %q, to = %q, want from=main to=HEAD", opts.from, opts.to)
	}
}

// A review that fails flag validation must exit before any session is created,
// so nothing is persisted under $HOME/.opencodereview (scenario 5: no artifacts).
func TestRunReviewFlagValidationWritesNoArtifacts(t *testing.T) {
	home := t.TempDir()
	setTestHome(t, home)

	// --to without --from is rejected in parseReviewFlags, before loadCommonContext,
	// git resolution, session.New, or any manifest work.
	if err := runReview([]string{"--to", "HEAD"}); err == nil {
		t.Fatal("expected --to without --from to fail")
	}

	if _, err := os.Stat(filepath.Join(home, ".opencodereview")); !os.IsNotExist(err) {
		t.Fatalf("validation failure left artifacts under $HOME/.opencodereview (stat err = %v)", err)
	}
}

func TestParseReviewFlagsAllowsFromAndTo(t *testing.T) {
	opts, err := parseReviewFlags([]string{"--from", "main", "--to", "HEAD"})
	if err != nil {
		t.Fatalf("expected --from/--to to pass, got: %v", err)
	}
	if opts.from != "main" || opts.to != "HEAD" {
		t.Fatalf("unexpected opts: from=%q to=%q", opts.from, opts.to)
	}
}
