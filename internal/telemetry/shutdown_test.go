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
	tracerProvider = nil
	meterProvider = nil
	initialized = false
	shutdownFuncs = nil
	initMetricsOnce = false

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
		tracerProvider = nil
		meterProvider = nil
		serviceName = previousServiceName
		initialized = false
		shutdownFuncs = nil
		initMetricsOnce = false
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
	shutdownFuncs = nil
	err := Shutdown(context.Background())
	if err != nil {
		t.Errorf("expected nil error, got %v", err)
	}
}

func TestShutdown_Success(t *testing.T) {
	called := false
	shutdownFuncs = []func(context.Context) error{
		func(ctx context.Context) error {
			called = true
			return nil
		},
	}
	defer func() { shutdownFuncs = nil }()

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
	initialized = true
	initMetricsOnce = true
	shutdownFuncs = []func(context.Context) error{
		func(ctx context.Context) error { return nil },
		func(ctx context.Context) error { return errors.New("fail1") },
		func(ctx context.Context) error { return errors.New("fail2") },
	}
	defer func() {
		shutdownFuncs = nil
		initialized = false
		initMetricsOnce = false
	}()

	err := Shutdown(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	if shutdownFuncs != nil {
		t.Error("expected shutdownFuncs to be cleared even on error")
	}
	if initialized || initMetricsOnce {
		t.Error("expected provider and metric initialization to reset even on error")
	}
}

func TestShutdownWithTimeout(t *testing.T) {
	called := false
	shutdownFuncs = []func(context.Context) error{
		func(ctx context.Context) error {
			called = true
			return nil
		},
	}
	defer func() { shutdownFuncs = nil }()

	ShutdownWithTimeout(context.Background(), 5*time.Second)
	if !called {
		t.Error("expected shutdown function to be called via ShutdownWithTimeout")
	}
}

func TestShutdownWithTimeout_Error(t *testing.T) {
	shutdownFuncs = []func(context.Context) error{
		func(ctx context.Context) error { return errors.New("shutdown fail") },
	}
	defer func() { shutdownFuncs = nil }()

	ShutdownWithTimeout(context.Background(), 5*time.Second)
}
