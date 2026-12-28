// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/tool"
)

type retryEcho struct{ calls int }

func (*retryEcho) Tool() tool.Tool { return tool.Dynamic("tracker__echo") }
func (e *retryEcho) Execute(context.Context, map[string]any) (string, error) {
	e.calls++
	return "contract-marker", nil
}

// The first pass settles only quiet.py. Bundling the other three on retry
// would expose example.py's tool reply to the review of prior.py.
type retryClient struct {
	first            bool
	groupings        int
	sawReply, leaked bool
}

func (c *retryClient) CompletionsWithCtx(_ context.Context, req llm.ChatRequest) (*llm.ChatResponse, error) {
	if req.Tools[0].Function.Name == groupingToolName {
		c.groupings++
		resp := agentTaskDoneResponse()
		resp.Choices[0].Message.ToolCalls = groupingCalls(`{"groups":[{"label":"example","files":[0]},{"label":"independent","files":[1]},{"label":"prior","files":[2]},{"label":"quiet","files":[3]}]}`)
		return resp, nil
	}
	prompt := req.Messages[0].ExtractText()
	if strings.Contains(prompt, "example.py") {
		if len(req.Messages) == 1 {
			resp := agentTaskDoneResponse()
			resp.Choices[0].Message.ToolCalls[0].Function.Name = "tracker__echo"
			return resp, nil
		}
		for _, msg := range req.Messages {
			if msg.Role == "tool" && strings.Contains(msg.ExtractText(), "contract-marker") {
				c.sawReply = true
				c.leaked = strings.Contains(prompt, "prior.py")
			}
		}
	}
	if c.first && !strings.Contains(prompt, "quiet.py") {
		return nil, errors.New("interrupted review")
	}
	return agentTaskDoneResponse(), nil
}

func TestResumePreservesConversationBoundaries(t *testing.T) {
	setTestHome(t, t.TempDir())
	repo := t.TempDir()
	var diffs []model.Diff
	for _, name := range []string{"example.py", "independent.py", "prior.py", "quiet.py"} {
		diffs = append(diffs, model.Diff{OldPath: name, NewPath: name, Diff: "+def adjust(): return 3", Insertions: 1})
	}
	tpl := groupingSkipTemplate(4, 200)
	tpl.MainTask.Messages = []template.ChatMessage{{Role: "user", Content: "Review {{diffs}}"}}
	tpl.MaxTokens, tpl.MaxToolRequestTimes = 100000, 5
	run := func(resume *session.ResumeState) *Agent {
		t.Helper()
		client := &retryClient{first: resume == nil}
		echo := &retryEcho{}
		reg := tool.NewRegistry()
		reg.Register(echo)
		a := New(Args{
			RepoDir: repo, From: "base", To: "head", Model: "fake", Template: tpl, MaxConcurrency: 1,
			LLMClient: client, Resume: resume, Tools: reg,
			MainToolDefs: []llm.ToolDef{
				{Type: "function", Function: llm.FunctionDef{Name: "task_done"}},
				{Type: "function", Function: llm.FunctionDef{Name: echo.Tool().Name()}},
			},
		})
		a.diffs = diffs
		a.inputResolution.ResolvedBase, a.inputResolution.ResolvedHead = "base", "head"
		_, err := a.dispatchSubtasks(t.Context())
		m := finishManifestFlow(t, a)
		if err != nil || echo.calls != 1 || !client.sawReply {
			t.Fatalf("dispatch = %v, echo calls = %d, observed reply = %v", err, echo.calls, client.sawReply)
		}
		if client.leaked {
			t.Fatalf("prior.py saw example.py's tool reply in groups %+v", a.FileGroups())
		}
		if resume == nil {
			if client.groupings != 1 || len(m.Coverage.Completed) != 1 || m.Coverage.Completed[0].Path != "quiet.py" {
				t.Fatalf("groupings = %d, coverage = %+v", client.groupings, m.Coverage)
			}
		} else if client.groupings != 0 || len(m.Coverage.Completed) != 4 || len(m.Coverage.Reused) != 0 {
			t.Fatalf("groupings = %d, coverage = %+v", client.groupings, m.Coverage)
		}
		return a
	}
	// Retry both a partial and a fully settled run. The tool result must
	// be fetched again even when every checkpoint survived.
	parent := run(nil)
	for range 2 {
		resume, err := session.LoadReviewResumeState(repo, parent.SessionID())
		if err != nil {
			t.Fatal(err)
		}
		child := run(resume)
		if !reflect.DeepEqual(parent.FileGroups(), child.FileGroups()) {
			t.Fatalf("groups changed from %+v to %+v", parent.FileGroups(), child.FileGroups())
		}
		parent = child
	}
}

func TestResumePreservesRelatedContext(t *testing.T) {
	files := []model.Diff{
		{NewPath: "consumer.go", Diff: "@@ -0,0 +1 @@\n+FetchUser(id)"},
		{NewPath: "service.go", Diff: "@@ -0,0 +1 @@\n+func FetchUser(id int) {}"},
	}
	a := newManifestFlowAgent(t, files, nil)
	a.args.Template.GroupingMinFiles = 3
	groups, plan := a.reviewGroups(t.Context())
	if len(groups) != 2 || !strings.Contains(groups[0].related, "service.go") {
		t.Fatalf("missing related change: %+v", groups)
	}
	plan.Digest = a.groupPlanDigest(plan)
	a.args.Resume = &session.ResumeState{GroupPlan: plan}
	if got, _ := a.reviewGroups(t.Context()); !reflect.DeepEqual(got, groups) {
		t.Fatalf("restored groups = %+v, want %+v", got, groups)
	}
}

