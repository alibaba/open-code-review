//go:build !windows

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResolveEndpoint_CredentialCommandsHonorCallerCancellation(t *testing.T) {
	clearAllEnv(t)
	previousTimeout := keyCmdTimeout
	keyCmdTimeout = 2 * time.Second
	t.Cleanup(func() { keyCmdTimeout = previousTimeout })
	configs := []struct {
		name string
		make func(string) configFile
	}{
		{"preset", func(cmd string) configFile {
			return configFile{Provider: "anthropic", Providers: map[string]providerEntryConfig{
				"anthropic": {Model: "claude-sonnet-4-6", APIKeyCmd: cmd},
			}}
		}},
		{"custom", func(cmd string) configFile {
			return configFile{Provider: "test", CustomProviders: map[string]providerEntryConfig{
				"test": {Model: "test-model", URL: "https://example.test/v1", Protocol: ProtocolOpenAIChatCompletions, APIKeyCmd: cmd},
			}}
		}},
		{"legacy", func(cmd string) configFile {
			return configFile{Llm: llmFileConfig{URL: "https://example.test", Model: "test-model", AuthTokenCmd: cmd}}
		}},
	}
	for _, cfg := range configs {
		t.Run(cfg.name, func(t *testing.T) {
			t.Run("already cancelled", func(t *testing.T) {
				marker := filepath.Join(t.TempDir(), "started")
				command := "printf ready > '" + strings.ReplaceAll(marker, "'", "'\\''") + "'; printf test-key"
				path := writeConfigJSON(t, cfg.make(command))
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				_, err := ResolveEndpointWithOptions(path, ResolveOptions{Context: ctx})
				if !errors.Is(err, context.Canceled) {
					t.Errorf("resolution error = %v, want caller cancellation", err)
				}
				if _, err := os.Stat(marker); !os.IsNotExist(err) {
					t.Errorf("credential helper ran for a cancelled caller: stat error = %v", err)
				}
			})
			t.Run("cancel running helper", func(t *testing.T) {
				marker := filepath.Join(t.TempDir(), "started")
				command := "printf ready > '" + strings.ReplaceAll(marker, "'", "'\\''") + "'; exec sleep 5"
				path := writeConfigJSON(t, cfg.make(command))
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				done := make(chan error, 1)
				go func() {
					_, err := ResolveEndpointWithOptions(path, ResolveOptions{Context: ctx})
					done <- err
				}()
				deadline := time.After(5 * time.Second)
				for {
					if _, err := os.Stat(marker); err == nil {
						break
					}
					select {
					case err := <-done:
						t.Fatalf("helper exited before reporting readiness: %v", err)
					case <-deadline:
						t.Fatal("credential helper did not start")
					case <-time.After(5 * time.Millisecond):
					}
				}
				cancel()
				if err := <-done; !errors.Is(err, context.Canceled) {
					t.Errorf("resolution error = %v, want caller cancellation rather than the helper timeout", err)
				}
			})
			t.Run("active caller", func(t *testing.T) {
				path := writeConfigJSON(t, cfg.make("printf test-key"))
				ep, err := ResolveEndpointWithOptions(path, ResolveOptions{Context: context.Background()})
				if err != nil || ep.Token != "test-key" {
					t.Errorf("resolution = %q, %v, want helper credential", ep.Token, err)
				}
			})
		})
	}
}

func TestResolveEndpoint_CredentialCommandCallerDeadline(t *testing.T) {
	clearAllEnv(t)
	path := writeConfigJSON(t, configFile{
		Provider: "anthropic", Providers: map[string]providerEntryConfig{
			"anthropic": {Model: "claude-sonnet-4-6", APIKeyCmd: "printf test-key"},
		},
	})
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	_, err := ResolveEndpointWithOptions(path, ResolveOptions{Context: ctx})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("resolution error = %v, want caller deadline", err)
	}
	if strings.Contains(err.Error(), "timed out after") {
		t.Errorf("caller deadline was misreported as the helper's independent timeout: %v", err)
	}
}
