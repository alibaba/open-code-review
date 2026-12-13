// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/session"
)

type reviewRejection struct {
	code, reason, source string
}

func engineRejection(code, reason string) reviewRejection {
	return reviewRejection{code, reason, "engine"}
}

func modelRejection(code, reason string) reviewRejection {
	if reason = strings.TrimSpace(reason); reason != "" {
		return reviewRejection{code, reason, "model"}
	}
	return unreportedRejection(code, "The model returned no per-candidate reason for its decision.")
}

func unreportedRejection(code, reason string) reviewRejection {
	return reviewRejection{code, reason, "unavailable"}
}

func (a *Agent) recordReviewDecision(d session.ReviewDecision) {
	b := a.session.Manifest()
	if b == nil {
		return
	}
	if err := b.AddReviewDecision(d); err != nil {
		a.recordWarning("manifest_error", d.Path, err.Error())
	}
}

func (c businessCheck) decision(group, stage, outcome string, r reviewRejection) session.ReviewDecision {
	d := session.ReviewDecision{
		Stage: stage, Outcome: outcome, Group: group, CandidateID: c.diagnosticID,
		TargetID: c.Candidate, Path: c.Path, StartLine: c.Line, RecordID: c.ID,
		SourceID: c.SourceID, Reference: c.Reference,
		ReasonCode: r.code, Reason: r.reason, ReasonSource: r.source,
	}
	if c.proposedLine != c.Line {
		d.ProposedLine = c.proposedLine
	}
	return d
}

func (b businessContext) reject(c businessCheck, stage string, r reviewRejection) {
	if b.report != nil {
		b.report(c, stage, r)
	}
}

// Filter analysis entries are attributed only to the explicitly named comment
// and only when that same tool call actually nominates it for removal.
var filterReasonEntry = regexp.MustCompile("(?s)^\\s*(?:[-*]\\s+)?[\x60\\[]?(c-[0-9]+)[\x60\\]]?(?:\\s*[:.)-]\\s*|\\s+)(.+)$")

func filterRemovalReasons(calls []llm.ToolCall) map[string]string {
	reasons := map[string]string{}
	for _, call := range calls {
		if call.Function.Name != "report_incorrect_comments" {
			continue
		}
		var args struct {
			CommentIDs []string `json:"comment_ids"`
			Analysis   []string `json:"analysis"`
		}
		if err := json.Unmarshal([]byte(call.Function.Arguments), &args); err != nil {
			continue
		}
		selected := make(map[string]bool, len(args.CommentIDs))
		for _, id := range args.CommentIDs {
			var index int
			if _, err := fmt.Sscanf(id, "c-%d", &index); err == nil {
				selected[fmt.Sprintf("c-%d", index)] = true
			}
		}
		for _, analysis := range args.Analysis {
			m := filterReasonEntry.FindStringSubmatch(analysis)
			if m == nil || !selected[m[1]] {
				continue
			}
			reason := strings.TrimSpace(m[2])
			if reason == "" {
				continue
			}
			if old, exists := reasons[m[1]]; exists && old != reason {
				reason = ""
			}
			reasons[m[1]] = reason
		}
	}
	return reasons
}
