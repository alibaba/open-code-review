// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package update

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

type runCapture struct {
	stdout bytes.Buffer
}

type fakeCommands struct {
	calls  []string
	handle func(name string, args []string) (CommandResult, bool)
}

func callKey(name string, args []string) string {
	return name + " " + strings.Join(args, " ")
}

func (f *fakeCommands) run(name string, args ...string) CommandResult {
	f.calls = append(f.calls, callKey(name, args))
	if f.handle != nil {
		if result, ok := f.handle(name, args); ok {
			return result
		}
	}
	return CommandResult{Err: fmt.Errorf("unexpected command: %s", callKey(name, args))}
}

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func versionResult(version string) CommandResult {
	return CommandResult{Stdout: fmt.Sprintf("open-code-review v%s (abc1234) linux/amd64\n", version)}
}

func assertContainsAll(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}
}

func assertCalls(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("commands:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

type brewFixture struct {
	prefix     string
	stateDir   string
	executable string
	entry      string
	brew       string
}

func newBrewFixture(t *testing.T) brewFixture {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Homebrew is not available on Windows")
	}
	prefix := t.TempDir()
	executable := filepath.Join(prefix, "Cellar", formulaName, "1.15.0", "bin", brewBinaryName)
	entry := filepath.Join(prefix, "bin", brewBinaryName)
	brew := filepath.Join(prefix, "bin", "brew")
	mustWriteFile(t, executable, "")
	mustWriteFile(t, entry, "")
	mustWriteFile(t, brew, "#!/bin/sh\n")
	return brewFixture{
		prefix:     prefix,
		stateDir:   filepath.Join(prefix, "state"),
		executable: executable,
		entry:      entry,
		brew:       brew,
	}
}

func (f brewFixture) options(t *testing.T, args0 string, commands *fakeCommands) (Options, *runCapture) {
	t.Helper()
	capture := &runCapture{}
	return Options{
		Executable:   f.executable,
		Args0:        args0,
		Stdout:       &capture.stdout,
		Command:      commands.run,
		LookPath:     func(name string) (string, error) { return "", fmt.Errorf("unexpected LookPath(%q)", name) },
		EvalSymlinks: func(path string) (string, error) { return path, nil },
		StateDir:     func() (string, error) { return f.stateDir, nil },
	}, capture
}

func TestParseHomebrewPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Homebrew is not available on Windows")
	}
	tests := []struct {
		name        string
		executable  string
		wantPrefix  string
		wantVersion string
		wantOK      bool
	}{
		{"apple silicon cellar", "/opt/homebrew/Cellar/open-code-review/1.15.0/bin/ocr", "/opt/homebrew", "1.15.0", true},
		{"intel cellar", "/usr/local/Cellar/open-code-review/1.15.0/bin/ocr", "/usr/local", "1.15.0", true},
		{"linuxbrew cellar", "/home/linuxbrew/.linuxbrew/Cellar/open-code-review/1.16.0/bin/ocr", "/home/linuxbrew/.linuxbrew", "1.16.0", true},
		{"opt symlink path", "/opt/homebrew/opt/open-code-review/bin/ocr", "/opt/homebrew", "", true},
		{"install script location", "/usr/local/bin/ocr", "", "", false},
		{"wrong binary name", "/opt/homebrew/Cellar/open-code-review/1.15.0/bin/opencodereview", "", "", false},
		{"other formula", "/opt/homebrew/Cellar/other-formula/1.0.0/bin/ocr", "", "", false},
		{"outside bin", "/opt/homebrew/Cellar/open-code-review/1.15.0/libexec/ocr", "", "", false},
		{"extra path segment", "/opt/homebrew/Cellar/open-code-review/1.15.0/bin/ocr/extra", "", "", false},
		{"relative path", "Cellar/open-code-review/1.15.0/bin/ocr", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			layout, ok := parseHomebrewPath(tt.executable)
			if ok != tt.wantOK || layout.prefix != tt.wantPrefix || layout.version != tt.wantVersion {
				t.Fatalf("parseHomebrewPath(%q) = %+v, %v; want prefix %q version %q ok %v", tt.executable, layout, ok, tt.wantPrefix, tt.wantVersion, tt.wantOK)
			}
		})
	}
}

