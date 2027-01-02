// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package telemetry

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestRecordFunctions_DisabledTelemetry(t *testing.T) {
	// Reset state so telemetry is disabled
	resetTelemetryState()

	ctx := context.Background()

	// These should all be no-ops when telemetry is disabled
	RecordReviewDuration(ctx, 5*time.Second)
	RecordFilesReviewed(ctx, 10)
	RecordCommentsGenerated(ctx, 3)
	RecordLLMRequest(ctx, "gpt-4", 2*time.Second, 1000, "ok")
	RecordToolCall(ctx, "file_read", 100*time.Millisecond, true)
	RecordToolCall(ctx, "file_read", 100*time.Millisecond, false)
}

func TestCheckMetricErr(t *testing.T) {
	checkMetricErr(nil)
	checkMetricErr(fmt.Errorf("some error"))
}

func TestRecordFunctions_EnabledTelemetry(t *testing.T) {
	setupEnabledTelemetry(t)
	ctx := context.Background()

	RecordReviewDuration(ctx, 5*time.Second)
	RecordFilesReviewed(ctx, 10)
	RecordCommentsGenerated(ctx, 3)
	RecordLLMRequest(ctx, "gpt-4", 2*time.Second, 1000, "ok")
	RecordLLMRequest(ctx, "gpt-4", 1*time.Second, 0, "error")
	RecordToolCall(ctx, "file_read", 100*time.Millisecond, true)
	RecordToolCall(ctx, "file_read", 200*time.Millisecond, false)
}

func TestEnsureMetrics_Idempotent(t *testing.T) {
	setupEnabledTelemetry(t)
	ensureMetrics()
	first := metricsCache.Load()
	ensureMetrics()
	second := metricsCache.Load()
	if first == nil {
		t.Fatal("expected metric instruments to be initialized")
	}
	if first != second {
		t.Error("expected ensureMetrics to reuse cached instruments")
	}
	if first.reviewDuration == nil {
		t.Error("expected reviewDuration to be initialized")
	}
	if first.filesReviewed == nil {
		t.Error("expected filesReviewed to be initialized")
	}
}

func TestGetMeter(t *testing.T) {
	setupEnabledTelemetry(t)
	m := getMeter()
	if m == nil {
		t.Error("expected non-nil meter")
	}
}

func TestLoadOrInitMetrics_DisabledReturnsNil(t *testing.T) {
	resetTelemetryState()
	if inst := loadOrInitMetrics(); inst != nil {
		t.Errorf("expected nil instruments when telemetry is disabled, got %v", inst)
	}
	RecordReviewDuration(context.Background(), time.Second)
	RecordFilesReviewed(context.Background(), 1)
	RecordCommentsGenerated(context.Background(), 1)
	RecordLLMRequest(context.Background(), "test-model", time.Second, 10, "ok")
	RecordToolCall(context.Background(), "file_read", time.Second, true)
}

// The review fans out per-file goroutines (--concurrency, default 8) that record
// LLM and tool metrics, so the first use of the metric handles is concurrent.
// Run with -race (as CI does) to detect unsynchronised lazy initialisation.
func TestRecordMetrics_ConcurrentFirstUse(t *testing.T) {
	setupEnabledTelemetry(t)
	ctx := context.Background()

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			RecordLLMRequest(ctx, "gpt-4", time.Millisecond, 10, "ok")
			RecordToolCall(ctx, "file_read", time.Millisecond, true)
		})
	}
	wg.Wait()

	inst := metricsCache.Load()
	if inst == nil || inst.llmRequests == nil || inst.toolCalls == nil {
		t.Fatal("expected metric handles to be initialised after concurrent first use")
	}
}

func TestRecordMetrics_ParallelSteadyState(t *testing.T) {
	setupEnabledTelemetry(t)
	ctx := context.Background()
	ensureMetrics()

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 200 {
				RecordReviewDuration(ctx, time.Millisecond)
				RecordFilesReviewed(ctx, 1)
				RecordCommentsGenerated(ctx, 1)
				RecordLLMRequest(ctx, "test-model", time.Millisecond, 10, "ok")
				RecordToolCall(ctx, "file_read", time.Millisecond, true)
			}
		})
	}
	wg.Wait()
}
