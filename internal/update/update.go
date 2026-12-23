// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// Package update implements `ocr update` for installations that a package
// manager owns. Global npm installs are handled by the npm launcher; this
// package handles Homebrew installations and explains how to update copies
// that no supported channel owns.
package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/alibaba/open-code-review/internal/ocrhome"
)

const (
	// ManualInstructionsURL is shown whenever OCR cannot update a copy itself.
	ManualInstructionsURL = "https://open-codereview.ai/docs/installation"

	formulaName      = "open-code-review"
	brewBinaryName   = "ocr"
	brewLockFileName = "brew-update.lock"
)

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
	// Command runs an external command and captures its output.
	Command func(name string, args ...string) CommandResult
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
	if o.Command == nil {
		o.Command = defaultRun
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

func defaultRun(name string, args ...string) CommandResult {
	cmd := exec.Command(name, args...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return CommandResult{Stdout: stdout.String(), Stderr: stderr.String(), Err: err}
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
	if isHomebrew && withinHomebrewKeg(abs, layout) {
		linked := filepath.Join(layout.prefix, "bin", brewBinaryName)
		if info, statErr := opts.Stat(linked); statErr == nil && !info.IsDir() {
			return linked, nil
		}
	}
	return abs, nil
}

func withinHomebrewKeg(path string, layout homebrewLayout) bool {
	return pathWithin(path, filepath.Join(layout.prefix, "Cellar", formulaName)) ||
		pathWithin(path, filepath.Join(layout.prefix, "opt", formulaName))
}

func pathWithin(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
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
		return versionProbe{output: output, err: fmt.Errorf("unexpected output from `%s version`", entry)}
	}
	return versionProbe{version: version, output: output}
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
		return nil, errors.New(failureDetail(result))
	}
	var versions []string
	for _, line := range strings.Split(result.Stdout, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == formulaName {
			versions = append(versions, fields[1:]...)
		}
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
				"Update it manually: %s", ManualInstructionsURL)
	}

	brewPath := filepath.Join(layout.prefix, "bin", "brew")
	if info, err := opts.Stat(brewPath); err != nil || info.IsDir() {
		writeHeader(opts.Stdout, probe.version, "unknown")
		return fmt.Errorf("Homebrew was not found at %s, so this installation could not be verified; nothing was changed.\nUpdate it manually: %s", brewPath, ManualInstructionsURL)
	}

	installed, err := brewInstalledVersions(brewPath, opts)
	if err != nil {
		writeHeader(opts.Stdout, probe.version, "unknown")
		return fmt.Errorf("this copy looks like a Homebrew installation, but Homebrew does not report %s as installed; nothing was changed.\n%v\nUpdate it manually: %s", formulaName, err, ManualInstructionsURL)
	}
	if layout.version != "" && !containsString(installed, layout.version) {
		writeHeader(opts.Stdout, probe.version, "unknown")
		return fmt.Errorf("Homebrew reports installed %s version(s) %s, not the %s from this executable; nothing was changed.\nUpdate it manually: %s", formulaName, strings.Join(installed, ", "), layout.version, ManualInstructionsURL)
	}

	if probe.version == "" {
		writeHeader(opts.Stdout, "", "Homebrew")
		return fmt.Errorf("could not determine the current version by running `%s version`; nothing was changed.\n%s\nUpdate it manually: %s", entry, probe.detail(), ManualInstructionsURL)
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
	defer func() { _ = lock.Close() }()

	fmt.Fprintln(opts.Stdout, "Updating OpenCodeReview via Homebrew...")
	fmt.Fprintln(opts.Stdout)

	upgrade := opts.Command(brewPath, "upgrade", formulaName)
	if upgrade.Err != nil {
		return fmt.Errorf("brew upgrade %s failed; the update could not be verified.\n%s\nUpdate it manually: %s", formulaName, failureDetail(upgrade), ManualInstructionsURL)
	}

	updated := probeVersion(entry, opts)
	if updated.version == "" {
		return fmt.Errorf("brew upgrade %s finished, but the installed version could not be verified by running `%s version`.\n%s\nUpdate it manually: %s", formulaName, entry, updated.detail(), ManualInstructionsURL)
	}
	if greaterVersion(updated.version, probe.version) {
		fmt.Fprintf(opts.Stdout, "Successfully updated OpenCodeReview from v%s to v%s.\n", probe.version, updated.version)
		return nil
	}
	if updated.version != probe.version {
		return fmt.Errorf("brew upgrade %s finished, but `%s version` changed from v%s to v%s, which is not an upgrade; verify the installation.\nUpdate it manually: %s", formulaName, entry, probe.version, updated.version, ManualInstructionsURL)
	}

	// The version did not change: confirm with Homebrew that no newer stable
	// release is available before reporting success.
	stable, outdated, infoErr := brewStableVersion(brewPath, opts)
	if infoErr != nil {
		return fmt.Errorf("could not confirm whether Homebrew has a newer version: %v\nUpdate it manually: %s", infoErr, ManualInstructionsURL)
	}
	if outdated || greaterVersion(stable, probe.version) {
		return fmt.Errorf("Homebrew reports v%s is available, but `%s version` still reports v%s after `brew upgrade`; the update could not be verified.\nRun `brew update && brew upgrade %s`, then run `ocr update` again.\nUpdate it manually: %s", stable, entry, probe.version, formulaName, ManualInstructionsURL)
	}
	if stable == probe.version {
		fmt.Fprintf(opts.Stdout, "OpenCodeReview is already up to date (v%s).\n", probe.version)
	} else {
		fmt.Fprintf(opts.Stdout, "OpenCodeReview is already up to date (v%s; Homebrew's stable version is v%s).\n", probe.version, stable)
	}
	return nil
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
