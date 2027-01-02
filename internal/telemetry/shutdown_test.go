// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric/noop"
)

func prepareTelemetryInit(t *testing.T) {
	t.Helper()
	previousTracer := otel.GetTracerProvider()
	previousMeter := otel.GetMeterProvider()
	previousPropagator := otel.GetTextMapPropagator()
	previousServiceName := serviceName
	resetTelemetryState()

	t.Setenv("OCR_HOME", t.TempDir())
	t.Setenv("OCR_ENABLE_TELEMETRY", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "")
	t.Setenv("OTEL_METRICS_EXPORTER", "")
	t.Setenv("OTEL_METRIC_EXPORT_INTERVAL", "3600000")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := Shutdown(ctx); err != nil {
			t.Errorf("cleanup telemetry: %v", err)
		}
		otel.SetTracerProvider(previousTracer)
		if otel.GetMeterProvider() != previousMeter {
			otel.SetMeterProvider(previousMeter)
		}
		otel.SetTextMapPropagator(previousPropagator)
		resetTelemetryState()
		serviceName = previousServiceName
	})
}

func TestShutdown_ReinitializeMetrics(t *testing.T) {
	prepareTelemetryInit(t)
	ctx := t.Context()
	for _, expected := range []int64{3, 5} {
		output, err := os.CreateTemp(t.TempDir(), "metrics-*.json")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = output.Close() })
		func() {
			previousStdout := os.Stdout
			os.Stdout = output
			defer func() { os.Stdout = previousStdout }()
			if !Init(ctx) {
				t.Fatal("expected telemetry to initialize")
			}
		}()

		RecordFilesReviewed(ctx, expected)
		if err := Shutdown(ctx); err != nil {
			t.Fatalf("shutdown telemetry: %v", err)
		}
		data, err := os.ReadFile(output.Name())
		if err != nil {
			t.Fatal(err)
		}
		var exported struct {
			ScopeMetrics []struct {
				Metrics []struct {
					Name string
					Data struct {
						DataPoints []struct {
							Value int64
						}
					}
				}
			}
		}
		if err := json.Unmarshal(data, &exported); err != nil {
			t.Fatalf("decode exported metrics: %v", err)
		}
		found := false
		for _, scope := range exported.ScopeMetrics {
			for _, metric := range scope.Metrics {
				if metric.Name != "ocr.files_reviewed_total" {
					continue
				}
				found = true
				if len(metric.Data.DataPoints) != 1 {
					t.Fatalf("expected one files-reviewed data point, got %d", len(metric.Data.DataPoints))
				}
				if actual := metric.Data.DataPoints[0].Value; actual != expected {
					t.Errorf("exported files reviewed = %d, want %d", actual, expected)
				}
			}
		}
		if !found {
			t.Fatalf("expected files-reviewed metric with value %d after shutdown", expected)
		}
	}
}

func TestShutdown_ReinitializeWithoutMetrics(t *testing.T) {
	prepareTelemetryInit(t)
	ctx := t.Context()
	if !Init(ctx) || meterProvider == nil {
		t.Fatal("expected a meter provider on first initialization")
	}
	if err := Shutdown(ctx); err != nil {
		t.Fatal(err)
	}

	external := noop.NewMeterProvider()
	otel.SetMeterProvider(external)
	t.Setenv("OTEL_METRICS_EXPORTER", "none")
	if !Init(ctx) {
		t.Fatal("expected tracing to remain enabled")
	}
	if otel.GetMeterProvider() != external {
		t.Error("trace-only initialization replaced the external meter provider")
	}
}

