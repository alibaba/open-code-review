// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package verifytask

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/alibaba/open-code-review/internal/codescope"
	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/config/toolsconfig"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

type ToolRecorder interface {
	RecordToolCall(name string) int64
	RecordToolFailure(number int64, name, taskKey, message string, rec *session.TaskRecord, arguments string, duration time.Duration)
}

type Deps struct {
	LLMClient        llm.LLMClient
	Model            string
	Session          *session.SessionHistory
	NewRequestMeta   func(string, session.TaskType, int) llm.RequestMeta
	MaxTokensBudget  int64
	MaxContextTokens int
	ToolRecorder     ToolRecorder
}

type Runner struct {
	store        *ledger
	tools        *codescope.Tools
	loop         *llmloop.Runner
	toolRecorder ToolRecorder
	messages     []llm.Message
	promptLimit  int
	started      atomic.Bool
	finished     bool
}

func NewRunner(deps Deps, input Input) (*Runner, error) {
	tpl, err := template.LoadVerifyForComparison(input.Comparison.modeName())
	if err != nil {
		return nil, err
	}
	return newRunner(deps, input, tpl)
}

func newRunner(deps Deps, input Input, tpl *template.VerifyTemplate) (*Runner, error) {
	comparison := input.Comparison
	candidates, err := newCandidates(input.Comments)
	if err != nil {
		return nil, err
	}
	contextLimit := tpl.MaxTokens
	if deps.MaxContextTokens > 0 {
		contextLimit = deps.MaxContextTokens
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("verify requires review candidates")
	}
	if deps.LLMClient == nil || deps.Model == "" || deps.Session == nil {
		return nil, fmt.Errorf("verify requires the review client, model and session")
	}
	if comparison.tools == nil {
		return nil, fmt.Errorf("verify requires a prepared comparison")
	}
	runner := &Runner{tools: comparison.tools, store: newLedger(candidates)}
	catalog, err := toolsconfig.LoadDefault()
	if err != nil {
		return nil, err
	}
	definitions, err := toolsconfig.Resolve(catalog, tpl.MainTask.Tools)
	if err != nil {
		return nil, err
	}
	withSides := toolsconfig.WithComparisonSides
	if comparison.Mode == tool.ModeWorkspace {
		withSides = toolsconfig.WithSnapshotSides
	}
	definitions, err = withSides(definitions)
	if err != nil {
		return nil, err
	}
	finalTools, err := toolsconfig.Resolve(catalog, tpl.FinalRound.Tools)
	if err != nil {
		return nil, err
	}
	toolJSON, err := json.Marshal(definitions)
	if err != nil {
		return nil, err
	}
	runner.promptLimit = llmloop.PromptTokenLimit(contextLimit) - llm.CountTokens(string(toolJSON))
	runner.messages, err = openingMessages(tpl.MainTask, comparison, input.Background, candidates, runner.promptLimit)
	if err != nil {
		return nil, err
	}
	var final []llm.Message
	for _, msg := range tpl.FinalRound.Messages {
		final = append(final, llm.NewTextMessage(msg.Role, msg.Content))
	}
	var compression []llmloop.MessageTemplate
	for _, msg := range tpl.MemoryCompressionTask.Messages {
		compression = append(compression, llmloop.MessageTemplate{Role: msg.Role, Content: msg.Content})
	}
	runner.loop = llmloop.NewRunner(llmloop.Deps{
		LLMClient: deps.LLMClient, Model: deps.Model, Session: deps.Session,
		NewRequestMeta: deps.NewRequestMeta, MaxTokensBudget: deps.MaxTokensBudget,
	}, llmloop.Task{
		MainTaskType: session.VerifyTask, ToolDefs: definitions, ExecuteTool: runner.executeTool,
		MaxRounds: tpl.MaxToolRequestTimes, MaxContextTokens: contextLimit, MaxCompletionTokens: tpl.MaxCompletionTokens,
		EmptyResponseMessage: "Read the code or call submit_verdicts.",
		StopAtTokenBudget:    true,
		Compression:          llmloop.CompressionPolicy{Messages: compression, SummaryTemplate: "\n\n<verification_summary>\n{{summary}}\n</verification_summary>", IncludeToolCalls: true},
		Grace:                llmloop.GracePolicy{Tools: finalTools, Messages: final, ReportErrors: true},
	})
	runner.toolRecorder = deps.ToolRecorder
	if runner.toolRecorder == nil {
		runner.toolRecorder = runner.loop
	}
	return runner, nil
}

