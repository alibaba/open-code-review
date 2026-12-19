// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/acp/internal/intent"
	acp "github.com/coder/acp-go-sdk"
)

// queuedLLM scripts one canned submit_intent reply per parser call and keeps
// every request for assertions.
type queuedLLM struct {
	replies []string
	reqs    []intent.LLMRequest
	i       int
}

func (q *queuedLLM) CallTool(_ context.Context, req intent.LLMRequest) (intent.ToolCall, error) {
	q.reqs = append(q.reqs, req)
	if q.i >= len(q.replies) {
		return intent.ToolCall{}, errors.New("no scripted reply left")
	}
	raw := q.replies[q.i]
	q.i++
	var probe map[string]any
	if err := json.Unmarshal([]byte(raw), &probe); err != nil {
		return intent.ToolCall{}, errors.New("scripted reply is not valid JSON")
	}
	return intent.ToolCall{Name: intent.SubmitIntentTool().Name, Arguments: []byte(raw)}, nil
}

func TestPromptAnswersFollowUpAboutDeliveredResult(t *testing.T) {
	llm := &queuedLLM{replies: []string{
		`{"action":"answer","answer":"The review reported the message: done. It did not run tests."}`,
	}}
	a := NewAgent("ocr", fakeRunner{}, intent.NewParser(llm, nil))
	recorder := &noticeRecorder{}
	a.SetAgentConnection(recorder)
	s, err := a.NewSession(context.Background(), acp.NewSessionRequest{Cwd: testGitDir(t)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Prompt(context.Background(), acp.PromptRequest{SessionId: s.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("/review")}}); err != nil {
		t.Fatal(err)
	}
	resp, err := a.Prompt(context.Background(), acp.PromptRequest{SessionId: s.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("What did the review verify?")}})
	if err != nil || resp.StopReason != acp.StopReasonEndTurn {
		t.Fatalf("follow-up turn = %+v, %v", resp, err)
	}
	if !strings.Contains(recorder.text, "The review reported the message: done") {
		t.Fatalf("answer not delivered: %q", recorder.text)
	}
	if len(llm.reqs) != 1 {
		t.Fatalf("slash turn must not call the parser LLM, calls = %d", len(llm.reqs))
	}
	for _, required := range []string{
		"What did the review verify?",
		"Result delivered in the previous turn",
		"operation: review",
		"OCR review",
	} {
		if !strings.Contains(llm.reqs[0].User, required) {
			t.Fatalf("parser prompt lacks %q: %q", required, llm.reqs[0].User)
		}
	}
}

func TestPromptFollowUpWithoutDeliveredResultStaysRejected(t *testing.T) {
	llm := &queuedLLM{replies: []string{
		`{"action":"answer","answer":"No review ran."}`,
	}}
	a := NewAgent("ocr", fakeRunner{}, intent.NewParser(llm, nil))
	recorder := &noticeRecorder{}
	a.SetAgentConnection(recorder)
	s, err := a.NewSession(context.Background(), acp.NewSessionRequest{Cwd: testGitDir(t)})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := a.Prompt(context.Background(), acp.PromptRequest{SessionId: s.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("What did the review verify?")}})
	if err != nil || resp.StopReason != acp.StopReasonEndTurn {
		t.Fatalf("follow-up turn = %+v, %v", resp, err)
	}
	if !strings.Contains(recorder.text, "no previous result to answer questions about") {
		t.Fatalf("guard rejection not delivered: %q", recorder.text)
	}
}