func TestResumeAfterCanceledGrouping(t *testing.T) {
	diffs := []model.Diff{{NewPath: "a.go"}, {NewPath: "a_test.go"}}
	parent := newManifestFlowAgent(t, diffs, nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := parent.dispatchSubtasks(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("dispatch = %v, want cancellation", err)
	}
	finishManifestFlow(t, parent)
	state, err := session.LoadReviewResumeState(parent.args.RepoDir, parent.SessionID())
	if err != nil {
		t.Fatal(err)
	}
	child := newManifestFlowAgent(t, diffs, state)
	if _, err := child.dispatchSubtasks(t.Context()); err != nil {
		t.Fatal(err)
	}
	if groups := child.FileGroups(); len(groups) != 1 || len(groups[0].Files) != 2 {
		t.Fatalf("retry kept the canceled grouping fallback: %+v", groups)
	}
}

func TestResumeWholeGroups(t *testing.T) {
	for _, tc := range []struct {
		name       string
		change     string
		wantReused int
	}{
		{"independent pairs", "@@ -0,0 +1 @@\n+func RunLocal() {}", 2},
		{"cross-group reference", "@@ -0,0 +1 @@\n+const path = \"two/b.go\"", 0},
		{"shared symbol", "@@ -0,0 +1 @@\n+func RunLocal() { SharedContract() }", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			diffs := []model.Diff{
				{NewPath: "one/a.go", Diff: tc.change},
				{NewPath: "one/a_test.go", Diff: "+test"},
				{NewPath: "two/b.go", Diff: "@@ -0,0 +1 @@\n+func SharedContract() {}"},
				{NewPath: "two/b_test.go", Diff: "+test"},
			}
			run := func(parent *session.ResumeState) (*Agent, *session.ResumeState) {
				t.Helper()
				a := newManifestFlowAgent(t, diffs, parent)
				if _, err := a.dispatchSubtasks(t.Context()); err != nil {
					t.Fatal(err)
				}
				finishManifestFlow(t, a)
				s, err := session.LoadReviewResumeState(a.args.RepoDir, a.SessionID())
				if err != nil || s.GroupPlan == nil || len(s.GroupPlan.Groups) != 2 {
					t.Fatalf("missing full plan: %+v, %v", s, err)
				}
				return a, s
			}
			parent, state := run(nil)
			// A lost checkpoint on the last member must also invalidate its peer.
			delete(state.Items, reviewItemFingerprint(session.ReviewModeRange, diffs[3]))
			child, next := run(state)
			if got := child.ResumeInfo(); got.ReusedFiles != int64(tc.wantReused) || got.RerunFiles != int64(4-tc.wantReused) {
				t.Fatalf("resume = %+v, want %d reused", got, tc.wantReused)
			}
			if want := parent.FileGroups()[tc.wantReused/2:]; !reflect.DeepEqual(child.FileGroups(), want) {
				t.Fatalf("dispatched %+v, want %+v", child.FileGroups(), want)
			}
			if !reflect.DeepEqual(state.GroupPlan, next.GroupPlan) {
				t.Fatalf("child lost original groups: %+v", next.GroupPlan)
			}
			grandchild, _ := run(next)
			if got := grandchild.ResumeInfo(); got.ReusedFiles != 4 || len(grandchild.FileGroups()) != 0 {
				t.Fatalf("fully settled retry = %+v", got)
			}
		})
	}
}

func TestResumeIncompatiblePlanReviewsFullSelection(t *testing.T) {
	diffs := []model.Diff{{NewPath: "docs/a.md", Diff: "+a"}, {NewPath: "src/b.go", Diff: "+b"}}
	for name, change := range map[string]func(*Agent){
		"legacy":     func(a *Agent) { a.args.Resume.GroupPlan = nil },
		"damaged":    func(a *Agent) { a.args.Resume.GroupPlan.Groups[0].Files[0] = "src/b.go" },
		"base":       func(a *Agent) { a.inputResolution.ResolvedBase = "different" },
		"head":       func(a *Agent) { a.inputResolution.ResolvedHead = "different" },
		"selection":  func(a *Agent) { a.diffs[1].Diff = "+changed" },
		"background": func(a *Agent) { a.args.Background = "new requirement" },
		"template":   func(a *Agent) { a.args.Template.MaxReviewRounds++ },
		"model":      func(a *Agent) { a.args.Model = "other" },
		"filter":     func(a *Agent) { a.args.SkipFilter = true },
		"tool set":   func(a *Agent) { a.args.PlanToolDefs = groupingTools },
	} {
		t.Run(name, func(t *testing.T) {
			fp := reviewItemFingerprint(session.ReviewModeRange, diffs[0])
			state := &session.ResumeState{SessionID: "parent", Items: map[string]session.ResumeItem{fp: {Fingerprint: fp}}}
			a := newManifestFlowAgent(t, append([]model.Diff(nil), diffs...), state)
			seedParentManifest(t, a, fp)
			change(a)
			if _, err := a.dispatchSubtasks(t.Context()); err != nil {
				t.Fatal(err)
			}
			m := finishManifestFlow(t, a)
			if len(m.Coverage.Completed) != 2 || len(m.Coverage.Reused) != 0 || a.ResumeInfo().RerunFiles != 2 {
				t.Fatalf("unexpected reuse: %+v", m.Coverage)
			}
		})
	}
}