func TestRunUnsupportedInstall(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "bin", "ocr")
	mustWriteFile(t, exe, "")

	t.Run("not managed by Homebrew or npm", func(t *testing.T) {
		commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
			if callKey(name, args) == exe+" version" {
				return versionResult("1.15.0"), true
			}
			return CommandResult{}, false
		}}
		capture := &runCapture{}
		err := Run(Options{
			Executable:   exe,
			Args0:        exe,
			Stdout:       &capture.stdout,
			Command:      commands.run,
			EvalSymlinks: func(path string) (string, error) { return path, nil },
		})
		if err == nil {
			t.Fatal("Run() = nil; want unsupported installation error")
		}
		assertContainsAll(t, capture.stdout.String(), "Current version: 1.15.0\nInstall method: unknown\n\n")
		assertContainsAll(t, err.Error(), "only supports global npm and Homebrew installations; nothing was changed", "not managed by Homebrew", "Update it manually: "+ManualInstructionsURL)
		assertCalls(t, commands.calls, []string{exe + " version"})
	})

	t.Run("version probe fails", func(t *testing.T) {
		commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
			if callKey(name, args) == exe+" version" {
				return CommandResult{Err: errors.New("permission denied")}, true
			}
			return CommandResult{}, false
		}}
		capture := &runCapture{}
		err := Run(Options{
			Executable:   exe,
			Args0:        exe,
			Stdout:       &capture.stdout,
			Command:      commands.run,
			EvalSymlinks: func(path string) (string, error) { return path, nil },
		})
		if err == nil {
			t.Fatal("Run() = nil; want unsupported installation error")
		}
		assertContainsAll(t, capture.stdout.String(), "Current version: unknown\nInstall method: unknown\n\n")
		assertContainsAll(t, err.Error(), "only supports global npm and Homebrew installations")
	})
}

func TestRunHomebrewNotInstalled(t *testing.T) {
	t.Run("brew list fails", func(t *testing.T) {
		f := newBrewFixture(t)
		commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
			switch callKey(name, args) {
			case f.entry + " version":
				return versionResult("1.15.0"), true
			case f.brew + " list --versions " + formulaName:
				return CommandResult{Err: errors.New("exit status 1"), Stderr: "Error: No such keg\n"}, true
			}
			return CommandResult{}, false
		}}
		opts, capture := f.options(t, f.entry, commands)
		err := Run(opts)
		if err == nil {
			t.Fatal("Run() = nil; want error")
		}
		assertContainsAll(t, capture.stdout.String(), "Current version: 1.15.0\nInstall method: unknown\n\n")
		assertContainsAll(t, err.Error(), "does not report open-code-review as installed", "nothing was changed", "Update it manually: "+ManualInstructionsURL)
		assertCalls(t, commands.calls, []string{f.entry + " version", f.brew + " list --versions " + formulaName})
	})

	t.Run("brew reports a different installed version", func(t *testing.T) {
		f := newBrewFixture(t)
		commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
			switch callKey(name, args) {
			case f.entry + " version":
				return versionResult("1.15.0"), true
			case f.brew + " list --versions " + formulaName:
				return CommandResult{Stdout: formulaName + " 1.16.0\n"}, true
			}
			return CommandResult{}, false
		}}
		opts, capture := f.options(t, f.entry, commands)
		err := Run(opts)
		if err == nil {
			t.Fatal("Run() = nil; want error")
		}
		assertContainsAll(t, capture.stdout.String(), "Install method: unknown")
		assertContainsAll(t, err.Error(), "version(s) 1.16.0", "1.15.0", "nothing was changed")
	})

	t.Run("brew binary missing", func(t *testing.T) {
		f := newBrewFixture(t)
		if err := os.Remove(f.brew); err != nil {
			t.Fatal(err)
		}
		commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
			if callKey(name, args) == f.entry+" version" {
				return versionResult("1.15.0"), true
			}
			return CommandResult{}, false
		}}
		opts, capture := f.options(t, f.entry, commands)
		err := Run(opts)
		if err == nil {
			t.Fatal("Run() = nil; want error")
		}
		assertContainsAll(t, capture.stdout.String(), "Install method: unknown")
		assertContainsAll(t, err.Error(), "Homebrew was not found at "+f.brew, "nothing was changed")
		assertCalls(t, commands.calls, []string{f.entry + " version"})
	})
}

