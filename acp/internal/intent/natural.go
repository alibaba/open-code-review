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

// parseNatural turns free text into an intent through one LLM tool call. There
// is no deterministic fallback: a failed call becomes a clarification or a
// rejection, never a keyword match.
func (p *Parser) parseNatural(ctx context.Context, text string, st *State) (Result, error) {
	if p.llm == nil {
		return RejectResult("natural-language parsing is unavailable because no parsing LLM is configured",
			"Use /review or /scan."), nil
	}

	req := LLMRequest{
		System: systemPrompt,
		User:   buildUserPrompt(text, st),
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
				"Use /review or /scan to bypass the parsing model, or try again."), nil
		}
		return RejectResult("could not parse the request with the LLM: "+err.Error(),
			"Use /review or /scan, or try again."), nil
	}
	if call.Name != submitIntentToolName {
		return RejectResult("the LLM returned an unexpected tool: "+call.Name,
			"Try again, or use /review or /scan."), nil
	}

	var raw rawIntent
	dec := json.NewDecoder(bytes.NewReader(call.Arguments))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return RejectResult("the LLM returned a malformed intent: "+err.Error(),
			"Try again, or use /review or /scan."), nil
	}
	if err := ensureEOF(dec); err != nil {
		return RejectResult("the LLM returned trailing data after the intent: "+err.Error(),
			"Try again, or use /review or /scan."), nil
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

func (p *Parser) applyRaw(ctx context.Context, st *State, raw *rawIntent) (Result, error) {
	switch raw.Action {
	case actionReview:
		// scan.paths is the only file target the schema can express, so a
		// non-empty list under action review carries file targets: review has
		// no path filter, and silently dropping the paths would review the
		// whole change set instead of the named files. Honor them as a scan.
		if raw.Scan != nil && len(raw.Scan.Paths) > 0 {
			return p.finalizeScan(ctx, st, mergeScanSlots(slotsFromState(st), raw))
		}
		if raw.Review == nil {
			p.clearPending(st)
			return RejectResult("the LLM returned action review without a review object",
				"Try again, or use /review."), nil
		}
		s := mergeReviewSlots(slotsFromState(st), raw)
		switch raw.Review.Type {
		case reviewWorkspace, reviewRange, reviewCommit:
		default:
			p.clearPending(st)
			return RejectResult("the LLM returned an unknown review type: "+raw.Review.Type,
				"Try again, or use /review."), nil
		}
		return p.finalizeReview(ctx, st, s)

	case actionScan:
		if raw.Scan == nil {
			p.clearPending(st)
			return RejectResult("the LLM returned action scan without a scan object",
				"Try again, or use /scan."), nil
		}
		s := mergeScanSlots(slotsFromState(st), raw)
		return p.finalizeScan(ctx, st, s)

	case actionClarify:
		if strings.TrimSpace(raw.Question) == "" {
			p.clearPending(st)
			return RejectResult("the LLM returned clarify without a question",
				"Try again, or use /review or /scan."), nil
		}
		if raw.Review != nil || raw.Scan != nil {
			var partial *pendingSlots
			// File targets are only representable as scan slots, so a clarify
			// reply that fills both objects keeps the scan paths; storing review
			// slots would drop the named files when the clarification completes.
			if raw.Review != nil && !(raw.Scan != nil && len(raw.Scan.Paths) > 0) {
				partial = mergeReviewSlots(slotsFromState(st), raw)
			} else {
				partial = mergeScanSlots(slotsFromState(st), raw)
			}
			p.storePending(st, partial, raw.Missing)
		} else {
			p.clearPending(st)
		}
		return ClarifyResult(raw.Question, raw.Missing...), nil

	case actionReject:
		if strings.TrimSpace(raw.Reason) == "" {
			p.clearPending(st)
			return RejectResult("the LLM returned reject without a reason",
				"Try again, or use /review or /scan."), nil
		}
		p.clearPending(st)
		return RejectResult(raw.Reason, raw.Hint), nil

	default:
		p.clearPending(st)
		return RejectResult("the LLM returned an unknown action: "+raw.Action,
			"Try again, or use /review or /scan."), nil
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
