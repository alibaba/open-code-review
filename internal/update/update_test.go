// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package update

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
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
	external   string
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
	mustWriteFile(t, brew, "#!/bin/sh\n")
	// Homebrew links <prefix>/bin/ocr to the keg binary; model that layout so
	// entry resolution exercises real symlink handling.
	if err := os.Symlink(executable, entry); err != nil {
		t.Fatalf("symlink %s -> %s: %v", entry, executable, err)
	}
	external := filepath.Join(t.TempDir(), "ocr")
	if err := os.Symlink(executable, external); err != nil {
		t.Fatalf("symlink %s -> %s: %v", external, executable, err)
	}
	return brewFixture{
		prefix:     prefix,
		stateDir:   filepath.Join(prefix, "state"),
		executable: executable,
		entry:      entry,
		external:   external,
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
		EvalSymlinks: filepath.EvalSymlinks,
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

	t.Run("development build probe detail is surfaced", func(t *testing.T) {
		commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
			if callKey(name, args) == exe+" version" {
				return CommandResult{Stdout: "open-code-review dev (abc1234) linux/amd64\n"}, true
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
		assertContainsAll(t, err.Error(), "only supports global npm and Homebrew installations", "unversioned development build")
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
		assertContainsAll(t, err.Error(), "could not determine which open-code-review version(s) Homebrew has installed", "run `brew list --versions open-code-review`", "exit status 1", "Error: No such keg", "nothing was changed", "Update it manually: "+ManualInstructionsURL)
		if strings.Contains(err.Error(), "does not report open-code-review as installed") {
			t.Errorf("an execution failure must not be reported as an unmanaged Homebrew copy: %v", err)
		}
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
			name:  "external symlink to the keg uses the validated linked entry",
			args0: func(f brewFixture) string { return f.external },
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
		{
			name:  "missing linked entry with external symlink uses resolved keg path",
			args0: func(f brewFixture) string { return f.external },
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

func TestRunHomebrewUpgradeDiscoversKegWhenEntryDisappears(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Homebrew is not available on Windows")
	}
	f := newBrewFixture(t)
	if err := os.Remove(f.entry); err != nil {
		t.Fatal(err)
	}
	newKeg := filepath.Join(f.prefix, "Cellar", formulaName, "1.16.0", "bin", brewBinaryName)
	upgraded := false
	commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
		switch callKey(name, args) {
		case f.executable + " version":
			return versionResult("1.15.0"), true
		case f.brew + " list --versions " + formulaName:
			if upgraded {
				return CommandResult{Stdout: formulaName + " 1.16.0\n"}, true
			}
			return CommandResult{Stdout: formulaName + " 1.15.0\n"}, true
		case f.brew + " upgrade " + formulaName:
			// `brew upgrade` removes the old keg by default. Without a linked
			// prefix entry, the post-upgrade probe must fall back to the new keg.
			if err := os.Remove(f.executable); err != nil {
				t.Fatalf("remove old keg: %v", err)
			}
			mustWriteFile(t, newKeg, "")
			upgraded = true
			return CommandResult{Stdout: "==> Upgrading open-code-review\n"}, true
		case newKeg + " version":
			return versionResult("1.16.0"), true
		}
		return CommandResult{}, false
	}}
	opts, capture := f.options(t, f.executable, commands)
	if err := Run(opts); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	wantOut := "Current version: 1.15.0\nInstall method: Homebrew\n\nUpdating OpenCodeReview via Homebrew...\n\nSuccessfully updated OpenCodeReview from v1.15.0 to v1.16.0.\n"
	if capture.stdout.String() != wantOut {
		t.Fatalf("stdout = %q; want %q", capture.stdout.String(), wantOut)
	}
	assertCalls(t, commands.calls, []string{
		f.executable + " version",
		f.brew + " list --versions " + formulaName,
		f.brew + " upgrade " + formulaName,
		f.brew + " list --versions " + formulaName,
		newKeg + " version",
	})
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
		{
			name:         "revisioned stable version",
			info:         CommandResult{Stdout: brewInfoJSON("1.15.0_1", false)},
			wantUpToDate: []string{"OpenCodeReview is already up to date (v1.15.0)."},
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

func TestRunHomebrewBuildMetadataNoChange(t *testing.T) {
	f := newBrewFixture(t)
	probeCalls := 0
	commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
		switch callKey(name, args) {
		case f.entry + " version":
			probeCalls++
			if probeCalls == 1 {
				return versionResult("1.15.0+abc"), true
			}
			return versionResult("1.15.0+def"), true
		case f.brew + " list --versions " + formulaName:
			return CommandResult{Stdout: formulaName + " 1.15.0_1\n"}, true
		case f.brew + " upgrade " + formulaName:
			return CommandResult{Stdout: "Warning: open-code-review 1.15.0 already installed\n"}, true
		case f.brew + " info --json=v2 " + formulaName:
			return CommandResult{Stdout: brewInfoJSON("1.15.0", false)}, true
		}
		return CommandResult{}, false
	}}
	opts, capture := f.options(t, f.entry, commands)
	if err := Run(opts); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	assertContainsAll(t, capture.stdout.String(), "OpenCodeReview is already up to date (v1.15.0+abc).")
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

func TestRunHomebrewRejectsTamperedLinkedEntry(t *testing.T) {
	tests := []struct {
		name  string
		args0 func(f brewFixture) string
	}{
		{"invoked through keg path", func(f brewFixture) string { return f.executable }},
		{"invoked through external symlink", func(f brewFixture) string { return f.external }},
		{"invoked through linked path", func(f brewFixture) string { return f.entry }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newBrewFixture(t)
			outside := filepath.Join(t.TempDir(), "evil")
			mustWriteFile(t, outside, "#!/bin/sh\necho pwned\n")
			if err := os.Remove(f.entry); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, f.entry); err != nil {
				t.Fatal(err)
			}
			commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
				return versionResult("9.9.9"), true
			}}
			opts, capture := f.options(t, tt.args0(f), commands)
			err := Run(opts)
			if err == nil {
				t.Fatal("Run() = nil; want tampered entry rejection")
			}
			assertContainsAll(t, capture.stdout.String(), "Current version: unknown\nInstall method: unknown\n\n")
			assertContainsAll(t, err.Error(), "could not resolve the ocr command entry point", "resolves to "+outside, "not the installed open-code-review keg binary", "nothing was changed", "Update it manually: "+ManualInstructionsURL)
			if len(commands.calls) != 0 {
				t.Fatalf("commands ran with a tampered entry point: %v", commands.calls)
			}
		})
	}
}