func TestRunHomebrewUpgradeSuccess(t *testing.T) {
	tests := []struct {
		name  string
		args0 func(f brewFixture) string
		entry func(f brewFixture) string
		setup func(t *testing.T, f brewFixture, opts *Options)
	}{
		{
			name:  "linked entry point",
			args0: func(f brewFixture) string { return f.entry },
			entry: func(f brewFixture) string { return f.entry },
		},
		{
			name:  "cellar path maps to linked entry point",
			args0: func(f brewFixture) string { return f.executable },
			entry: func(f brewFixture) string { return f.entry },
		},
		{
			name:  "bare command name resolved through PATH",
			args0: func(f brewFixture) string { return "ocr" },
			entry: func(f brewFixture) string { return f.entry },
			setup: func(t *testing.T, f brewFixture, opts *Options) {
				opts.LookPath = func(name string) (string, error) {
					if name != "ocr" {
						return "", fmt.Errorf("unexpected LookPath(%q)", name)
					}
					return f.entry, nil
				}
			},
		},
		{
			name:  "missing linked entry falls back to cellar path",
			args0: func(f brewFixture) string { return f.executable },
			entry: func(f brewFixture) string { return f.executable },
			setup: func(t *testing.T, f brewFixture, opts *Options) {
				if err := os.Remove(f.entry); err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newBrewFixture(t)
			entry := tt.entry(f)
			version := "1.15.0"
			commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
				switch callKey(name, args) {
				case entry + " version":
					return versionResult(version), true
				case f.brew + " list --versions " + formulaName:
					return CommandResult{Stdout: formulaName + " 1.15.0\n"}, true
				case f.brew + " upgrade " + formulaName:
					version = "1.16.0"
					return CommandResult{Stdout: "==> Upgrading open-code-review\n"}, true
				}
				return CommandResult{}, false
			}}
			opts, capture := f.options(t, tt.args0(f), commands)
			if tt.setup != nil {
				tt.setup(t, f, &opts)
			}
			if err := Run(opts); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			wantOut := "Current version: 1.15.0\nInstall method: Homebrew\n\nUpdating OpenCodeReview via Homebrew...\n\nSuccessfully updated OpenCodeReview from v1.15.0 to v1.16.0.\n"
			if capture.stdout.String() != wantOut {
				t.Fatalf("stdout = %q; want %q", capture.stdout.String(), wantOut)
			}
			assertCalls(t, commands.calls, []string{
				entry + " version",
				f.brew + " list --versions " + formulaName,
				f.brew + " upgrade " + formulaName,
				entry + " version",
			})
		})
	}
}

func brewInfoJSON(stable string, outdated bool) string {
	return fmt.Sprintf(`{"formulae":[{"name":%q,"full_name":%q,"outdated":%t,"versions":{"stable":%q},"installed":[{"version":%q}]}],"casks":[]}`, formulaName, formulaName, outdated, stable, stable)
}

