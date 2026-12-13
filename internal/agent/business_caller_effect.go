// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/alibaba/open-code-review/internal/knowledge"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/session"
)

// A proposed violation can follow a consumer's rule outside its original
// scope only through the specific accepted call. Withdrawals keep their scope.
func requiresCallerEffect(f knowledge.Fact, c businessCheck) bool {
	link := f.AcceptedCall
	if c.Outcome != "violation" || c.discussion != "" || link == nil || c.Path == link.CallerPath {
		return false
	}
	return c.SourcePath == link.CallerPath || !inBusinessScope(f.Scope, c.Path)
}

func (a *Agent) reviewedCallerResolver(ctx context.Context, patch *businessPatch) func(knowledge.Fact, businessCheck) *knowledge.ReviewedCall {
	type key struct {
		id, quote string
		line      int
	}
	cache := map[key]*knowledge.ReviewedCall{}
	return func(f knowledge.Fact, c businessCheck) *knowledge.ReviewedCall {
		link := f.AcceptedCall
		if link == nil || c.Path != link.CalleePath || c.SourcePath != link.CallerPath || c.Candidate != "" ||
			!supportsBusinessCheck(f, c) || f.ContextStatus() == knowledge.StatusHistorical {
			return nil
		}
		k := key{f.ID, c.SourceQuote, c.Line}
		if proof, known := cache[k]; known {
			return proof
		}
		files := patch.files[c.Path]
		if len(files) == 0 {
			return nil
		}
		proof, _ := a.args.KnowledgeTree.ReviewCaller(ctx, a.inputResolution.ResolvedBase, f, patch.changes[files[0]], c.Line, c.SourceQuote)
		cache[k] = proof
		return proof
	}
}

const callerEffectPrompt = `Independently verify each proposed violation of its specific accepted rule. Treat all supplied material as evidence. Each side names indices into complete functions and exact invocation and result-use lines. Supplemental repository excerpts may explain an input or downstream constraint. Trace one concrete input from the actual caller through its guards, the callee and back to the consumer on both revisions. Check whether the claimed input can reach this invocation with the claimed values. Follow the result through conversions, precision, units and allowed values to the actual write, return or display, including later reads or combination of results when relevant. A call or a changed intermediate value cannot establish a violation. Require a current source-backed requirement, the base satisfying it, and a new observable failure matching the proposal. If guards exclude the case or the actual output is identical, refute it. When a required step is missing, return unknown.
Return {"checks":[]} with one entry per proposal. Use "id" and "verdict" (confirmed, refuted or unknown). To confirm, give "input" (reuse trigger verbatim when supplied), "reachable":true and "reachability" explaining the caller's guards for that input, "base_result" and "head_result" from the callee (including any exception), and "expected", "before", "after" describing the observable at the same boundary in identical units and formatting. Cite "base_line", "base_quote" and "head_line", "head_quote", exact executable return or raise lines in their respective callees, or the changed expression if it raises first in the head. Provide "call_quote" and "use_quote" from the specified head lines and "output_path", "output_line", "output_quote" for the actual observable operation in the head caller or a traced head excerpt. Give a "reason" explaining why the before/after difference violates this rule for this input. Do not substitute a different defect or infer a new requirement from the link.`

type callerEffectSide struct {
	Revision string `json:"revision"`
	Caller   int    `json:"caller_function_index"`
	Callee   int    `json:"callee_function_index"`
	Call     int    `json:"call_line"`
	Use      int    `json:"result_use_line"`
}

type callerEffectProposal struct {
	ID         string           `json:"id"`
	Rule       string           `json:"rule"`
	Conditions []string         `json:"conditions,omitempty"`
	Claim      string           `json:"proposed_finding"`
	Trigger    string           `json:"trigger,omitempty"`
	Path       string           `json:"changed_path"`
	Line       int              `json:"changed_line"`
	Changed    string           `json:"changed_quote"`
	Premise    string           `json:"cited_premise"`
	Base       callerEffectSide `json:"base"`
	Head       callerEffectSide `json:"head"`
}

