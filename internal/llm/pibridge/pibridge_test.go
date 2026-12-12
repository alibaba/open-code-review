// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package pibridge

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestProviderID(t *testing.T) {
	tests := []struct {
		name      string
		selection string
		id        string
		wantPi    bool
		wantErr   string
	}{
		{name: "native provider", selection: "openai"},
		{name: "empty selection", selection: ""},
		{name: "pi provider", selection: "pi:openai", id: "openai", wantPi: true},
		{name: "dashed id", selection: "pi:google-ai-ultra", id: "google-ai-ultra", wantPi: true},
		{name: "empty id", selection: "pi:", wantErr: "must not be empty"},
		{name: "leading dash", selection: "pi:-x", wantErr: "must not start with '-'"},
		{name: "leading space", selection: "pi: openai", wantErr: "whitespace"},
		{name: "inner space", selection: "pi:open ai", wantErr: "whitespace"},
		{name: "control char", selection: "pi:open\tai", wantErr: "control"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, isPi, err := ProviderID(tt.selection)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("ProviderID(%q) error = %v, want containing %q", tt.selection, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ProviderID(%q): %v", tt.selection, err)
			}
			if isPi != tt.wantPi || id != tt.id {
				t.Fatalf("ProviderID(%q) = (%q, %t), want (%q, %t)", tt.selection, id, isPi, tt.id, tt.wantPi)
			}
		})
	}
}

func TestVersionAtLeast(t *testing.T) {
	tests := []struct {
		got  string
		want bool
	}{
		{"22.19.0", true},
		{"22.19.1", true},
		{"22.20.0", true},
		{"23.0.0", true},
		{"22.18.9", false},
		{"21.99.99", false},
		{"22.19.0-rc1", true},
	}
	for _, tt := range tests {
		ok, err := versionAtLeast(tt.got, MinNodeVersion)
		if err != nil {
			t.Fatalf("versionAtLeast(%q): %v", tt.got, err)
		}
		if ok != tt.want {
			t.Errorf("versionAtLeast(%q) = %t, want %t", tt.got, ok, tt.want)
		}
	}
	if _, err := versionAtLeast("22.19", MinNodeVersion); err == nil {
		t.Error("a two-component version must be rejected")
	}
}

func TestAssetHashIsStableAndNamesTheInstallDir(t *testing.T) {
	first, err := AssetHash()
	if err != nil {
		t.Fatalf("AssetHash: %v", err)
	}
	second, err := AssetHash()
	if err != nil {
		t.Fatalf("AssetHash again: %v", err)
	}
	if first != second {
		t.Fatalf("AssetHash is not deterministic: %q != %q", first, second)
	}
	if len(first) != 64 {
		t.Fatalf("AssetHash = %q, want 64 hex characters", first)
	}
	files, err := assetContents()
	if err != nil {
		t.Fatalf("assetContents: %v", err)
	}
	for _, name := range assetNames {
		if len(files[name]) == 0 {
			t.Errorf("embedded asset %s is empty", name)
		}
	}
	t.Setenv("OCR_HOME", t.TempDir())
	dir, err := InstalledDir()
	if err != nil {
		t.Fatalf("InstalledDir: %v", err)
	}
	if filepath.Base(dir) != first {
		t.Errorf("install dir %q is not named by the asset hash %q", dir, first)
	}
}

// fakeRuntime installs shell-script stand-ins for node and npm on PATH. It is
// the fast path: no real SDK download, and every invocation is recorded.
func fakeRuntime(t *testing.T) (nodeLog, npmLog string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell-script stand-ins are POSIX only; the gated integration test covers Windows")
	}
	dir := t.TempDir()
	nodeLog = filepath.Join(dir, "node.log")
	npmLog = filepath.Join(dir, "npm.log")
	node := `#!/bin/sh
echo "$@" >> "` + nodeLog + `"
if [ "$1" = "--version" ]; then echo v22.19.0; exit 0; fi
if [ "$2" = "auth" ]; then
  if [ "$FAKE_NODE_AUTH_FAIL" = "1" ]; then exit 3; fi
  exit 0
fi
if [ "$FAKE_NODE_BAD" = "1" ]; then echo "not json"; exit 0; fi
req=$(cat)
case "$req" in
  *'"op":"providers"'*) printf '%s' '{"version":1,"providers":[{"id":"fake","name":"Fake","apiKey":true,"oauth":false}]}' ;;
  *'"op":"models"'*) printf '%s' '{"version":1,"models":[{"id":"fake-model","name":"Fake Model"}]}' ;;
  *'"op":"complete"'*) printf '%s' '{"version":1,"completion":{"id":"resp","model":"fake-model","text":"hello","toolCalls":[],"stopReason":"stop","usage":{"input":3,"output":2,"cacheRead":0,"cacheWrite":0,"totalTokens":5},"native":{"role":"assistant","content":[{"type":"text","text":"hello"}]}}}' ;;
  *) printf '%s' '{"version":1,"error":{"code":"invalid_request","message":"unexpected operation"}}' ;;
esac
`
	npm := `#!/bin/sh
echo "$@" >> "` + npmLog + `"
if [ "$FAKE_NPM_FAIL" = "1" ]; then exit 1; fi
mkdir -p node_modules/@earendil-works/pi-coding-agent/dist/bundle
printf '%s' '{"name":"@earendil-works/pi-coding-agent","bin":{"pi":"dist/bundle/cli.js"}}' > node_modules/@earendil-works/pi-coding-agent/package.json
printf '%s' 'console.log("cli")' > node_modules/@earendil-works/pi-coding-agent/dist/bundle/cli.js
`
	if err := os.WriteFile(filepath.Join(dir, "node"), []byte(node), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "npm"), []byte(npm), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("OCR_HOME", t.TempDir())
	return nodeLog, npmLog
}

