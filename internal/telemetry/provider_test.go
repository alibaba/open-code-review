// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package telemetry

import (
	"context"
	"os"
	"testing"
)

func TestIsEnabled_NotInitialized(t *testing.T) {
	resetTelemetryState()

	if IsEnabled() {
		t.Error("expected IsEnabled()=false when not initialized")
	}
	if got := currentServiceName(); got != defaultServiceName {
		t.Errorf("currentServiceName() = %q, want %q", got, defaultServiceName)
	}
}

func TestIsEnabled_InitializedButNoShutdowns(t *testing.T) {
	setTelemetryStateForTest(nil, nil, nil)
	t.Cleanup(resetTelemetryState)

	if IsEnabled() {
		t.Error("expected IsEnabled()=false when no shutdown funcs registered")
	}
}

func TestIsEnabled_WithShutdowns(t *testing.T) {
	setTelemetryStateForTest(nil, nil, []func(context.Context) error{
		func(ctx context.Context) error { return nil },
	})
	t.Cleanup(resetTelemetryState)

	if !IsEnabled() {
		t.Error("expected IsEnabled()=true when shutdown funcs registered")
	}
}

func TestContentLogging_Disabled(t *testing.T) {
	resetTelemetryState()

	if ContentLogging() {
		t.Error("expected ContentLogging()=false when telemetry disabled")
	}
}

func TestContentLogging_EnabledWithEnv(t *testing.T) {
	setupEnabledTelemetry(t)
	t.Setenv("OCR_CONTENT_LOGGING", "1")
	if !ContentLogging() {
		t.Error("expected ContentLogging()=true when enabled and env var set")
	}
}

func TestContentLogging_EnabledWithoutEnv(t *testing.T) {
	setupEnabledTelemetry(t)
	t.Setenv("OCR_CONTENT_LOGGING", "")
	_ = os.Unsetenv("OCR_CONTENT_LOGGING")
	if ContentLogging() {
		t.Error("expected ContentLogging()=false when enabled but env var not set")
	}
}

func TestInit_AlreadyInitialized(t *testing.T) {
	setTelemetryStateForTest(nil, nil, nil)
	t.Cleanup(resetTelemetryState)

	result := Init(context.Background())
	if result {
		t.Error("expected false when already initialized with no shutdown funcs")
	}
}

func TestInit_AlreadyInitializedWithShutdowns(t *testing.T) {
	setTelemetryStateForTest(nil, nil, []func(context.Context) error{
		func(ctx context.Context) error { return nil },
	})
	t.Cleanup(resetTelemetryState)

	result := Init(context.Background())
	if !result {
		t.Error("expected true when already initialized with shutdown funcs")
	}
}

func TestInit_DisabledByDefault(t *testing.T) {
	resetTelemetryState()
	t.Cleanup(resetTelemetryState)

	envKeys := []string{
		"OCR_ENABLE_TELEMETRY", "OTEL_SERVICE_NAME",
		"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_PROTOCOL",
		"OCR_CONTENT_LOGGING",
	}
	for _, k := range envKeys {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}

	result := Init(context.Background())
	if result {
		t.Error("expected false when telemetry is not enabled via env")
	}
}

func TestInit_EnabledConsole(t *testing.T) {
	prepareTelemetryInit(t)
	if !Init(t.Context()) {
		t.Error("expected true when telemetry is enabled")
	}
	if tracerProvider == nil {
		t.Error("expected tracerProvider to be set")
	}
	if meterProvider == nil {
		t.Error("expected meterProvider to be set")
	}
}
