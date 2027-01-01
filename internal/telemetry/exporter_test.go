// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package telemetry

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel/sdk/resource"
)

func TestParseOTLPEndpoint(t *testing.T) {
	cases := []struct {
		name         string
		endpoint     string
		wantAddr     string
		wantInsecure bool
	}{
		{"http scheme strips and is insecure", "http://192.0.2.1:4317", "192.0.2.1:4317", true},
		{"https scheme strips and keeps TLS", "https://otel.example.com:4317", "otel.example.com:4317", false},
		{"bare host:port unchanged and keeps TLS", "localhost:4317", "localhost:4317", false},
		{"uppercase HTTP scheme strips and is insecure", "HTTP://192.0.2.1:4317", "192.0.2.1:4317", true},
		{"mixed-case Https scheme strips and keeps TLS", "Https://otel.example.com:4317", "otel.example.com:4317", false},
		{"endpoint shorter than scheme prefix is unchanged", "ht", "ht", false},
		{"http scheme with trailing slash is trimmed", "http://192.0.2.1:4317/", "192.0.2.1:4317", true},
		{"https scheme with trailing slash is trimmed", "https://otel.example.com:4317/", "otel.example.com:4317", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			addr, insecure := parseOTLPEndpoint(tc.endpoint)
			if addr != tc.wantAddr {
				t.Errorf("addr = %q, want %q", addr, tc.wantAddr)
			}
			if insecure != tc.wantInsecure {
				t.Errorf("insecure = %v, want %v", insecure, tc.wantInsecure)
			}
		})
	}
}

func TestNewStdoutTraceExporter(t *testing.T) {
	exp, err := newStdoutTraceExporter()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if exp == nil {
		t.Error("expected non-nil exporter")
	}
}

func TestNewStdoutMetricExporter(t *testing.T) {
	exp, err := newStdoutMetricExporter()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if exp == nil {
		t.Error("expected non-nil exporter")
	}
}

func TestInitConsoleProviders(t *testing.T) {
	tracerProvider = nil
	meterProvider = nil
	shutdownFuncs = nil
	defer func() {
		for _, fn := range shutdownFuncs {
			_ = fn(context.Background())
		}
		tracerProvider = nil
		meterProvider = nil
		shutdownFuncs = nil
	}()

	initConsoleProviders(resource.Default(), DefaultConfig())
	if tracerProvider == nil {
		t.Error("expected tracerProvider to be set after initConsoleProviders")
	}
	if meterProvider == nil {
		t.Error("expected meterProvider to be set after initConsoleProviders")
	}
	if len(shutdownFuncs) != 2 {
		t.Errorf("expected 2 shutdown funcs, got %d", len(shutdownFuncs))
	}
}

func startTestOTLP(t *testing.T, cfg Config, reachable bool) string {
	t.Helper()
	t.Setenv("OTEL_TRACES_SAMPLER", "always_on")
	for _, key := range []string{"OTEL_EXPORTER_OTLP_COMPRESSION", "OTEL_EXPORTER_OTLP_TRACES_COMPRESSION", "OTEL_EXPORTER_OTLP_METRICS_COMPRESSION"} {
		t.Setenv(key, "")
	}
	oldTracer, oldMeter, oldShutdown := tracerProvider, meterProvider, shutdownFuncs
	tracerProvider, meterProvider, shutdownFuncs = nil, nil, nil
	t.Cleanup(func() {
		timeout := 2 * time.Second
		if !reachable {
			timeout = 100 * time.Millisecond
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		for _, shutdown := range shutdownFuncs {
			if err := shutdown(ctx); err != nil && reachable {
				t.Errorf("shutdown: %v", err)
			}
		}
		tracerProvider, meterProvider, shutdownFuncs = oldTracer, oldMeter, oldShutdown
	})
	stderr := captureStderr(t, func() {
		initOTLPProviders(t.Context(), resource.Default(), cfg)
	})
	if tracerProvider == nil || meterProvider == nil || len(shutdownFuncs) != 2 {
		t.Fatalf("expected trace and metric providers with shutdown functions: %s", stderr)
	}
	return stderr
}

func TestInitOTLPProviders_InvalidEndpoint(t *testing.T) {
	for _, protocol := range []string{"grpc", "http/protobuf"} {
		t.Run(protocol, func(t *testing.T) {
			startTestOTLP(t, Config{Exporter: "otlp", OTLPEndpoint: "127.0.0.1:0", OTLPProtocol: protocol}, false)
		})
	}
}

func TestInitOTLPProviders_ProtocolRouting(t *testing.T) {
	cases := []struct {
		name        string
		protocol    string
		wantHTTP    bool
		wantWarning bool // default branch emits a gRPC fallback warning
	}{
		{"explicit grpc", "grpc", false, false},
		{"empty defaults to grpc", "", false, false},
		{"http/protobuf routes to http", "http/protobuf", true, false},
		{"http/json routes to http", "http/json", true, false},
		{"unknown falls back to grpc", "foo", false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var received sync.Map
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				body, err := io.ReadAll(request.Body)
				if err != nil {
					t.Error(err)
				}
				received.Store(request.URL.Path, body)
				if strings.HasPrefix(request.Header.Get("Content-Type"), "application/grpc") {
					writer.Header().Set("Content-Type", "application/grpc")
					writer.Header().Set("Trailer", "Grpc-Status")
					writer.Write([]byte{0, 0, 0, 0, 0})
					writer.Header().Set("Grpc-Status", "0")
				}
			}))
			server.Config.Protocols = new(http.Protocols)
			server.Config.Protocols.SetHTTP1(true)
			server.Config.Protocols.SetUnencryptedHTTP2(true)
			server.Start()
			t.Cleanup(server.Close)

			endpoint := server.URL
			tracePath := "/opentelemetry.proto.collector.trace.v1.TraceService/Export"
			metricPath := "/opentelemetry.proto.collector.metrics.v1.MetricsService/Export"
			if tc.wantHTTP {
				endpoint += "/api/public/otel"
				tracePath, metricPath = "/api/public/otel/v1/traces", "/api/public/otel/v1/metrics"
			}
			cfg := Config{Exporter: "otlp", OTLPEndpoint: endpoint, OTLPProtocol: tc.protocol}
			stderr := startTestOTLP(t, cfg, true)
			if strings.Contains(stderr, "falling back to gRPC") != tc.wantWarning {
				t.Errorf("want fallback warning=%t, got %q", tc.wantWarning, stderr)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			_, span := tracerProvider.Tracer("test").Start(ctx, "probe.span")
			span.End()
			counter, err := meterProvider.Meter("test").Int64Counter("probe.counter")
			if err != nil {
				t.Fatal(err)
			}
			counter.Add(ctx, 1)
			if err := tracerProvider.ForceFlush(ctx); err != nil {
				t.Fatal(err)
			}
			if err := meterProvider.ForceFlush(ctx); err != nil {
				t.Fatal(err)
			}
			for path, name := range map[string]string{tracePath: "probe.span", metricPath: "probe.counter"} {
				if body, ok := received.Load(path); !ok || !bytes.Contains(body.([]byte), []byte(name)) {
					t.Errorf("collector did not receive %s at %s", name, path)
				}
			}
		})
	}
}

