// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewtask

import (
	"errors"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
)

func TestPhaseHistoryAndUsage(t *testing.T) {
	failure := errors.New("request failed")
	client := &metaCaptureClient{respondErr: func(n int) (*llm.ChatResponse, error) {
		if n == 1 {
			return nil, failure
		}
		resp := emptyResponse()
		resp.Usage = &llm.UsageInfo{PromptTokens: 9, CompletionTokens: 2, TotalTokens: 11}
		return resp, nil
	}}
	for _, review := range []bool{false, true} {
		client.captured = nil
		deps := newTestDeps(client)
		if review {
			deps.TracePhases = true
			deps.NewRequestMeta = metaFactory("fixture", deps.Model)
		}
		runner := NewRunner(deps)
		messages := RenderMessages([]template.ChatMessage{{Role: "user", Content: "{{x}}/{{y}}"}}, "{{x}}", "{{y}}", "{{y}}", "b")
		if got := messages[0].ExtractText(); got != "{{y}}/b" {
			t.Fatal(got)
		}
		for i := range 2 {
			_, err := runner.RunPhase(t.Context(), "a.go", session.PlanTask, messages, nil)
			if (i == 0 && err != nil) || (i == 1 && !errors.Is(err, failure)) {
				t.Fatalf("request %d: %v", i, err)
			}
		}
		records := deps.Session.GetOrCreateFileSession("a.go").TaskRecords[session.PlanTask]
		if len(records) != 2 || records[0].Response == nil || records[1].Error != "request failed" || runner.TotalTokensUsed() != 11 {
			t.Fatalf("records=%v tokens=%d", records, runner.TotalTokensUsed())
		}
		for i, req := range client.requests() {
			if review {
				wantMeta(t, req, deps.NewRequestMeta("a.go", session.PlanTask, i+1))
			} else if req.ok {
				t.Fatal("scan acquired review metadata")
			}
		}
		if got := FinishSession(deps.Session, failure); got != failure {
			t.Fatalf("lost original error: %v", got)
		}
	}
}

func TestCommentPromptFields(t *testing.T) {
	comments := []model.LlmComment{{Path: "a.go", Content: "a", Thinking: "private", StartLine: 7}, {Path: "b.go", Content: "b", ExistingCode: "code"}}
	const want = `[{"id":"c-0","path":"a.go","content":"a"},{"id":"c-1","path":"b.go","content":"b","existing_code":"code"}]`
	if got := CommentsJSON(comments); got != want || CommentsJSON(nil) != "[]" {
		t.Fatal(got)
	}
}