func TestRunHomebrewAlreadyUpToDate(t *testing.T) {
	tests := []struct {
		name         string
		info         CommandResult
		wantUpToDate []string
	}{
		{
			name:         "same version",
			info:         CommandResult{Stdout: brewInfoJSON("1.15.0", false)},
			wantUpToDate: []string{"OpenCodeReview is already up to date (v1.15.0)."},
		},
		{
			name:         "installed version ahead of stable",
			info:         CommandResult{Stdout: brewInfoJSON("1.14.0", false)},
			wantUpToDate: []string{"OpenCodeReview is already up to date (v1.15.0; Homebrew's stable version is v1.14.0)."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newBrewFixture(t)
			commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
				switch callKey(name, args) {
				case f.entry + " version":
					return versionResult("1.15.0"), true
				case f.brew + " list --versions " + formulaName:
					return CommandResult{Stdout: formulaName + " 1.15.0\n"}, true
				case f.brew + " upgrade " + formulaName:
					return CommandResult{Stdout: "Warning: open-code-review 1.15.0 already installed\n"}, true
				case f.brew + " info --json=v2 " + formulaName:
					return tt.info, true
				}
				return CommandResult{}, false
			}}
			opts, capture := f.options(t, f.entry, commands)
			if err := Run(opts); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			assertContainsAll(t, capture.stdout.String(), "Current version: 1.15.0\nInstall method: Homebrew\n\n", "Updating OpenCodeReview via Homebrew...\n\n")
			assertContainsAll(t, capture.stdout.String(), tt.wantUpToDate...)
			assertCalls(t, commands.calls, []string{
				f.entry + " version",
				f.brew + " list --versions " + formulaName,
				f.brew + " upgrade " + formulaName,
				f.entry + " version",
				f.brew + " info --json=v2 " + formulaName,
			})
		})
	}
}

func TestRunHomebrewOutcomeCannotBeVerified(t *testing.T) {
	tests := []struct {
		name    string
		info    CommandResult
		wantErr []string
	}{
		{
			name:    "formula still outdated",
			info:    CommandResult{Stdout: brewInfoJSON("1.16.0", true)},
			wantErr: []string{"Homebrew reports v1.16.0 is available", "still reports v1.15.0", "could not be verified", "brew update && brew upgrade open-code-review"},
		},
		{
			name:    "brew info fails",
			info:    CommandResult{Err: errors.New("exit status 1"), Stderr: "Error: network failure\n"},
			wantErr: []string{"could not confirm whether Homebrew has a newer version", "network failure"},
		},
		{
			name:    "brew info is malformed",
			info:    CommandResult{Stdout: "not json"},
			wantErr: []string{"could not confirm whether Homebrew has a newer version"},
		},
		{
			name:    "brew info omits the formula",
			info:    CommandResult{Stdout: `{"formulae":[],"casks":[]}`},
			wantErr: []string{"could not confirm whether Homebrew has a newer version", "did not report formula"},
		},
		{
			name:    "brew info stable version is invalid",
			info:    CommandResult{Stdout: brewInfoJSON("latest", false)},
			wantErr: []string{"could not confirm whether Homebrew has a newer version", "unexpected stable version"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newBrewFixture(t)
			commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
				switch callKey(name, args) {
				case f.entry + " version":
					return versionResult("1.15.0"), true
				case f.brew + " list --versions " + formulaName:
					return CommandResult{Stdout: formulaName + " 1.15.0\n"}, true
				case f.brew + " upgrade " + formulaName:
					return CommandResult{Stdout: formulaName + " already installed\n"}, true
				case f.brew + " info --json=v2 " + formulaName:
					return tt.info, true
				}
				return CommandResult{}, false
			}}
			opts, _ := f.options(t, f.entry, commands)
			err := Run(opts)
			if err == nil {
				t.Fatal("Run() = nil; want verification error")
			}
			assertContainsAll(t, err.Error(), tt.wantErr...)
			assertContainsAll(t, err.Error(), "Update it manually: "+ManualInstructionsURL)
		})
	}
}

func TestRunHomebrewUpgradeFailure(t *testing.T) {
	f := newBrewFixture(t)
	commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
		switch callKey(name, args) {
		case f.entry + " version":
			return versionResult("1.15.0"), true
		case f.brew + " list --versions " + formulaName:
			return CommandResult{Stdout: formulaName + " 1.15.0\n"}, true
		case f.brew + " upgrade " + formulaName:
			return CommandResult{Stdout: "==> Building open-code-review\n", Stderr: "Error: compilation failed\n", Err: errors.New("exit status 1")}, true
		}
		return CommandResult{}, false
	}}
	opts, capture := f.options(t, f.entry, commands)
	err := Run(opts)
	if err == nil {
		t.Fatal("Run() = nil; want upgrade failure")
	}
	assertContainsAll(t, capture.stdout.String(), "Current version: 1.15.0\nInstall method: Homebrew\n\nUpdating OpenCodeReview via Homebrew...")
	assertContainsAll(t, err.Error(), "brew upgrade open-code-review failed", "compilation failed", "Building open-code-review", "Update it manually: "+ManualInstructionsURL)
	// The lock is released when the command returns.
	lock, acquired, lockErr := acquireUpdateLock(filepath.Join(f.stateDir, brewLockFileName))
	if lockErr != nil || !acquired {
		t.Fatalf("lock after failed update = acquired:%v err:%v; want acquired", acquired, lockErr)
	}
	_ = lock.Close()
}

