// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package knowledge

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestReviewReplyAcrossPushesAndImports(t *testing.T) {
	ctx := t.Context()
	repo := newLifecycleRepo(t)
	repo.write("base.py", "DEFAULT = True\n")
	base := repo.commit("base without the proposed file")
	const path = "orders.py"
	const selection = "def pending(order):\n    return order.ready"
	repo.write(path, selection+"\n")
	original := repo.commit("propose queue")
	repo.write(path, "# callers pass ready orders\n"+selection+"\n")
	submitted := repo.commit("before publishing the reply")
	repo.write(path, "# callers pass ready orders\ndef pending(order):\n    # orders are filtered by the caller\n    return order.ready\n")
	current := repo.commit("insert a comment inside the reviewed range")
	root := Discussion{ID: "note-17", ReviewID: "change-4", Path: path, Body: "Pending orders can be lost.",
		OriginalRevision: original.Commit, StartLine: 1, EndLine: 2, SourceQuote: selection,
		PublishedRevision: original.Commit, PublishedAt: "2025-08-06T14:01:00Z", UpdatedAt: "2025-08-06T14:01:00Z"}
	reply := Discussion{ID: "note-21", ReplyTo: root.ID, ReviewID: root.ReviewID, Path: path, Body: "The caller queues only ready orders.",
		PublishedRevision: submitted.Commit, PublishedAt: "2025-08-06T15:00:00Z", UpdatedAt: "2025-08-06T14:20:00Z"}
	db := testStore(t)
	asOf := func(at string) time.Time {
		v, err := time.Parse(time.RFC3339, at)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	end := asOf("2025-08-07T00:00:00Z")
	save := func(notes ...Discussion) {
		t.Helper()
		result := discoverWithoutRules(t, base, DiscoverOptions{AsOf: end, Discussions: notes})
		if err := db.Save(ctx, result.DiscussionObservations()); err != nil {
			t.Fatal(err)
		}
	}
	read := func(tree Tree, id string, at time.Time) []Checked {
		t.Helper()
		facts, err := db.ListAt(ctx, id, "", at)
		if err != nil {
			t.Fatal(err)
		}
		tree.Now = at
		checked, err := tree.CheckReview(ctx, base.Commit, facts)
		if err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(checked, func(c Checked) bool { return c.ReviewReply == nil })
	}
	save(reply)
	if got := read(current, root.ReviewID, end); len(got) != 0 {
		t.Fatalf("orphaned reply entered review: %+v", got)
	}
	save(root)
	if got := read(current, "another-review", end); len(got) != 0 {
		t.Fatalf("reply crossed reviews: %+v", got)
	}
	if got := read(current, root.ReviewID, asOf("2025-08-06T14:59:00Z")); len(got) != 0 {
		t.Fatalf("unpublished draft entered review: %+v", got)
	}
	if got := read(original, root.ReviewID, end); len(got) != 0 {
		t.Fatalf("used a reply from a later commit: %+v", got)
	}
	got := read(current, root.ReviewID, end)
	if len(got) != 1 || got[0].Status != StatusHistorical || got[0].Revision != submitted.Commit ||
		got[0].Finding != root.Body || got[0].Reason != reply.Body || got[0].ReviewReply.OriginalRevision != original.Commit ||
		got[0].ReviewReply.SubmittedStartLine != 2 || got[0].ReviewReply.SubmittedEndLine != 3 ||
		len(got[0].Citations) != 1 || got[0].Citations[0].CurrentStartLine != 2 || got[0].Citations[0].CurrentEndLine != 4 ||
		!strings.Contains(got[0].Citations[0].Quote, "filtered by") {
		t.Fatalf("wrong review reply or evidence: %+v", got)
	}
	id := got[0].ID
	save(root, reply)
	if repeat := read(current, root.ReviewID, end); len(repeat) != 1 || repeat[0].ID != id {
		t.Fatalf("reimport duplicated or replaced the reply: %+v", repeat)
	}
	repo.write(path, "def pending(order):\n    return order.cancelled\n")
	changed := repo.commit("replace the discussed operation")
	if after := read(changed, root.ReviewID, end); len(after) != 1 || after[0].Status != StatusChanged || len(ReviewSnapshot(after)) != 0 {
		t.Fatalf("stale reply remained eligible: %+v", after)
	}
	edited := reply
	edited.UpdatedAt, edited.Body = "2025-08-06T17:00:00Z", "The queue now accepts pending orders."
	save(edited)
	if now := read(current, root.ReviewID, end); len(now) != 1 || now[0].Reason != edited.Body || now[0].ID != id {
		t.Fatalf("edited reply not selected: %+v", now)
	}
	if then := read(current, root.ReviewID, asOf("2025-08-06T16:00:00Z")); len(then) != 1 || then[0].Reason != reply.Body {
		t.Fatalf("later edit leaked into older review: %+v", then)
	}
	conflict := edited
	conflict.Body = "A contradictory edition at exactly the same time."
	save(conflict)
	if ambiguous := read(current, root.ReviewID, end); len(ambiguous) != 0 {
		t.Fatalf("ambiguous edition overrode an earlier one: %+v", ambiguous)
	}
	redacted := reply
	redacted.ID = "another-reply"
	save(redacted)
	secret := "ghp_" + strings.Repeat("x", 36)
	redacted.Body, redacted.UpdatedAt = "Use "+secret, "2025-08-06T18:00:00Z"
	save(redacted)
	if previous := read(current, root.ReviewID, asOf("2025-08-06T17:59:00Z")); len(previous) != 1 || previous[0].Reason != reply.Body {
		t.Fatalf("lost the earlier public reply: %+v", previous)
	}
	if visible := read(current, root.ReviewID, end); len(visible) != 0 {
		t.Fatalf("kept an earlier reply after its text became ineligible: %+v", visible)
	}
	all, err := db.ListAt(ctx, root.ReviewID, "", end)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range all {
		if strings.Contains(f.DiscussionBody, secret) {
			t.Fatal("stored the text of an ineligible edit")
		}
	}
}

func TestReviewReplyContextUsesEachSubmissionsCommit(t *testing.T) {
	ctx := t.Context()
	repo := newLifecycleRepo(t)
	const path, quote = "queue.go", "func pending() bool { return ready() }"
	repo.write(path, "package queue\n"+quote+"\n")
	first := repo.commit("queue ready orders")
	repo.write(path, "package queue\n// Called after validation.\n"+quote+"\n")
	second := repo.commit("document caller")
	const review = "https://github.com/example/store/pull/7"
	root := Discussion{ID: "first", ReviewID: review, Path: path, Body: "A queued order could still be pending.",
		PublishedAt: "2025-08-06T14:01:00Z", UpdatedAt: "2025-08-06T14:01:00Z", PublishedRevision: first.Commit,
		OriginalRevision: first.Commit, StartLine: 3, EndLine: 3, SourceQuote: quote}
	correction := Discussion{ID: "reply", ReviewID: review, ReplyTo: root.ID, Path: path, Body: "Only ready orders are queued.",
		PublishedAt: "2025-08-06T14:05:00Z", UpdatedAt: "2025-08-06T14:05:00Z", PublishedRevision: first.Commit}
	ack := correction
	ack.ID, ack.Body, ack.PublishedRevision = "ack", "Thanks for explaining the caller.", second.Commit
	ack.PublishedAt, ack.UpdatedAt = "2025-08-06T15:00:00Z", "2025-08-06T15:00:00Z"
	check := func(at string, notes ...Discussion) []Checked {
		t.Helper()
		now, err := time.Parse(time.RFC3339, at)
		if err != nil {
			t.Fatal(err)
		}
		second.Now = now
		db := testStore(t)
		result := discoverWithoutRules(t, first, DiscoverOptions{AsOf: now, Discussions: notes})
		if err := db.Save(ctx, result.DiscussionObservations()); err != nil {
			t.Fatal(err)
		}
		facts, err := db.ListAt(ctx, "https://github.com/Example/Store/pull/7", "", now)
		if err != nil {
			t.Fatal(err)
		}
		got, err := second.CheckReview(ctx, first.Commit, facts)
		if err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(got, func(c Checked) bool { return c.ReviewReply == nil })
	}
	const end = "2025-08-06T18:00:00Z"
	truncated := root
	truncated.StartLine, truncated.EndLine, truncated.ReportedOriginalLine = 2, 2, 4
	if found := check(end, truncated, correction); len(found) != 1 || found[0].Status != StatusHistorical || found[0].ReviewReply.ReportedOriginalLine != 4 {
		t.Fatalf("did not preserve the verified truncated selection and reported line: %+v", found)
	}
	truncated.StartLine, truncated.EndLine = 1, 1
	if missing := check(end, truncated, correction); len(missing) != 1 || missing[0].Status != StatusChanged {
		t.Fatalf("a matching line elsewhere was used for a truncated selection: %+v", missing)
	}
	got := check(end, ack, root, correction)
	if len(got) != 2 {
		t.Fatalf("wanted both replies, got %+v", got)
	}
	for _, c := range got {
		if c.Status != StatusHistorical || c.Citations[0].CurrentStartLine != 3 {
			t.Fatalf("did not locate the original selection in the current file: %+v", c)
		}
		switch c.ReviewReply.ID {
		case correction.ID:
			if c.Revision != first.Commit || !strings.Contains(c.ReviewReply.LaterNotes, ack.Body) {
				t.Fatalf("later acknowledgement replaced the correction: %+v", c)
			}
		case ack.ID:
			if c.Revision != second.Commit || !strings.Contains(c.ReviewReply.EarlierNotes, correction.Body) {
				t.Fatalf("missing the correction in the later turn: %+v", c)
			}
		}
	}
	if early := check("2025-08-06T14:59:00Z", ack, root, correction); len(early) != 1 || early[0].ReviewReply.LaterNotes != "" {
		t.Fatalf("early review saw later acknowledgement: %+v", early)
	}
	third, fourth := ack, ack
	third.ID, third.PublishedAt, third.Body = "third", "2025-08-06T16:00:00Z", "The batch caller also checks readiness."
	fourth.ID, fourth.PublishedAt, fourth.Body = "fourth", "2025-08-06T17:00:00Z", "This last reply concerns a separate queue."
	turns := check(end, fourth, third, ack, root, correction)
	if !slices.ContainsFunc(turns, func(c Checked) bool {
		notes := c.ReviewReply.LaterNotes
		return c.ReviewReply.ID == correction.ID && strings.Contains(notes, ack.Body) && strings.Contains(notes, third.Body) && !strings.Contains(notes, fourth.Body)
	}) {
		t.Fatalf("early correction lost its adjacent replies: %+v", turns)
	}
	edited := root
	edited.Body, edited.UpdatedAt = "A different finding.", "2025-08-06T16:00:00Z"
	if changed := check(end, edited, correction); len(changed) != 0 {
		t.Fatalf("reply was assigned to a later edit of its parent: %+v", changed)
	}
	second.ProposalRepliesOnly = true
	if imported := check(end, root, correction, ack); len(imported) != 1 || imported[0].ReviewReply.ID != ack.ID {
		t.Fatalf("auto-selected an already accepted historical reply: %+v", imported)
	}
	manual, err := second.DecideWithCitation(ctx, path, path, review, "A different finding.", "Locally recorded decision.", 3, 3)
	if err != nil {
		t.Fatal(err)
	}
	manual.ObservedAt = correction.PublishedAt
	if auto, err := second.CheckReview(ctx, first.Commit, []Fact{manual}); err != nil || len(auto) != 0 {
		t.Fatalf("auto-selected a manual decision for a source PR: %+v, %v", auto, err)
	}
	second.ProposalRepliesOnly = false
	if explicit, err := second.CheckReview(ctx, first.Commit, []Fact{manual}); err != nil || len(explicit) != 1 || explicit[0].Status != StatusHistorical {
		t.Fatalf("lost the explicit manual decision: %+v, %v", explicit, err)
	}
	db := testStore(t)
	result := discoverWithoutRules(t, first, DiscoverOptions{AsOf: second.Now, Discussions: []Discussion{root, correction, ack}})
	if err := db.Save(ctx, result.DiscussionObservations()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Feedback(ctx, second, reviewNoteID(review, correction.ID), Feedback{Action: FeedbackReject, Reason: "The queue accepts unready orders."}); err != nil {
		t.Fatal(err)
	}
	second.Now = time.Now().Add(time.Second)
	facts, err := db.ListAt(ctx, review, "", second.Now)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := second.Check(ctx, facts)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(checked, func(c Checked) bool {
		return c.ReviewReply != nil && c.ReviewReply.ID == ack.ID && c.ReviewReply.EarlierNotes == ""
	}) {
		t.Fatalf("the rejected reply still influenced its neighbor: %+v", checked)
	}
	_, packet := ReviewSnapshot(checked).ReviewHistory([]model.Diff{{NewPath: path}}, 8000)
	if strings.Contains(packet, correction.Body) || !strings.Contains(packet, ack.Body) {
		t.Fatalf("ordinary review kept a rejected duplicate or hid an independent response: %s", packet)
	}
}

func TestReviewReplyWithdrawalRetiresItsSourceAndDependentRules(t *testing.T) {
	ctx := t.Context()
	repo := newDiscoveryRepo(t)
	const p = "queue.py"
	const selection = "    return item.ready"
	repo.write(p, "def enqueue(item):\n"+selection+"\n")
	base := repo.commit("Accept queue readiness check")
	repo.write(p, "# Callers receive the eligibility result.\ndef enqueue(item):\n"+selection+"\n")
	head := repo.commit("Describe the accepted result")
	const review = "https://github.com/example/carrier/pull/7"
	const laterReview = "https://github.com/example/carrier/pull/8"
	const created = "2025-08-06T10:00:00Z"
	const published = "2025-08-06T11:00:00Z"
	const independentBody = "Different reviewer confirms the queue is bounded."
	root := Discussion{ID: "start", ReviewID: review, Path: p, URL: review + "#discussion_r6", Body: "The queue might accept pending items.",
		PublishedAt: created, UpdatedAt: created, PublishedRevision: base.Commit, OriginalRevision: base.Commit, StartLine: 2, EndLine: 2, SourceQuote: selection}
	reply := Discussion{ID: "7", ReplyTo: root.ID, ReviewID: review, Path: p, URL: review + "#discussion_r7", Body: "The caller validates readiness first.",
		PublishedAt: published, UpdatedAt: published, PublishedRevision: base.Commit}
	independent := Discussion{ID: "different-reviewer", Path: p, Body: independentBody, UpdatedAt: published}
	otherPR := reply
	otherPR.ReviewID, otherPR.URL, otherPR.Body = laterReview, laterReview+"#discussion_r81", "A separate queue has no readiness requirement."
	earlier := time.Date(2025, 8, 6, 12, 0, 0, 0, time.UTC)
	changes := []model.Diff{{OldPath: p, NewPath: p, Diff: repo.git("diff", "--no-color", base.Commit, head.Commit, "--", p)}}
	manual, err := head.DecideWithCitation(ctx, p, p, "7", "Warn about unused queue capacity.", "The manual note is independent.", 3, 3)
	if err != nil {
		t.Fatal(err)
	}
	manual.ObservedAt = created
	for _, test := range []struct {
		name   string
		legacy bool
		revoke bool
	}{{"reject from the legacy database", true, false}, {"withdraw from the legacy database", true, true}, {"withdraw a linked edition", false, true}} {
		t.Run(test.name, func(t *testing.T) {
			store := testStore(t)
			notes := []Discussion{root, reply, independent}
			result := discoverWithoutRules(t, base, DiscoverOptions{AsOf: earlier, Discussions: notes})
			observations := result.DiscussionObservations()
			var source Citation
			for i := range observations {
				for j := range observations[i].Citations {
					c := &observations[i].Citations[j]
					if c.Reference != reply.ID {
						continue
					}
					if c.ReplySource != reviewNoteID(review, reply.ID) {
						t.Fatalf("the stored source lost the exact reply identity: %+v", c)
					}
					if test.legacy {
						c.ReplySource = ""
					}
					source = *c
				}
			}
			claim := prepareFact(t, base, Fact{Category: CategoryBusinessRule, Authority: AuthorityInferred, Claim: "Only ready items can enter this queue.",
				Scope: p, Source: p, Citations: []Citation{{Kind: "code", Path: p, StartLine: 2, EndLine: 2}, source}})
			all := append(observations, claim, manual)
			if err := store.Save(ctx, all); err != nil {
				t.Fatal(err)
			}
			view := func(at time.Time, id string) (Snapshot, string) {
				t.Helper()
				facts, err := store.ListAt(ctx, id, "", at)
				if err != nil {
					t.Fatal(err)
				}
				tree := head
				tree.Now = at
				checked, err := tree.CheckReview(ctx, base.Commit, facts)
				if err != nil {
					t.Fatal(err)
				}
				snapshot := ReviewSnapshot(checked)
				_, packet := snapshot.ReviewHistory(changes, 16000)
				return snapshot, packet
			}
			assertView := func(at time.Time, active bool) {
				t.Helper()
				snapshot, packet := view(at, review)
				if strings.Contains(packet, reply.Body) != active || !strings.Contains(packet, independentBody) ||
					slices.ContainsFunc(snapshot, func(f Fact) bool { return f.ID == all[len(observations)].ID }) != active {
					t.Fatalf("incorrect review evidence after disposition (active=%t): %s, %+v", active, packet, snapshot)
				}
			}
			assertView(earlier, true)
			id := reviewNoteID(review, reply.ID)
			if test.revoke {
				if err := store.Revoke(ctx, id); err != nil {
					t.Fatal(err)
				}
			} else if _, err := store.Feedback(ctx, head, id, Feedback{Action: FeedbackReject, Reason: "The caller can enqueue pending items."}); err != nil {
				t.Fatal(err)
			}
			head.Now = time.Now().Add(time.Second)
			assertView(head.Now, false)
			assertView(earlier, true)
			if _, packet := view(head.Now, "7"); !strings.Contains(packet, manual.Reason) {
				t.Fatalf("a manual decision in review 7 was hidden by the reply ID: %s", packet)
			}
			resubmitted := reply
			resubmitted.Body = "The author rephrased the original reply."
			resubmitted.UpdatedAt = head.Now.Format(time.RFC3339Nano)
			options := DiscoverOptions{Discussions: []Discussion{resubmitted, independent, otherPR}}
			if err := store.FilterDiscussionInputs(ctx, head, &options); err != nil || !slices.Equal(options.Discussions, []Discussion{independent, otherPR}) {
				t.Fatalf("refresh used a withdrawn reply or suppressed another author/review: %+v (%v)", options.Discussions, err)
			}
			repeated := discoverWithoutRules(t, base, DiscoverOptions{AsOf: head.Now, Discussions: []Discussion{resubmitted}})
			if err := store.Save(ctx, repeated.DiscussionObservations()); err != nil {
				t.Fatal(err)
			}
			if _, packet := view(head.Now, review); strings.Contains(packet, resubmitted.Body) {
				t.Fatalf("rediscovery reintroduced the same withdrawn source: %s", packet)
			}
			assertView(head.Now, false)
			if !test.legacy && test.revoke {
				t.Run("tracked export stays excluded after its only reply is removed", func(t *testing.T) {
					const archive = "review-export.json"
					data, err := json.Marshal([]Discussion{reply})
					if err != nil {
						t.Fatal(err)
					}
					repo.write(archive, string(data))
					current := repo.commit("Archive the review discussion")
					current.Now = head.Now
					notes, err := LoadDiscussions(ctx, repo.dir, filepath.Join(repo.dir, archive))
					if err != nil {
						t.Fatal(err)
					}
					options := DiscoverOptions{AsOf: current.Now, Discussions: notes}
					if err := store.FilterDiscussionInputs(ctx, current, &options); err != nil || len(options.Discussions) != 0 {
						t.Fatalf("withdrawn reply remained an extraction source: %+v (%v)", options.Discussions, err)
					}
					result, err := current.Discover(ctx, options, func(_ context.Context, _, corpus string) (string, error) {
						if strings.Contains(corpus, archive) || strings.Contains(corpus, reply.Body) {
							t.Fatalf("the withdrawn reply reentered through its tracked export: %s", corpus)
						}
						return `{"records":[]}`, nil
					})
					if err != nil || result.SourceKinds["code"] == 0 || result.SourceKinds["discussion"] != 0 {
						t.Fatalf("discovery should still see committed application code: %+v (%v)", result, err)
					}
				})
			}
		})
	}
}
