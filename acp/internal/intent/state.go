// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package intent

import "sync"

// Pending holds one clarification per session, not a conversation history.
type Pending struct {
	Action     string // "review" or "scan"
	ReviewType string // workspace | range | commit, when Action is review
	From       string
	To         string
	Commit     string
	Paths      []string
	Extra      []string
	Missing    []string
}

// maxLastResultDigest bounds the report excerpt kept per session so the
// parsing prompt stays small no matter how large the delivered report is.
const maxLastResultDigest = 4000

// LastResult records the operation whose formatted report was most recently
// delivered to the user, plus a capped excerpt of that report. It gives the
// parser the context to treat questions about the report as follow-ups
// instead of unrelated conversation.
type LastResult struct {
	Operation string // "review" or "scan"
	Digest    string // capped excerpt of the delivered report
}

// State holds at most one pending clarification and the most recently
// delivered result.
type State struct {
	mu      sync.Mutex
	pending *Pending
	last    *LastResult
}

// NewState returns an empty clarification state.
func NewState() *State { return &State{} }

// Pending returns a deep copy of the pending clarification, or nil.
func (s *State) Pending() *Pending {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return clonePending(s.pending)
}

func (s *State) setPending(p *Pending) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = clonePending(p)
}

// SetLastResult records the delivered report, truncated to the digest limit.
func (s *State) SetLastResult(operation, digest string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last = &LastResult{Operation: operation, Digest: truncateRunes(digest, maxLastResultDigest)}
}

// LastResult returns a copy of the recorded report, or nil.
func (s *State) LastResult() *LastResult {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last == nil {
		return nil
	}
	c := *s.last
	return &c
}

// Clear drops the clarification when a command ends or is replaced. The
// recorded result survives: follow-up questions still refer to it.
func (s *State) Clear() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = nil
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func clonePending(p *Pending) *Pending {
	if p == nil {
		return nil
	}
	c := *p
	c.Paths = append([]string(nil), p.Paths...)
	c.Extra = append([]string(nil), p.Extra...)
	c.Missing = append([]string(nil), p.Missing...)
	return &c
}
