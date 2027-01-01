// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveConcurrentTaskTimeout(t *testing.T) {
	thirty := 30
	zero := 0
	negative := -1
	tooLarge := maxConcurrentTaskTimeout + 1
	tests := []struct {
		name        string
		cfg         *Config
		cliValue    int
		flagChanged bool
		want        int
		wantErr     bool
	}{
		{name: "default when unset", cfg: nil, cliValue: defaultConcurrentTaskTimeout, flagChanged: false, want: defaultConcurrentTaskTimeout},
		{name: "config overrides default", cfg: &Config{Timeout: &thirty}, cliValue: defaultConcurrentTaskTimeout, flagChanged: false, want: 30},
		{name: "config zero means unlimited", cfg: &Config{Timeout: &zero}, cliValue: defaultConcurrentTaskTimeout, flagChanged: false, want: 0},
		{name: "explicit flag wins over config", cfg: &Config{Timeout: &thirty}, cliValue: 15, flagChanged: true, want: 15},
		{name: "explicit flag zero wins over config", cfg: &Config{Timeout: &thirty}, cliValue: 0, flagChanged: true, want: 0},
		{name: "explicit flag without config", cfg: nil, cliValue: 45, flagChanged: true, want: 45},
		{name: "negative flag rejected", cfg: nil, cliValue: -1, flagChanged: true, wantErr: true},
		{name: "largest flag accepted", cfg: nil, cliValue: maxConcurrentTaskTimeout, flagChanged: true, want: maxConcurrentTaskTimeout},
		{name: "oversized flag rejected", cfg: nil, cliValue: tooLarge, flagChanged: true, wantErr: true},
		{name: "oversized config rejected", cfg: &Config{Timeout: &tooLarge}, cliValue: defaultConcurrentTaskTimeout, flagChanged: false, wantErr: true},
		{name: "negative config rejected", cfg: &Config{Timeout: &negative}, cliValue: defaultConcurrentTaskTimeout, flagChanged: false, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveConcurrentTaskTimeout(tt.cfg, tt.cliValue, tt.flagChanged)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveConcurrentTaskTimeout: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestResolveConfiguredTimeout(t *testing.T) {
	t.Run("missing config uses built-in default", func(t *testing.T) {
		isolatedConfigPath(t)
		got, err := resolveConfiguredTimeout(false, defaultConcurrentTaskTimeout)
		if err != nil || got != defaultConcurrentTaskTimeout {
			t.Fatalf("got %d, %v; want %d, nil", got, err, defaultConcurrentTaskTimeout)
		}
	})

	for _, testCase := range []struct {
		name    string
		content string
		want    int
	}{
		{"config value", `{"timeout": 30}`, 30},
		{"config zero", `{"timeout": 0}`, 0},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			path := isolatedConfigPath(t)
			if err := os.WriteFile(path, []byte(testCase.content), 0o600); err != nil {
				t.Fatalf("write config: %v", err)
			}
			got, err := resolveConfiguredTimeout(false, defaultConcurrentTaskTimeout)
			if err != nil || got != testCase.want {
				t.Fatalf("got %d, %v; want %d, nil", got, err, testCase.want)
			}
		})
	}

	t.Run("explicit flag does not read malformed config", func(t *testing.T) {
		path := isolatedConfigPath(t)
		if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}
		got, err := resolveConfiguredTimeout(true, 7)
		if err != nil || got != 7 {
			t.Fatalf("got %d, %v; want 7, nil", got, err)
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != "{" {
			t.Fatalf("config modified: %q, %v", data, err)
		}
	})

	t.Run("malformed config fails fast", func(t *testing.T) {
		path := isolatedConfigPath(t)
		if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}
		_, err := resolveConfiguredTimeout(false, defaultConcurrentTaskTimeout)
		if err == nil || !strings.Contains(err.Error(), "load app config") {
			t.Fatalf("err = %v; want load app config error", err)
		}
	})

	t.Run("negative config timeout fails fast", func(t *testing.T) {
		path := isolatedConfigPath(t)
		if err := os.WriteFile(path, []byte(`{"timeout": -3}`), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}
		_, err := resolveConfiguredTimeout(false, defaultConcurrentTaskTimeout)
		if err == nil || !strings.Contains(err.Error(), "invalid timeout in app config") {
			t.Fatalf("err = %v; want invalid timeout in app config error", err)
		}
	})

	t.Run("relative OCR_HOME rejected", func(t *testing.T) {
		t.Setenv("OCR_HOME", filepath.Join("relative", "home"))
		_, err := resolveConfiguredTimeout(false, defaultConcurrentTaskTimeout)
		if err == nil || !strings.Contains(err.Error(), "OCR_HOME must be an absolute path") {
			t.Fatalf("err = %v; want absolute path error", err)
		}
	})
}
