// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewtask

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/telemetry"
	"github.com/alibaba/open-code-review/internal/tool"
)

type reviewTargetsKey struct{}

// WithReviewTargets scopes comment submission and cross-file relocation to one
// review group. Its session key is not a path list: paths may contain commas.
func WithReviewTargets(ctx context.Context, targets []model.Diff) context.Context {
	return context.WithValue(ctx, reviewTargetsKey{}, targets)
}

func (r *Runner) ownedComments(comments []model.LlmComment, targets []model.Diff) []model.LlmComment {
	owns := func(path string) bool {
		return slices.ContainsFunc(targets, func(d model.Diff) bool { return d.NewPath == path })
	}
	owned := comments[:0]
	for _, cm := range comments {
		switch {
		case owns(cm.Path):
		case cm.Path == "":
			if _, ok := diff.RelocateAcrossFiles(&cm, targets); !ok {
				continue
			}
		case r.deps.DiffLookup != nil:
			d := r.deps.DiffLookup(cm.Path)
			if d == nil || !d.IsRenamed || d.OldPath != cm.Path || !owns(d.NewPath) {
				continue
			}
			cm.Path = d.NewPath
		default:
			continue
		}
		owned = append(owned, cm)
	}
	return owned
}

// TaskDoneCheckpoint interprets the raw task_done arguments for both execution
// and session replay, including recovery of JSON followed by model prose.
func TaskDoneCheckpoint(arguments string) tool.TaskCheckpoint {
	args, err := parseToolArgs(arguments)
	if err != nil {
		return tool.Of(fmt.Sprintf("Error parsing tool arguments for %s: %v", tool.TaskDone.Name(), err))
	}
	rawState, hasState := args["state"]
	if !hasState {
		return tool.Complete()
	}
	state, ok := rawState.(string)
	if !ok {
		return tool.Of("Error: task_done state must be DONE or FAILED.")
	}
	switch state {
	case "DONE":
		return tool.Complete()
	case "FAILED":
		return tool.Fail("task_done reported FAILED")
	default:
		return tool.Of(fmt.Sprintf("Error: invalid task_done state %q; expected DONE or FAILED.", state))
	}
}

