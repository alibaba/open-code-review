// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/telemetry"
	"github.com/alibaba/open-code-review/internal/tool"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

type scanTaskDoneClient struct{}

func (scanTaskDoneClient) CompletionsWithCtx(_ context.Context, _ llm.ChatRequest) (*llm.ChatResponse, error) {
	doneContent := ""
	return &llm.ChatResponse{
		Choices: []llm.Choice{{
			Message: llm.ResponseMessage{
				Content: &doneContent,
				ToolCalls: []llm.ToolCall{{
					ID:   "call_done",
					Type: "function",
					Function: llm.FunctionCall{
						Name:      "task_done",
						Arguments: `{"state":"DONE"}`,
					},
				}},
			},
		}},
		Usage: &llm.UsageInfo{PromptTokens: 20, CompletionTokens: 10},
	}, nil
}

// setupRecordingTelemetry enables telemetry through the public Init entrypoint,
// then redirects the global tracer provider to an in-process span recorder.
func setupRecordingTelemetry(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	t.Setenv("OCR_ENABLE_TELEMETRY", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "")
	telemetry.Init(context.Background())
	recorder := tracetest.NewSpanRecorder()
	prevTP := otel.GetTracerProvider()
	prevMP := otel.GetMeterProvider()
	prevProp := otel.GetTextMapPropagator()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(tp)
	// Release exporters and restore global providers for later tests.
	t.Cleanup(func() {
		_ = telemetry.Shutdown(context.Background())
		otel.SetTracerProvider(prevTP)
		otel.SetMeterProvider(prevMP)
		otel.SetTextMapPropagator(prevProp)
	})
	return recorder
}

func TestRecordingTelemetryIgnoresOTLPEnvironment(t *testing.T) {
	var requests atomic.Int64
	collector := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		response.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(collector.Close)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf")

	t.Run("record", func(t *testing.T) {
		setupRecordingTelemetry(t)
		if !telemetry.IsEnabled() {
			t.Fatal("expected telemetry to be enabled")
		}
		telemetry.RecordFilesReviewed(context.Background(), 1)
	})

	if count := requests.Load(); count != 0 {
		t.Fatalf("expected no OTLP requests, got %d", count)
	}
}

func TestScanSubtaskSpansDoNotParentToEnumerate(t *testing.T) {
	recorder := setupRecordingTelemetry(t)
	repo := initTestRepo(t)
	writeFile(t, repo, "main.go", []byte("package main\n\nfunc main() {}\n"))
	gitCommit(t, repo, "init")

	sess := session.New(repo, "main", "test-model", session.SessionOptions{
		ReviewMode: session.ReviewModeFullScan,
	})
	a := NewAgent(Args{
		RepoDir:          repo,
		Template:         makeTemplateWithFullScan(),
		LLMClient:        scanTaskDoneClient{},
		Model:            "test-model",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "code_comment"}},
			{Type: "function", Function: llm.FunctionDef{Name: "task_done"}},
		},
		SkipPlan:       true,
		SkipDedup:      true,
		SkipSummary:    true,
		MaxConcurrency: 1,
		Session:        sess,
	})

	if _, err := a.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}

	var enumerateSpanID trace.SpanID
	haveEnumerate := false
	var subtasks []sdktrace.ReadOnlySpan
	for _, span := range recorder.Ended() {
		name := span.Name()
		switch {
		case name == "scan.enumerate":
			enumerateSpanID = span.SpanContext().SpanID()
			haveEnumerate = true
		case strings.HasPrefix(name, "scan.subtask."):
			subtasks = append(subtasks, span)
		}
	}
	if !haveEnumerate {
		t.Fatal("expected a scan.enumerate span to be exported")
	}
	if len(subtasks) == 0 {
		t.Fatal("expected scan.subtask.* spans to be exported")
	}
	for _, span := range subtasks {
		if span.Parent().SpanID() == enumerateSpanID {
			t.Errorf("%s parents to the ended scan.enumerate span (parent=%s); scan subtasks must not inherit the enumeration span's context",
				span.Name(), span.Parent().SpanID())
		}
	}
}

func newRunRootScanAgent(t *testing.T, client llm.LLMClient) *Agent {
	t.Helper()
	repo := initTestRepo(t)
	writeFile(t, repo, "main.go", []byte("package main\n\nfunc main() {}\n"))
	gitCommit(t, repo, "init")

	sess := session.New(repo, "main", "test-model", session.SessionOptions{
		ReviewMode: session.ReviewModeFullScan,
	})
	return NewAgent(Args{
		RepoDir:          repo,
		Template:         makeTemplateWithFullScan(),
		LLMClient:        client,
		Model:            "test-model",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "code_comment"}},
			{Type: "function", Function: llm.FunctionDef{Name: "task_done"}},
		},
		SkipPlan:       true,
		SkipDedup:      true,
		SkipSummary:    true,
		MaxConcurrency: 1,
		Session:        sess,
	})
}

type taskTypeProbe struct {
	llm.LLMClient
	mu   sync.Mutex
	seen []telemetry.TaskType
}

func (probe *taskTypeProbe) CompletionsWithCtx(ctx context.Context, request llm.ChatRequest) (*llm.ChatResponse, error) {
	probe.mu.Lock()
	probe.seen = append(probe.seen, telemetry.TaskTypeFromContext(ctx))
	probe.mu.Unlock()
	return probe.LLMClient.CompletionsWithCtx(ctx, request)
}

// Tool metrics take their task type from the same context as these requests.
func TestScanRunLabelsItsWorkAsScan(t *testing.T) {
	probe := &taskTypeProbe{LLMClient: scanTaskDoneClient{}}
	if _, err := newRunRootScanAgent(t, probe).Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(probe.seen) == 0 {
		t.Fatal("expected the scan to make LLM requests")
	}
	for _, taskType := range probe.seen {
		if taskType != telemetry.TaskTypeScan {
			t.Fatalf("scan work carries task types %v, want only %q", probe.seen, telemetry.TaskTypeScan)
		}
	}
}

