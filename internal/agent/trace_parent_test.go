// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/telemetry"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

// initTraceParentRepo builds a two-commit git repository so the range diff
// provider has real work for diff.parse.
func initTraceParentRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-b", "main")
	run("config", "user.email", "trace@example.com")
	run("config", "user.name", "Trace Test")
	if err := os.WriteFile(filepath.Join(dir, "alpha.go"), []byte("package main\n\nfunc one() int { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-m", "base")
	run("checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(dir, "alpha.go"), []byte("package main\n\nfunc one() int { return 2 }\n\nfunc two() int { return 3 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-m", "change")
	return dir
}

// setupRecordingTelemetry enables telemetry through the public Init entrypoint,
// then redirects the global tracer provider to an in-process span recorder so
// exported spans can be asserted without any exporter I/O.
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

func TestSkippedTelemetrySeparatesSnapshotAndTokenLimits(t *testing.T) {
	recorder := setupRecordingTelemetry(t)
	repo := initPreviewRepo(t)
	path := filepath.Join(repo, "oversize.go")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, model.MaxUntrackedFileBytes+1); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "empty.go"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(capturedArgs(t, Args{RepoDir: repo})).Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	values := skippedReviewAttributes(t, recorder)
	if values["reason"] != string(model.ExcludeSnapshotSize) || values["too_large.count"] != "0" ||
		values["not_captured.count"] != "1" || values["unchanged.count"] != "1" {
		t.Fatalf("unexpected skip attributes: %v", values)
	}
}

func skippedReviewAttributes(t *testing.T, recorder *tracetest.SpanRecorder) map[string]string {
	t.Helper()
	var values map[string]string
	for _, span := range recorder.Ended() {
		switch span.Name() {
		case "event.review.started", "event.no.files.changed":
			t.Errorf("unexpected %s", span.Name())
		case "event.review.skipped":
			if values != nil {
				t.Fatal("duplicate review.skipped event")
			}
			values = make(map[string]string)
			for _, attr := range span.Attributes() {
				values[string(attr.Key)] = attr.Value.Emit()
			}
		}
	}
	if values == nil {
		t.Fatal("missing review.skipped event")
	}
	return values
}

func TestContextOnlyReviewSkipsWithoutStarting(t *testing.T) {
	for _, tc := range []struct {
		reason    ExcludeReason
		files     int
		unchanged string
	}{
		{ExcludeUnchanged, 3, "3"},
		{ExcludeDeleted, 1, "0"},
	} {
		t.Run(string(tc.reason), func(t *testing.T) {
			recorder := setupRecordingTelemetry(t)
			repo := initPreviewRepo(t)
			if tc.reason == ExcludeDeleted {
				gitIn(t, repo, "rm", "gone.go")
			} else {
				commitIn(t, repo, "run.sh", "echo hi\n", "add script")
				gitIn(t, repo, "mv", "gone.go", "moved.go")
				gitIn(t, repo, "update-index", "--chmod=+x", "run.sh")
				if err := os.WriteFile(filepath.Join(repo, "empty.go"), nil, 0600); err != nil {
					t.Fatal(err)
				}
				gitIn(t, repo, "add", "empty.go")
			}
			gitIn(t, repo, "commit", "-m", "context only")
			spy := &promptSpy{}
			args := Args{
				RepoDir: repo, Commit: "HEAD", LLMClient: spy,
				Template: budgetAgentTestTemplate(), MaxTokensBudget: 100000,
			}
			if tc.reason == ExcludeUnchanged {
				// Older sessions could select files that now serve only as context.
				args.Resume = &session.ResumeState{SessionID: "parent", Manifest: &session.RunManifest{RunID: "parent"}}
			}
			a := New(args)
			if _, err := a.Run(t.Context()); err != nil {
				t.Fatal(err)
			}
			m := a.RunManifest()
			if m == nil || m.TerminalState != session.StateSkipped || len(m.Coverage.Selected) != 0 || len(m.Coverage.Excluded) != tc.files {
				t.Fatalf("expected a skipped manifest with %d exclusions: %+v", tc.files, m)
			}
			if len(spy.prompts) != 0 || len(a.Diffs()) != tc.files || estimateDiffCost(nil, a.Diffs()).TotalTokens != 0 {
				t.Fatalf("expected context only, got %d requests for %+v", len(spy.prompts), a.Diffs())
			}
			if args.Resume != nil {
				info := a.ResumeInfo()
				if info == nil || info.ResumedFrom != args.Resume.SessionID || info.ReusedFiles != 0 || info.RerunFiles != 0 {
					t.Errorf("unexpected resume counts: %+v", info)
				}
			}
			values := skippedReviewAttributes(t, recorder)
			if values["reason"] != string(tc.reason) || values["unchanged.count"] != tc.unchanged {
				t.Errorf("unexpected skip attributes: %v", values)
			}
		})
	}
}

func newTraceParentAgent(t *testing.T, client llm.LLMClient) *Agent {
	t.Helper()
	repoDir := initTraceParentRepo(t)
	setTestHome(t, t.TempDir())

	sh := session.New(repoDir, "feature", "fake", session.SessionOptions{
		ReviewMode: session.ReviewModeRange,
		DiffFrom:   "main",
		DiffTo:     "feature",
		Operation:  session.OperationReview,
	})
	t.Cleanup(func() { _ = sh.Finalize() })

	a := New(Args{
		RepoDir:    repoDir,
		From:       "main",
		To:         "feature",
		ReviewMode: session.ReviewModeRange,
		LLMClient:  client,
		Model:      "fake",
		Session:    sh,
		Template: template.Template{
			MaxTokens:           100000,
			MaxToolRequestTimes: 5,
			MainTask: template.LlmConversation{
				Messages: []template.ChatMessage{{Role: "user", Content: "Review {{diffs}}"}},
			},
		},
		MainToolDefs: []llm.ToolDef{{
			Type: "function",
			Function: llm.FunctionDef{
				Name:        "task_done",
				Description: "finish the review",
			},
		}},
	})
	a.currentDate = "2026-07-26 12:00"
	return a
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
func TestReviewRunLabelsItsWorkAsReview(t *testing.T) {
	probe := &taskTypeProbe{LLMClient: manifestFlowClient{}}
	if _, err := newTraceParentAgent(t, probe).Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(probe.seen) == 0 {
		t.Fatal("expected the review to make LLM requests")
	}
	for _, taskType := range probe.seen {
		if taskType != telemetry.TaskTypeReview {
			t.Fatalf("review work carries task types %v, want only %q", probe.seen, telemetry.TaskTypeReview)
		}
	}
}

func TestRunPipelineSpansDoNotParentToDiffParse(t *testing.T) {
	recorder := setupRecordingTelemetry(t)
	a := newTraceParentAgent(t, manifestFlowClient{})

	// Mirror the review command's root span.
	runCtx, runSpan := telemetry.StartSpan(context.Background(), "review.run")
	if _, err := a.Run(runCtx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	runSpan.End()

	var diffParseID trace.SpanID
	haveParse := false
	var runSpanID trace.SpanID
	haveRun := false
	var pipeline []sdktrace.ReadOnlySpan
	for _, span := range recorder.Ended() {
		name := span.Name()
		switch {
		case name == "diff.parse":
			diffParseID = span.SpanContext().SpanID()
			haveParse = true
		case name == "review.run":
			runSpanID = span.SpanContext().SpanID()
			haveRun = true
		case strings.HasPrefix(name, "subtask.execute.group."),
			name == "main.loop",
			name == "review_filter.execute",
			name == "plan.execute":
			pipeline = append(pipeline, span)
		}
	}
	if !haveParse {
		t.Fatal("expected a diff.parse span to be exported")
	}
	if !haveRun {
		t.Fatal("expected a review.run span to be exported")
	}
	if len(pipeline) == 0 {
		t.Fatal("expected review pipeline spans (subtask.execute.group.*, main.loop, ...) to be exported")
	}
	// The group subtasks parent directly to the review.run root; main.loop and
	// review_filter.execute run inside their group's subtask span. Both shapes
	// must stay rooted in review.run (transitively), never in the ended
	// diff.parse span.
	rooted := map[string]bool{runSpanID.String(): true}
	for _, span := range recorder.Ended() {
		if strings.HasPrefix(span.Name(), "subtask.execute.group.") &&
			span.Parent().SpanID() == runSpanID {
			rooted[span.SpanContext().SpanID().String()] = true
		}
	}
	for _, span := range pipeline {
		if span.Parent().SpanID() == diffParseID {
			t.Errorf("%s parents to the ended diff.parse span (parent=%s); the review pipeline must not inherit the parse span's context",
				span.Name(), span.Parent().SpanID())
		}
		if !rooted[span.Parent().SpanID().String()] {
			t.Errorf("%s has parent %s; the review pipeline must stay rooted in the review.run span (rooted=%v)",
				span.Name(), span.Parent().SpanID(), rooted)
		}
	}
}

type panickingClient struct{}

func (panickingClient) CompletionsWithCtx(context.Context, llm.ChatRequest) (*llm.ChatResponse, error) {
	panic("provider fixture")
}

func TestGroupingPanicStillEndsItsLLMSpan(t *testing.T) {
	recorder := setupRecordingTelemetry(t)
	task := &template.LlmConversation{Messages: []template.ChatMessage{{Role: "user", Content: "{{file_list}}"}}}
	_, _, err := callGroupingLLM(context.Background(), []model.Diff{{NewPath: "a.go"}}, panickingClient{}, "fake", template.Template{GroupingTask: task, MaxTokens: 4096}, 0, nil, groupingHints{})
	if err == nil || !strings.Contains(err.Error(), "panicked") {
		t.Fatalf("expected the panic to become an error, got %v", err)
	}
	var statuses []string
	for _, span := range recorder.Ended() {
		if span.Name() != "llm.request" {
			continue
		}
		for _, attribute := range span.Attributes() {
			if attribute.Key == "llm.status" {
				statuses = append(statuses, attribute.Value.AsString())
			}
		}
	}
	if len(statuses) != 1 || statuses[0] != "error" {
		t.Fatalf("a panicking grouping request must end one llm.request span as an error, got %v", statuses)
	}
}
