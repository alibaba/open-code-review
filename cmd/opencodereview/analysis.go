// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alibaba/open-code-review/internal/agent"
	"github.com/alibaba/open-code-review/internal/behaviortask"
	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/pathutil"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/telemetry"
	"github.com/alibaba/open-code-review/internal/workflow"

	"go.opentelemetry.io/otel/attribute"
)

func validateAnalysisOptions(opts reviewOptions) error {
	if opts.analysisMaxTokensBudget < 0 {
		return fmt.Errorf("--analysis-max-tokens-budget must be a non-negative integer (0 means unlimited)")
	}
	if !opts.analysis {
		return nil
	}
	if opts.resume != "" || opts.preview {
		return fmt.Errorf("--analysis cannot be combined with --resume or --preview")
	}
	format := strings.ToLower(strings.TrimSpace(opts.outputFormat))
	if format != "text" && format != "json" {
		return fmt.Errorf("--analysis supports only --format text or json")
	}
	return nil
}

type analysisRequest struct {
	input                               behaviortask.Input
	endpoint                            llm.ResolvedEndpoint
	rawHolder                           *llm.RawHolder
	model, provider, language, reviewID string
	maxTokens                           int
	budget                              int64
	timeout                             time.Duration
}

func analysisInputForReview(cc *commonContext, opts reviewOptions, runtime *llmRuntime, reviewID string, resolution diff.InputResolution) analysisRequest {
	input := behaviortask.Input{RepoDir: cc.RepoDir, Mode: reviewModeFromOptions(opts), Resolution: resolution, GitRunner: cc.GitRunner}
	if cc.FileFilter != nil {
		input.ExcludePatterns = append([]string(nil), cc.FileFilter.Exclude...)
	}
	if opts.background != "" {
		input.Contexts = []behaviortask.Context{{ID: "background", Kind: "background", Source: "review background input", CollectedAt: time.Now().UTC().Format(time.RFC3339), Content: opts.background}}
	}
	return analysisRequest{
		input: input, endpoint: runtime.Endpoint, rawHolder: runtime.RawHolder, maxTokens: cc.Template.MaxTokens,
		model: runtime.Model, provider: runtime.Provider, language: runtime.RuntimeConfig.Language,
		reviewID: reviewID, budget: int64(opts.analysisMaxTokensBudget), timeout: time.Duration(opts.concurrentTaskTimeout) * time.Minute,
	}
}

type analysisExecution struct {
	runner     *behaviortask.Runner
	initialize func(context.Context) error
	execute    func(context.Context) (behaviortask.Result, error)
	directory  string
	artifacts  *behaviortask.Artifacts
	collector  *llm.RetryCollector
	timeout    time.Duration
	fallback   behaviortask.Result
}

func newAnalysisExecution(request analysisRequest) *analysisExecution {
	input := request.input
	execution := &analysisExecution{timeout: request.timeout,
		fallback: behaviortask.Result{
			SchemaVersion: behaviortask.SchemaVersion, SubmissionStatus: "not_submitted", StopReason: "preparation", Model: request.model,
			Comparison: input.Comparison(),
		},
	}
	execution.initialize = func(ctx context.Context) error {
		return execution.prepare(ctx, request)
	}
	execution.execute = func(ctx context.Context) (behaviortask.Result, error) {
		return execution.runner.Run(ctx)
	}
	return execution
}

