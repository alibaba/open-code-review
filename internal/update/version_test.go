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
		{"prerelease with build metadata", "open-code-review v1.15.0-rc.1+build.7 (abc) linux/amd64\n", "1.15.0-rc.1+build.7", true},
		// `make build` without a tag stamps v0.0.0-<sha> into main.Version.
		{"untagged build version", "open-code-review v0.0.0-abc1234 (abc1234) linux/amd64\n", "0.0.0-abc1234", true},
		{"dev build", "open-code-review dev (abc) linux/amd64\n", "", false},
		{"overflowing core version", "open-code-review v99999999999999999999.0.0 (abc) linux/amd64\n", "", false},
		// A longer token must not be accepted as a prefix of this build.
		{"four-part version token", "open-code-review v1.15.0.4 (abc) linux/amd64\n", "", false},
		{"garbage suffix after version", "open-code-review v1.15.0garbage (abc) linux/amd64\n", "", false},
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
	for _, valid := range []string{"1.15.0", "1.15.0-rc.1", "1.15.0+build.7", "1.15.0-rc.1+build.7"} {
		if got, ok := parseStableVersion("  " + valid + "\n"); !ok || got != valid {
			t.Errorf("parseStableVersion(%q) = %q, %v; want %q, true", valid, got, ok, valid)
		}
	}
	// Homebrew reports a formula revision as a "_N" suffix; it is stripped
	// before parsing so the normalized stable version compares with the binary.
	for _, tt := range []struct{ raw, want string }{
		{"1.15.0_1", "1.15.0"},
		{"1.15.0-rc.1_2", "1.15.0-rc.1"},
		{"1.15.0+build.7_1", "1.15.0+build.7"},
	} {
		if got, ok := parseStableVersion(tt.raw); !ok || got != tt.want {
			t.Errorf("parseStableVersion(%q) = %q, %v; want %q, true", tt.raw, got, ok, tt.want)
		}
	}
	for _, invalid := range []string{"", "dev", "v1.15.0", "1.15", "1.15.0 extra", "99999999999999999999.0.0", "1.15.0_", "1.15.0_x"} {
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
		{"1.15.0-alpha.beta", "1.15.0-alpha.1", true},
		{"1.15.0-alpha.1", "1.15.0-alpha.beta", false},
		{"1.15.0-1", "1.15.0-01", false},
		{"1.15.0-99999999999999999999", "1.15.0-2", true},
		{"1.15.0-a-b", "1.15.0-a.b", true},
		{"1.15.0-rc.2+build.1", "1.15.0-rc.1+build.9", true},
		{"1.15.0-rc.1+build.7", "1.15.0-rc.1", false},
		{"1.15.0+build.7", "1.15.0", false},
		{"2.0.0_1", "2.0.0", false},
		{"2.0.0_1", "1.9.0", true},
		{"1.15.0", "1.14.0_1", true},
		{"1.14.0_1", "1.14.0", false},
		{"dev", "1.15.0", false},
		{"1.16.0", "dev", false},
		{"1.0.0", "99999999999999999999.0.0", false},
		{"99999999999999999999.0.0", "1.0.0", false},
	}
	for _, tt := range tests {
		t.Run(tt.a+"/"+tt.b, func(t *testing.T) {
			if got := greaterVersion(tt.a, tt.b); got != tt.want {
				t.Fatalf("greaterVersion(%q, %q) = %v; want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestCompareVersions(t *testing.T) {
	if _, ok := compareVersions("dev", "1.0.0"); ok {
		t.Fatal("compareVersions(dev, 1.0.0) reported ok; want false")
	}
	if _, ok := compareVersions("1.0.0", "99999999999999999999.0.0"); ok {
		t.Fatal("compareVersions(1.0.0, overflowing) reported ok; want false")
	}
	if cmp, ok := compareVersions("1.15.0", "1.15.0-rc.1"); !ok || cmp != 1 {
		t.Fatalf("compareVersions(1.15.0, 1.15.0-rc.1) = %d, %v; want 1, true", cmp, ok)
	}
	if cmp, ok := compareVersions("1.15.0-rc.1", "1.15.0-rc.1"); !ok || cmp != 0 {
		t.Fatalf("compareVersions(same) = %d, %v; want 0, true", cmp, ok)
	}
}

func TestIsDevelopmentVersionOutput(t *testing.T) {
	if !isDevelopmentVersionOutput("open-code-review dev (abc1234) linux/amd64\n") {
		t.Fatal("development build output was not recognized")
	}
	if isDevelopmentVersionOutput("open-code-review v1.15.0 (abc1234) linux/amd64\n") {
		t.Fatal("release output was misidentified as a development build")
	}
	if isDevelopmentVersionOutput("open-code-review development (abc1234)\n") {
		t.Fatal("development substring was treated as the dev build marker")
	}
}