func TestShutdown_OTLPHTTPMetricsExporter(t *testing.T) {
	const basePath = "/api/public/otel"
	for _, tc := range []struct {
		name        string
		exporter    string
		wantMetrics bool
	}{
		{"default", "", true},
		{"trace only", "none", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var traces, metrics atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				switch request.URL.Path {
				case basePath + "/v1/traces":
					traces.Store(true)
				case basePath + "/v1/metrics":
					metrics.Store(true)
					if !tc.wantMetrics {
						http.NotFound(writer, request)
					}
				default:
					t.Errorf("unexpected OTLP path %q", request.URL.Path)
					http.NotFound(writer, request)
				}
			}))
			t.Cleanup(server.Close)
			prepareTelemetryInit(t)
			t.Setenv("OTEL_TRACES_SAMPLER", "always_on")
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", server.URL+basePath)
			t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf")
			t.Setenv("OTEL_METRICS_EXPORTER", tc.exporter)

			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			if !Init(ctx) {
				t.Fatal("expected telemetry to initialize")
			}
			_, span := StartSpan(ctx, "probe.span")
			span.End()
			RecordReviewDuration(ctx, time.Second)
			RecordLLMRequest(ctx, "model", time.Second, 10, "ok")
			if err := Shutdown(ctx); err != nil {
				t.Errorf("Shutdown: %v", err)
			}
			if !traces.Load() {
				t.Error("collector never received traces")
			}
			if got := metrics.Load(); got != tc.wantMetrics {
				t.Errorf("collector received metrics = %t, want %t", got, tc.wantMetrics)
			}
		})
	}
}

func TestShutdown_NoFuncs(t *testing.T) {
	resetTelemetryState()
	err := Shutdown(context.Background())
	if err != nil {
		t.Errorf("expected nil error, got %v", err)
	}
}

func TestShutdown_Success(t *testing.T) {
	called := false
	setTelemetryStateForTest(nil, nil, []func(context.Context) error{
		func(ctx context.Context) error {
			called = true
			return nil
		},
	})
	t.Cleanup(resetTelemetryState)

	err := Shutdown(context.Background())
	if err != nil {
		t.Errorf("expected nil error, got %v", err)
	}
	if !called {
		t.Error("expected shutdown function to be called")
	}
	if shutdownFuncs != nil {
		t.Error("expected shutdownFuncs to be cleared after shutdown")
	}
}

func TestShutdown_WithErrors(t *testing.T) {
	setTelemetryStateForTest(nil, nil, []func(context.Context) error{
		func(ctx context.Context) error { return nil },
		func(ctx context.Context) error { return errors.New("fail1") },
		func(ctx context.Context) error { return errors.New("fail2") },
	})
	t.Cleanup(resetTelemetryState)

	err := Shutdown(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	if shutdownFuncs != nil {
		t.Error("expected shutdownFuncs to be cleared even on error")
	}
	if IsEnabled() {
		t.Error("expected telemetry to be disabled after shutdown even on error")
	}
	if metricsCache.Load() != nil {
		t.Error("expected metric handles cache to be cleared even on error")
	}
}

func TestShutdownWithTimeout(t *testing.T) {
	called := false
	setTelemetryStateForTest(nil, nil, []func(context.Context) error{
		func(ctx context.Context) error {
			called = true
			return nil
		},
	})
	t.Cleanup(resetTelemetryState)

	ShutdownWithTimeout(context.Background(), 5*time.Second)
	if !called {
		t.Error("expected shutdown function to be called via ShutdownWithTimeout")
	}
}

func TestShutdownWithTimeout_Error(t *testing.T) {
	setTelemetryStateForTest(nil, nil, []func(context.Context) error{
		func(ctx context.Context) error { return errors.New("shutdown fail") },
	})
	t.Cleanup(resetTelemetryState)

	ShutdownWithTimeout(context.Background(), 5*time.Second)
}

type wrappedShutdownErr struct {
	code string
}

func (e *wrappedShutdownErr) Error() string { return "shutdown error: " + e.code }

func TestShutdown_PreservesErrorChain(t *testing.T) {
	errA := &wrappedShutdownErr{code: "trace_flush"}
	errB := &wrappedShutdownErr{code: "metric_flush"}
	setTelemetryStateForTest(nil, nil, []func(context.Context) error{
		func(ctx context.Context) error { return errA },
		func(ctx context.Context) error { return errB },
	})
	t.Cleanup(resetTelemetryState)

	err := Shutdown(context.Background())
	if err == nil {
		t.Fatal("expected error from Shutdown")
	}
	if !errors.Is(err, errA) {
		t.Errorf("expected errors.Is(err, errA) to be true, got: %v", err)
	}
	if !errors.Is(err, errB) {
		t.Errorf("expected errors.Is(err, errB) to be true, got: %v", err)
	}
	var target *wrappedShutdownErr
	if !errors.As(err, &target) || target.code != "trace_flush" {
		t.Errorf("expected errors.As to match trace_flush, got: %v", target)
	}
}

func TestShutdown_ConcurrentDoubleShutdownPrevented(t *testing.T) {
	var calls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	setTelemetryStateForTest(nil, nil, []func(context.Context) error{
		func(ctx context.Context) error {
			if calls.Add(1) == 1 {
				close(started)
			}
			<-release
			return nil
		},
	})
	t.Cleanup(resetTelemetryState)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = Shutdown(context.Background())
	}()
	<-started

	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = Shutdown(context.Background())
	}()
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Errorf("shutdown callback called %d times, want 1", got)
	}
}

