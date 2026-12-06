// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewtask

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/config/toolsconfig"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

type parallelTestProvider struct {
	name tool.Tool
	run  func(context.Context, string) (string, error)
}

func (p parallelTestProvider) Tool() tool.Tool { return p.name }
func (p parallelTestProvider) Execute(ctx context.Context, args map[string]any) (string, error) {
	id, _ := args["id"].(string)
	return p.run(ctx, id)
}

func readCall(id string, name tool.Tool) llm.ToolCall {
	return llm.ToolCall{ID: id, Type: "function", Function: llm.FunctionCall{Name: name.Name(), Arguments: fmt.Sprintf(`{"id":%q}`, id)}}
}

func responseWithCalls(calls ...llm.ToolCall) *llm.ChatResponse {
	return &llm.ChatResponse{Choices: []llm.Choice{{Message: llm.ResponseMessage{ToolCalls: calls}}}}
}

func TestParallelReadsInRequestOrder(t *testing.T) {
	review, err := template.LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	scan, err := template.LoadScanDefault()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := toolsconfig.LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mode      string
		tools     []string
		wantReads int
	}{
		{"scan", scan.MainTask.Tools, 5},
		{"review", review.MainTask.Tools, 6},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			defs, err := toolsconfig.Resolve(entries, tc.tools)
			if err != nil {
				t.Fatal(err)
			}
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				invalid := readCall("invalid", tool.FileRead)
				invalid.Function.Arguments = "{"
				comment := codeCommentResponse("", "").ToolCalls()[0]
				first := responseWithCalls(readCall("A", tool.FileRead), readCall("B", tool.FileRead), invalid,
					readCall("find", tool.FileFind), readCall("search", tool.CodeSearch), readCall("find2", tool.FileFind),
					readCall("diff", tool.FileReadDiff), comment, readCall("C", tool.FileRead))
				client := &fakeClient{responses: []*llm.ChatResponse{first, taskDoneResponse()}}
				deps := newTestDeps(client)
				deps.MainToolDefs = defs
				started := make(chan string, len(first.ToolCalls()))
				releaseA, releaseOthers, releaseComment := make(chan struct{}), make(chan struct{}), make(chan struct{})
				run := func(ctx context.Context, id string) (string, error) {
					started <- id
					gate := releaseOthers
					if id == "A" {
						gate = releaseA
					}
					select {
					case <-ctx.Done():
						return "", ctx.Err()
					case <-gate:
					}
					if id == "B" {
						return "", errors.New("read B failed")
					}
					return id, nil
				}
				for _, name := range []tool.Tool{tool.FileRead, tool.FileFind, tool.CodeSearch, tool.FileReadDiff} {
					deps.Tools.Register(parallelTestProvider{name, run})
				}
				deps.Tools.Register(&tool.CodeCommentProvider{Collector: deps.CommentCollector})
				inComment := false
				deps.DiffLookup = func(string) *model.Diff {
					inComment = true
					select {
					case <-releaseComment:
					case <-ctx.Done():
					}
					return nil
				}
				r := NewRunner(deps)
				go func() {
					if ok, _, err := r.RunMainTask(ctx, nil, "file.go"); err != nil || !ok {
						t.Errorf("RunMainTask = %v, %v", ok, err)
					}
				}()

				synctest.Wait()
				if len(started) != tc.wantReads || inComment {
					t.Fatalf("started %d reads, inComment=%v; want %d concurrent reads", len(started), inComment, tc.wantReads)
				}
				close(releaseOthers)
				synctest.Wait()
				rec := deps.Session.GetOrCreateFileSession("file.go").TaskRecords[session.MainTask][0]
				if len(rec.ToolResults) != 0 || inComment {
					t.Fatal("published results or dispatched comment while A was blocked")
				}
				close(releaseA)
				synctest.Wait()
				if !inComment || len(started) != tc.wantReads || len(rec.ToolResults) != tc.wantReads+1 {
					t.Fatalf("at comment: inComment=%v, started=%d, records=%+v", inComment, len(started), rec.ToolResults)
				}
				for i, record := range rec.ToolResults {
					call := first.ToolCalls()[i]
					if record.Arguments != call.Function.Arguments || record.ToolName != call.Function.Name {
						t.Fatalf("session result %d: %+v, want %v", i, record, call)
					}
				}
				failures := r.ToolFailures()
				if len(failures) != 2 || failures[0].ToolCallNumber != 2 || failures[1].ToolCallNumber != 3 {
					t.Fatalf("failures = %+v", failures)
				}
				close(releaseComment)
				synctest.Wait()
				if len(client.requests) != 2 {
					t.Fatalf("requests = %d, want 2", len(client.requests))
				}
				messages := client.requests[1].Messages
				calls := first.ToolCalls()
				results := messages[len(messages)-len(calls):]
				for i, call := range calls {
					if results[i].Role != "tool" || results[i].ToolCallID != call.ID {
						t.Fatalf("tool response %d = %+v, want ID %s", i, results[i], call.ID)
					}
				}
				wantDiff := "diff"
				if tc.mode == "scan" {
					wantDiff = tool.NotAvailableMsg
				}
				for i, want := range []string{"A", "read B failed", "second consecutive failure", "find", "search", "find2", wantDiff, tool.CommentSucceed, "C"} {
					if !strings.Contains(results[i].ExtractText(), want) {
						t.Errorf("reply to %s = %q, want %q", calls[i].ID, results[i].ExtractText(), want)
					}
				}
			})
		})
	}
}