func TestRunHomebrewVerificationFailure(t *testing.T) {
	tests := []struct {
		name      string
		second    CommandResult
		wantError []string
	}{
		{
			name:      "probe command fails",
			second:    CommandResult{Err: errors.New("exit status 1"), Stderr: "permission denied\n"},
			wantError: []string{"could not be verified", "permission denied"},
		},
		{
			name:      "probe output has no version",
			second:    CommandResult{Stdout: "open-code-review dev\n"},
			wantError: []string{"could not be verified", "dev"},
		},
		{
			name:      "version went backwards",
			second:    versionResult("1.14.0"),
			wantError: []string{"changed from v1.15.0 to v1.14.0", "not an upgrade"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newBrewFixture(t)
			probes := 0
			commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
				switch callKey(name, args) {
				case f.entry + " version":
					probes++
					if probes == 1 {
						return versionResult("1.15.0"), true
					}
					return tt.second, true
				case f.brew + " list --versions " + formulaName:
					return CommandResult{Stdout: formulaName + " 1.15.0\n"}, true
				case f.brew + " upgrade " + formulaName:
					return CommandResult{Stdout: "upgraded\n"}, true
				}
				return CommandResult{}, false
			}}
			opts, _ := f.options(t, f.entry, commands)
			err := Run(opts)
			if err == nil {
				t.Fatal("Run() = nil; want verification error")
			}
			assertContainsAll(t, err.Error(), tt.wantError...)
			assertContainsAll(t, err.Error(), "Update it manually: "+ManualInstructionsURL)
		})
	}
}

func TestRunHomebrewCurrentVersionFailure(t *testing.T) {
	f := newBrewFixture(t)
	commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
		switch callKey(name, args) {
		case f.entry + " version":
			return CommandResult{Err: errors.New("exec format error")}, true
		case f.brew + " list --versions " + formulaName:
			return CommandResult{Stdout: formulaName + " 1.15.0\n"}, true
		}
		return CommandResult{}, false
	}}
	opts, capture := f.options(t, f.entry, commands)
	err := Run(opts)
	if err == nil {
		t.Fatal("Run() = nil; want current version error")
	}
	assertContainsAll(t, capture.stdout.String(), "Current version: unknown\nInstall method: Homebrew\n\n")
	assertContainsAll(t, err.Error(), "could not determine the current version", "nothing was changed", "Update it manually: "+ManualInstructionsURL)
	for _, call := range commands.calls {
		if strings.Contains(call, " upgrade ") {
			t.Fatalf("brew upgrade ran without a verified current version: %s", call)
		}
	}
}

func TestRunHomebrewEntryResolutionFailure(t *testing.T) {
	f := newBrewFixture(t)
	commands := &fakeCommands{}
	opts, capture := f.options(t, "ocr", commands)
	opts.LookPath = func(string) (string, error) { return "", errors.New("not found in PATH") }
	err := Run(opts)
	if err == nil {
		t.Fatal("Run() = nil; want entry resolution error")
	}
	assertContainsAll(t, capture.stdout.String(), "Current version: unknown\nInstall method: unknown\n\n")
	assertContainsAll(t, err.Error(), "could not resolve the ocr command", "not found in PATH", "Update it manually: "+ManualInstructionsURL)
	if len(commands.calls) != 0 {
		t.Fatalf("commands ran without a resolved entry point: %v", commands.calls)
	}
}

