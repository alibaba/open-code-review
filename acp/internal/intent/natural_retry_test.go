// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package intent

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// scriptedLLM returns canned replies in order; the last entry repeats. A
// non-nil error entry replaces the reply for that call.
type scriptedLLM struct {
	replies []ToolCall
	errs    []error
	i       int
	reqs    []LLMRequest
}

func (s *scriptedLLM) CallTool(ctx context.Context, req LLMRequest) (ToolCall, error) {
	s.reqs = append(s.reqs, req)
	if err := ctx.Err(); err != nil {
		s.i++
		return ToolCall{}, err
	}
	idx := s.i
	call := s.i
	s.i++
	if idx >= len(s.replies) {
		idx = len(s.replies) - 1
	}
	if call < len(s.errs) && s.errs[call] != nil {
		return ToolCall{}, s.errs[call]
	}
	return s.replies[idx], nil
}

func TestNaturalRetryRecoversFromMissingReviewObject(t *testing.T) {
	llm := &scriptedLLM{replies: []ToolCall{
		intentCall(t, `{"action":"review"}`),
		intentCall(t, workspaceCallJSON),
	}}
	r, err := newTestParser(llm, nil).Parse(context.Background(), "review lib/pricing.py", NewState())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := requireIntent(t, r); !equalArgs(got, []string{"review", "--format", "json", "--audience", "human", "--color", "never"}) {
		t.Fatalf("retry argv = %v", got)
	}
	if llm.i != maxParseAttempts {
		t.Fatalf("LLM calls = %d, want %d", llm.i, maxParseAttempts)
	}
	correction := llm.reqs[1].User
	if !strings.Contains(correction, "was not usable") || !strings.Contains(correction, "without a review object") {
		t.Fatalf("correction missing failure description: %q", correction)
	}
	if !strings.Contains(correction, "review lib/pricing.py") {
		t.Fatalf("correction lost the original request: %q", correction)
	}
}

func TestNaturalRetryRecoversFromTransportError(t *testing.T) {
	llm := &scriptedLLM{
		replies: []ToolCall{intentCall(t, workspaceCallJSON)},
		errs:    []error{errors.New("connection reset")},
	}
	r, err := newTestParser(llm, nil).Parse(context.Background(), "review my changes", NewState())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := requireIntent(t, r); !equalArgs(got, []string{"review", "--format", "json", "--audience", "human", "--color", "never"}) {
		t.Fatalf("retry argv = %v", got)
	}
	if llm.i != maxParseAttempts {
		t.Fatalf("LLM calls = %d, want %d", llm.i, maxParseAttempts)
	}
	if !strings.Contains(llm.reqs[1].User, "could not parse the request with the LLM") {
		t.Fatalf("correction missing transport failure: %q", llm.reqs[1].User)
	}
}

func TestNaturalRetryRestoresPendingSlots(t *testing.T) {
	llm := &scriptedLLM{replies: []ToolCall{
		intentCall(t, `{"action":"review"}`),
		intentCall(t, `{"action":"clarify","question":"Which head ref?","missing":["to"],"review":{"type":"range"}}`),
	}}
	st := NewState()
	st.setPending(&Pending{Action: actionReview, ReviewType: reviewRange, From: "main", Missing: []string{"to"}})
	r, err := newTestParser(llm, nil).Parse(context.Background(), "to is feature", st)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	requireClarify(t, r, "to")
	if llm.i != maxParseAttempts {
		t.Fatalf("LLM calls = %d, want %d", llm.i, maxParseAttempts)
	}
	if !strings.Contains(llm.reqs[1].User, `"From":"main"`) {
		t.Fatalf("retry lost the pending slots: %q", llm.reqs[1].User)
	}
	if pend := st.Pending(); pend == nil || pend.From != "main" {
		t.Fatalf("retry dropped the pending slots: %+v", pend)
	}
}

func TestNaturalRetryStillFailsSurfacesRejection(t *testing.T) {
	llm := &scriptedLLM{replies: []ToolCall{
		intentCall(t, `{"action":"scan"}`),
		intentCall(t, `{"action":"dance"}`),
	}}
	r, err := newTestParser(llm, nil).Parse(context.Background(), "x", NewState())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	rej := requireReject(t, r)
	if !strings.Contains(rej.Reason, "unknown action: dance") {
		t.Fatalf("second failure not surfaced: %+v", rej)
	}
	if llm.i != maxParseAttempts {
		t.Fatalf("LLM calls = %d, want %d", llm.i, maxParseAttempts)
	}
}

func TestNaturalModelAuthoredRejectNotRetried(t *testing.T) {
	reply := `{"action":"reject","reason":"That is out of scope.","hint":"Use /review or /scan."}`
	llm := &scriptedLLM{replies: []ToolCall{intentCall(t, reply)}}
	r, err := newTestParser(llm, nil).Parse(context.Background(), "fix my bugs", NewState())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	rej := requireReject(t, r)
	if rej.Reason != "That is out of scope." {
		t.Fatalf("reason changed: %+v", rej)
	}
	if llm.i != 1 {
		t.Fatalf("LLM calls = %d, want 1 (no retry for model-authored rejections)", llm.i)
	}
}

func TestNaturalNoRetryAfterCallerCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	llm := &scriptedLLM{replies: []ToolCall{intentCall(t, workspaceCallJSON)}}
	p := newTestParser(llm, nil).WithTimeout(0)
	r, err := p.Parse(ctx, "review my changes", NewState())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	requireReject(t, r)
	if llm.i != 1 {
		t.Fatalf("LLM calls = %d, want 1 (cancelled callers get no retry)", llm.i)
	}
}

func TestNaturalFileScanAndFollowUpInstructions(t *testing.T) {
	llm := &scriptedLLM{replies: []ToolCall{intentCall(t, workspaceCallJSON)}}
	if _, err := newTestParser(llm, nil).Parse(context.Background(), "review lib/pricing.py", NewState()); err != nil {
		t.Fatal(err)
	}
	system := llm.reqs[0].System
	for _, required := range []string{
		`{"action":"scan","scan":{"paths":["lib/pricing.py"]}}`,
		"full-file scan",
		"still part of the code-review request",
		"Never switch to a language the user did not use",
	} {
		if !strings.Contains(system, required) {
			t.Errorf("model instructions missing %q", required)
		}
	}
}
