// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/rules"
)

func TestCommandsRejectInvalidExcludePatterns(t *testing.T) {
	for _, command := range []string{"review", "scan", "delegate"} {
		t.Run(command, func(t *testing.T) {
			freshOCRHome(t)
			t.Setenv("OCR_HOME", "")
			for _, key := range []string{"OCR_LLM_URL", "OCR_LLM_TOKEN", "OCR_LLM_MODEL", "ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_MODEL"} {
				t.Setenv(key, "")
			}
			repo := initTestGitRepo(t)
			var err error
			silenceStdout(t, func() {
				switch command {
				case "review":
					err = executeReview(reviewOptions{repoDir: repo, excludes: "**/*.txt,**/*.go[", preview: true, outputFormat: "json"})
				case "scan":
					err = executeScan(scanOptions{repoDir: repo, excludes: "**/*.txt,**/*.go[", outputFormat: "json"})
				case "delegate":
					_, err = loadDelegateContext(delegateOptions{repoDir: repo, excludes: "**/*.txt,**/*.go["})
				}
			})
			if err == nil || !strings.Contains(err.Error(), "--exclude") || !strings.Contains(err.Error(), "exclude[1]") || !strings.Contains(err.Error(), "**/*.go[") {
				t.Fatalf("invalid --exclude did not stop %s with a useful error: %v", command, err)
			}
		})
	}
}

func TestApplyCLIExcludesRejectsTheWholeInvalidBatch(t *testing.T) {
	cc := &commonContext{FileFilter: &rules.FileFilter{Exclude: []string{"existing/**"}}}
	if err := applyCLIExcludes(cc, []string{"valid/**", "["}); err == nil {
		t.Fatal("invalid exclude batch was accepted")
	}
	if len(cc.FileFilter.Exclude) != 1 || cc.FileFilter.Exclude[0] != "existing/**" {
		t.Fatalf("invalid batch changed existing exclusions: %v", cc.FileFilter.Exclude)
	}
}