func TestParallelReadsStopSubtask(t *testing.T) {
	for _, mode := range []string{"cancel", "panic", "task_done_failed"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				calls := []llm.ToolCall{readCall("A", tool.FileRead), readCall("B", tool.FileRead)}
				failed := taskDoneResponseWithArguments(`{"state":"FAILED"}`).ToolCalls()[0]
				if mode == "task_done_failed" {
					calls = append([]llm.ToolCall{failed}, calls...)
				} else {
					calls = append(calls, failed, readCall("C", tool.FileRead))
				}
				client := &fakeClient{responses: []*llm.ChatResponse{responseWithCalls(calls...)}}
				deps := newTestDeps(client)
				started, exited := make(chan string, 3), make(chan string, 3)
				trigger := make(chan struct{})
				deps.Tools.Register(parallelTestProvider{tool.FileRead, func(ctx context.Context, id string) (string, error) {
					started <- id
					defer func() { exited <- id }()
					if mode == "panic" && id == "B" {
						select {
						case <-trigger:
							panic("broken reader")
						case <-ctx.Done():
						}
					}
					<-ctx.Done()
					return "", ctx.Err()
				}})
				r := NewRunner(deps)
				var runErr error
				go func() { _, _, runErr = r.RunMainTask(ctx, nil, "file.go") }()
				synctest.Wait()
				if mode == "task_done_failed" {
					if len(started) != 0 || runErr == nil || !strings.Contains(runErr.Error(), "task_done reported FAILED") {
						t.Fatalf("reads started=%d, err=%v", len(started), runErr)
					}
					return
				}
				if len(started) != 2 {
					t.Fatalf("started = %d, want 2", len(started))
				}
				if mode == "cancel" {
					cancel()
				} else {
					close(trigger)
				}
				synctest.Wait()
				if len(exited) != 2 || len(started) != 2 || len(r.ToolFailures()) != 2 {
					t.Fatalf("started=%d, exited=%d, failures=%+v", len(started), len(exited), r.ToolFailures())
				}
				if mode == "cancel" && !errors.Is(runErr, context.Canceled) {
					t.Errorf("subtask error = %v", runErr)
				}
				if mode == "panic" {
					p, ok := errors.AsType[*ToolPanicError](runErr)
					if !ok || !strings.Contains(p.Error(), "broken reader") || !strings.Contains(string(p.Stack), "parallelTestProvider.Execute") {
						t.Errorf("expected worker panic with provider stack, got %v", runErr)
					}
				}
			})
		})
	}
}