func TestHomebrewKegBinaryValidation(t *testing.T) {
	layout := homebrewLayout{prefix: "/opt/homebrew", version: "1.15.0"}
	if !homebrewKegBinary("/opt/homebrew/Cellar/open-code-review/1.15.0/bin/ocr", layout) {
		t.Fatal("keg binary path was rejected")
	}
	if !homebrewKegBinary("/opt/homebrew/opt/open-code-review/bin/ocr", layout) {
		t.Fatal("opt binary path was rejected")
	}
	for _, path := range []string{
		"/opt/homebrew/Cellar/open-code-review/1.15.0/bin/other",
		"/opt/homebrew/Cellar/open-code-review/1.15.0/evil/ocr",
		"/tmp/ocr",
		"/opt/homebrew/Cellar/other-formula/1.0.0/bin/ocr",
	} {
		if homebrewKegBinary(path, layout) {
			t.Errorf("homebrewKegBinary(%q) = true; want false", path)
		}
	}
}

func TestRunHomebrewRejectsNonKegLinkedEntry(t *testing.T) {
	// A launcher of another installation (for example the npm bin/ocr script)
	// at <prefix>/bin/ocr must never be probed or executed by the Homebrew
	// update path.
	f := newBrewFixture(t)
	if err := os.Remove(f.entry); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, f.entry, "#!/usr/bin/env node\n")
	commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
		return versionResult("9.9.9"), true
	}}
	opts, capture := f.options(t, f.executable, commands)
	err := Run(opts)
	if err == nil {
		t.Fatal("Run() = nil; want non-keg linked entry rejection")
	}
	assertContainsAll(t, capture.stdout.String(), "Current version: unknown\nInstall method: unknown\n\n")
	assertContainsAll(t, err.Error(), "could not resolve the ocr command entry point", "resolves to "+f.entry, "not the installed open-code-review keg binary", "nothing was changed", "Update it manually: "+ManualInstructionsURL)
	if len(commands.calls) != 0 {
		t.Fatalf("commands ran with a non-keg linked entry: %v", commands.calls)
	}
}

