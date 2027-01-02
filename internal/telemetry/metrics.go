// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package telemetry

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// metricInstruments is an immutable bundle of instrument handles bound to a
// specific MeterProvider. Once published to metricsCache, hot-path Record*
// calls read it without acquiring metricsMu.
type metricInstruments struct {
	provider          metric.MeterProvider
	reviewDuration    metric.Int64Histogram
	filesReviewed     metric.Int64Counter
	commentsGenerated metric.Int64Counter
	llmRequests       metric.Int64Counter
	llmTokens         metric.Int64Counter
	llmDuration       metric.Float64Histogram
	toolCalls         metric.Int64Counter
	toolExecutionTime metric.Float64Histogram
}

var (
	metricsMu    sync.Mutex
	metricsCache atomic.Pointer[metricInstruments]
)

func getMeter() metric.Meter {
	return otel.GetMeterProvider().Meter(currentServiceName())
}

func resetMetricsCache() {
	metricsMu.Lock()
	metricsCache.Store(nil)
	metricsMu.Unlock()
}

func loadOrInitMetrics() *metricInstruments {
	mp := otel.GetMeterProvider()
	if inst := metricsCache.Load(); inst != nil && inst.provider == mp {
		return inst
	}

	metricsMu.Lock()
	defer metricsMu.Unlock()

	if !IsEnabled() {
		return nil
	}

	mp = otel.GetMeterProvider()
	if inst := metricsCache.Load(); inst != nil && inst.provider == mp {
		return inst
	}

	m := mp.Meter(currentServiceName())
	inst := &metricInstruments{provider: mp}

	var err error
	inst.reviewDuration, err = m.Int64Histogram("ocr.review.duration_seconds",
		metric.WithUnit("s"), metric.WithDescription("Total duration of a code review run"))
	checkMetricErr(err)

	inst.filesReviewed, err = m.Int64Counter("ocr.files_reviewed_total",
		metric.WithDescription("Number of files reviewed in this session"))
	checkMetricErr(err)

	inst.commentsGenerated, err = m.Int64Counter("ocr.comments_generated_total",
		metric.WithDescription("Number of review comments generated"))
	checkMetricErr(err)

	inst.llmRequests, err = m.Int64Counter("ocr.llm.requests_total",
		metric.WithDescription("Total LLM API requests made"))
	checkMetricErr(err)

	inst.llmTokens, err = m.Int64Counter("ocr.llm.tokens_used",
		metric.WithDescription("Tokens consumed by LLM requests"))
	checkMetricErr(err)

	inst.llmDuration, err = m.Float64Histogram("ocr.llm.request_duration_seconds",
		metric.WithUnit("s"), metric.WithDescription("Duration of individual LLM API requests"))
	checkMetricErr(err)

	inst.toolCalls, err = m.Int64Counter("ocr.tool.calls_total",
		metric.WithDescription("Total tool calls made"))
	checkMetricErr(err)

	inst.toolExecutionTime, err = m.Float64Histogram("ocr.tool.execution_duration_seconds",
		metric.WithUnit("s"), metric.WithDescription("Duration of tool executions"))
	checkMetricErr(err)

	metricsCache.Store(inst)
	return inst
}

func ensureMetrics() {
	_ = loadOrInitMetrics()
}

// checkMetricErr intentionally ignores metric registration errors:
// telemetry is best-effort and must not interrupt the main flow.
func checkMetricErr(err error) {}

func RecordReviewDuration(ctx context.Context, dur time.Duration) {
	if !IsEnabled() {
		return
	}
	if inst := loadOrInitMetrics(); inst != nil {
		inst.reviewDuration.Record(ctx, int64(dur.Seconds()))
	}
}

func RecordFilesReviewed(ctx context.Context, n int64) {
	if !IsEnabled() {
		return
	}
	if inst := loadOrInitMetrics(); inst != nil {
		inst.filesReviewed.Add(ctx, n)
	}
}

func RecordCommentsGenerated(ctx context.Context, n int64) {
	if !IsEnabled() {
		return
	}
	if inst := loadOrInitMetrics(); inst != nil {
		inst.commentsGenerated.Add(ctx, n)
	}
}

func RecordLLMRequest(ctx context.Context, model string, dur time.Duration, totalTokens int64, status string) {
	if !IsEnabled() {
		return
	}
	inst := loadOrInitMetrics()
	if inst == nil {
		return
	}

	attrs := []attribute.KeyValue{attribute.String("model", model), attribute.String("status", status)}

	inst.llmRequests.Add(ctx, 1, metric.WithAttributes(attrs...))
	inst.llmDuration.Record(ctx, dur.Seconds(), metric.WithAttributes(attribute.String("model", model)))

	if totalTokens > 0 {
		inst.llmTokens.Add(ctx, totalTokens, metric.WithAttributes(attribute.String("type", "total"), attribute.String("model", model)))
	}
}

// TaskType names the workflow a tool call belongs to, so each workflow's tool
// usage can be monitored on its own. Every value becomes a separate metric
// series, so keep the set small: new work should use the existing type it
// belongs to, and a new type is only for a workflow none of these describes.
// Calls made outside these workflows, or with any other value, are recorded
// as unknown.
type TaskType string

const (
	TaskTypeReview   TaskType = "review"
	TaskTypeScan     TaskType = "scan"
	TaskTypeAnalysis TaskType = "analysis"
)

type taskTypeKey struct{}

// WithTaskType marks the tool calls made under ctx as belonging to taskType.
func WithTaskType(ctx context.Context, taskType TaskType) context.Context {
	return context.WithValue(ctx, taskTypeKey{}, taskType)
}

// TaskTypeFromContext returns the task type set by WithTaskType, or "" if none.
func TaskTypeFromContext(ctx context.Context) TaskType {
	taskType, _ := ctx.Value(taskTypeKey{}).(TaskType)
	return taskType
}

func taskTypeOf(ctx context.Context) string {
	switch taskType := TaskTypeFromContext(ctx); taskType {
	case TaskTypeReview, TaskTypeScan, TaskTypeAnalysis:
		return string(taskType)
	}
	return "unknown"
}

func RecordToolCall(ctx context.Context, name string, dur time.Duration, ok bool) {
	if !IsEnabled() {
		return
	}
	inst := loadOrInitMetrics()
	if inst == nil {
		return
	}

	status := "ok"
	if !ok {
		status = "error"
	}
	taskType := attribute.String("task.type", taskTypeOf(ctx))
	attrs := []attribute.KeyValue{attribute.String("tool.name", name), attribute.String("status", status), taskType}

	inst.toolCalls.Add(ctx, 1, metric.WithAttributes(attrs...))
	inst.toolExecutionTime.Record(ctx, dur.Seconds(), metric.WithAttributes(attribute.String("tool.name", name), taskType))
}
