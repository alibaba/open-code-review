// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package update

import "testing"

func TestParseVersionOutput(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   string
		ok     bool
	}{
		{"release with commit and platform", "open-code-review v1.15.0 (abc1234) darwin/arm64\nbuilt at: 2026-12-23T00:00:00Z\n", "1.15.0", true},
		{"without leading v", "open-code-review 1.15.0\n", "1.15.0", true},
		{"prerelease", "open-code-review v1.15.0-rc.1 (abc) linux/amd64\n", "1.15.0-rc.1", true},
		{"dev build", "open-code-review dev (abc) linux/amd64\n", "", false},
		{"unrelated output", "no version here\n", "", false},
		{"empty", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseVersionOutput(tt.output)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("parseVersionOutput(%q) = %q, %v; want %q, %v", tt.output, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestParseStableVersion(t *testing.T) {
	for _, valid := range []string{"1.15.0", "1.15.0-rc.1", "1.15.0+build.7"} {
		if got, ok := parseStableVersion("  " + valid + "\n"); !ok || got != valid {
			t.Errorf("parseStableVersion(%q) = %q, %v; want %q, true", valid, got, ok, valid)
		}
	}
	for _, invalid := range []string{"", "dev", "v1.15.0", "1.15", "1.15.0 extra"} {
		if got, ok := parseStableVersion(invalid); ok {
			t.Errorf("parseStableVersion(%q) = %q, true; want false", invalid, got)
		}
	}
}

func TestGreaterVersion(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"1.15.0", "1.14.0", true},
		{"1.15.0", "1.15.0", false},
		{"1.10.0", "1.9.9", true},
		{"2.0.0", "1.99.99", true},
		{"1.15.0-rc.1", "1.14.0", true},
		{"1.15.0", "1.15.0-rc.1", true},
		{"1.15.0-rc.1", "1.15.0", false},
		{"1.15.0-rc.2", "1.15.0-rc.1", true},
		{"1.15.0-rc.10", "1.15.0-rc.2", true},
		{"1.15.0-beta.1", "1.15.0-alpha.9", true},
		{"1.15.0+build.7", "1.15.0", false},
		{"dev", "1.15.0", false},
		{"1.16.0", "dev", false},
	}
	for _, tt := range tests {
		t.Run(tt.a+"/"+tt.b, func(t *testing.T) {
			if got := greaterVersion(tt.a, tt.b); got != tt.want {
				t.Fatalf("greaterVersion(%q, %q) = %v; want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}
