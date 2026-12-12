// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// Package pibridge installs and drives the optional Pi model-runtime bridge.
//
// The bridge is a pinned Node.js package installed on demand under the OCR home
// directory. OCR keeps doing the review; Pi supplies provider protocols, model
// catalogs, and credentials (API keys and subscription OAuth). Neither the Go
// build nor the existing release artifacts need Node.
package pibridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/alibaba/open-code-review/internal/ocrhome"
)

// Protocol is the internal OCR protocol name for a Pi-backed endpoint. It is
// deliberately absent from llm.ValidateProtocol: users cannot select it as an
// HTTP wire protocol, and only the resolver's Pi selection produces it.
const Protocol = "pi"

// ProviderPrefix namespaces a provider selection that Pi resolves. The
// namespace keeps Pi providers independent from OCR presets: "openai" and
// "pi:openai" are different endpoints with different credentials.
const ProviderPrefix = "pi:"

// ProbeVersion is the bridge protocol version this package speaks.
const ProbeVersion = 1

// MinNodeVersion is the oldest Node.js the pinned Pi SDK supports.
const MinNodeVersion = "22.19.0"

// ErrNotInstalled reports that the bridge matching the embedded assets has not
// been installed yet.
var ErrNotInstalled = errors.New("the Pi bridge is not installed")

// InstallHint tells the user how to obtain the missing bridge.
const InstallHint = "Run 'ocr pi install' with Node.js >=22.19.0 and npm."

// ProviderID splits a selection into the Pi provider id and whether the
// selection was namespaced at all. A non-Pi selection returns ("", false, nil).
// The id itself is passed to Pi verbatim: OCR neither lowercases it nor parses
// it further.
func ProviderID(selection string) (string, bool, error) {
	if !strings.HasPrefix(selection, ProviderPrefix) {
		return "", false, nil
	}
	id := strings.TrimPrefix(selection, ProviderPrefix)
	if err := ValidateProviderID(id); err != nil {
		return "", false, err
	}
	return id, true, nil
}

// ValidateProviderID rejects ids that cannot be passed as a single argv entry
// or that Pi would interpret as an option.
func ValidateProviderID(id string) error {
	if id == "" {
		return fmt.Errorf("invalid Pi provider id: it must not be empty")
	}
	if strings.TrimSpace(id) != id {
		return fmt.Errorf("invalid Pi provider id %q: it must not start or end with whitespace", id)
	}
	if strings.HasPrefix(id, "-") {
		return fmt.Errorf("invalid Pi provider id %q: it must not start with '-'", id)
	}
	for _, r := range id {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return fmt.Errorf("invalid Pi provider id %q: it must not contain whitespace or control characters", id)
		}
	}
	return nil
}

// Request is one bridge call. Only the fields the operation needs are sent.
type Request struct {
	Version     int       `json:"version"`
	Op          string    `json:"op"`
	Provider    string    `json:"provider,omitempty"`
	Model       string    `json:"model,omitempty"`
	Messages    []Message `json:"messages,omitempty"`
	Tools       []Tool    `json:"tools,omitempty"`
	ToolChoice  string    `json:"toolChoice,omitempty"`
	Temperature *float64  `json:"temperature,omitempty"`
	MaxTokens   int       `json:"maxTokens,omitempty"`
	SessionID   string    `json:"sessionId,omitempty"`
}

// Operations understood by the bridge.
const (
	OpProviders = "providers"
	OpModels    = "models"
	OpComplete  = "complete"
)

// Message is the wire form of one conversation message. Text is the flattened
// content; Native carries the opaque assistant turn for replay.
type Message struct {
	Role       string     `json:"role"`
	Text       string     `json:"text"`
	ToolCallID string     `json:"toolCallId,omitempty"`
	ToolCalls  []ToolCall `json:"toolCalls,omitempty"`
	Native     string     `json:"native,omitempty"`
}

// ToolCall is a provider-neutral tool invocation. Arguments is a JSON string.
type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// Tool declares one tool available to the model.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