func TestRunHomebrewDevelopmentBuildMessage(t *testing.T) {
	f := newBrewFixture(t)
	commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
		switch callKey(name, args) {
		case f.entry + " version":
			return CommandResult{Stdout: "open-code-review dev (abc1234) linux/amd64\n"}, true
		case f.brew + " list --versions " + formulaName:
			return CommandResult{Stdout: formulaName + " 1.15.0\n"}, true
		}
		return CommandResult{}, false
	}}
	opts, capture := f.options(t, f.entry, commands)
	err := Run(opts)
	if err == nil {
		t.Fatal("Run() = nil; want development-build error")
	}
	assertContainsAll(t, capture.stdout.String(), "Current version: unknown\nInstall method: Homebrew\n\n")
	assertContainsAll(t, err.Error(), "could not determine the current version", "unversioned development build", "open-code-review dev", "nothing was changed", "Update it manually: "+ManualInstructionsURL)
	for _, call := range commands.calls {
		if strings.Contains(call, " upgrade ") {
			t.Fatalf("brew upgrade ran for an unversioned development build: %s", call)
		}
	}
}

func TestRunHomebrewProbeDetailIncludesOutput(t *testing.T) {
	tests := []struct {
		name    string
		output  string
		wantErr []string
	}{
		{
			name:    "unparsable output is shown",
			output:  "open-code-review build-unknown\n",
			wantErr: []string{"could not determine the current version", "unexpected output from `" + "ENTRY" + " version`", "open-code-review build-unknown"},
		},
		{
			name:    "empty output still explains the probe failure",
			output:  "",
			wantErr: []string{"could not determine the current version", "unexpected output from `" + "ENTRY" + " version`"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newBrewFixture(t)
			commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
				switch callKey(name, args) {
				case f.entry + " version":
					return CommandResult{Stdout: tt.output}, true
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
			for _, want := range tt.wantErr {
				want = strings.ReplaceAll(want, "ENTRY", f.entry)
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error missing %q:\n%v", want, err)
				}
			}
			assertContainsAll(t, err.Error(), "Update it manually: "+ManualInstructionsURL)
		})
	}
}

func TestRunHomebrewCommitFallbackVersion(t *testing.T) {
	f := newBrewFixture(t)
	version := "0.0.0-abc1234"
	commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
		switch callKey(name, args) {
		case f.entry + " version":
			return CommandResult{Stdout: "open-code-review v" + version + " (abc1234) linux/amd64\n"}, true
		case f.brew + " list --versions " + formulaName:
			return CommandResult{Stdout: formulaName + " 1.15.0\n"}, true
		case f.brew + " upgrade " + formulaName:
			version = "1.16.0"
			return CommandResult{Stdout: "==> Upgrading open-code-review\n"}, true
		}
		return CommandResult{}, false
	}}
	opts, capture := f.options(t, f.entry, commands)
	if err := Run(opts); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	assertContainsAll(t, capture.stdout.String(), "Current version: 0.0.0-abc1234\nInstall method: Homebrew\n\n", "Successfully updated OpenCodeReview from v0.0.0-abc1234 to v1.16.0.")
}

