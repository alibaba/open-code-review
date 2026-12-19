// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package intent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

var errParserTimeout = errors.New("parser timeout")

// maxParseAttempts bounds the LLM calls per prompt: one parse plus one
// corrective retry for a structurally unusable reply.
const maxParseAttempts = 2

// parseNatural turns free text into an intent through an LLM tool call. There
// is no deterministic fallback: a failed call becomes a clarification or a
// rejection, never a keyword match. A reply that fails the deterministic
// guards (for example action review without a review object) gets one
// corrective retry before the rejection is surfaced to the user.
func (p *Parser) parseNatural(ctx context.Context, text string, st *State) (Result, error) {
	if p.llm == nil {
		return RejectResult("natural-language parsing is unavailable because no parsing LLM is configured",
			"Use /review or /scan."), nil
	}

	pending := st.Pending()
	res, retryable, failure := p.parseAttempt(ctx, text, st, "")
	if !retryable {
		return res, nil
	}

	// The model produced a structurally unusable reply, which may have cleared
	// the pending slots. Restore them so the corrective attempt sees the same
	// context as the first one, state exactly what was wrong with the previous
	// call, and try once more. A second failure surfaces that rejection.
	if pending != nil {
		st.setPending(pending)
	}
	res, _, _ = p.parseAttempt(ctx, text, st, failure)
	return res, nil
}

// parseAttempt performs one LLM tool call and validates its reply. The
// retryable flag marks structural failures that a corrective retry can fix;
// failure carries the description included in that correction. A nil failure
// with retryable set never happens.
func (p *Parser) parseAttempt(ctx context.Context, text string, st *State, correction string) (res Result, retryable bool, failure string) {
	req := LLMRequest{
		System: systemPrompt,
		User:   buildUserPrompt(text, st, correction),
		Tool:   SubmitIntentTool(),
	}

	callCtx := ctx
	if p.timeout > 0 {
		var cancel context.CancelFunc
		callCtx, cancel = context.WithTimeoutCause(ctx, p.timeout, errParserTimeout)
		defer cancel()
	}

	call, err := p.llm.CallTool(callCtx, req)
	if err != nil {
		if errors.Is(context.Cause(callCtx), errParserTimeout) {
			return RejectResult(fmt.Sprintf("natural-language parsing exceeded the configured parser timeout of %s; OCR has not started: %s", p.timeout, err),
				"Use /review or /scan to bypass the parsing model, or try again."), false, ""
		}
		reason := "could not parse the request with the LLM: " + err.Error()
		// A caller that already cancelled or timed out gets no retry.
		if ctx.Err() != nil {
			return RejectResult(reason, "Use /review or /scan, or try again."), false, ""
		}
		return RejectResult(reason, "Use /review or /scan, or try again."), true, reason
	}
	if call.Name != submitIntentToolName {
		reason := "the LLM returned an unexpected tool: " + call.Name
		return RejectResult(reason, "Try again, or use /review or /scan."), true, reason
	}

	var raw rawIntent
	dec := json.NewDecoder(bytes.NewReader(call.Arguments))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		reason := "the LLM returned a malformed intent: " + err.Error()
		return RejectResult(reason, "Try again, or use /review or /scan."), true, reason
	}
	if err := ensureEOF(dec); err != nil {
		reason := "the LLM returned trailing data after the intent: " + err.Error()
		return RejectResult(reason, "Try again, or use /review or /scan."), true, reason
	}

	return p.applyRaw(ctx, st, &raw)
}