func (execution *analysisExecution) prepare(ctx context.Context, request analysisRequest) error {
	if err := session.ValidateSessionID(request.reviewID); err != nil {
		return err
	}
	input := request.input
	parent, err := session.SessionsDir(input.RepoDir)
	if err != nil {
		return err
	}
	for ancestor := parent; ; ancestor = filepath.Dir(ancestor) {
		resolved, err := pathutil.CanonicalPath(ancestor)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if pathutil.WithinBase(input.RepoDir, resolved) {
			return behaviortask.ErrArtifactLocation
		}
		break
	}
	reportDir := filepath.Join(parent, request.reviewID)
	if _, err := os.Stat(reportDir + ".jsonl"); err != nil {
		return err
	}
	if err := os.Mkdir(reportDir, 0700); err != nil {
		return err
	}
	directory := filepath.Join(reportDir, "analysis")
	execution.artifacts, err = behaviortask.CreateArtifacts(input.RepoDir, directory)
	if err != nil {
		return err
	}
	execution.directory = directory
	execution.fallback.SessionID = request.reviewID
	if err := execution.artifacts.Save(execution.fallback, "started"); err != nil {
		return err
	}
	input, err = behaviortask.PrepareInput(ctx, input)
	if err != nil {
		return err
	}
	tpl, err := template.LoadBehaviorDefault()
	if err != nil {
		return err
	}
	tpl.MaxTokens = request.maxTokens
	execution.collector = llm.NewRetryCollector()
	client := llm.NewLLMClient(request.endpoint, execution.collector, request.rawHolder)
	execution.runner, err = behaviortask.NewRunner(ctx, behaviortask.Deps{LLMClient: client, Model: request.model, Language: request.language,
		Template: tpl, Artifacts: execution.artifacts, ReportID: request.reviewID, MaxTokensBudget: request.budget,
		NewRequestMeta: func(key string, taskType session.TaskType, requestNo int) llm.RequestMeta {
			return llm.RequestMeta{Provider: request.provider, Model: request.model, FilePath: key, TaskType: string(taskType), RequestNo: requestNo}
		},
	}, input)
	return err
}

func (execution *analysisExecution) run(ctx context.Context) (result behaviortask.Result, err error) {
	ctx, span := telemetry.StartSpan(ctx, "analysis.run")
	defer func() {
		status := result.ExecutionStatus(err)
		span.SetAttributes(attribute.String("analysis.status", status))
		var failure error
		switch {
		case err != nil:
			failure = errors.New(behaviortask.FailureSummary(err))
		case status == "failed":
			// The loop can stop without an error and without a submitted analysis.
			failure = fmt.Errorf("analysis did not submit a result (stop reason: %s)", result.StopReason)
		}
		telemetry.EndSpan(span, failure)
	}()
	if execution.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, execution.timeout)
		defer cancel()
	}
	if err := execution.initialize(ctx); err != nil {
		if execution.artifacts != nil {
			execution.fallback.Errors = []string{behaviortask.FailureSummary(err)}
			if writeErr := execution.artifacts.Save(execution.fallback, execution.fallback.ExecutionStatus(err)); writeErr != nil {
				err = errors.Join(err, behaviortask.ErrResultWrite, writeErr)
			}
		}
		return execution.fallback, err
	}
	return execution.execute(ctx)
}

func (execution *analysisExecution) report(outcome workflow.Outcome) *workflow.Report {
	report := workflow.NewReport(outcome.Analysis, outcome.AnalysisError, execution.directory)
	report.Elapsed = outcome.AnalysisElapsed.Round(time.Second).String()
	if execution.runner != nil {
		var err error
		report.RetryReport, err = execution.collector.Freeze(execution.runner.Session().SessionID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[ocr] warning: analysis retry report suppressed: %v\n", err)
		}
	}
	return report
}

type combinedResult struct {
	*agent.Agent
	report        *workflow.Report
	reviewErr     error
	reviewElapsed time.Duration
}

func reviewDuration(provider ResultProvider, start time.Time) time.Duration {
	if combined, ok := provider.(*combinedResult); ok {
		return combined.reviewElapsed
	}
	return time.Since(start)
}

type analysisOutput struct {
	Report       *workflow.Report
	ReviewStatus string
}

func (result *combinedResult) AnalysisOutput() *analysisOutput {
	status := "failed"
	if manifest := result.RunManifest(); manifest != nil {
		status = string(manifest.TerminalState)
	}
	if result.reviewErr != nil && (status == string(session.StateComplete) || status == string(session.StateSkipped)) {
		status = "partial"
	}
	return &analysisOutput{Report: result.report, ReviewStatus: status}
}

func analysisOutputOf(provider ResultProvider) *analysisOutput {
	if provider, ok := provider.(interface{ AnalysisOutput() *analysisOutput }); ok {
		return provider.AnalysisOutput()
	}
	return nil
}