func installForTest(t *testing.T) string {
	t.Helper()
	if err := Install(context.Background(), &bytes.Buffer{}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	dir, err := InstalledDir()
	if err != nil {
		t.Fatalf("InstalledDir: %v", err)
	}
	return dir
}

func TestInstallAndCallWithFakeRuntime(t *testing.T) {
	_, npmLog := fakeRuntime(t)
	dir := installForTest(t)
	for _, name := range append(assetNames, filepath.Join("node_modules", "@earendil-works", "pi-coding-agent", "package.json")) {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("installed bridge is missing %s: %v", name, err)
		}
	}

	providers, err := Call(context.Background(), Request{Op: OpProviders})
	if err != nil {
		t.Fatalf("Call providers: %v", err)
	}
	if len(providers.Providers) != 1 || providers.Providers[0].ID != "fake" || !providers.Providers[0].APIKey {
		t.Fatalf("providers = %+v", providers.Providers)
	}

	models, err := Call(context.Background(), Request{Op: OpModels, Provider: "fake"})
	if err != nil {
		t.Fatalf("Call models: %v", err)
	}
	if len(models.Models) != 1 || models.Models[0].ID != "fake-model" {
		t.Fatalf("models = %+v", models.Models)
	}

	completion, err := Call(context.Background(), Request{Op: OpComplete, Provider: "fake", Model: "fake-model"})
	if err != nil {
		t.Fatalf("Call complete: %v", err)
	}
	if completion.Completion == nil || completion.Completion.Text != "hello" || completion.Completion.Usage.TotalTokens != 5 {
		t.Fatalf("completion = %+v", completion.Completion)
	}

	npmCalls, err := os.ReadFile(npmLog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(npmCalls), "ci --ignore-scripts --no-audit --no-fund") != 1 {
		t.Fatalf("npm invocations = %q", npmCalls)
	}

	// Installing the same assets again must not re-download or rewrite.
	var out bytes.Buffer
	if err := Install(context.Background(), &out); err != nil {
		t.Fatalf("second Install: %v", err)
	}
	if !strings.Contains(out.String(), "already installed") {
		t.Errorf("second Install output = %q", out.String())
	}
	again, err := os.ReadFile(npmLog)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(npmCalls) {
		t.Errorf("second Install ran npm again: %q", again)
	}
}

func TestInstallReportsDamagedDirectoryWithoutOverwriting(t *testing.T) {
	fakeRuntime(t)
	dir := installForTest(t)
	if err := os.RemoveAll(filepath.Join(dir, "node_modules")); err != nil {
		t.Fatal(err)
	}
	err := Install(context.Background(), &bytes.Buffer{})
	if err == nil {
		t.Fatal("Install over a damaged directory must fail")
	}
	for _, want := range []string{dir, "unusable", "Do not remove the Pi agent directory"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
}

func TestInstallFailureLeavesNothingBehind(t *testing.T) {
	fakeRuntime(t)
	t.Setenv("FAKE_NPM_FAIL", "1")
	if err := Install(context.Background(), &bytes.Buffer{}); err == nil {
		t.Fatal("Install must fail when npm fails")
	}
	root, err := installRoot()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read install root: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("failed install left %d entries in %s", len(entries), root)
	}
}

func TestCallWithoutInstall(t *testing.T) {
	fakeRuntime(t)
	_, err := Call(context.Background(), Request{Op: OpProviders})
	if err == nil {
		t.Fatal("Call must fail without an installed bridge")
	}
	if !strings.Contains(err.Error(), "ocr pi install") {
		t.Errorf("error %q must point at ocr pi install", err)
	}
}

func TestAuthRunsThePinnedCLI(t *testing.T) {
	nodeLog, _ := fakeRuntime(t)
	installForTest(t)
	dir, err := InstalledDir()
	if err != nil {
		t.Fatal(err)
	}
	cli, err := CLICommand(dir)
	if err != nil {
		t.Fatalf("CLICommand: %v", err)
	}
	if err := Auth(context.Background(), []string{"check", "--provider", "fake", "--json"}, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("Auth: %v", err)
	}
	logged, err := os.ReadFile(nodeLog)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(logged), cli+" auth check --provider fake --json") {
		t.Fatalf("node invocations = %q, want the CLI with auth arguments", logged)
	}

	t.Setenv("FAKE_NODE_AUTH_FAIL", "1")
	if err := Auth(context.Background(), []string{"logout", "fake"}, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "exit code 3") {
		t.Fatalf("Auth error = %v, want exit code 3", err)
	}
	if err := Auth(context.Background(), []string{"delete", "fake"}, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("Auth must reject an unsupported command")
	}
}

func TestCallRejectsUnreadableOutput(t *testing.T) {
	fakeRuntime(t)
	installForTest(t)
	t.Setenv("FAKE_NODE_BAD", "1")
	_, err := Call(context.Background(), Request{Op: OpProviders})
	if err == nil || !strings.Contains(err.Error(), "unreadable response") {
		t.Fatalf("Call error = %v, want an unreadable-response error", err)
	}
}

func TestRelativeNodeOnPathIsRejected(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX PATH semantics only")
	}
	work := t.TempDir()
	t.Chdir(work)
	if err := os.MkdirAll("relbin", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("relbin", "node"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "relbin"+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("OCR_HOME", t.TempDir())
	err := Install(context.Background(), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "not an absolute path") {
		t.Fatalf("Install error = %v, want a relative-path rejection", err)
	}
}