// Response is the bridge envelope. Exactly one payload field is set unless the
// response carries an error.
type Response struct {
	Version    int          `json:"version"`
	Providers  []Provider   `json:"providers,omitempty"`
	Models     []Model      `json:"models,omitempty"`
	Completion *Completion  `json:"completion,omitempty"`
	Error      *BridgeError `json:"error,omitempty"`
}

// Provider is one built-in provider and the auth methods it declares.
type Provider struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	APIKey bool   `json:"apiKey"`
	OAuth  bool   `json:"oauth"`
}

// Model is one chat model offered by a provider.
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Completion is one model turn.
type Completion struct {
	ID         string          `json:"id,omitempty"`
	Model      string          `json:"model"`
	Text       string          `json:"text"`
	Reasoning  string          `json:"reasoning,omitempty"`
	ToolCalls  []ToolCall      `json:"toolCalls"`
	StopReason string          `json:"stopReason"`
	Usage      *Usage          `json:"usage,omitempty"`
	Native     json.RawMessage `json:"native,omitempty"`
}

// Usage is the provider-reported token accounting for one turn.
type Usage struct {
	Input       int64 `json:"input"`
	Output      int64 `json:"output"`
	CacheRead   int64 `json:"cacheRead"`
	CacheWrite  int64 `json:"cacheWrite"`
	TotalTokens int64 `json:"totalTokens"`
}

// BridgeError is a classified failure from the bridge. Message is always safe
// to display: the bridge strips provider response bodies and credentials.
type BridgeError struct {
	Code    string
	Message string
}

// Error implements error.
func (e *BridgeError) Error() string {
	if e.Message == "" {
		return e.Code
	}
	return e.Code + ": " + e.Message
}

// Error codes returned by the bridge.
const (
	CodeUnknownProvider = "unknown_provider"
	CodeUnknownModel    = "unknown_model"
	CodeAuthRequired    = "auth_required"
	CodeInvalidRequest  = "invalid_request"
	CodeRequestFailed   = "request_failed"
)

// Install installs the bridge assets that match this build under
// <ocr-home>/pi/<asset-hash>, or reuses that directory when it already works.
func Install(ctx context.Context, out io.Writer) error {
	files, err := assetContents()
	if err != nil {
		return err
	}
	hash, err := assetHash(files)
	if err != nil {
		return err
	}
	root, err := installRoot()
	if err != nil {
		return err
	}
	target := filepath.Join(root, hash)
	if _, statErr := os.Stat(target); statErr == nil {
		if checkErr := validateInstall(ctx, target); checkErr != nil {
			return damagedInstallError(target, checkErr)
		}
		fmt.Fprintf(out, "Pi bridge %s is already installed at %s\n", shortHash(hash), target)
		return nil
	} else if !os.IsNotExist(statErr) {
		return fmt.Errorf("inspect Pi bridge install dir: %w", statErr)
	}

	npmArgv, err := installToolchain()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("create Pi bridge root: %w", err)
	}
	tmp, err := os.MkdirTemp(root, ".install-")
	if err != nil {
		return fmt.Errorf("create Pi bridge temp dir: %w", err)
	}
	defer os.RemoveAll(tmp)

	for _, name := range assetNames {
		if err := os.WriteFile(filepath.Join(tmp, name), files[name], 0o644); err != nil {
			return fmt.Errorf("write Pi bridge asset %s: %w", name, err)
		}
	}
	fmt.Fprintln(out, "Installing the Pi bridge (this downloads the pinned Pi SDK)...")
	if err := runNPM(ctx, npmArgv, tmp, out); err != nil {
		return err
	}
	if err := validateInstall(ctx, tmp); err != nil {
		return fmt.Errorf("the installed Pi bridge failed its self-check: %w", err)
	}

	// A concurrent install of the same assets may have published first. Both
	// directories are byte-identical, so keeping either is correct.
	if _, statErr := os.Stat(target); statErr == nil {
		if checkErr := validateInstall(ctx, target); checkErr != nil {
			return damagedInstallError(target, checkErr)
		}
		fmt.Fprintf(out, "Pi bridge %s is already installed at %s\n", shortHash(hash), target)
		return nil
	}
	if err := os.Rename(tmp, target); err != nil {
		// A concurrent install may have published between the check above and
		// this rename. Keep that validated directory instead of failing.
		if _, statErr := os.Stat(target); statErr == nil {
			if checkErr := validateInstall(ctx, target); checkErr == nil {
				fmt.Fprintf(out, "Pi bridge %s is already installed at %s\n", shortHash(hash), target)
				return nil
			}
		}
		return fmt.Errorf("publish Pi bridge install: %w", err)
	}
	fmt.Fprintf(out, "Installed Pi bridge %s at %s\n", shortHash(hash), target)
	return nil
}

