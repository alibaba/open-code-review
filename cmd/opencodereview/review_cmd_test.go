// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alibaba/open-code-review/internal/session"
	"github.com/spf13/cobra"
)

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

func TestExtractReasoningLabel(t *testing.T) {
	tests := []struct {
		name      string
		extraBody map[string]any
		protocol  string
		want      string
	}{
		{name: "nil", extraBody: nil, want: ""},
		{name: "empty", extraBody: map[string]any{}, want: ""},
		{
			name:      "responses reasoning effort",
			extraBody: map[string]any{"reasoning": map[string]any{"effort": " HIGH "}},
			protocol:  "openai-responses",
			want:      "high",
		},
		{
			name:      "chat completions reasoning_effort",
			extraBody: map[string]any{"reasoning_effort": "Low"},
			protocol:  "openai",
			want:      "low",
		},
		{
			name:      "responses takes precedence over top-level reasoning_effort on openai-responses",
			extraBody: map[string]any{"reasoning": map[string]any{"effort": "medium"}, "reasoning_effort": "low"},
			protocol:  "openai-responses",
			want:      "medium",
		},
		{
			name:      "openai prefers top-level reasoning_effort over stale null reasoning.effort",
			extraBody: map[string]any{"reasoning": map[string]any{"effort": nil}, "reasoning_effort": "high"},
			protocol:  "openai",
			want:      "high",
		},
		{
			name:      "anthropic ignores leftover reasoning_effort and reads thinking",
			extraBody: map[string]any{"thinking": map[string]any{"type": "disabled"}, "reasoning_effort": "high"},
			protocol:  "anthropic",
			want:      "off",
		},
		{
			name:      "anthropic-bedrock ignores leftover reasoning_effort and reads thinking",
			extraBody: map[string]any{"thinking": map[string]any{"type": "disabled"}, "reasoning_effort": "high"},
			protocol:  "anthropic-bedrock",
			want:      "off",
		},
		{
			name:      "anthropic without thinking returns empty even with reasoning_effort",
			extraBody: map[string]any{"reasoning_effort": "high"},
			protocol:  "anthropic",
			want:      "",
		},
		{
			name:      "thinking disabled",
			extraBody: map[string]any{"thinking": map[string]any{"type": "disabled"}},
			want:      "off",
		},
		{
			name:      "thinking enabled with float64 budget",
			extraBody: map[string]any{"thinking": map[string]any{"type": "enabled", "budget_tokens": float64(8192)}},
			want:      "enabled (8192)",
		},
		{
			name:      "thinking enabled with int budget",
			extraBody: map[string]any{"thinking": map[string]any{"type": "enabled", "budget_tokens": 4096}},
			want:      "enabled (4096)",
		},
		{
			name:      "thinking enabled with int64 budget",
			extraBody: map[string]any{"thinking": map[string]any{"type": "enabled", "budget_tokens": int64(16384)}},
			want:      "enabled (16384)",
		},
		{
			name:      "thinking enabled without valid budget",
			extraBody: map[string]any{"thinking": map[string]any{"type": "enabled", "budget_tokens": 0}},
			want:      "enabled",
		},
		{
			name:      "thinking adaptive",
			extraBody: map[string]any{"thinking": map[string]any{"type": "adaptive"}},
			protocol:  "anthropic",
			want:      "adaptive",
		},
		{
			name:      "thinking adaptive with output_config effort",
			extraBody: map[string]any{"thinking": map[string]any{"type": "adaptive"}, "output_config": map[string]any{"effort": "HIGH"}},
			protocol:  "anthropic",
			want:      "adaptive (high)",
		},
		{
			name:      "explicit null reasoning effort omits label",
			extraBody: map[string]any{"reasoning": map[string]any{"effort": nil}},
			protocol:  "openai-responses",
			want:      "",
		},
		{
			name:      "explicit null top-level reasoning_effort omits label",
			extraBody: map[string]any{"reasoning_effort": nil},
			protocol:  "openai",
			want:      "",
		},
		{
			name:      "unknown keys ignored",
			extraBody: map[string]any{"temperature": 0.2, "thinking": map[string]any{"type": "   "}},
			want:      "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractReasoningLabel(tc.extraBody, tc.protocol); got != tc.want {
				t.Fatalf("extractReasoningLabel(%v, %q) = %q, want %q", tc.extraBody, tc.protocol, got, tc.want)
			}
		})
	}
}
