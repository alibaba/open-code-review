// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package gitcmd

import (
	"os"
	"runtime"
	"testing"
)

func TestRepairInheritedConfigEnv(t *testing.T) {
	unsetConfig := func(t *testing.T) {
		t.Helper()
		for _, key := range []string{"GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_KEY_1", "GIT_CONFIG_VALUE_0", "GIT_CONFIG_VALUE_1"} {
			t.Setenv(key, "")
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
		}
	}

	t.Run("missing key drops count", func(t *testing.T) {
		unsetConfig(t)
		t.Setenv("GIT_CONFIG_COUNT", "1")
		t.Setenv("GIT_CONFIG_VALUE_0", "false")
		if err := RepairInheritedConfigEnv(); err != nil {
			t.Fatal(err)
		}
		if _, ok := os.LookupEnv("GIT_CONFIG_COUNT"); ok {
			t.Fatal("incomplete index kept GIT_CONFIG_COUNT")
		}
		if got := os.Getenv("GIT_CONFIG_VALUE_0"); got != "false" {
			t.Fatalf("GIT_CONFIG_VALUE_0 = %q, want false", got)
		}
	})

	t.Run("later missing key drops count", func(t *testing.T) {
		unsetConfig(t)
		t.Setenv("GIT_CONFIG_COUNT", "2")
		t.Setenv("GIT_CONFIG_KEY_0", "core.quotepath")
		t.Setenv("GIT_CONFIG_VALUE_0", "false")
		if err := RepairInheritedConfigEnv(); err != nil {
			t.Fatal(err)
		}
		if _, ok := os.LookupEnv("GIT_CONFIG_COUNT"); ok {
			t.Fatal("incomplete index kept GIT_CONFIG_COUNT")
		}
	})

	t.Run("complete index is preserved", func(t *testing.T) {
		unsetConfig(t)
		t.Setenv("GIT_CONFIG_COUNT", "2")
		t.Setenv("GIT_CONFIG_KEY_0", "core.quotepath")
		t.Setenv("GIT_CONFIG_VALUE_0", "false")
		t.Setenv("GIT_CONFIG_KEY_1", "core.ignoreCase")
		t.Setenv("GIT_CONFIG_VALUE_1", "false")
		if err := RepairInheritedConfigEnv(); err != nil {
			t.Fatal(err)
		}
		if got := os.Getenv("GIT_CONFIG_COUNT"); got != "2" {
			t.Fatalf("GIT_CONFIG_COUNT = %q, want 2", got)
		}
	})

	t.Run("absent zero and malformed counts are preserved", func(t *testing.T) {
		unsetConfig(t)
		if err := RepairInheritedConfigEnv(); err != nil {
			t.Fatal(err)
		}
		for _, value := range []string{"0", "not-a-number"} {
			t.Setenv("GIT_CONFIG_COUNT", value)
			if err := RepairInheritedConfigEnv(); err != nil {
				t.Fatal(err)
			}
			if got := os.Getenv("GIT_CONFIG_COUNT"); got != value {
				t.Fatalf("GIT_CONFIG_COUNT = %q, want %q", got, value)
			}
		}
	})
}

func TestRepairInheritedConfigEnvWindowsCase(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows environment names are case-insensitive")
	}
	t.Setenv("Git_Config_Count", "1")
	t.Setenv("Git_Config_Value_0", "false")
	t.Setenv("Git_Config_Key_0", "")
	if err := os.Unsetenv("Git_Config_Key_0"); err != nil {
		t.Fatal(err)
	}
	if err := RepairInheritedConfigEnv(); err != nil {
		t.Fatal(err)
	}
	if _, ok := os.LookupEnv("GIT_CONFIG_COUNT"); ok {
		t.Fatal("mixed-case incomplete index kept GIT_CONFIG_COUNT")
	}
}