func ensureEOF(dec *json.Decoder) error {
	var extra json.RawMessage
	err := dec.Decode(&extra)
	if err == nil {
		return errors.New("extra JSON value")
	}
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// applyRaw validates one decoded intent. The retryable flag marks structural
// guard failures a corrective retry can fix; model-authored rejections and
// successful parses are final and never retried.
func (p *Parser) applyRaw(ctx context.Context, st *State, raw *rawIntent) (res Result, retryable bool, failure string) {
	switch raw.Action {
	case actionReview:
		if raw.Review == nil {
			p.clearPending(st)
			reason := "the LLM returned action review without a review object"
			return RejectResult(reason,
				"Try again, or use /review."), true, reason
		}
		s := mergeReviewSlots(slotsFromState(st), raw)
		switch raw.Review.Type {
		case reviewWorkspace, reviewRange, reviewCommit:
		default:
			p.clearPending(st)
			reason := "the LLM returned an unknown review type: " + raw.Review.Type
			return RejectResult(reason,
				"Try again, or use /review."), true, reason
		}
		// finalizeReview reports post-parse validation outcomes (missing slots,
		// ref resolution, argv build); they are deterministic and never retryable.
		res, _ := p.finalizeReview(ctx, st, s)
		return res, false, ""

	case actionScan:
		if raw.Scan == nil {
			p.clearPending(st)
			reason := "the LLM returned action scan without a scan object"
			return RejectResult(reason,
				"Try again, or use /scan."), true, reason
		}
		s := mergeScanSlots(slotsFromState(st), raw)
		res, _ := p.finalizeScan(ctx, st, s)
		return res, false, ""

	case actionClarify:
		if strings.TrimSpace(raw.Question) == "" {
			p.clearPending(st)
			reason := "the LLM returned clarify without a question"
			return RejectResult(reason,
				"Try again, or use /review or /scan."), true, reason
		}
		if raw.Review != nil || raw.Scan != nil {
			var partial *pendingSlots
			if raw.Review != nil {
				partial = mergeReviewSlots(slotsFromState(st), raw)
			} else {
				partial = mergeScanSlots(slotsFromState(st), raw)
			}
			p.storePending(st, partial, raw.Missing)
		} else {
			p.clearPending(st)
		}
		return ClarifyResult(raw.Question, raw.Missing...), false, ""

	case actionReject:
		if strings.TrimSpace(raw.Reason) == "" {
			p.clearPending(st)
			reason := "the LLM returned reject without a reason"
			return RejectResult(reason,
				"Try again, or use /review or /scan."), true, reason
		}
		p.clearPending(st)
		return RejectResult(raw.Reason, raw.Hint), false, ""

	default:
		p.clearPending(st)
		reason := "the LLM returned an unknown action: " + raw.Action
		return RejectResult(reason,
			"Try again, or use /review or /scan."), true, reason
	}
}

// Omitted lists inherit compatible pending state; explicit lists (including
// empty arrays) replace it. Never concatenate targets or command options.
func mergeScanSlots(prev *pendingSlots, raw *rawIntent) *pendingSlots {
	s := &pendingSlots{action: actionScan, paths: append([]string(nil), raw.Scan.Paths...), extra: append([]string(nil), raw.Extra...)}
	if prev != nil && prev.action == actionScan {
		if raw.Scan.Paths == nil {
			s.paths = append([]string(nil), prev.paths...)
		}
		if raw.Extra == nil {
			s.extra = append([]string(nil), prev.extra...)
		}
	}
	return s
}

func mergeReviewSlots(prev *pendingSlots, raw *rawIntent) *pendingSlots {
	s := &pendingSlots{action: actionReview, extra: append([]string(nil), raw.Extra...)}
	if raw.Review.Type == reviewRange {
		s.reviewType = reviewRange
		s.from, s.to = raw.Review.From, raw.Review.To
	} else if raw.Review.Type == reviewCommit {
		s.reviewType = raw.Review.Type
		s.commit = raw.Review.Commit
	} else {
		s.reviewType = raw.Review.Type
	}
	if prev == nil || prev.action != actionReview || prev.reviewType != s.reviewType {
		return s
	}
	if raw.Extra == nil {
		s.extra = append([]string(nil), prev.extra...)
	}
	if s.reviewType == reviewWorkspace {
		return s
	}
	if s.from == "" {
		s.from = prev.from
	}
	if s.to == "" {
		s.to = prev.to
	}
	if s.commit == "" {
		s.commit = prev.commit
	}
	return s
}