func TestOTLPSignalURL(t *testing.T) {
	cases := []struct {
		name     string
		endpoint string
		signal   string
		want     string
	}{
		{"http scheme keeps its scheme", "http://192.0.2.1:4318", "/v1/traces", "http://192.0.2.1:4318/v1/traces"},
		{"https scheme keeps its scheme", "https://otel.example.com:4318", "/v1/traces", "https://otel.example.com:4318/v1/traces"},
		{"bare host:port gains https to keep TLS", "localhost:4318", "/v1/traces", "https://localhost:4318/v1/traces"},
		{"a base path is preserved", "http://langfuse:3000/api/public/otel", "/v1/traces", "http://langfuse:3000/api/public/otel/v1/traces"},
		{"a trailing slash does not double up", "http://192.0.2.1:4318/", "/v1/traces", "http://192.0.2.1:4318/v1/traces"},
		{"an endpoint already naming the signal is left alone", "http://192.0.2.1:4318/v1/traces", "/v1/traces", "http://192.0.2.1:4318/v1/traces"},
		{"metrics get their own path", "http://192.0.2.1:4318", "/v1/metrics", "http://192.0.2.1:4318/v1/metrics"},
		{"base path with query appends signal before query", "http://otel.example.com:4318/api/public/otel?api_key=secret", "/v1/traces", "http://otel.example.com:4318/api/public/otel/v1/traces?api_key=secret"},
		{"root url with query appends signal to path", "https://otel.example.com?tenant=team-a", "/v1/traces", "https://otel.example.com/v1/traces?tenant=team-a"},
		{"base path with trailing slash and query", "http://otel.example.com/api/public/otel/?api_key=secret", "/v1/metrics", "http://otel.example.com/api/public/otel/v1/metrics?api_key=secret"},
		{"signal path already present with query is left alone", "http://otel.example.com/v1/traces?api_key=secret", "/v1/traces", "http://otel.example.com/v1/traces?api_key=secret"},
		{"signal path with trailing slash and query is normalized", "http://otel.example.com/v1/traces/?api_key=secret", "/v1/traces", "http://otel.example.com/v1/traces?api_key=secret"},
		{"query value ending in signal path still appends to path", "http://otel.example.com/otel?next=/v1/traces", "/v1/traces", "http://otel.example.com/otel/v1/traces?next=/v1/traces"},
		{"base path with fragment appends signal before fragment", "http://otel.example.com/otel#section", "/v1/traces", "http://otel.example.com/otel/v1/traces#section"},
		{"malformed url falls back to string append", "http://[::1", "/v1/traces", "http://[::1/v1/traces"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := otlpSignalURL(tc.endpoint, tc.signal); got != tc.want {
				t.Errorf("otlpSignalURL(%q, %q) = %q, want %q", tc.endpoint, tc.signal, got, tc.want)
			}
		})
	}
}

func TestResolveEnv_MetricsExporterNone(t *testing.T) {
	t.Setenv("OTEL_METRICS_EXPORTER", "none")
	if cfg := ResolveConfig(""); !cfg.NoMetrics {
		t.Error("OTEL_METRICS_EXPORTER=none should turn metrics off")
	}
	t.Setenv("OTEL_METRICS_EXPORTER", "otlp")
	if cfg := ResolveConfig(""); cfg.NoMetrics {
		t.Error("metrics should stay on unless OTEL_METRICS_EXPORTER=none")
	}
}

func TestInitProviders_MetricsOff(t *testing.T) {
	for _, protocol := range []string{"grpc", "http/protobuf", "console"} {
		t.Run(protocol, func(t *testing.T) {
			prepareTelemetryInit(t)
			t.Setenv("OTEL_METRICS_EXPORTER", "none")
			if protocol != "console" {
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:0")
				t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", protocol)
			}
			if !Init(t.Context()) || tracerProvider == nil {
				t.Fatal("expected tracing to remain enabled")
			}
			if meterProvider != nil || len(shutdownFuncs) != 1 {
				t.Fatal("expected only the trace provider and its shutdown callback")
			}
		})
	}
}
