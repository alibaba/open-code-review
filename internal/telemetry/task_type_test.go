// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package telemetry

import (
	"context"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestToolMetricsSeparateTheSameToolByTaskType(t *testing.T) {
	setupEnabledTelemetry(t)
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	otel.SetMeterProvider(provider)
	initMetricsOnce = false

	ctx := context.Background()
	RecordToolCall(WithTaskType(ctx, TaskTypeReview), "file_read", time.Second, true)
	RecordToolCall(WithTaskType(ctx, TaskTypeAnalysis), "file_read", time.Second, true)
	RecordToolCall(WithTaskType(ctx, TaskTypeAnalysis), "file_read", time.Second, false)
	RecordToolCall(ctx, "file_read", time.Second, true)
	RecordToolCall(WithTaskType(ctx, TaskType("unlisted")), "file_read", time.Second, true)

	var data metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &data); err != nil {
		t.Fatal(err)
	}
	calls := map[string]int64{}
	durations := map[string]uint64{}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			switch m.Name {
			case "ocr.tool.calls_total":
				for _, point := range m.Data.(metricdata.Sum[int64]).DataPoints {
					taskType, _ := point.Attributes.Value("task.type")
					status, _ := point.Attributes.Value("status")
					calls[taskType.AsString()+"/"+status.AsString()] += point.Value
				}
			case "ocr.tool.execution_duration_seconds":
				for _, point := range m.Data.(metricdata.Histogram[float64]).DataPoints {
					taskType, _ := point.Attributes.Value("task.type")
					durations[taskType.AsString()] += point.Count
				}
			}
		}
	}
	wantCalls := map[string]int64{"review/ok": 1, "analysis/ok": 1, "analysis/error": 1, "unknown/ok": 2}
	if len(calls) != len(wantCalls) {
		t.Fatalf("ocr.tool.calls_total = %v, want %v", calls, wantCalls)
	}
	for key, want := range wantCalls {
		if calls[key] != want {
			t.Errorf("ocr.tool.calls_total[%s] = %d, want %d", key, calls[key], want)
		}
	}
	if durations["review"] != 1 || durations["analysis"] != 2 || durations["unknown"] != 2 {
		t.Errorf("ocr.tool.execution_duration_seconds counts by task type = %v, want review 1, analysis 2, unknown 2", durations)
	}
}