func damagedInstallError(target string, cause error) error {
	return fmt.Errorf("the Pi bridge install at %s is unusable: %v\nRemove only that directory and run 'ocr pi install' again. Do not remove the Pi agent directory (usually ~/.pi/agent)", target, cause)
}

func shortHash(hash string) string {
	if len(hash) > 12 {
		return hash[:12]
	}
	return hash
}

// Call runs one bridge operation against the installed package.
func Call(ctx context.Context, request Request) (Response, error) {
	dir, err := installedDir()
	if err != nil {
		return Response{}, err
	}
	if err := ensureInstalled(dir); err != nil {
		return Response{}, err
	}
	request.Version = ProbeVersion
	payload, err := json.Marshal(request)
	if err != nil {
		return Response{}, fmt.Errorf("encode Pi bridge request: %w", err)
	}
	nodePath, err := findNode()
	if err != nil {
		return Response{}, err
	}
	var stdout bytes.Buffer
	cmd := exec.CommandContext(ctx, nodePath, filepath.Join(dir, "bridge.mjs"))
	cmd.Dir = dir
	cmd.Env = bridgeEnv(nil)
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Stdout = &stdout
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Response{}, fmt.Errorf("Pi bridge stopped: %w", ctxErr)
		}
		return Response{}, fmt.Errorf("Pi bridge exited abnormally: %w; %s", err, InstallHint)
	}
	var response Response
	if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
		return Response{}, fmt.Errorf("Pi bridge returned an unreadable response: %w; %s", err, InstallHint)
	}
	if response.Version != ProbeVersion {
		return Response{}, fmt.Errorf("Pi bridge speaks protocol version %d, this ocr build expects %d; %s", response.Version, ProbeVersion, InstallHint)
	}
	if response.Error != nil {
		return Response{}, &BridgeError{Code: response.Error.Code, Message: response.Error.Message}
	}
	return response, nil
}

// Auth runs one Pi credential command against the installed CLI. args are the
// words after "auth" (login, logout, or check).
//
// The CLI keeps its own interactive prompts on stdin/stdout/stderr so OAuth
// links, device codes, and secret input behave exactly as they do in Pi.
func Auth(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("missing Pi auth command")
	}
	switch args[0] {
	case "login", "logout", "check":
	default:
		return fmt.Errorf("unsupported Pi auth command %q", args[0])
	}
	dir, err := installedDir()
	if err != nil {
		return err
	}
	if err := ensureInstalled(dir); err != nil {
		return err
	}
	cli, err := cliPath(dir)
	if err != nil {
		return err
	}
	nodePath, err := findNode()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, nodePath, append([]string{cli, "auth"}, args...)...)
	cmd.Dir = dir
	cmd.Env = bridgeEnv(nil)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return fmt.Errorf("Pi auth %s failed with exit code %d", args[0], exitErr.ExitCode())
		}
		return fmt.Errorf("run Pi auth %s: %w", args[0], err)
	}
	return nil
}

