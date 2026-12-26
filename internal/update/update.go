// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// Package update implements `ocr update` for installations that a package
// manager owns. Global npm installs are handled by the npm launcher; this
// package handles Homebrew installations and explains how to update copies
// that no supported channel owns.
package update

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
	"sync"
	"time"

	"github.com/alibaba/open-code-review/internal/ocrhome"
)

const (
	// ManualInstructionsURL is shown whenever OCR cannot update a copy itself.
	ManualInstructionsURL = "https://open-codereview.ai/docs/installation"

	formulaName      = "open-code-review"
	brewBinaryName   = "ocr"
	brewLockFileName = "brew-update.lock"

	probeCommandTimeout   = 30 * time.Second
	brewQueryTimeout      = 30 * time.Second
	brewUpgradeTimeout    = 10 * time.Minute
	defaultCommandTimeout = 120 * time.Second
)

// errBrewFormulaNotInstalled marks a successful `brew list --versions` result
// that does not report the formula at all, as opposed to a listing that could
// not be run or parsed.
var errBrewFormulaNotInstalled = errors.New("brew does not report the formula as installed")

// CommandResult is the captured result of one external command.
type CommandResult struct {
	Stdout string
	Stderr string
	Err    error
}

// Options configures Run. Zero values fall back to the real environment.
type Options struct {
	// Executable is the path of the running ocr binary, usually from os.Executable.
	Executable string
	// Args0 is os.Args[0], used to find the entry point the user invoked.
	Args0 string
	// Stdout receives the command output. Errors are returned to the caller.
	Stdout io.Writer
	// Stderr receives command error output streamed by a long-running command.
	Stderr io.Writer
	// Command runs an external command and captures its output.
	Command func(name string, args ...string) CommandResult
	// CommandStream runs a long-running command, forwarding its output to the
	// writers while capturing it. When nil, Command is used and output is only
	// captured.
	CommandStream func(stdout, stderr io.Writer, name string, args ...string) CommandResult
	// LookPath resolves a bare command name from PATH.
	LookPath func(string) (string, error)
	// EvalSymlinks resolves symlinks in Executable.
	EvalSymlinks func(string) (string, error)
	// Stat checks whether a path exists.
	Stat func(string) (os.FileInfo, error)
	// StateDir returns the directory for the update lock.
	StateDir func() (string, error)
}

func (o *Options) withDefaults() {
	if o.Stdout == nil {
		o.Stdout = os.Stdout
	}
	if o.Stderr == nil {
		o.Stderr = os.Stderr
	}
	if o.Command == nil {
		o.Command = defaultRun
		if o.CommandStream == nil {
			o.CommandStream = defaultRunStream
		}
	}
	if o.LookPath == nil {
		o.LookPath = exec.LookPath
	}
	if o.EvalSymlinks == nil {
		o.EvalSymlinks = filepath.EvalSymlinks
	}
	if o.Stat == nil {
		o.Stat = os.Stat
	}
	if o.StateDir == nil {
		o.StateDir = ocrhome.Dir
	}
	if o.Executable == "" {
		if executable, err := os.Executable(); err == nil {
			o.Executable = executable
		}
	}
	if o.Args0 == "" && len(os.Args) > 0 {
		o.Args0 = os.Args[0]
	}
}

// commandTimeout returns the timeout budget for one external command. Version
// probes and Homebrew queries are short; `brew upgrade` builds from source and
// gets a longer budget while streaming progress to the user.
func commandTimeout(_ string, args ...string) time.Duration {
	if len(args) > 0 {
		switch args[0] {
		case "version":
			return probeCommandTimeout
		case "list", "info":
			return brewQueryTimeout
		case "upgrade":
			return brewUpgradeTimeout
		}
	}
	return defaultCommandTimeout
}

// lockedBuffer captures command output safely. With cmd.WaitDelay, Run can
// return while its I/O copy goroutines are still writing captured output, so
// reads after Run must be synchronized with late writes to avoid a data race.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// streamWriter forwards output to the caller's writer until it is closed after
// the command returns. Closing first guarantees a late copy goroutine cannot
// interleave output with the next command or status line.
type streamWriter struct {
	mu     sync.Mutex
	w      io.Writer
	closed bool
}

