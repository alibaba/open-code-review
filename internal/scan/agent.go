// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/alibaba/open-code-review/internal/config/rules"
	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewplan"
	"github.com/alibaba/open-code-review/internal/reviewtask"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/stdout"
	"github.com/alibaba/open-code-review/internal/telemetry"
	"github.com/alibaba/open-code-review/internal/tool"
)

// changeFilesScanLiteral substitutes for the {{change_files}} placeholder.
// Full-scan has no "other changed files" concept; using a fixed sentinel is
// less misleading than leaving the placeholder empty.
const changeFilesScanLiteral = "(not applicable in full-scan mode)"

// Args bundles all dependencies needed for one scan session.
//
// Note: Template is the scan-specific template.ScanTemplate (loaded from
// scan_template.json), not the diff-review template.Template. The two are
// intentionally separate so review/scan prompts evolve independently.
//
// MaxFileSizeBytes overrides the default 2 MiB per-file size cap; it is
// usually populated from ScanTemplate.MaxFileSizeBytes via scan_cmd.
type Args struct {
	RepoDir               string
	Paths                 []string // empty = whole repo
	Template              template.ScanTemplate
	SystemRule            rules.Resolver
	FileFilter            *rules.FileFilter
	LLMClient             llm.LLMClient
	Tools                 *tool.Registry
	MainToolDefs          []llm.ToolDef
	CommentCollector      *tool.CommentCollector
	CommentWorkerPool     *reviewtask.CommentWorkerPool
	MaxConcurrency        int
	ConcurrentTaskTimeout int
	Model                 string
	EndpointSource        string
	Background            string
	GitRunner             *gitcmd.Runner
	Session               *session.SessionHistory
	// Resume is an optional read-only checkpoint index from a previous scan
	// session.
	Resume *session.ResumeState

	MaxFileSizeBytes int64
	// SkipPlan disables the PLAN_TASK pre-pass even when the template
	// defines one. Set via the --no-plan CLI flag.
	SkipPlan bool
	// SkipDedup disables the per-batch DEDUP_TASK even when the template
	// defines one. Set via the --no-dedup CLI flag.
	SkipDedup bool
	// SkipSummary disables the post-run PROJECT_SUMMARY_TASK even when the
	// template defines one. Set via the --no-summary CLI flag.
	SkipSummary bool
	// MaxTokensBudget, when > 0, caps total token usage (input+output, as
	// reported by the API). Once the running total exceeds it, no further
	// batches are dispatched. 0 = unlimited. Set via --max-tokens-budget
	// or ScanTemplate.MaxTokensBudget.
	MaxTokensBudget int64
}

// planEnabled / dedupEnabled / summaryEnabled report whether each optional
// phase will actually run: template must define it AND the corresponding
// --no-* flag must not be set. Used by both cost estimation and dispatch.
func (a *Agent) planEnabled() bool {
	return !a.args.SkipPlan && a.args.Template.PlanTask != nil && len(a.args.Template.PlanTask.Messages) > 0
}

func (a *Agent) planEnabledFor(it model.ScanItem) bool {
	if !a.planEnabled() || it.IsBinary || it.Content == "" {
		return false
	}
	threshold := a.args.Template.PlanModeLineThreshold
	return threshold <= 0 || it.LineCount >= threshold
}

func (a *Agent) dedupEnabled() bool {
	return !a.args.SkipDedup && a.args.Template.DedupTask != nil && len(a.args.Template.DedupTask.Messages) > 0
}

func (a *Agent) summaryEnabled() bool {
	return !a.args.SkipSummary && a.args.Template.ProjectSummaryTask != nil && len(a.args.Template.ProjectSummaryTask.Messages) > 0
}

// Agent orchestrates full-file code review. It delegates the per-file LLM
// tool-use loop to reviewtask.Runner and owns only scan-specific concerns
// (file enumeration, FULL_SCAN_TASK rendering, per-file filtering).
type Agent struct {
	tokenCounts    llm.TokenCounts
	args           Args
	items          []model.ScanItem
	currentDate    string
	session        *session.SessionHistory
	subtaskFailed  int64 // atomic
	runner         *reviewtask.Runner
	resumeInfo     *session.ResumeInfo
	byPath         map[string]scanEntry
	projectSummary string      // populated post-run by maybeRunProjectSummary
	budgetExceeded atomic.Bool // set when the aggregate token budget stops dispatch or an in-flight task
}

// ProjectSummary returns the markdown project-level summary produced after
// all batches finish. Empty when SkipSummary is set, PROJECT_SUMMARY_TASK
// is absent, no comments were collected, or the summary LLM call failed.
func (a *Agent) ProjectSummary() string { return a.projectSummary }

// NewAgent creates a scan Agent from the given args. The Session is
// auto-created (review_mode = full_scan) when not supplied.
func NewAgent(args Args) *Agent {
	return NewAgentWithContext(context.Background(), args)
}

