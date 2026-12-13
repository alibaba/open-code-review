// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package knowledge

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// replySourceID looks up the exact stored reply. Older observations
// can use their own permalink or the current explicitly selected review.
func (c Citation) replySourceID(review string) string {
	if c.Kind != "discussion" || c.Reference == "" {
		return ""
	}
	if validDigest(c.ReplySource) {
		return c.ReplySource
	}
	if fromURL := DiscussionReviewID(c.URL); fromURL != "" {
		review = fromURL
	}
	if review == "" {
		return ""
	}
	return reviewNoteID(review, c.Reference)
}

type inactiveReply struct {
	ref, url, file, digest string
	observed               time.Time
	revoked                bool
	feedback               FeedbackRecord
}

func (r inactiveReply) matches(c Citation) bool {
	if c.Reference != r.ref {
		return false
	}
	if validDigest(c.ReplySource) {
		return true // The caller already selected the exact review note ID.
	}
	observed, err := time.Parse(time.RFC3339Nano, c.ObservedAt)
	return err == nil && observed.Equal(r.observed) && c.Path == r.file && c.URL == r.url && c.Digest == r.digest
}

type replySourceActions map[string][]inactiveReply

func (s *Store) inactiveReplies(ctx context.Context, tx *sql.Tx, ids map[string]bool, cutoff time.Time) (replySourceActions, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	wanted, _ := json.Marshal(slices.Sorted(maps.Keys(ids)))
	body, editions := "facts.body", ""
	if s.discussionEdits {
		body = "COALESCE(e.body,facts.body)"
		editions = " LEFT JOIN discussion_edits e ON e.fact_row=facts.rowid"
	}
	rows, err := tx.QueryContext(ctx, `SELECT facts.id,facts.body,`+body+`,facts.revoked_at,COALESCE(a.revision,''),COALESCE(a.recorded_at,'')
 FROM json_each(?) wanted CROSS JOIN facts ON facts.repo=? AND facts.id=wanted.value`+editions+`
 LEFT JOIN fact_feedback a ON a.fact_row=facts.rowid AND a.action IN ('reject','replace')
 WHERE facts.review<>'' AND (facts.revoked_at IS NOT NULL OR a.event_id IS NOT NULL)`, string(wanted), s.repo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	inactive := replySourceActions{}
	for rows.Next() {
		var id, original, current string
		var at sql.NullString
		var reply inactiveReply
		if err := rows.Scan(&id, &original, &current, &at, &reply.feedback.Revision, &reply.feedback.RecordedAt); err != nil {
			return nil, err
		}
		reply.revoked = withdrawnBy(at, cutoff)
		for _, raw := range slices.Compact([]string{original, current}) {
			var f Fact
			if err := json.Unmarshal([]byte(raw), &f); err != nil {
				return nil, fmt.Errorf("decode source review reply: %w", err)
			}
			n := f.ReviewReply
			if n == nil || n.ReplyTo == "" || n.ReplyTo == n.ID || id != reviewNoteID(f.ReviewID, n.ID) {
				continue
			}
			reply.ref, reply.url, reply.file = n.ID, n.URL, f.Scope
			reply.observed, _ = time.Parse(time.RFC3339Nano, f.ObservedAt)
			reply.digest = Digest([]byte(strings.ReplaceAll(f.DiscussionBody, "\r\n", "\n")))
			inactive[id] = append(inactive[id], reply)
		}
	}
	return inactive, rows.Err()
}

func (s *Store) withReplySourceFeedback(ctx context.Context, tx *sql.Tx, facts []Fact, review string, cutoff time.Time) ([]Fact, error) {
	if canonical := DiscussionReviewID(review); canonical != "" {
		review = canonical
	}
	ids := map[string]bool{}
	for _, f := range facts {
		for _, c := range f.Citations {
			if id := c.replySourceID(review); id != "" {
				ids[id] = true
			}
		}
	}
	inactive, err := s.inactiveReplies(ctx, tx, ids, cutoff)
	if err != nil {
		return nil, err
	}
	if len(inactive) == 0 {
		return facts, nil
	}
	kept := facts[:0]
	for _, f := range facts {
		withdrawn := false
		for _, c := range f.Citations {
			for _, reply := range inactive[c.replySourceID(review)] {
				if reply.matches(c) {
					withdrawn = withdrawn || reply.revoked
					if reply.feedback.Revision != "" && !slices.Contains(f.replyFeedback, reply.feedback) {
						f.replyFeedback = append(f.replyFeedback, reply.feedback)
					}
				}
			}
		}
		if !withdrawn {
			kept = append(kept, f)
		}
	}
	return kept, nil
}

// FilterDiscussionInputs excludes rejected and withdrawn replies before
// extraction. Their exports remain protected as historical material.
func (s *Store) FilterDiscussionInputs(ctx context.Context, tree Tree, opts *DiscoverOptions) error {
	notes := opts.Discussions
	ids := map[string]bool{}
	for _, d := range notes {
		if id := d.withdrawalCitation().replySourceID(d.ReviewID); id != "" {
			ids[id] = true
		}
	}
	if len(ids) == 0 || !s.lifecycle {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	inactive, err := s.inactiveReplies(ctx, tx, ids, tree.Now)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if len(inactive) == 0 {
		return nil
	}
	r := newRechecker(ctx, tree)
	exports := discussionExportPaths(notes)
	maps.Copy(exports, opts.exports)
	opts.exports = exports
	opts.Discussions = slices.DeleteFunc(slices.Clone(notes), func(d Discussion) bool {
		c := d.withdrawalCitation()
		return slices.ContainsFunc(inactive[c.replySourceID(d.ReviewID)], func(reply inactiveReply) bool {
			return reply.matches(c) && (reply.revoked || r.appliesReplyFeedback(reply.feedback))
		})
	})
	return nil
}

func (d Discussion) withdrawalCitation() Citation {
	return Citation{Kind: "discussion", Path: d.Path, Reference: d.ID, ReplySource: d.reviewReplySource(), URL: d.URL,
		ObservedAt: discussionTime(d).UTC().Format(time.RFC3339Nano), Digest: Digest([]byte(strings.ReplaceAll(d.Body, "\r\n", "\n")))}
}

func (r *rechecker) appliesReplyFeedback(v FeedbackRecord) bool {
	return v.Revision != "" && r.observedBy(v.RecordedAt) && r.ancestor(v.Revision)
}