func openingMessages(task template.LlmConversation, comparison Comparison, background string, candidates []candidate, limit int) ([]llm.Message, error) {
	if strings.TrimSpace(background) == "" {
		background = ""
	}
	old, newSide := comparison.Resolution.ResolvedBase, comparison.Resolution.ResolvedHead
	if comparison.Resolution.BaseIsEmpty {
		old = "empty tree"
	}
	if comparison.Snapshot != nil {
		newSide = comparison.Snapshot.Head
	}
	var replacements []string
	for key, value := range map[string]any{
		"{{comparison_manifest}}": map[string]string{"old": old, "new": newSide},
		"{{background_context}}":  background,
		"{{candidates}}":          candidates,
	} {
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		replacements = append(replacements, key, string(encoded))
	}
	changes := comparison.Inventory
	ordered := prioritizeChanges(changes, candidates)
	render := func(count int) ([]llm.Message, error) {
		inventory, err := json.Marshal(changeInventory{Total: len(changes), Omitted: len(changes) - count, Files: ordered[:count]})
		if err != nil {
			return nil, err
		}
		replacer := strings.NewReplacer(append(replacements, "{{change_inventory}}", string(inventory))...)
		return []llm.Message{
			llm.NewTextMessage("system", task.Messages[0].Content),
			llm.NewTextMessage("user", replacer.Replace(task.Messages[1].Content)),
		}, nil
	}
	messages, err := render(len(ordered))
	if err != nil || len(ordered) == 0 || llmloop.CountMessagesTokens(messages) < limit {
		return messages, err
	}
	low, high := 0, len(ordered)-1
	for low < high {
		count := low + (high-low+1)/2
		messages, err := render(count)
		if err != nil {
			return nil, err
		}
		if llmloop.CountMessagesTokens(messages) < limit {
			low = count
		} else {
			high = count - 1
		}
	}
	return render(low)
}

func (runner *Runner) Usage() *llm.UsageInfo {
	return &llm.UsageInfo{
		PromptTokens: runner.loop.TotalInputTokens(), CompletionTokens: runner.loop.TotalOutputTokens(), TotalTokens: runner.loop.TotalTokensUsed(),
		CacheReadTokens: runner.loop.TotalCacheReadTokens(), CacheWriteTokens: runner.loop.TotalCacheWriteTokens(),
	}
}

func (runner *Runner) Run(ctx context.Context) (map[int]Decision, error) {
	if runner.started.Swap(true) {
		return nil, fmt.Errorf("a verify runner can run only once")
	}
	if llmloop.CountMessagesTokens(runner.messages) >= runner.promptLimit {
		return nil, fmt.Errorf("verification input exceeds the context limit even with the changed-file inventory omitted")
	}
	result, err := runner.loop.Run(ctx, runner.messages, "__verify__")
	runner.loop.WaitBackground()
	switch {
	case ctx.Err() != nil:
		err = ctx.Err()
	case errors.Is(err, llm.ErrRequestTimeout):
		err = errors.New("verification request timed out")
	case llm.ProviderHTTPStatus(err) != 0:
		err = fmt.Errorf("verification provider returned HTTP %d", llm.ProviderHTTPStatus(err))
	case err != nil:
		err = errors.New("verification did not complete; see the session trace")
	case !result.Completed || !runner.finished:
		err = errors.New(result.StopReason.Reason())
	}
	return runner.store.decisions(), err
}

func (runner *Runner) executeTool(ctx context.Context, taskKey string, call llm.ToolCall, rec *session.TaskRecord, _ string) llmloop.ToolOutcome {
	if runner.finished {
		return llmloop.ToolOutcome{Action: llmloop.Complete, Content: "Already completed."}
	}
	name, arguments := call.Function.Name, call.Function.Arguments
	if name != "submit_verdicts" && !runner.tools.Supports(name) {
		return llmloop.ToolOutcome{Content: tool.NotAvailableMsg}
	}
	number := runner.toolRecorder.RecordToolCall(name)
	started := time.Now()
	var out llmloop.ToolOutcome
	var err error
	if name == "submit_verdicts" {
		var batch struct {
			Verdicts []Verdict `json:"verdicts"`
		}
		err = json.Unmarshal([]byte(arguments), &batch)
		if err == nil {
			runner.finished, err = runner.store.submit(batch.Verdicts)
		}
		switch {
		case err != nil:
			out.Content = "Invalid submission: " + err.Error()
		case runner.finished:
			out = llmloop.ToolOutcome{Action: llmloop.Complete, Content: "All verdicts accepted."}
		default:
			out.Content = fmt.Sprintf("Accepted; %d/%d IDs submitted.", len(runner.store.verdicts), len(runner.store.candidates))
		}
	} else {
		var args map[string]any
		err = json.Unmarshal([]byte(arguments), &args)
		if err == nil {
			var result codescope.Result
			result, err = runner.tools.Execute(ctx, name, args)
			out.Content = result.Content
			if result.HasExcerpts {
				out.Content += "\nNote: " + tool.SearchExcerptHint
			}
			if result.Truncated {
				out.Content += "\nNote: Showing the first 100 files. Narrow query_name to see more."
			}
		}
		if err != nil {
			out.Content = "Error: " + err.Error()
		}
	}
	if err != nil {
		runner.toolRecorder.RecordToolFailure(number, name, taskKey, out.Content, rec, arguments, time.Since(started))
	} else {
		rec.AddToolResult(name, arguments, out.Content)
	}
	return out
}