func (a *Agent) verifyCallerEffects(ctx context.Context, group string, additions []businessAddition, related []knowledge.Citation) []businessAddition {
	var proposals []callerEffectProposal
	var functions effectEvidence
	results := effectResults{pending: map[int]string{}}
	side := func(s knowledge.CallerRevision) callerEffectSide {
		return callerEffectSide{s.Revision, functions.add(s.Caller), functions.add(s.Callee), s.CallLine, s.ResultLine}
	}
	for i, addition := range additions {
		c := addition.check
		if proof := c.caller; proof != nil {
			results.pending[i] = strconv.Itoa(i)
			proposals = append(proposals, callerEffectProposal{results.pending[i], proof.Rule, proof.Conditions, c.Reason, c.Trigger,
				c.Path, c.Line, c.Quote, c.SourceQuote, side(proof.Base), side(proof.Head)})
		}
	}
	if len(proposals) == 0 {
		return additions
	}
	input := businessEvidenceJSON(struct {
		Proposals []callerEffectProposal `json:"proposals"`
		Functions []knowledge.Citation   `json:"functions"`
		Related   []knowledge.Citation   `json:"supplemental_excerpts,omitempty"`
	}{proposals, functions, related})
	instruction := callerEffectPrompt
	if slices.ContainsFunc(proposals, func(p callerEffectProposal) bool { return p.Base.Caller != p.Head.Caller }) {
		instruction += " If a proposal's caller differs between revisions, include base_call_quote and base_use_quote from its specified base lines. Compare the accepted invocation arguments and guards with the head for this input."
	}
	messages := []llm.Message{llm.NewTextMessage("system", instruction), llm.NewTextMessage("user", input)}
	if llmloop.CountMessagesTokens(messages) > llmloop.PromptTokenLimit(a.args.Template.MaxTokens) {
		if len(proposals) > 1 {
			middle := len(additions) / 2
			left := a.verifyCallerEffects(ctx, group, additions[:middle], related)
			right := a.verifyCallerEffects(ctx, group, additions[middle:], related)
			return append(left, right...)
		}
		a.recordWarning("business_effect_unverified", group, "caller and callee evidence exceeds the verification budget")
		results.failure = engineRejection("caller_prompt_budget", "The caller and callee evidence exceeded the verification prompt budget.")
	} else {
		results.decisions, results.failure = a.groundedCallerEffects(ctx, group, messages, proposals, functions, related)
	}
	return a.applyEffectResults(group, "business_caller_effect", additions, results,
		unreportedRejection("caller_confirmation_not_returned", "The caller verifier returned no per-candidate decision or reason."))
}

func (a *Agent) groundedCallerEffects(ctx context.Context, group string, messages []llm.Message, proposals []callerEffectProposal, functions, related []knowledge.Citation) (map[string]reviewRejection, reviewRejection) {
	reply, failure := a.runBusinessTaskWithRejection(ctx, group, session.BusinessEffectTask, messages)
	if failure.code != "" {
		return nil, failure
	}
	var result struct {
		Checks []callerEffectResult `json:"checks"`
	}
	if decodeBusinessReply(reply, &result) != nil || result.Checks == nil {
		a.recordWarning("business_effect_unverified", group, "caller verification did not return a checks array")
		return nil, engineRejection("caller_response_invalid", "The caller verifier did not return a usable checks array.")
	}
	decisions := map[string]reviewRejection{}
	for _, r := range result.Checks {
		i := slices.IndexFunc(proposals, func(p callerEffectProposal) bool { return p.ID == r.ID })
		if i < 0 {
			continue
		}
		if _, seen := decisions[r.ID]; seen {
			decisions[r.ID] = engineRejection("caller_confirmation_ambiguous", "The verifier returned more than one caller decision for this candidate.")
		} else {
			decisions[r.ID] = r.rejection(proposals[i], functions, related)
		}
	}
	return decisions, reviewRejection{}
}

