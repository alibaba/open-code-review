// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package telemetry

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestFinishLLMCallRecordsTheSpanAndTheRequestMetrics(t *testing.T) {
	setupEnabledTelemetry(t)
	spans := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	initMetricsOnce = false

	ctx := context.Background()
	_, ok := StartLLMSpan(ctx, "model-a")
	FinishLLMCall(ctx, ok, "model-a", 2*time.Second, 150, nil)
	_, failed := StartLLMSpan(ctx, "model-a")
	FinishLLMCall(ctx, failed, "model-a", time.Second, 0, errors.New("boom"))

	ended := spans.Ended()
	if len(ended) != 2 {
		t.Fatalf("both llm.request spans must be ended, got %d", len(ended))
	}
	for i, want := range []string{"ok", "error"} {
		if got := attributeOf(ended[i].Attributes(), "llm.status"); got != want {
			t.Errorf("span %d llm.status = %q, want %q", i, got, want)
		}
	}

	var data metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &data); err != nil {
		t.Fatal(err)
	}
	requests := map[string]int64{}
	var tokens int64
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			sum, isSum := m.Data.(metricdata.Sum[int64])
			if !isSum {
				continue
			}
			for _, point := range sum.DataPoints {
				switch m.Name {
				case "ocr.llm.requests_total":
					status, _ := point.Attributes.Value("status")
					requests[status.AsString()] += point.Value
				case "ocr.llm.tokens_used":
					tokens += point.Value
				}
			}
		}
	}
	if requests["ok"] != 1 || requests["error"] != 1 {
		t.Errorf("ocr.llm.requests_total by status = %v, want one ok and one error", requests)
	}
	if tokens != 150 {
		t.Errorf("ocr.llm.tokens_used = %d, want 150", tokens)
	}
}

func attributeOf(attributes []attribute.KeyValue, key string) string {
	for _, kv := range attributes {
		if string(kv.Key) == key {
			return kv.Value.Emit()
		}
	}
	return ""
}