func (s *streamWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return len(p), nil
	}
	return s.w.Write(p)
}

func (s *streamWriter) close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}

// runCommand runs one external command with a context timeout. When stdout or
// stderr is non-nil, output is streamed there while still being captured for
// the returned result.
func runCommand(name string, args []string, timeout time.Duration, stdout, stderr io.Writer) CommandResult {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 5 * time.Second
	var outBuf, errBuf lockedBuffer
	var outStream, errStream *streamWriter
	if stdout != nil {
		outStream = &streamWriter{w: stdout}
		cmd.Stdout = io.MultiWriter(&outBuf, outStream)
	} else {
		cmd.Stdout = &outBuf
	}
	if stderr != nil {
		errStream = &streamWriter{w: stderr}
		cmd.Stderr = io.MultiWriter(&errBuf, errStream)
	} else {
		cmd.Stderr = &errBuf
	}
	err := cmd.Run()
	// WaitDelay can return before the I/O copy goroutines finish. Close the
	// stream writers so late output cannot interleave with later output, and
	// read the capture buffers only through their synchronized accessors.
	if outStream != nil {
		outStream.close()
	}
	if errStream != nil {
		errStream.close()
	}
	if err != nil && ctx.Err() == context.DeadlineExceeded {
		err = fmt.Errorf("timed out after %s: %w", timeout, err)
	}
	return CommandResult{Stdout: outBuf.String(), Stderr: errBuf.String(), Err: err}
}

func defaultRun(name string, args ...string) CommandResult {
	return runCommand(name, args, commandTimeout(name, args...), nil, nil)
}

func defaultRunStream(stdout, stderr io.Writer, name string, args ...string) CommandResult {
	return runCommand(name, args, commandTimeout(name, args...), stdout, stderr)
}

type homebrewLayout struct {
	prefix  string
	version string
}

// parseHomebrewPath reports whether executable sits in a Homebrew keg for the
// open-code-review formula. The result is only a candidate: Run still asks
// Homebrew to confirm that the formula is installed, because an installer can
// also place a binary under the Homebrew prefix (install.sh defaults to
// /usr/local/bin on Intel macOS).
func parseHomebrewPath(executable string) (homebrewLayout, bool) {
	if runtime.GOOS == "windows" {
		return homebrewLayout{}, false
	}
	clean := filepath.Clean(executable)
	if !filepath.IsAbs(clean) {
		return homebrewLayout{}, false
	}
	parts := strings.Split(clean, string(filepath.Separator))
	for i := 1; i < len(parts); i++ {
		switch parts[i] {
		case "Cellar":
			if i+1 >= len(parts) || parts[i+1] != formulaName {
				continue
			}
			rest := parts[i+2:]
			if len(rest) == 3 && rest[0] != "" && rest[1] == "bin" && rest[2] == brewBinaryName {
				return homebrewLayout{prefix: homebrewPrefix(parts[:i]), version: rest[0]}, true
			}
		case "opt":
			if i+1 >= len(parts) || parts[i+1] != formulaName {
				continue
			}
			rest := parts[i+2:]
			if len(rest) == 2 && rest[0] == "bin" && rest[1] == brewBinaryName {
				return homebrewLayout{prefix: homebrewPrefix(parts[:i])}, true
			}
		}
	}
	return homebrewLayout{}, false
}

func homebrewPrefix(parts []string) string {
	if len(parts) <= 1 {
		return string(filepath.Separator)
	}
	return string(filepath.Separator) + strings.Join(parts[1:], string(filepath.Separator))
}

