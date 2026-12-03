// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"os"
	"strings"
	"testing"
)

func TestValidateOutputFileMode(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode os.FileMode
		want string
	}{
		{"regular", 0o600, ""},
		{"permissions", 0o644 | os.ModeSetuid | os.ModeSetgid | os.ModeSticky, ""},
		{"irregular", 0o600 | os.ModeIrregular, ""},
		{"pipe", 0o600 | os.ModeNamedPipe, "regular file"},
		{"irregular pipe", 0o600 | os.ModeNamedPipe | os.ModeIrregular, "regular file"},
		{"socket", 0o600 | os.ModeSocket, "regular file"},
		{"block device", 0o600 | os.ModeDevice, "regular file"},
		{"character device", 0o600 | os.ModeDevice | os.ModeCharDevice, "regular file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateOutputFileMode("report.json", tc.mode)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("valid output mode rejected: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "report.json") || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected diagnostic %q, got %v", tc.want, err)
			}
		})
	}
}