// NewAgentWithContext is NewAgent with a caller context that bounds the
// session branch lookup.
func NewAgentWithContext(ctx context.Context, args Args) *Agent {
	if args.Tools == nil {
		args.Tools = tool.NewRegistry()
	}
	if args.CommentCollector == nil {
		args.CommentCollector = tool.NewCommentCollector()
	}
	if args.Session == nil {
		gitBranch := args.GitRunner.CurrentBranch(ctx, args.RepoDir)
		args.Session = session.New(args.RepoDir, gitBranch, args.Model, session.SessionOptions{
			ReviewMode:  session.ReviewModeFullScan,
			ScanPaths:   args.Paths,
			ResumedFrom: resumedFromSession(args.Resume),
			LLMSource:   args.EndpointSource,
		})
	}
	a := &Agent{
		args:    args,
		session: args.Session,
	}
	a.runner = reviewtask.NewRunner(reviewtask.Deps{
		LLMClient:         args.LLMClient,
		Model:             args.Model,
		Template:          toLoopTemplate(args.Template),
		Tools:             args.Tools,
		MainToolDefs:      args.MainToolDefs,
		CommentCollector:  args.CommentCollector,
		CommentWorkerPool: args.CommentWorkerPool,
		Session:           args.Session,
		// DiffLookup returns a synthetic Diff so the code_comment tool's
		// line-number resolver (resolveFromFileContent) can match against
		// the full file content of the scanned file.
		DiffLookup:      a.lookupDiff,
		MaxTokensBudget: args.MaxTokensBudget,
		// NewRequestMeta is deliberately left nil. The retry report describes
		// ocr review; scan shares this Runner, and a nil factory is what keeps
		// scan's requests out of the report. See llmloop.Deps.NewRequestMeta.
	})
	return a
}

// toLoopTemplate maps the scan-specific ScanTemplate onto the subset of
// fields reviewtask.Runner reads from template.Template. The adapter only needs
// MaxTokens / MaxToolRequestTimes / MemoryCompressionTask / ReLocationTask,
// so we leave the diff-only fields (MainTask / PlanTask / ReviewFilterTask)
// at their zero values.
func toLoopTemplate(s template.ScanTemplate) template.Template {
	return template.Template{
		MemoryCompressionTask: s.MemoryCompressionTask,
		MaxTokens:             s.MaxTokens,
		MaxCompletionTokens:   s.CompletionTokenLimit(),
		MaxToolRequestTimes:   s.MaxToolRequestTimes,
		ReLocationTask:        s.ReLocationTask,
	}
}

// Session returns the session history associated with this Agent.
func (a *Agent) Session() *session.SessionHistory { return a.session }

// SessionID returns the current scan's persisted session ID. It returns an empty
// string when no session file exists.
func (a *Agent) SessionID() string {
	if a == nil || a.session == nil || !a.session.HasPersistence() {
		return ""
	}
	return a.session.SessionID
}

// RunManifest returns nil because scan is intentionally outside the v1 run
// manifest scope. It exists so review and scan can share the output pipeline
// without synthesizing a manifest for scan.
func (a *Agent) RunManifest() *session.RunManifest { return nil }

// ResumeInfo returns resume metadata for output. Nil means this was not a resume run.
func (a *Agent) ResumeInfo() *session.ResumeInfo {
	if a.resumeInfo == nil {
		return nil
	}
	info := *a.resumeInfo
	return &info
}

// FilesReviewed returns the number of items included in this scan.
func (a *Agent) FilesReviewed() int64 { return int64(len(a.items)) }

// Diffs returns the scanned items adapted to model.Diff form so callers
// (e.g. cmd/opencodereview's outputJSON / ResolveLineNumbers) can treat
// both review and scan results uniformly.
func (a *Agent) Diffs() []model.Diff {
	out := make([]model.Diff, len(a.items))
	for i := range a.items {
		out[i] = *a.items[i].AsDiff()
	}
	return out
}

// TotalTokensUsed / TotalInputTokens / ... delegate to the underlying runner.
func (a *Agent) TotalTokensUsed() int64      { return a.runner.TotalTokensUsed() }
func (a *Agent) TotalInputTokens() int64     { return a.runner.TotalInputTokens() }
func (a *Agent) TotalOutputTokens() int64    { return a.runner.TotalOutputTokens() }
func (a *Agent) TotalCacheReadTokens() int64 { return a.runner.TotalCacheReadTokens() }
func (a *Agent) TotalCacheWriteTokens() int64 {
	return a.runner.TotalCacheWriteTokens()
}

// Warnings returns the warnings recorded by the LLM runner.
func (a *Agent) Warnings() []llmloop.AgentWarning { return a.runner.Warnings() }

// ToolCalls returns per-tool call counts accumulated during scan.
func (a *Agent) ToolCalls() map[string]int64 { return a.runner.ToolCalls() }

// ToolFailures returns failed registered-tool calls accumulated during scan.
func (a *Agent) ToolFailures() []llmloop.ToolFailureDetail { return a.runner.ToolFailures() }

