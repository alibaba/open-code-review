// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package telemetry

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sync"
	"sync/atomic"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// lifecycleMu serializes Init, Shutdown, and test state transitions.
// Hot-path readers (IsEnabled, Record*, getMeter) read providerState atomically
// without acquiring lifecycleMu.
var (
	lifecycleMu    sync.Mutex
	providerState  atomic.Pointer[lifecycleState]
	tracerProvider *sdktrace.TracerProvider
	meterProvider  *sdkmetric.MeterProvider
	shutdownFuncs  []func(context.Context) error
)

// lifecycleState is an immutable snapshot published to providerState once Init
// finishes configuring providers.
type lifecycleState struct {
	initialized   bool
	enabled       bool
	serviceName   string
	shutdownFuncs []func(context.Context) error
}

// serviceName holds the name set during Init.
var serviceName = defaultServiceName

// Init initializes global TracerProvider and MeterProvider based on
// environment variables and optional config file. Returns true when enabled.
// Safe to call multiple times and concurrently.
func Init(ctx context.Context) bool {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()

	if s := providerState.Load(); s != nil && s.initialized {
		return s.enabled
	}

	cfg := ResolveConfig(HomeConfigPath())
	if serviceName != cfg.ServiceName {
		serviceName = cfg.ServiceName
	}
	tracerProvider = nil
	meterProvider = nil
	shutdownFuncs = nil

	if !cfg.Enabled {
		providerState.Store(&lifecycleState{
			initialized: true,
			serviceName: cfg.ServiceName,
		})
		return false
	}

	res, err := resource.New(ctx,
		resource.WithFromEnv(),
		resource.WithProcess(),
		resource.WithOS(),
		resource.WithHost(),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[ocr] WARNING: failed to create OTel resource: %v\n", err)
		res = resource.Default()
	}

	resetMetricsCache()

	switch cfg.Exporter {
	case "otlp":
		initOTLPProviders(ctx, res, cfg)
	default:
		initConsoleProviders(res, cfg)
	}

	if tracerProvider != nil {
		otel.SetTracerProvider(tracerProvider)
	}
	// A nil *MeterProvider would replace the global no-op provider and panic on first use.
	if meterProvider != nil {
		otel.SetMeterProvider(meterProvider)
	}
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	fns := slices.Clone(shutdownFuncs)
	enabled := len(fns) > 0
	providerState.Store(&lifecycleState{
		initialized:   true,
		enabled:       enabled,
		serviceName:   cfg.ServiceName,
		shutdownFuncs: fns,
	})

	return enabled
}

// IsEnabled returns true when telemetry has been initialized with exporters.
func IsEnabled() bool {
	s := providerState.Load()
	return s != nil && s.enabled
}

func currentServiceName() string {
	if s := providerState.Load(); s != nil && s.serviceName != "" {
		return s.serviceName
	}
	return defaultServiceName
}

func resetTelemetryState() {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()

	tracerProvider = nil
	meterProvider = nil
	shutdownFuncs = nil
	serviceName = defaultServiceName
	providerState.Store(nil)
	resetMetricsCache()
}

func setTelemetryStateForTest(tp *sdktrace.TracerProvider, mp *sdkmetric.MeterProvider, fns []func(context.Context) error) {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()

	cloned := slices.Clone(fns)
	tracerProvider = tp
	meterProvider = mp
	shutdownFuncs = cloned
	providerState.Store(&lifecycleState{
		initialized:   true,
		enabled:       len(cloned) > 0,
		serviceName:   serviceName,
		shutdownFuncs: cloned,
	})
	resetMetricsCache()
}

// ContentLogging returns true when content logging is enabled via OCR_CONTENT_LOGGING.
func ContentLogging() bool {
	if !IsEnabled() {
		return false
	}
	cfg := ResolveConfig("")
	return cfg.ContentLog
}