func TestRunHomebrewBrewListVariants(t *testing.T) {
	tests := []struct {
		name    string
		stdout  string
		listErr error
		wantErr []string
		wantNot []string
	}{
		{
			name:    "brew list times out",
			listErr: context.DeadlineExceeded,
			wantErr: []string{"could not determine which open-code-review version(s) Homebrew has installed", "run `brew list --versions open-code-review`", "context deadline exceeded", "nothing was changed", "Update it manually: " + ManualInstructionsURL},
			wantNot: []string{"does not report open-code-review as installed"},
		},
		{
			name:    "formula listed without a version",
			stdout:  formulaName + "\n",
			wantErr: []string{"could not determine which open-code-review version(s) Homebrew has installed", "unexpected output from `brew list --versions open-code-review`", `"open-code-review"`, "nothing was changed", "Update it manually: " + ManualInstructionsURL},
			wantNot: []string{"does not report open-code-review as installed"},
		},
		{
			name:    "empty listing means not installed",
			stdout:  "",
			wantErr: []string{"Homebrew does not report open-code-review as installed", "listed no such formula", "nothing was changed"},
		},
		{
			name:    "only other formulae listed means not installed",
			stdout:  "other-formula 1.0.0\n",
			wantErr: []string{"Homebrew does not report open-code-review as installed", "other-formula 1.0.0"},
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
					return CommandResult{Stdout: tt.stdout, Err: tt.listErr}, true
				}
				return CommandResult{}, false
			}}
			opts, capture := f.options(t, f.entry, commands)
			err := Run(opts)
			if err == nil {
				t.Fatal("Run() = nil; want brew list error")
			}
			assertContainsAll(t, capture.stdout.String(), "Install method: unknown")
			assertContainsAll(t, err.Error(), tt.wantErr...)
			for _, unwanted := range tt.wantNot {
				if strings.Contains(err.Error(), unwanted) {
					t.Errorf("error must not contain %q:\n%v", unwanted, err)
				}
			}
			for _, call := range commands.calls {
				if strings.Contains(call, " upgrade ") {
					t.Fatalf("brew upgrade ran despite an unusable brew list: %s", call)
				}
			}
		})
	}
}