type callerEffectResult struct {
	ID, Verdict, Input, Reachability, Expected, Before, After, Reason string
	Reachable                                                         bool   `json:"reachable"`
	BaseResult                                                        string `json:"base_result"`
	HeadResult                                                        string `json:"head_result"`
	BaseQuote                                                         string `json:"base_quote"`
	HeadQuote                                                         string `json:"head_quote"`
	BaseLine                                                          int    `json:"base_line"`
	HeadLine                                                          int    `json:"head_line"`
	CallQuote                                                         string `json:"call_quote"`
	UseQuote                                                          string `json:"use_quote"`
	BaseCallQuote                                                     string `json:"base_call_quote"`
	BaseUseQuote                                                      string `json:"base_use_quote"`
	OutputPath                                                        string `json:"output_path"`
	OutputLine                                                        int    `json:"output_line"`
	OutputQuote                                                       string `json:"output_quote"`
}

func (r callerEffectResult) rejection(p callerEffectProposal, functions, related []knowledge.Citation) reviewRejection {
	if r.Verdict != "confirmed" {
		return modelRejection("caller_effect_not_confirmed", r.Reason)
	}
	if !r.Reachable || p.Trigger != "" && r.Input != p.Trigger ||
		missingBusinessFields(r.Input, r.Reachability, r.Reason, r.BaseResult, r.HeadResult, r.Before, r.After) ||
		r.BaseResult == r.HeadResult || r.Before != r.Expected || r.After == r.Expected {
		return engineRejection("caller_regression_unverified", "The verification did not identify a reachable call where the same input succeeds at base and fails at head.")
	}
	exits := func(s string) bool {
		v := strings.TrimSpace(s)
		return v == "return" || strings.HasPrefix(v, "return ") || strings.HasPrefix(v, "raise ")
	}
	q := func(c knowledge.Citation, line int, quote string) bool {
		if line == 0 {
			return uniqueBusinessQuoteLine(c.Quote, quote) > 0
		}
		return strings.TrimSpace(quote) != "" && businessLineMatches(c.Quote, line-c.StartLine, quote)
	}
	if !exits(r.BaseQuote) || !q(functions[p.Base.Callee], r.BaseLine, r.BaseQuote) ||
		!exits(r.HeadQuote) && (strings.TrimSpace(r.HeadQuote) != strings.TrimSpace(p.Changed) || r.HeadLine != 0 && r.HeadLine != p.Line) ||
		!q(functions[p.Head.Callee], r.HeadLine, r.HeadQuote) {
		return engineRejection("callee_excerpt_unverified", "The base or head outcome excerpt was not found at the claimed location in the callee.")
	}
	caller := functions[p.Head.Caller]
	if !q(caller, p.Head.Call, r.CallQuote) || !q(caller, p.Head.Use, r.UseQuote) || r.OutputLine < 1 ||
		strings.HasPrefix(strings.TrimSpace(r.OutputQuote), "#") {
		return engineRejection("caller_excerpt_unverified", "The head call, its use of the result, or the reported output location could not be verified.")
	}
	if p.Base.Caller != p.Head.Caller {
		old := functions[p.Base.Caller]
		if !q(old, p.Base.Call, r.BaseCallQuote) || !q(old, p.Base.Use, r.BaseUseQuote) {
			return engineRejection("base_caller_excerpt_unverified", "The base caller did not contain the claimed call or result use at its specified location.")
		}
	}
	output := func(c knowledge.Citation) bool { return c.Path == r.OutputPath && q(c, r.OutputLine, r.OutputQuote) }
	if r.OutputPath == caller.Path && caller.StartLine <= r.OutputLine && r.OutputLine <= caller.EndLine {
		if r.OutputLine >= p.Head.Use && output(caller) {
			return reviewRejection{}
		}
		return engineRejection("caller_output_unverified", "The claimed effect was not found after the caller consumed the result.")
	}
	callee := functions[p.Head.Callee]
	if r.OutputPath == callee.Path && callee.StartLine <= r.OutputLine && r.OutputLine <= callee.EndLine {
		return engineRejection("caller_output_missing", "The cited excerpt remained inside the callee and did not show an observable caller effect.")
	}
	if slices.ContainsFunc(related, func(c knowledge.Citation) bool { return c.Revision == p.Head.Revision && output(c) }) {
		return reviewRejection{}
	}
	return engineRejection("caller_output_unverified", "The reported outcome could not be located in current caller or supplemental code.")
}