// CLICommand returns the Pi CLI entry point inside an installed bridge. It is
// exported for tests that need to inspect the resolved path.
func CLICommand(dir string) (string, error) {
	return cliPath(dir)
}

func cliPath(dir string) (string, error) {
	pkgDir := filepath.Join(dir, "node_modules", "@earendil-works", "pi-coding-agent")
	data, err := os.ReadFile(filepath.Join(pkgDir, "package.json"))
	if err != nil {
		return "", fmt.Errorf("read the installed Pi package: %w; %s", err, InstallHint)
	}
	var pkg struct {
		Bin map[string]string `json:"bin"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return "", fmt.Errorf("parse the installed Pi package: %w; %s", err, InstallHint)
	}
	entry := pkg.Bin["pi"]
	if entry == "" {
		return "", fmt.Errorf("the installed Pi package declares no pi binary; %s", InstallHint)
	}
	return filepath.Join(pkgDir, filepath.FromSlash(entry)), nil
}

func validateInstall(ctx context.Context, dir string) error {
	if err := ensureInstalled(dir); err != nil {
		return err
	}
	nodePath, err := findNode()
	if err != nil {
		return err
	}
	agentDir, err := os.MkdirTemp("", "ocr-pi-agent-")
	if err != nil {
		return fmt.Errorf("create the Pi self-check agent dir: %w", err)
	}
	defer os.RemoveAll(agentDir)
	payload, err := json.Marshal(Request{Version: ProbeVersion, Op: OpProviders})
	if err != nil {
		return err
	}
	var stdout bytes.Buffer
	cmd := exec.CommandContext(ctx, nodePath, filepath.Join(dir, "bridge.mjs"))
	cmd.Dir = dir
	cmd.Env = bridgeEnv(map[string]string{"PI_CODING_AGENT_DIR": agentDir})
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Stdout = &stdout
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("run the bundled bridge: %w", err)
	}
	var response Response
	if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
		return fmt.Errorf("parse the bundled bridge response: %w", err)
	}
	if response.Version != ProbeVersion || len(response.Providers) == 0 {
		return errors.New("the bundled bridge returned no providers")
	}
	return nil
}

func ensureInstalled(dir string) error {
	if _, err := os.Stat(filepath.Join(dir, "bridge.mjs")); err != nil {
		return fmt.Errorf("%w at %s; %s", ErrNotInstalled, dir, InstallHint)
	}
	pkg := filepath.Join(dir, "node_modules", "@earendil-works", "pi-coding-agent", "package.json")
	if _, err := os.Stat(pkg); err != nil {
		return fmt.Errorf("%w at %s; %s", ErrNotInstalled, dir, InstallHint)
	}
	return nil
}

func installRoot() (string, error) {
	home, err := ocrhome.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "pi"), nil
}

func installedDir() (string, error) {
	hash, err := AssetHash()
	if err != nil {
		return "", err
	}
	root, err := installRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, hash), nil
}

// InstalledDir returns the directory the embedded assets install into.
func InstalledDir() (string, error) {
	return installedDir()
}

func bridgeEnv(extra map[string]string) []string {
	dropped := map[string]bool{
		"NODE_OPTIONS": true,
		"NODE_PATH":    true,
	}
	env := make([]string, 0, len(os.Environ())+len(extra))
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if dropped[name] {
			continue
		}
		env = append(env, entry)
	}
	for name, value := range extra {
		env = append(env, name+"="+value)
	}
	return env
}

func findNode() (string, error) {
	path, err := lookPath("node")
	if err != nil {
		return "", fmt.Errorf("Node.js >=%s was not found in PATH (%v); %s", MinNodeVersion, err, InstallHint)
	}
	return path, nil
}

// installToolchain resolves the argv prefix used to run npm. npm is launched
// through node's own npm-cli.js when that file exists, which avoids the Windows
// .cmd shim and its shell quoting rules entirely.
func installToolchain() ([]string, error) {
	nodePath, err := findNode()
	if err != nil {
		return nil, err
	}
	if err := checkNodeVersion(nodePath); err != nil {
		return nil, err
	}
	npmPath, err := lookPath("npm")
	if err != nil {
		return nil, fmt.Errorf("npm was not found in PATH; %s", InstallHint)
	}
	if cli := npmCLIFor(nodePath); cli != "" {
		return []string{nodePath, cli}, nil
	}
	if runtime.GOOS == "windows" && isCmdShim(npmPath) {
		comspec := os.Getenv("ComSpec")
		if comspec == "" {
			comspec = "cmd.exe"
		}
		// Only the fixed npm arguments reach this command line; no user input.
		return []string{comspec, "/d", "/c", npmPath}, nil
	}
	return []string{npmPath}, nil
}

func isCmdShim(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cmd", ".bat":
		return true
	default:
		return false
	}
}

var npmCIArgs = []string{"ci", "--ignore-scripts", "--no-audit", "--no-fund"}

func npmCLIFor(nodePath string) string {
	cli := filepath.Join(filepath.Dir(nodePath), "node_modules", "npm", "bin", "npm-cli.js")
	if info, err := os.Stat(cli); err == nil && !info.IsDir() {
		return cli
	}
	return ""
}

func runNPM(ctx context.Context, argv []string, dir string, out io.Writer) error {
	args := append(append([]string{}, argv[1:]...), npmCIArgs...)
	cmd := exec.CommandContext(ctx, argv[0], args...)
	cmd.Dir = dir
	env := bridgeEnv(map[string]string{
		"npm_config_audit":           "false",
		"npm_config_fund":            "false",
		"npm_config_update_notifier": "false",
		"NO_COLOR":                   "1",
	})
	cmd.Env = env
	cmd.Stdout = out
	cmd.Stderr = out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("npm ci for the Pi bridge failed: %w", err)
	}
	return nil
}

func checkNodeVersion(nodePath string) error {
	out, err := exec.Command(nodePath, "--version").Output()
	if err != nil {
		return fmt.Errorf("read the Node.js version: %w", err)
	}
	raw := strings.TrimSpace(string(out))
	ok, err := versionAtLeast(strings.TrimPrefix(raw, "v"), MinNodeVersion)
	if err != nil {
		return fmt.Errorf("parse the Node.js version %q: %w", raw, err)
	}
	if !ok {
		return fmt.Errorf("Node.js %s is installed, but the Pi bridge needs >=%s", raw, MinNodeVersion)
	}
	return nil
}

func versionAtLeast(got, want string) (bool, error) {
	parse := func(v string) ([3]int, error) {
		var out [3]int
		parts := strings.SplitN(v, ".", 3)
		if len(parts) != 3 {
			return out, fmt.Errorf("expected MAJOR.MINOR.PATCH")
		}
		for i, part := range parts {
			digits := part
			if idx := strings.IndexFunc(part, func(r rune) bool { return r < '0' || r > '9' }); idx >= 0 {
				digits = part[:idx]
			}
			if digits == "" {
				return out, fmt.Errorf("non-numeric component %q", part)
			}
			n := 0
			for _, r := range digits {
				n = n*10 + int(r-'0')
			}
			out[i] = n
		}
		return out, nil
	}
	g, err := parse(got)
	if err != nil {
		return false, err
	}
	w, err := parse(want)
	if err != nil {
		return false, err
	}
	for i := range g {
		if g[i] != w[i] {
			return g[i] > w[i], nil
		}
	}
	return true, nil
}

// lookPath is a variable so tests can intercept runtime discovery.
var lookPath = func(name string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		// ErrDot means PATH found the binary relative to the current directory;
		// it could live in the tree being reviewed, so never execute it.
		if errors.Is(err, exec.ErrDot) {
			return "", fmt.Errorf("refusing to use %s: it is not an absolute path; put an absolute directory on PATH", name)
		}
		return "", err
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("refusing to use %q for %s: it is not an absolute path; put an absolute directory on PATH", path, name)
	}
	return path, nil
}