func TestRunHomebrewUpgradeStreamsOutput(t *testing.T) {
	f := newBrewFixture(t)
	version := "1.15.0"
	upgradeCalls := 0
	commands := &fakeCommands{handle: func(name string, args []string) (CommandResult, bool) {
		switch callKey(name, args) {
		case f.entry + " version":
			return versionResult(version), true
		case f.brew + " list --versions " + formulaName:
			return CommandResult{Stdout: formulaName + " 1.15.0\n"}, true
		}
		return CommandResult{}, false
	}}
	opts, capture := f.options(t, f.entry, commands)
	var streamedErr bytes.Buffer
	opts.Stderr = &streamedErr
	opts.CommandStream = func(stdout, stderr io.Writer, name string, args ...string) CommandResult {
		upgradeCalls++
		if callKey(name, args) != f.brew+" upgrade "+formulaName {
			t.Fatalf("CommandStream call = %q; want brew upgrade", callKey(name, args))
		}
		fmt.Fprintln(stdout, "==> Upgrading open-code-review 1.15.0 -> 1.16.0")
		fmt.Fprintln(stderr, "==> Building open-code-review from source")
		version = "1.16.0"
		return CommandResult{
			Stdout: "==> Upgrading open-code-review 1.15.0 -> 1.16.0\n",
			Stderr: "==> Building open-code-review from source\n",
		}
	}
	if err := Run(opts); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if upgradeCalls != 1 {
		t.Fatalf("CommandStream calls = %d; want 1", upgradeCalls)
	}
	wantOut := "Current version: 1.15.0\nInstall method: Homebrew\n\n" +
		"Updating OpenCodeReview via Homebrew...\n\n" +
		"==> Upgrading open-code-review 1.15.0 -> 1.16.0\n" +
		"Successfully updated OpenCodeReview from v1.15.0 to v1.16.0.\n"
	if capture.stdout.String() != wantOut {
		t.Fatalf("stdout = %q; want %q", capture.stdout.String(), wantOut)
	}
	assertContainsAll(t, streamedErr.String(), "Building open-code-review from source")
	for _, call := range commands.calls {
		if strings.Contains(call, " upgrade ") {
			t.Fatalf("upgrade bypassed CommandStream: %s", call)
		}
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
	if opts.Stdout == nil || opts.Stderr == nil || opts.Command == nil || opts.CommandStream == nil || opts.LookPath == nil || opts.EvalSymlinks == nil || opts.Stat == nil || opts.StateDir == nil {
		t.Fatalf("withDefaults left a field nil: %+v", opts)
	}
	if opts.Executable == "" || opts.Args0 == "" {
		t.Fatalf("withDefaults did not fill executable/args0: %+v", opts)
	}

	// A custom Command runner keeps working without a streaming runner: the
	// upgrade step falls back to Command rather than invoking the real brew.
	custom := Options{Command: func(string, ...string) CommandResult { return CommandResult{} }}
	custom.withDefaults()
	if custom.CommandStream != nil {
		t.Fatalf("withDefaults replaced a custom Command's nil CommandStream: %+v", custom)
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

func TestDefaultRunStreamForwardsAndCaptures(t *testing.T) {
	t.Setenv("OCR_UPDATE_RUN_HELPER", "1")
	t.Setenv("OCR_UPDATE_RUN_HELPER_EXIT", "0")
	var stdout, stderr bytes.Buffer
	result := defaultRunStream(&stdout, &stderr, os.Args[0], "-test.run=^TestUpdateCommandRunnerHelper$")
	if result.Err != nil {
		t.Fatalf("defaultRunStream() error = %v; stderr: %s", result.Err, result.Stderr)
	}
	assertContainsAll(t, result.Stdout, "helper stdout")
	assertContainsAll(t, result.Stderr, "helper stderr")
	assertContainsAll(t, stdout.String(), "helper stdout")
	assertContainsAll(t, stderr.String(), "helper stderr")
}

func TestLockedBufferConcurrentAccess(t *testing.T) {
	var buffer lockedBuffer
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			_, _ = buffer.Write([]byte("line\n"))
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			_ = buffer.String()
		}
	}()
	wg.Wait()
	if got := strings.Count(buffer.String(), "\n"); got != 200 {
		t.Fatalf("captured %d lines; want 200", got)
	}
}

func TestUpdateSleepHelper(t *testing.T) {
	if os.Getenv("OCR_UPDATE_RUN_HELPER_SLEEP") != "1" {
		return
	}
	time.Sleep(10 * time.Second)
}

func TestRunCommandTimeout(t *testing.T) {
	t.Setenv("OCR_UPDATE_RUN_HELPER_SLEEP", "1")
	start := time.Now()
	result := runCommand(os.Args[0], []string{"-test.run=^TestUpdateSleepHelper$"}, 200*time.Millisecond, nil, nil)
	if result.Err == nil {
		t.Fatal("runCommand() error = nil; want timeout error")
	}
	assertContainsAll(t, result.Err.Error(), "timed out after 200ms")
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("runCommand() took %s; timeout did not stop the command", elapsed)
	}
}

func TestCommandTimeoutBudgets(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want time.Duration
	}{
		{"version probe", []string{"version"}, probeCommandTimeout},
		{"brew list", []string{"list", "--versions", formulaName}, brewQueryTimeout},
		{"brew info", []string{"info", "--json=v2", formulaName}, brewQueryTimeout},
		{"brew upgrade", []string{"upgrade", formulaName}, brewUpgradeTimeout},
		{"other command", []string{"shellenv"}, defaultCommandTimeout},
		{"no arguments", nil, defaultCommandTimeout},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := commandTimeout("brew", tt.args...); got != tt.want {
				t.Fatalf("commandTimeout(%v) = %s; want %s", tt.args, got, tt.want)
			}
		})
	}
}
