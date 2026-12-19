// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDelegatePreviewWithScrubbedGitConfigKeys(t *testing.T) {
	if os.Getenv("OCR_TEST_SCRUBBED_GIT_CONFIG") == "1" {
		rootCmd.SetArgs(os.Args[3:])
		os.Exit(run())
	}
	freshOCRHome(t)
	repo := initTestGitRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "scrubbed.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	env := make([]string, 0, len(os.Environ())+4)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		upper := strings.ToUpper(name)
		if upper == "GIT_CONFIG_COUNT" || strings.HasPrefix(upper, "GIT_CONFIG_KEY_") || strings.HasPrefix(upper, "GIT_CONFIG_VALUE_") {
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "OCR_TEST_SCRUBBED_GIT_CONFIG=1", "OCR_NO_UPDATE=1", "OCR_ENABLE_TELEMETRY=0",
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_VALUE_0=false")

	cmd := exec.Command(os.Args[0], "-test.run=^TestDelegatePreviewWithScrubbedGitConfigKeys$", "--",
		"delegate", "preview", "--repo", repo, "--format", "json")
	cmd.Env = env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("delegate preview failed: %v\n%s", err, stderr.String())
	}
	var preview delegatePreviewJSON
	if err := json.Unmarshal(output, &preview); err != nil {
		t.Fatalf("decode delegate preview: %v\n%s", err, output)
	}
	if preview.SchemaVersion != delegateSchemaVersion || preview.Mode != "workspace" {
		t.Fatalf("unexpected preview header: %+v", preview)
	}
	for _, file := range preview.ReviewableFiles {
		if file.Path == "scrubbed.go" {
			return
		}
	}
	t.Fatalf("scrubbed.go is missing from preview: %+v", preview)
}