func TestTelemetryLifecycle_ConcurrentInitShutdownAndRecord(t *testing.T) {
	prepareTelemetryInit(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "")
	t.Setenv("OTEL_METRICS_EXPORTER", "none")

	ctx := t.Context()
	var wg sync.WaitGroup

	// Concurrent Init callers must initialize at most once per cycle without racing.
	for range 4 {
		wg.Go(func() {
			_ = Init(ctx)
			_ = IsEnabled()
			_ = getMeter()
		})
	}
	wg.Wait()

	if !IsEnabled() {
		t.Fatal("expected telemetry to be enabled after concurrent Init")
	}

	// Concurrent Record*, IsEnabled, Event, and getMeter must be race-free.
	for range 8 {
		wg.Go(func() {
			for range 20 {
				_ = IsEnabled()
				_ = getMeter()
				RecordReviewDuration(ctx, time.Millisecond)
				RecordFilesReviewed(ctx, 1)
				RecordCommentsGenerated(ctx, 1)
				RecordLLMRequest(ctx, "test-model", time.Millisecond, 10, "ok")
				RecordToolCall(ctx, "file_read", time.Millisecond, true)
				Event(ctx, "concurrent.test")
			}
		})
	}
	wg.Wait()

	// Concurrent Shutdown must flush cleanly and execute callbacks once, then allow re-init.
	for range 3 {
		if !Init(ctx) {
			t.Fatal("expected re-initialization to succeed")
		}
		var shutdownCalls atomic.Int32
		probe := func(context.Context) error {
			shutdownCalls.Add(1)
			return nil
		}
		lifecycleMu.Lock()
		shutdownFuncs = append(shutdownFuncs, probe)
		s := providerState.Load()
		fns := slices.Clone(shutdownFuncs)
		providerState.Store(&lifecycleState{
			initialized:   s.initialized,
			enabled:       len(fns) > 0,
			serviceName:   s.serviceName,
			shutdownFuncs: fns,
		})
		lifecycleMu.Unlock()

		for range 4 {
			wg.Go(func() {
				_ = IsEnabled()
				RecordFilesReviewed(ctx, 1)
				RecordToolCall(ctx, "file_read", time.Millisecond, true)
			})
		}
		for range 4 {
			wg.Go(func() {
				_ = Shutdown(ctx)
			})
		}
		wg.Wait()

		if IsEnabled() {
			t.Error("expected telemetry to be disabled after Shutdown")
		}
		if got := shutdownCalls.Load(); got != 1 {
			t.Errorf("custom shutdown callback ran %d times, want 1", got)
		}
	}
}
