// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/alibaba/open-code-review/internal/behaviortask"
	"github.com/alibaba/open-code-review/internal/telemetry"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func recordAnalysisSpans(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	t.Setenv("OCR_ENABLE_TELEMETRY", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "")
	telemetry.Init(context.Background())
	recorder := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() {
		_ = telemetry.Shutdown(context.Background())
		otel.SetTracerProvider(previous)
	})
	return recorder
}

func TestAnalysisRunGroupsItsWorkUnderOneSpan(t *testing.T) {
	recorder := recordAnalysisSpans(t)

	failure := errors.New("provider response fixture")
	execution := &analysisExecution{initialize: func(ctx context.Context) error {
		_, child := telemetry.StartSpan(ctx, "analysis.child")
		child.End()
		return failure
	}}
	if _, err := execution.run(context.Background()); !errors.Is(err, failure) {
		t.Fatalf("run must return the initialization error, got %v", err)
	}

	spans := map[string]sdktrace.ReadOnlySpan{}
	for _, span := range recorder.Ended() {
		spans[span.Name()] = span
	}
	run, child := spans["analysis.run"], spans["analysis.child"]
	if run == nil || child == nil {
		t.Fatalf("expected analysis.run and its child span, got %v", spans)
	}
	if child.Parent().SpanID() != run.SpanContext().SpanID() {
		t.Error("work started by the analysis must be a child of analysis.run")
	}
	if got, want := run.Status().Description, behaviortask.FailureSummary(failure); got != want {
		t.Errorf("analysis.run status = %q, want the failure summary %q", got, want)
	}
}

// The loop can end without an error and without a submitted analysis; the
// report calls that failed, so the span must too.
func TestAnalysisRunSpanFollowsTheExecutionStatus(t *testing.T) {
	for _, testCase := range []struct {
		name        string
		result      behaviortask.Result
		status      string
		code        codes.Code
		description string
	}{
		{"no submission", behaviortask.Result{SubmissionStatus: "not_submitted", StopReason: "empty_rounds"},
			"failed", codes.Error, "analysis did not submit a result (stop reason: empty_rounds)"},
		{"completed", behaviortask.Result{Analysis: &behaviortask.Analysis{Markdown: "Report"}, Completed: true, StopReason: "none"},
			"completed", codes.Unset, ""},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := recordAnalysisSpans(t)
			execution := &analysisExecution{
				initialize: func(context.Context) error { return nil },
				execute: func(context.Context) (behaviortask.Result, error) {
					return testCase.result, nil
				},
			}
			result, err := execution.run(context.Background())
			if err != nil || !reflect.DeepEqual(result, testCase.result) {
				t.Fatalf("run must return the runner's result and error unchanged, got %+v, %v", result, err)
			}
			ended := recorder.Ended()
			if len(ended) != 1 || ended[0].Name() != "analysis.run" {
				t.Fatalf("expected only the analysis.run span, got %d spans", len(ended))
			}
			span := ended[0]
			if span.Status().Code != testCase.code || span.Status().Description != testCase.description {
				t.Errorf("analysis.run status = %v %q, want %v %q", span.Status().Code, span.Status().Description, testCase.code, testCase.description)
			}
			var status string
			for _, attribute := range span.Attributes() {
				if attribute.Key == "analysis.status" {
					status = attribute.Value.AsString()
				}
			}
			if status != testCase.status || status != testCase.result.ExecutionStatus(nil) {
				t.Errorf("analysis.status = %q, want the report status %q", status, testCase.status)
			}
		})
	}
}
