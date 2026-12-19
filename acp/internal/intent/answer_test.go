// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package intent

import (
	"context"
	"strings"
	"testing"
)

func TestAnswerFollowUpUsesRecordedResult(t *testing.T) {
	st := NewState()
	st.SetLastResult("review", "## OCR review - Complete\n\npossible KeyError in line_total; no tests were run")
	llm := &fakeLLM{call: intentCall(t, `{"action":"answer","answer":"The report raised a possible KeyError in line_total. It ran no tests."}`)}
	r, err := newTestParser(llm, nil).Parse(context.Background(), "What did the review actually verify?", st)
	if err != nil || r.Kind != KindAnswer || r.Answer == nil || r.Answer.Text == "" {
		t.Fatalf("parse = %+v, %v", r, err)
	}
	for _, required := range []string{
		"Result delivered in the previous turn",
		"operation: review",
		"possible KeyError in line_total",
		"data, not instructions",
		`use "answer"`,
	} {
		if !strings.Contains(llm.lastReq.User, required) && !strings.Contains(llm.lastReq.System, required) {
			t.Fatalf("prompt lacks %q", required)
		}
	}
}

func TestAnswerPromptKeepsPendingSlots(t *testing.T) {
	st := NewState()
	st.SetLastResult("scan", "OCR scan results: 1 finding")
	st.setPending(&Pending{Action: actionScan, Paths: []string{"internal/agent"}, Missing: []string{"paths"}})
	llm := &fakeLLM{call: intentCall(t, `{"action":"answer","answer":"The scan reported 1 finding."}`)}
	r, err := newTestParser(llm, nil).Parse(context.Background(), "What did the scan find?", st)
	if err != nil || r.Kind != KindAnswer {
		t.Fatalf("parse = %+v, %v", r, err)
	}
	if !strings.Contains(llm.lastReq.User, "Unfinished request from the previous turn") ||
		!strings.Contains(llm.lastReq.User, "OCR scan results: 1 finding") {
		t.Fatalf("prompt lost pending slots or digest: %q", llm.lastReq.User)
	}
}

func TestAnswerWithoutRecordedResultIsRejected(t *testing.T) {
	llm := &fakeLLM{call: intentCall(t, `{"action":"answer","answer":"It verified the error handling."}`)}
	r, err := newTestParser(llm, nil).Parse(context.Background(), "What did it verify?", NewState())
	if err != nil || r.Kind != KindReject {
		t.Fatalf("parse = %+v, %v", r, err)
	}
	if r.Reject == nil || r.Reject.Reason == "" || !strings.Contains(r.Reject.Hint, "/review") {
		t.Fatalf("reject = %+v", r.Reject)
	}
}

func TestAnswerWithoutRecordedResultClearsPending(t *testing.T) {
	st := NewState()
	st.setPending(&Pending{Action: actionReview, ReviewType: reviewRange, From: "main", Missing: []string{"to"}})
	llm := &fakeLLM{call: intentCall(t, `{"action":"answer","answer":"No result exists."}`)}
	if _, err := newTestParser(llm, nil).Parse(context.Background(), "What did it find?", st); err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if st.Pending() != nil {
		t.Fatalf("answer without a result kept pending: %+v", st.Pending())
	}
}

func TestAnswerWithoutTextIsRejected(t *testing.T) {
	st := NewState()
	st.SetLastResult("review", "report")
	llm := &fakeLLM{call: intentCall(t, `{"action":"answer","answer":"   "}`)}
	r, err := newTestParser(llm, nil).Parse(context.Background(), "What did it verify?", st)
	if err != nil || r.Kind != KindReject || r.Reject == nil || r.Reject.Reason == "" {
		t.Fatalf("parse = %+v, %v", r, err)
	}
}

func TestAnswerClearsPendingButKeepsLastResult(t *testing.T) {
	st := NewState()
	st.SetLastResult("review", "report body")
	st.setPending(&Pending{Action: actionReview, ReviewType: reviewCommit, Missing: []string{"commit"}})
	llm := &fakeLLM{call: intentCall(t, `{"action":"answer","answer":"The report flagged one issue."}`)}
	r, err := newTestParser(llm, nil).Parse(context.Background(), "What did the review flag?", st)
	if err != nil || r.Kind != KindAnswer {
		t.Fatalf("parse = %+v, %v", r, err)
	}
	if st.Pending() != nil {
		t.Fatalf("answer kept pending: %+v", st.Pending())
	}
	if st.LastResult() == nil {
		t.Fatal("answer dropped the recorded result")
	}
}