func TestScanSubtaskSpansParentToRunRoot(t *testing.T) {
	recorder := setupRecordingTelemetry(t)
	a := newRunRootScanAgent(t, scanTaskDoneClient{})

	// The scan command wraps the agent in a scan.run root span; mirror that
	// here so the expected hierarchy can be asserted.
	runCtx, runSpan := telemetry.StartSpan(context.Background(), "scan.run")
	if _, err := a.Run(runCtx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	runSpan.End()

	var runSpanID trace.SpanID
	haveRun := false
	var subtasks []sdktrace.ReadOnlySpan
	for _, span := range recorder.Ended() {
		name := span.Name()
		switch {
		case name == "scan.run":
			runSpanID = span.SpanContext().SpanID()
			haveRun = true
		case strings.HasPrefix(name, "scan.subtask."):
			subtasks = append(subtasks, span)
		}
	}
	if !haveRun {
		t.Fatal("expected a scan.run span to be exported")
	}
	if len(subtasks) == 0 {
		t.Fatal("expected scan.subtask.* spans to be exported")
	}
	for _, span := range subtasks {
		if span.Parent().SpanID() != runSpanID {
			t.Errorf("%s has parent %s; scan subtasks must parent to the scan.run root (expected %s)",
				span.Name(), span.Parent().SpanID(), runSpanID)
		}
	}
}

func TestScanNoFilesEventParentsToIncomingContext(t *testing.T) {
	recorder := setupRecordingTelemetry(t)
	repo := initTestRepo(t)

	sess := session.New(repo, "main", "test-model", session.SessionOptions{
		ReviewMode: session.ReviewModeFullScan,
	})
	a := NewAgent(Args{
		RepoDir:          repo,
		Template:         makeTemplateWithFullScan(),
		LLMClient:        scanTaskDoneClient{},
		Model:            "test-model",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "code_comment"}},
			{Type: "function", Function: llm.FunctionDef{Name: "task_done"}},
		},
		SkipPlan:       true,
		SkipDedup:      true,
		SkipSummary:    true,
		MaxConcurrency: 1,
		Session:        sess,
	})

	runCtx, runSpan := telemetry.StartSpan(context.Background(), "scan.run")
	if _, err := a.Run(runCtx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	runSpan.End()

	var runSpanID, enumerateSpanID trace.SpanID
	haveRun, haveEnumerate := false, false
	var noFiles []sdktrace.ReadOnlySpan
	for _, span := range recorder.Ended() {
		switch span.Name() {
		case "scan.run":
			runSpanID = span.SpanContext().SpanID()
			haveRun = true
		case "scan.enumerate":
			enumerateSpanID = span.SpanContext().SpanID()
			haveEnumerate = true
		case "event.scan.no.files":
			noFiles = append(noFiles, span)
		}
	}
	if !haveRun || !haveEnumerate {
		t.Fatal("expected scan.run and scan.enumerate spans to be exported")
	}
	if len(noFiles) == 0 {
		t.Fatal("expected an event.scan.no.files span on the empty-scan path")
	}
	for _, span := range noFiles {
		if span.Parent().SpanID() == enumerateSpanID {
			t.Errorf("event.scan.no.files parents to the ended scan.enumerate span (parent=%s); it must parent to the incoming context",
				span.Parent().SpanID())
		}
		if span.Parent().SpanID() != runSpanID {
			t.Errorf("event.scan.no.files has parent %s; it must parent to the incoming scan.run root (expected %s)",
				span.Parent().SpanID(), runSpanID)
		}
	}
}

type countingClient struct {
	llm.LLMClient
	calls atomic.Int64
}

func (client *countingClient) CompletionsWithCtx(ctx context.Context, request llm.ChatRequest) (*llm.ChatResponse, error) {
	client.calls.Add(1)
	return client.LLMClient.CompletionsWithCtx(ctx, request)
}

// Every request the model receives must appear in the trace, including the
// plan request that runs outside the tool loop.
func TestScanTracesEveryLLMRequest(t *testing.T) {
	recorder := setupRecordingTelemetry(t)
	repo := initTestRepo(t)
	writeFile(t, repo, "main.go", []byte("package main\n\nfunc main() {}\n"))
	gitCommit(t, repo, "init")

	tpl := makeTemplateWithFullScan()
	tpl.PlanTask = &template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "plan {{file_content}}"}}}
	client := &countingClient{LLMClient: scanTaskDoneClient{}}
	a := NewAgent(Args{
		RepoDir:          repo,
		Template:         tpl,
		LLMClient:        client,
		Model:            "test-model",
		CommentCollector: tool.NewCommentCollector(),
		Tools:            tool.NewRegistry(),
		MainToolDefs: []llm.ToolDef{
			{Type: "function", Function: llm.FunctionDef{Name: "code_comment"}},
			{Type: "function", Function: llm.FunctionDef{Name: "task_done"}},
		},
		SkipDedup:      true,
		SkipSummary:    true,
		MaxConcurrency: 1,
		Session: session.New(repo, "main", "test-model", session.SessionOptions{
			ReviewMode: session.ReviewModeFullScan,
		}),
	})
	if _, err := a.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}

	var llmSpans int64
	for _, span := range recorder.Ended() {
		if span.Name() == "llm.request" {
			llmSpans++
		}
	}
	if calls := client.calls.Load(); calls < 2 || llmSpans != calls {
		t.Fatalf("got %d llm.request spans for %d LLM requests (plan and main loop expected)", llmSpans, calls)
	}
}