func TestRunHomebrewLockHeld(t *testing.T) {
	f := newBrewFixture(t)
	lock, acquired, err := acquireUpdateLock(filepath.Join(f.stateDir, brewLockFileName))
	if err != nil || !acquired {
		t.Fatalf("acquireUpdateLock() = %v, %v; want acquired", acquired, err)
	}
	defer lock.Close()

	commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
		switch callKey(name, args) {
		case f.entry + " version":
			return versionResult("1.15.0"), true
		case f.brew + " list --versions " + formulaName:
			return CommandResult{Stdout: formulaName + " 1.15.0\n"}, true
		}
		return CommandResult{}, false
	}}
	opts, capture := f.options(t, f.entry, commands)
	err = Run(opts)
	if err == nil {
		t.Fatal("Run() = nil; want update-in-progress error")
	}
	assertContainsAll(t, capture.stdout.String(), "Current version: 1.15.0\nInstall method: Homebrew\n\n")
	assertContainsAll(t, err.Error(), "another update is already in progress", "ocr update")
	for _, call := range commands.calls {
		if strings.Contains(call, " upgrade ") {
			t.Fatalf("brew upgrade ran while the update lock was held: %s", call)
		}
	}
}

func TestAcquireUpdateLock(t *testing.T) {
	stateDir := filepath.Join(t.TempDir(), "state")
	lockPath := filepath.Join(stateDir, brewLockFileName)
	first, acquired, err := acquireUpdateLock(lockPath)
	if err != nil || !acquired {
		t.Fatalf("first acquire = %v, %v; want acquired", acquired, err)
	}
	second, acquired, err := acquireUpdateLock(lockPath)
	if err != nil {
		t.Fatalf("second acquire error = %v", err)
	}
	if acquired {
		t.Fatal("second acquire succeeded while the lock was held")
	}
	if second != nil {
		_ = second.Close()
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close first lock: %v", err)
	}
	third, acquired, err := acquireUpdateLock(lockPath)
	if err != nil || !acquired {
		t.Fatalf("acquire after release = %v, %v; want acquired", acquired, err)
	}
	_ = third.Close()

	blocker := filepath.Join(t.TempDir(), "file")
	mustWriteFile(t, blocker, "")
	if _, _, err := acquireUpdateLock(filepath.Join(blocker, brewLockFileName)); err == nil {
		t.Fatal("acquire under a regular file succeeded; want error")
	}
}

func TestOptionsDefaults(t *testing.T) {
	opts := Options{}
	opts.withDefaults()
	if opts.Stdout == nil || opts.Command == nil || opts.LookPath == nil || opts.EvalSymlinks == nil || opts.Stat == nil || opts.StateDir == nil {
		t.Fatalf("withDefaults left a field nil: %+v", opts)
	}
	if opts.Executable == "" || opts.Args0 == "" {
		t.Fatalf("withDefaults did not fill executable/args0: %+v", opts)
	}
}

func TestUpdateCommandRunnerHelper(t *testing.T) {
	if os.Getenv("OCR_UPDATE_RUN_HELPER") != "1" {
		return
	}
	fmt.Fprintln(os.Stdout, "helper stdout")
	fmt.Fprintln(os.Stderr, "helper stderr")
	code, _ := strconv.Atoi(os.Getenv("OCR_UPDATE_RUN_HELPER_EXIT"))
	os.Exit(code)
}

func TestDefaultRunCapturesOutputAndStatus(t *testing.T) {
	t.Setenv("OCR_UPDATE_RUN_HELPER", "1")
	t.Setenv("OCR_UPDATE_RUN_HELPER_EXIT", "0")
	result := defaultRun(os.Args[0], "-test.run=^TestUpdateCommandRunnerHelper$")
	if result.Err != nil {
		t.Fatalf("defaultRun() error = %v; stderr: %s", result.Err, result.Stderr)
	}
	assertContainsAll(t, result.Stdout, "helper stdout")
	assertContainsAll(t, result.Stderr, "helper stderr")

	t.Setenv("OCR_UPDATE_RUN_HELPER_EXIT", "3")
	result = defaultRun(os.Args[0], "-test.run=^TestUpdateCommandRunnerHelper$")
	if result.Err == nil {
		t.Fatal("defaultRun() error = nil; want non-zero exit status error")
	}
}
