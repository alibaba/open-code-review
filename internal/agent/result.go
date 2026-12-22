// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
)

// Session returns the session history associated with this Agent.
func (a *Agent) Session() *session.SessionHistory {
	return a.session
}

// SessionID returns the current review's resumable session ID. It returns an
// empty string when the session file could not be created, so callers do not
// advertise a retry target that does not exist.
func (a *Agent) SessionID() string {
	if a == nil || a.session == nil || !a.session.HasPersistence() {
		return ""
	}
	return a.session.SessionID
}

// RunManifest returns the immutable coverage snapshot produced for this review,
// or nil when manifest construction failed. The scan path deliberately returns
// nil because scan is outside the v1 manifest scope.
func (a *Agent) RunManifest() *session.RunManifest {
	if a == nil || a.session == nil {
		return nil
	}
	return a.session.FinalManifest()
}

// ResumeInfo returns resume metadata for output. Nil means this was not a resume run.
func (a *Agent) ResumeInfo() *ResumeInfo {
	if a.resumeInfo == nil {
		return nil
	}
	info := *a.resumeInfo
	return &info
}

// FilesReviewed returns the number of dispatchable files included in this review.
func (a *Agent) FilesReviewed() int64 {
	return countDispatchable(a.diffs)
}

// Diffs returns the parsed diffs loaded by the agent.
func (a *Agent) Diffs() []model.Diff {
	return a.diffs
}

// FileGroups returns the semantic grouping result for JSON output.
func (a *Agent) FileGroups() []FileGroupInfo {
	if len(a.fileGroups) == 0 {
		return nil
	}
	result := make([]FileGroupInfo, len(a.fileGroups))
	for i, g := range a.fileGroups {
		files := make([]string, len(g.Diffs))
		for j, d := range g.Diffs {
			files[j] = d.NewPath
		}
		result[i] = FileGroupInfo{Label: g.Label, Files: files}
	}
	return result
}

// TotalTokensUsed returns PromptTokens + CompletionTokens across all LLM calls.
// For Anthropic, PromptTokens already includes cache read/write tokens.
func (a *Agent) TotalTokensUsed() int64 { return a.runner.TotalTokensUsed() }

// TotalInputTokens returns the accumulated input/prompt tokens from all LLM calls.
func (a *Agent) TotalInputTokens() int64 { return a.runner.TotalInputTokens() }

// TotalOutputTokens returns the accumulated completion tokens from all LLM calls.
func (a *Agent) TotalOutputTokens() int64 { return a.runner.TotalOutputTokens() }

// TotalCacheReadTokens returns the accumulated cache read tokens from all LLM calls.
func (a *Agent) TotalCacheReadTokens() int64 { return a.runner.TotalCacheReadTokens() }

// TotalCacheWriteTokens returns the accumulated cache write tokens from all LLM calls.
func (a *Agent) TotalCacheWriteTokens() int64 { return a.runner.TotalCacheWriteTokens() }

// ProjectSummary returns the markdown project-level summary. Always empty
// for the diff-review path; defined so *Agent satisfies the
// cmd/opencodereview.ResultProvider interface that scan.Agent also implements.
func (a *Agent) ProjectSummary() string { return "" }

// Warnings returns a copy of non-fatal warnings recorded during review.
func (a *Agent) Warnings() []AgentWarning { return a.runner.Warnings() }

// ToolCalls returns per-tool call counts accumulated during review.
func (a *Agent) ToolCalls() map[string]int64 { return a.runner.ToolCalls() }

// ToolFailures returns failed registered-tool calls accumulated during review.
func (a *Agent) ToolFailures() []llmloop.ToolFailureDetail { return a.runner.ToolFailures() }

// BudgetExceeded reports whether the aggregate token budget gate stopped
// dispatch before all files were reviewed. The run still returns the partial
// comments collected up to that point (and a nil error), so those results are
// published before the exit status is decided.
//
// This is a diagnostic signal, not a terminal state. The stop records a pending
// failure cause (not a run_failure), so the manifest attributes the undispatched
// items to failed(budget) and its coverage alone determines the terminal state:
// partial whenever anything was covered, failed when the cap left nothing
// covered. The CLI keeps a budget-only partial at exit 0. Exhausting a per-file
// token or tool-round budget does NOT set this flag — it is an item-level
// failed(budget) outcome instead.
func (a *Agent) BudgetExceeded() bool { return a.budgetExceeded.Load() }

// recordWarning adds a non-fatal warning to the agent's warning list.
func (a *Agent) recordWarning(warningType, file, message string) {
	a.runner.RecordWarning(warningType, file, message)
}
