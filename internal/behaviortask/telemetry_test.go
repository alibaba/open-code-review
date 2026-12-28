// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package behaviortask

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/telemetry"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestAnalysisToolCallsAreTraced(test *testing.T) {
	test.Setenv("OCR_ENABLE_TELEMETRY", "1")
	test.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	test.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "")
	telemetry.Init(context.Background())
	recorder := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	test.Cleanup(func() {
		_ = telemetry.Shutdown(context.Background())
		otel.SetTracerProvider(previous)
	})

	runner := newTestRunner(test, fixture(test), nil, nil)
	for _, arguments := range []string{
		`{"side":"new","file_path":"main.go","start_line":1,"end_line":2}`,
		`{"file_path":"missing.go"}`,
		`{"file_path":`,
	} {
		call := response("file_read", arguments).ToolCalls()[0]
		runner.executeTool(test.Context(), "fixture", call, nil, "")
	}

	var statuses, failures []string
	for _, span := range recorder.Ended() {
		if span.Name() != "tool.execute.file_read" {
			continue
		}
		for _, attribute := range span.Attributes() {
			if attribute.Key == "tool.status" {
				statuses = append(statuses, attribute.Value.AsString())
			}
		}
		if description := span.Status().Description; description != "" {
			failures = append(failures, description)
		}
	}
	if strings.Join(statuses, ",") != "ok,error,error" {
		test.Fatalf("tool.status per call = %v, want ok,error,error", statuses)
	}
	if strings.Join(failures, "|") != "obs-000002: unavailable|analysis tool request failed" {
		test.Fatalf("span errors must carry only the generic failure, got %q", failures)
	}
}

func TestAnalysisRunLabelsItsToolMetricsAsAnalysis(test *testing.T) {
	test.Setenv("OCR_ENABLE_TELEMETRY", "1")
	test.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	test.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "")
	telemetry.Init(context.Background())
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	previous := otel.GetMeterProvider()
	otel.SetMeterProvider(provider)
	test.Cleanup(func() {
		_ = telemetry.Shutdown(context.Background())
		_ = provider.Shutdown(context.Background())
		otel.SetMeterProvider(previous)
	})

	var calls atomic.Int32
	runner := newTestRunner(test, fixture(test), func(context.Context, llm.ChatRequest) (*llm.ChatResponse, error) {
		if calls.Add(1) == 1 {
			return response("file_read", `{"side":"new","file_path":"main.go","start_line":1,"end_line":2}`), nil
		}
		return response("submit_analysis", `{"markdown":"Report"}`), nil
	}, nil)
	if _, err := runner.Run(test.Context()); err != nil {
		test.Fatal(err)
	}

	var data metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &data); err != nil {
		test.Fatal(err)
	}
	var taskTypes []string
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != "ocr.tool.calls_total" {
				continue
			}
			for _, point := range m.Data.(metricdata.Sum[int64]).DataPoints {
				taskType, _ := point.Attributes.Value("task.type")
				taskTypes = append(taskTypes, taskType.AsString())
			}
		}
	}
	if len(taskTypes) == 0 {
		test.Fatal("expected the analysis tool call to be counted")
	}
	for _, taskType := range taskTypes {
		if taskType != "analysis" {
			test.Fatalf("ocr.tool.calls_total task types = %v, want only analysis", taskTypes)
		}
	}
}