// executeToolCall dispatches a single tool call from the LLM response and
// records the result in session history. code_comment handling includes
// optional async dispatch through CommentWorkerPool plus line-number
// resolution / re-location.
//
// taskKey is the calling subtask's key (see RunMainTask). It labels the
// session/telemetry records and the worker-pool submission, and stands in as a
// code_comment's path when the model omitted one.
func (r *Runner) executeToolCall(ctx context.Context, taskKey string, call llm.ToolCall, rec *session.TaskRecord, thinking string) tool.TaskCheckpoint {
	t := tool.OfName(call.Function.Name)

	if t == tool.TaskDone {
		return TaskDoneCheckpoint(call.Function.Arguments)
	}

	toolName := call.Function.Name
	p, found := r.deps.Tools.Get(toolName)
	if !found {
		return r.toolFailureResult(taskKey, toolName, tool.NotAvailableMsg)
	}

	toolCallNumber := r.RecordToolCall(toolName)
	callStarted := time.Now()

	args, err := parseToolArgs(call.Function.Arguments)
	if err != nil {
		errMsg := fmt.Sprintf("Error parsing tool arguments for %s: %v", toolName, err)
		telemetry.PrintToolCallStarted(toolName, nil)
		telemetry.PrintToolCallError(toolName, fmt.Errorf("%s", errMsg))
		r.RecordToolFailure(toolCallNumber, toolName, taskKey, errMsg,
			rec, call.Function.Arguments, time.Since(callStarted))
		return r.toolFailureResult(taskKey, toolName, errMsg)
	}

	startTime := time.Now()

	if t == tool.CodeComment {
		telemetry.PrintToolCallStarted(t.Name(), args)
		_, toolSpan := telemetry.StartToolSpan(ctx, t.Name())

		targets, scoped := ctx.Value(reviewTargetsKey{}).([]model.Diff)
		batch, errMsg := tool.ParseCommentBatch(args, taskKey, len(targets) > 1)
		comments := batch.Comments
		if batch.Repair != nil && batch.Repair.WrappedSingle && !isUnambiguousFlatComment(call.Function.Arguments) {
			errMsg = "Error: submit a single JSON object with a 'comments' array. Use unique field names in each finding."
		} else if batch.Repair != nil {
			// The model sees a plain success, so this warning is the only record
			// that its `comments` violated the array schema — without it the
			// repair would absorb an unbounded number of them unobserved.
			r.RecordWarning("comment_args_repaired", taskKey, batch.Repair.Message())
		}
		// Report failure so the model can retry instead of assuming its findings were saved.
		if errMsg == "" && len(comments) == 0 {
			errMsg = tool.CommentNoneUsableMsg
		}
		result := tool.CommentSucceed
		if scoped && errMsg == "" {
			original := len(comments) + batch.InvalidPaths
			comments = r.ownedComments(comments, targets)
			const outside = "Comments with invalid paths or paths outside this group's review files were not saved."
			if len(comments) == 0 {
				errMsg = "Error: " + outside
			} else if len(comments) != original {
				result += " " + outside
				r.RecordWarning("comment_outside_group", taskKey, outside)
			}
		}
		if errMsg != "" {
			dur := time.Since(startTime)
			toolErr := fmt.Errorf("%s", errMsg)
			telemetry.RecordToolResult(toolSpan, t.Name(), dur.Milliseconds(), toolErr)
			toolSpan.End()
			telemetry.RecordToolCall(ctx, t.Name(), dur, false)
			r.RecordToolFailure(toolCallNumber, toolName, taskKey, errMsg,
				rec, call.Function.Arguments, dur)
			telemetry.PrintToolCallError(t.Name(), toolErr)
			return r.toolFailureResult(taskKey, toolName, errMsg)
		}

		// Batched comments share the turn's thinking.
		if thinking != "" {
			for i := range comments {
				if comments[i].Thinking == "" {
					comments[i].Thinking = thinking
				}
			}
		}

		resolveAndCollect := func(rctx context.Context) {
			for i := range comments {
				cm := &comments[i]
				var d *model.Diff
				if r.deps.DiffLookup != nil {
					d = r.deps.DiffLookup(cm.Path)
				}
				// Search the owner group before LLM relocation overwrites ExistingCode.
				located := d != nil && diff.ResolveComment(cm, d)
				if !located && len(targets) > 1 {
					from := cm.Path
					if to, ok := diff.RelocateAcrossFiles(cm, targets); ok {
						located = true
						r.RecordWarning("comment_refiled", to, fmt.Sprintf(
							"comment filed against %s describes code in %s; re-filed", from, to))
					}
				}
				if d != nil {
					if !located && r.deps.Template.ReLocationTask != nil {
						// rlStart stays ahead of prompt construction, which is
						// where it sat when ReLocateComment built the messages
						// itself — moving it would silently change what
						// TaskRecord.Duration measures.
						rlStart := time.Now()
						msgs := diff.BuildReLocationMessages(cm, d, r.deps.Template.ReLocationTask)
						if len(msgs) > 0 {
							fs := r.deps.Session.GetOrCreateFileSession(cm.Path)
							rlRec := fs.AppendTaskRecord(session.ReLocationTask, msgs)
							rlCtx := llm.ContextWithSessionKey(rctx,
								llm.SessionTaskKey(r.deps.Session.SessionID, string(session.ReLocationTask), cm.Path))
							reqCtx := r.RequestContext(rlCtx, cm.Path, session.ReLocationTask, rlRec.RequestNo)
							_, resp := diff.ReLocateComment(reqCtx, cm, d, r.deps.LLMClient, msgs, r.deps.Model, r.deps.Template.CompletionTokenLimit())
							if resp != nil {
								rlRec.SetResponse(resp, time.Since(rlStart))
								r.RecordUsage(resp.Usage)
							} else {
								rlRec.SetError(fmt.Errorf("re-location LLM call failed"), time.Since(rlStart))
							}
						}
					}
				}
				r.deps.CommentCollector.Add(*cm)
			}
		}

		if r.deps.CommentWorkerPool != nil {
			if rec != nil {
				rec.AddToolResult(t.Name(), call.Function.Arguments, "(async)", 0)
			}
			pool := r.deps.CommentWorkerPool
			asyncCtx := context.WithoutCancel(ctx)
			toolName := t.Name()
			pool.SubmitFor(taskKey, func() ([]model.LlmComment, error) {
				defer func() {
					dur := time.Since(startTime)
					telemetry.RecordToolResult(toolSpan, toolName, dur.Milliseconds(), nil)
					toolSpan.End()
					telemetry.PrintToolCallFinished(toolName, dur)
				}()
				resolveAndCollect(asyncCtx)
				return []model.LlmComment{}, nil
			})
			telemetry.RecordToolCall(asyncCtx, toolName, time.Since(startTime), true)
			r.resetToolFailureStreak(taskKey, t.Name())
			return tool.Of(result)
		}

		resolveAndCollect(ctx)
		dur := time.Since(startTime)
		telemetry.RecordToolResult(toolSpan, t.Name(), dur.Milliseconds(), nil)
		toolSpan.End()
		telemetry.RecordToolCall(ctx, t.Name(), dur, true)
		telemetry.PrintToolCallFinished(t.Name(), dur)
		if rec != nil {
			rec.AddToolResult(t.Name(), call.Function.Arguments, result, dur)
		}
		r.resetToolFailureStreak(taskKey, t.Name())
		return tool.Of(result)
	}

	// Synchronous path for all other tools
	telemetry.PrintToolCallStarted(toolName, args)
	_, toolSpan := telemetry.StartToolSpan(ctx, toolName)
	result, err := p.Execute(ctx, args)
	dur := time.Since(startTime)
	ok := err == nil
	telemetry.RecordToolResult(toolSpan, toolName, dur.Milliseconds(), err)
	toolSpan.End()
	telemetry.RecordToolCall(ctx, toolName, dur, ok)

	if err != nil {
		r.RecordToolFailure(toolCallNumber, toolName, taskKey, err.Error(),
			rec, call.Function.Arguments, dur)
		telemetry.PrintToolCallError(toolName, err)
		var pathErr *tool.FileReadPathError
		if t == tool.FileRead && errors.As(err, &pathErr) {
			return tool.Of(err.Error())
		}
		return r.toolFailureResult(taskKey, toolName, fmt.Sprintf("Error executing tool %s: %v", toolName, err))
	}
	telemetry.PrintToolCallFinished(toolName, dur)
	if rec != nil {
		rec.AddToolResult(toolName, call.Function.Arguments, result, dur)
	}
	r.resetToolFailureStreak(taskKey, toolName)
	return tool.Of(result)
}

// parseToolArgs returns a writable map even for JSON null, matching
// buildAnthropicParams. Recover the first complete value so trailing model
// prose cannot cause repeated retries of an otherwise valid tool call.
func parseToolArgs(raw string) (map[string]any, error) {
	var args map[string]any
	err := json.Unmarshal([]byte(raw), &args)
	if err != nil {
		span, ok := extractTopLevelJSON(raw)
		if !ok {
			return nil, err
		}
		var spanArgs map[string]any
		if spanErr := json.Unmarshal([]byte(span), &spanArgs); spanErr != nil {
			return nil, err
		}
		args = spanArgs
	}
	if args == nil {
		args = make(map[string]any)
	}
	return args, nil
}