// resolveEntry finds the command entry point the user invoked. Running the
// linked prefix command after a keg upgrade verifies the new binary, whereas a
// keg path would be removed together with the old version.
//
// Homebrew entries are resolved and validated against the formula's keg before
// they are ever executed: argv[0] can be a symlink, and the linked prefix
// command can have been replaced by something outside the keg. Executing
// either path unvalidated would run attacker-controlled code during the
// version probes.
func resolveEntry(args0, resolvedExecutable string, layout homebrewLayout, isHomebrew bool, opts Options) (string, error) {
	entry := args0
	if entry == "" {
		return resolvedExecutable, nil
	}
	if !strings.ContainsAny(entry, `/\`) {
		found, err := opts.LookPath(entry)
		if err != nil {
			return "", err
		}
		entry = found
	}
	abs, err := filepath.Abs(entry)
	if err != nil {
		return "", err
	}
	if !isHomebrew {
		return abs, nil
	}

	// Prefer the linked prefix command: it keeps working after the keg upgrade.
	// It is only trusted when its resolved target is inside the formula's keg.
	linked := filepath.Join(layout.prefix, "bin", brewBinaryName)
	if info, statErr := opts.Stat(linked); statErr == nil && !info.IsDir() {
		resolvedLinked, linkErr := opts.EvalSymlinks(linked)
		if linkErr != nil {
			return "", fmt.Errorf("resolve the Homebrew entry point %s: %w", linked, linkErr)
		}
		if homebrewKegBinary(resolvedLinked, layout) {
			return linked, nil
		}
		return "", fmt.Errorf("the Homebrew entry point %s resolves to %s, which is not the installed %s keg binary", linked, resolvedLinked, formulaName)
	}

	// No linked entry: use the resolved invoked path only when it points into
	// the formula's keg. A symlink that merely targets the keg is not executed;
	// its resolved target is.
	resolvedInvoked, linkErr := opts.EvalSymlinks(abs)
	if linkErr != nil {
		return "", fmt.Errorf("resolve the invoked entry point %s: %w", abs, linkErr)
	}
	if homebrewKegBinary(resolvedInvoked, layout) {
		return resolvedInvoked, nil
	}
	return "", fmt.Errorf("cannot verify the Homebrew entry point: %s resolves to %s, which is not the installed %s keg binary", abs, resolvedInvoked, formulaName)
}

// homebrewKegBinary reports whether path is the ocr binary inside the
// formula's keg, i.e. a file that an entry symlink may legitimately execute.
func homebrewKegBinary(path string, layout homebrewLayout) bool {
	parsed, ok := parseHomebrewPath(path)
	return ok && parsed.prefix == layout.prefix
}

// findInstalledKegEntry returns the binary of the newest installed keg when
// the entry point that was resolved before an upgrade no longer exists (for
// example a keg path removed by `brew upgrade` after `brew unlink`).
func findInstalledKegEntry(brewPath string, layout homebrewLayout, opts Options) (string, error) {
	installed, err := brewInstalledVersions(brewPath, opts)
	if err != nil {
		return "", err
	}
	var bestEntry, bestVersion string
	for _, version := range installed {
		normalized, ok := parseStableVersion(version)
		if !ok {
			continue
		}
		candidate := filepath.Join(layout.prefix, "Cellar", formulaName, version, "bin", brewBinaryName)
		info, statErr := opts.Stat(candidate)
		if statErr != nil || info.IsDir() || !homebrewKegBinary(candidate, layout) {
			continue
		}
		if bestEntry == "" || greaterVersion(normalized, bestVersion) {
			bestEntry, bestVersion = candidate, normalized
		}
	}
	if bestEntry == "" {
		return "", fmt.Errorf("no installed %s keg binary was found under %s", formulaName, filepath.Join(layout.prefix, "Cellar", formulaName))
	}
	return bestEntry, nil
}

type versionProbe struct {
	version string
	output  string
	err     error
}

func (p versionProbe) detail() string {
	switch {
	case p.err != nil && p.output != "":
		return fmt.Sprintf("%v: %s", p.err, p.output)
	case p.err != nil:
		return p.err.Error()
	default:
		return p.output
	}
}

func probeVersion(entry string, opts Options) versionProbe {
	result := opts.Command(entry, "version")
	output := combineOutput(result)
	if result.Err != nil {
		return versionProbe{output: output, err: result.Err}
	}
	version, ok := parseVersionOutput(result.Stdout)
	if !ok {
		if isDevelopmentVersionOutput(result.Stdout) {
			return versionProbe{output: output, err: fmt.Errorf("`%s version` reports an unversioned development build; install a release build to update automatically", entry)}
		}
		return versionProbe{output: output, err: fmt.Errorf("unexpected output from `%s version`", entry)}
	}
	return versionProbe{version: version, output: output}
}

// probeDetailNote explains an unparsable version probe on the early-exit
// paths that surface "unknown" before Homebrew ownership is established.
func probeDetailNote(probe versionProbe, entry string) string {
	if probe.version != "" {
		return ""
	}
	detail := probe.detail()
	if detail == "" {
		return ""
	}
	return fmt.Sprintf("`%s version` reported: %s\n", entry, detail)
}

func combineOutput(result CommandResult) string {
	parts := make([]string, 0, 2)
	for _, part := range []string{result.Stdout, result.Stderr} {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}
	return strings.Join(parts, "\n")
}

func failureDetail(result CommandResult) string {
	output := combineOutput(result)
	if result.Err != nil && output != "" {
		return fmt.Sprintf("%v: %s", result.Err, output)
	}
	if result.Err != nil {
		return result.Err.Error()
	}
	return output
}

// brewInstalledVersions asks Homebrew which open-code-review kegs it has
// installed. This is the ownership evidence that a matching path alone cannot
// provide.
func brewInstalledVersions(brewPath string, opts Options) ([]string, error) {
	result := opts.Command(brewPath, "list", "--versions", formulaName)
	if result.Err != nil {
		// Only a successful listing that omits the formula is evidence that it
		// is not installed. A timeout, permission error, or broken Homebrew is
		// an execution failure and must not be reported as a non-brew copy.
		return nil, fmt.Errorf("run `brew list --versions %s`: %s", formulaName, failureDetail(result))
	}
	listed := false
	var versions []string
	for _, line := range strings.Split(result.Stdout, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != formulaName {
			continue
		}
		listed = true
		versions = append(versions, fields[1:]...)
	}
	if !listed {
		return nil, fmt.Errorf("%w: `brew list --versions %s` listed no such formula: %q", errBrewFormulaNotInstalled, formulaName, strings.TrimSpace(result.Stdout))
	}
	if len(versions) == 0 {
		return nil, fmt.Errorf("unexpected output from `brew list --versions %s`: %q", formulaName, strings.TrimSpace(result.Stdout))
	}
	return versions, nil
}

type brewInfoOutput struct {
	Formulae []struct {
		Name     string `json:"name"`
		FullName string `json:"full_name"`
		Outdated bool   `json:"outdated"`
		Versions struct {
			Stable string `json:"stable"`
		} `json:"versions"`
	} `json:"formulae"`
}

// brewStableVersion reports the channel's current stable version and whether
// Homebrew still considers the installed keg outdated.
func brewStableVersion(brewPath string, opts Options) (string, bool, error) {
	result := opts.Command(brewPath, "info", "--json=v2", formulaName)
	if result.Err != nil {
		return "", false, errors.New(failureDetail(result))
	}
	var payload brewInfoOutput
	if err := json.Unmarshal([]byte(result.Stdout), &payload); err != nil {
		return "", false, fmt.Errorf("parse brew info output: %w", err)
	}
	for _, formula := range payload.Formulae {
		if formula.Name != formulaName && formula.FullName != formulaName {
			continue
		}
		stable, ok := parseStableVersion(formula.Versions.Stable)
		if !ok {
			return "", false, fmt.Errorf("brew info reported unexpected stable version %q", formula.Versions.Stable)
		}
		return stable, formula.Outdated, nil
	}
	return "", false, fmt.Errorf("brew info did not report formula %s", formulaName)
}

func acquireUpdateLock(path string) (*os.File, bool, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, false, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, false, err
	}
	acquired, err := tryLock(file)
	if err != nil || !acquired {
		_ = file.Close()
		return nil, false, err
	}
	return file, true, nil
}

func writeHeader(w io.Writer, current, method string) {
	if current == "" {
		current = "unknown"
	}
	fmt.Fprintf(w, "Current version: %s\nInstall method: %s\n\n", current, method)
}

// Run updates the invoked copy when Homebrew owns it, or explains how to
// proceed. It returns nil when the command should exit 0.
func Run(opts Options) error {
	opts.withDefaults()

	executable := opts.Executable
	if resolved, err := opts.EvalSymlinks(executable); err == nil {
		executable = resolved
	}

	layout, isHomebrew := parseHomebrewPath(executable)
	entry, entryErr := resolveEntry(opts.Args0, executable, layout, isHomebrew, opts)
	if entryErr != nil {
		writeHeader(opts.Stdout, "", "unknown")
		return fmt.Errorf("could not resolve the ocr command entry point %q: %v; nothing was changed.\nUpdate it manually: %s", opts.Args0, entryErr, ManualInstructionsURL)
	}

	probe := probeVersion(entry, opts)
	if !isHomebrew {
		writeHeader(opts.Stdout, probe.version, "unknown")
		return fmt.Errorf(
			"ocr update only supports global npm and Homebrew installations; nothing was changed.\n"+
				"This copy is not managed by Homebrew. Run `ocr update` through the npm-installed `ocr` command to update an npm installation.\n"+
				"%sUpdate it manually: %s", probeDetailNote(probe, entry), ManualInstructionsURL)
	}

	brewPath := filepath.Join(layout.prefix, "bin", "brew")
	if info, err := opts.Stat(brewPath); err != nil || info.IsDir() {
		writeHeader(opts.Stdout, probe.version, "unknown")
		return fmt.Errorf("Homebrew was not found at %s, so this installation could not be verified; nothing was changed.\n%sUpdate it manually: %s", brewPath, probeDetailNote(probe, entry), ManualInstructionsURL)
	}

	installed, err := brewInstalledVersions(brewPath, opts)
	if err != nil {
		writeHeader(opts.Stdout, probe.version, "unknown")
		if errors.Is(err, errBrewFormulaNotInstalled) {
			return fmt.Errorf("this copy looks like a Homebrew installation, but Homebrew does not report %s as installed; nothing was changed.\n%v\n%sUpdate it manually: %s", formulaName, err, probeDetailNote(probe, entry), ManualInstructionsURL)
		}
		return fmt.Errorf("could not determine which %s version(s) Homebrew has installed; nothing was changed.\n%v\n%sUpdate it manually: %s", formulaName, err, probeDetailNote(probe, entry), ManualInstructionsURL)
	}
	if layout.version != "" && !containsVersion(installed, layout.version) {
		writeHeader(opts.Stdout, probe.version, "unknown")
		return fmt.Errorf("Homebrew reports installed %s version(s) %s, not the %s from this executable; nothing was changed.\n%sUpdate it manually: %s", formulaName, strings.Join(installed, ", "), layout.version, probeDetailNote(probe, entry), ManualInstructionsURL)
	}

	if probe.version == "" {
		writeHeader(opts.Stdout, "", "Homebrew")
		detail := probe.detail()
		if detail == "" {
			detail = fmt.Sprintf("unexpected output from `%s version`", entry)
		}
		return fmt.Errorf("could not determine the current version by running `%s version`; nothing was changed.\n%s\nUpdate it manually: %s", entry, detail, ManualInstructionsURL)
	}
	writeHeader(opts.Stdout, probe.version, "Homebrew")

	stateDir, err := opts.StateDir()
	if err != nil {
		return fmt.Errorf("resolve the state directory for the update lock: %w", err)
	}
	lock, acquired, err := acquireUpdateLock(filepath.Join(stateDir, brewLockFileName))
	if err != nil {
		return fmt.Errorf("acquire the update lock: %w", err)
	}
	if !acquired {
		return errors.New("another update is already in progress; wait for it to finish and run `ocr update` again")
	}
	defer func() {
		_ = tryUnlock(lock)
		_ = lock.Close()
	}()

	fmt.Fprintln(opts.Stdout, "Updating OpenCodeReview via Homebrew...")
	fmt.Fprintln(opts.Stdout)

	upgrade := runBrewUpgrade(brewPath, opts)
	if upgrade.Err != nil {
		return fmt.Errorf("brew upgrade %s failed; the update could not be verified.\n%s\nUpdate it manually: %s", formulaName, failureDetail(upgrade), ManualInstructionsURL)
	}

	// `brew upgrade` removes the old keg by default, so an entry resolved to a
	// keg path before the upgrade may no longer exist. Re-resolve the linked
	// prefix entry (it points at the new keg once linking succeeds), and fall
	// back to the newly installed keg when the prefix entry was absent (for
	// example after `brew unlink`).
	verifyEntry := entry
	if _, statErr := opts.Stat(verifyEntry); statErr != nil {
		verifyEntry = ""
		if resolved, resolveErr := resolveEntry(opts.Args0, executable, layout, isHomebrew, opts); resolveErr == nil {
			if info, err := opts.Stat(resolved); err == nil && !info.IsDir() {
				verifyEntry = resolved
			}
		}
		if verifyEntry == "" {
			if found, findErr := findInstalledKegEntry(brewPath, layout, opts); findErr == nil {
				verifyEntry = found
			}
		}
		if verifyEntry == "" {
			return fmt.Errorf("brew upgrade %s finished, but the entry point %s no longer exists and no installed %s keg could be found to verify the new version.\nUpdate it manually: %s", formulaName, entry, formulaName, ManualInstructionsURL)
		}
	}

	updated := probeVersion(verifyEntry, opts)
	if updated.version == "" {
		return fmt.Errorf("brew upgrade %s finished, but the installed version could not be verified by running `%s version`.\n%s\nUpdate it manually: %s", formulaName, verifyEntry, updated.detail(), ManualInstructionsURL)
	}
	if greaterVersion(updated.version, probe.version) {
		fmt.Fprintf(opts.Stdout, "Successfully updated OpenCodeReview from v%s to v%s.\n", probe.version, updated.version)
		return nil
	}
	// Compare semantically: a rebuild that reports the same version with
	// different build metadata (semver-equivalent) is a no-op, not a failure.
	if cmp, ok := compareVersions(updated.version, probe.version); !ok || cmp != 0 {
		return fmt.Errorf("brew upgrade %s finished, but `%s version` changed from v%s to v%s, which is not an upgrade; verify the installation.\nUpdate it manually: %s", formulaName, verifyEntry, probe.version, updated.version, ManualInstructionsURL)
	}

	// The version did not change: confirm with Homebrew that no newer stable
	// release is available before reporting success.
	stable, outdated, infoErr := brewStableVersion(brewPath, opts)
	if infoErr != nil {
		return fmt.Errorf("could not confirm whether Homebrew has a newer version: %v\nUpdate it manually: %s", infoErr, ManualInstructionsURL)
	}
	if outdated || greaterVersion(stable, probe.version) {
		return fmt.Errorf("Homebrew reports v%s is available, but `%s version` still reports v%s after `brew upgrade`; the update could not be verified.\nRun `brew update && brew upgrade %s`, then run `ocr update` again.\nUpdate it manually: %s", stable, verifyEntry, probe.version, formulaName, ManualInstructionsURL)
	}
	if cmp, ok := compareVersions(stable, probe.version); ok && cmp == 0 {
		fmt.Fprintf(opts.Stdout, "OpenCodeReview is already up to date (v%s).\n", probe.version)
	} else {
		fmt.Fprintf(opts.Stdout, "OpenCodeReview is already up to date (v%s; Homebrew's stable version is v%s).\n", probe.version, stable)
	}
	return nil
}

// containsVersion compares installed versions against the keg version. A
// Homebrew revision suffix ("1.15.0_1") is ignored, because the keg path and
// brew list --versions may report the revision while the executable reports the
// plain semantic version.
func containsVersion(values []string, want string) bool {
	wantNorm, wantOK := parseStableVersion(want)
	for _, value := range values {
		if value == want {
			return true
		}
		if !wantOK {
			continue
		}
		if norm, ok := parseStableVersion(value); ok && norm == wantNorm {
			return true
		}
	}
	return false
}

// runBrewUpgrade upgrades the formula, streaming output when the caller
// supplied a streaming runner (the default) so a source build does not look
// hung for minutes. Fakes that only provide Command keep using it.
func runBrewUpgrade(brewPath string, opts Options) CommandResult {
	if opts.CommandStream != nil {
		return opts.CommandStream(opts.Stdout, opts.Stderr, brewPath, "upgrade", formulaName)
	}
	return opts.Command(brewPath, "upgrade", formulaName)
}