// BudgetExceeded reports whether the aggregate token budget gate stopped
// dispatch before every file was reviewed. Diagnostic only: scan still returns
// its partial comments and a nil error, and the value reaches output solely as
// summary.budget_exceeded. Per-file MaxToolRequestTimes exhaustion does NOT set
// it — that is an item-level outcome, not a run-level budget stop.
func (a *Agent) BudgetExceeded() bool { return a.budgetExceeded.Load() }

func (a *Agent) recordWarning(warningType, file, message string) {
	a.runner.RecordWarning(warningType, file, message)
}

// Run executes the full-scan pipeline: enumerate → filter → token-filter →
// dispatch one subtask per file → collect comments.
func (a *Agent) Run(ctx context.Context) ([]model.LlmComment, error) {
	defer a.session.CloseUnfinished()
	if len(a.args.Template.MainTask.Messages) == 0 {
		return nil, fmt.Errorf("scan template MAIN_TASK is missing or empty")
	}

	// Base prompt-cache affinity key for any LLM request in this run that a
	// task doesn't re-scope. Each task conversation (plan, per-file main
	// loop, dedup, summary) refines it with llm.SessionTaskKey where it
	// starts, so affinity keys stay per-conversation — the granularity
	// provider prompt caches actually reuse prefixes at.
	ctx = llm.ContextWithSessionKey(ctx, a.SessionID())
	ctx = telemetry.WithTaskType(ctx, telemetry.TaskTypeScan)

	// Keep later scan work under the incoming parent, not the short-lived enumeration span.
	enumerateCtx, scanSpan := telemetry.StartSpan(ctx, "scan.enumerate")
	provider := NewProvider(a.args.RepoDir, a.args.Paths, a.args.GitRunner, a.args.MaxFileSizeBytes)
	items, err := provider.Enumerate(enumerateCtx)
	if err != nil {
		scanSpan.End()
		return nil, fmt.Errorf("enumerate files: %w", err)
	}
	telemetry.SetAttr(scanSpan, "files.enumerated", len(items))
	scanSpan.End()

	a.items = items
	a.args.Tools.Freeze()

	totalDiscovered := len(a.items)
	a.tokenCounts = make(llm.TokenCounts)
	defer func() { a.tokenCounts = nil }()
	decisions := a.selectScanItems(a.items)
	a.logSelection(decisions)
	a.items = selectedScanItems(decisions)

	reviewable := len(a.items)
	fmt.Fprintf(stdout.Writer(), "[ocr] full-scan: %d file(s) discovered, reviewing %d in %s\n",
		totalDiscovered, reviewable, a.args.RepoDir)

	if reviewable == 0 {
		fmt.Fprintln(stdout.Writer(), "[ocr] No reviewable files. Skipping scan.")
		telemetry.Event(ctx, "scan.no.files")
		return []model.LlmComment{}, reviewtask.FinishSession(a.session, nil)
	}

	// Pre-run cost projection so users aren't surprised by a large scan.
	est := estimateCost(a.tokenCounts, a.items, a.planEnabledFor, a.dedupEnabled(), a.summaryEnabled())
	fmt.Fprintf(stdout.Writer(), "[ocr] estimated cost: %s\n", est)
	if a.args.MaxTokensBudget > 0 {
		fmt.Fprintf(stdout.Writer(), "[ocr] token budget: %s (dispatch stops once exceeded)\n", reviewplan.HumanTokens(a.args.MaxTokensBudget))
		if est.TotalTokens > a.args.MaxTokensBudget {
			fmt.Fprintf(stdout.Writer(), "[ocr] WARNING: estimate (%s) exceeds budget (%s); scan will stop partway\n",
				reviewplan.HumanTokens(est.TotalTokens), reviewplan.HumanTokens(a.args.MaxTokensBudget))
		}
	}

	a.currentDate = time.Now().Format("2006-01-02 15:04")
	telemetry.Event(ctx, "scan.started",
		telemetry.AnyToAttr("file.count", totalDiscovered),
		telemetry.AnyToAttr("review.count", reviewable),
		telemetry.AnyToAttr("est.total.tokens", est.TotalTokens),
		telemetry.AnyToAttr("repo.dir", a.args.RepoDir))
	telemetry.RecordFilesReviewed(ctx, int64(reviewable))

	comments, err := a.dispatchSubtasks(ctx)
	if len(comments) > 0 {
		telemetry.RecordCommentsGenerated(ctx, int64(len(comments)))
	}

	// Project-level summary runs after all batches; never blocks return.
	a.maybeRunProjectSummary(ctx, comments)

	// Join background memory compression before anything finalizes the session.
	// Those jobs are cancelled rather than awaited when a conversation ends, so
	// their LLM request can still be in flight here; joining them ensures no
	// background goroutine is left leaking or writing to a finalized session.
	a.runner.WaitBackground()

	return comments, reviewtask.FinishSession(a.session, err)
}
