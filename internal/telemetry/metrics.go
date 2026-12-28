// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package telemetry

import (
	"context"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Metric handles — initialized once on first use. Record* functions are called
// from concurrent review goroutines, so initialization is serialized by
// metricsMu; the unlock in ensureMetrics publishes the handles to every caller.
var (
	metricsMu          sync.Mutex
	initMetricsOnce    bool // guarded by metricsMu; tests reset it to re-initialize
	mReviewDuration    metric.Int64Histogram
	mFilesReviewed     metric.Int64Counter
	mCommentsGenerated metric.Int64Counter
	mLLMRequests       metric.Int64Counter
	mLLMTokens         metric.Int64Counter
	mLLMDuration       metric.Float64Histogram
	mToolCalls         metric.Int64Counter
	mToolExecutionTime metric.Float64Histogram
)

func getMeter() metric.Meter {
	return otel.GetMeterProvider().Meter(serviceName)
}

func ensureMetrics() {
	metricsMu.Lock()
	defer metricsMu.Unlock()
	if initMetricsOnce {
		return
	}
	initMetricsOnce = true
	m := getMeter()

	var err error
	mReviewDuration, err = m.Int64Histogram("ocr.review.duration_seconds",
		metric.WithUnit("s"), metric.WithDescription("Total duration of a code review run"))
	checkMetricErr(err)

	mFilesReviewed, err = m.Int64Counter("ocr.files_reviewed_total",
		metric.WithDescription("Number of files reviewed in this session"))
	checkMetricErr(err)

	mCommentsGenerated, err = m.Int64Counter("ocr.comments_generated_total",
		metric.WithDescription("Number of review comments generated"))
	checkMetricErr(err)

	mLLMRequests, err = m.Int64Counter("ocr.llm.requests_total",
		metric.WithDescription("Total LLM API requests made"))
	checkMetricErr(err)

	mLLMTokens, err = m.Int64Counter("ocr.llm.tokens_used",
		metric.WithDescription("Tokens consumed by LLM requests"))
	checkMetricErr(err)

	mLLMDuration, err = m.Float64Histogram("ocr.llm.request_duration_seconds",
		metric.WithUnit("s"), metric.WithDescription("Duration of individual LLM API requests"))
	checkMetricErr(err)

	mToolCalls, err = m.Int64Counter("ocr.tool.calls_total",
		metric.WithDescription("Total tool calls made"))
	checkMetricErr(err)

	mToolExecutionTime, err = m.Float64Histogram("ocr.tool.execution_duration_seconds",
		metric.WithUnit("s"), metric.WithDescription("Duration of tool executions"))
	checkMetricErr(err)
}

// checkMetricErr intentionally ignores metric registration errors:
// telemetry is best-effort and must not interrupt the main flow.
func checkMetricErr(err error) {}

func RecordReviewDuration(ctx context.Context, dur time.Duration) {
	if !IsEnabled() {
		return
	}
	ensureMetrics()
	if mReviewDuration != nil {
		mReviewDuration.Record(ctx, int64(dur.Seconds()))
	}
}

func RecordFilesReviewed(ctx context.Context, n int64) {
	if !IsEnabled() {
		return
	}
	ensureMetrics()
	if mFilesReviewed != nil {
		mFilesReviewed.Add(ctx, n)
	}
}

func RecordCommentsGenerated(ctx context.Context, n int64) {
	if !IsEnabled() {
		return
	}
	ensureMetrics()
	if mCommentsGenerated != nil {
		mCommentsGenerated.Add(ctx, n)
	}
}

func RecordLLMRequest(ctx context.Context, model string, dur time.Duration, totalTokens int64, status string) {
	if !IsEnabled() {
		return
	}
	ensureMetrics()

	attrs := []attribute.KeyValue{attribute.String("model", model), attribute.String("status", status)}

	if mLLMRequests != nil {
		mLLMRequests.Add(ctx, 1, metric.WithAttributes(attrs...))
	}
	if mLLMDuration != nil {
		mLLMDuration.Record(ctx, dur.Seconds(), metric.WithAttributes(attribute.String("model", model)))
	}

	if mLLMTokens != nil && totalTokens > 0 {
		mLLMTokens.Add(ctx, totalTokens, metric.WithAttributes(attribute.String("type", "total"), attribute.String("model", model)))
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
	ensureMetrics()

	status := "ok"
	if !ok {
		status = "error"
	}
	taskType := attribute.String("task.type", taskTypeOf(ctx))
	attrs := []attribute.KeyValue{attribute.String("tool.name", name), attribute.String("status", status), taskType}

	if mToolCalls != nil {
		mToolCalls.Add(ctx, 1, metric.WithAttributes(attrs...))
	}
	if mToolExecutionTime != nil {
		mToolExecutionTime.Record(ctx, dur.Seconds(), metric.WithAttributes(attribute.String("tool.name", name), taskType))
	}
}
