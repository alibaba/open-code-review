// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import "testing"

func TestResolveConcurrentTaskTimeout(t *testing.T) {
	thirty := 30
	zero := 0
	negative := -1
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
