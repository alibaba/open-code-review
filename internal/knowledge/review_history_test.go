// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package knowledge

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestReviewPacketsPreserveIndependentRankingAndByteLimits(t *testing.T) {
	const p = "billing/charge.go"
	first := Fact{ID: "a", Scope: p, Source: p, Category: CategoryBusinessRule, Authority: AuthorityConfirmed,
		contextStatus: StatusCurrent, ObservedAt: "2025-01-02T00:00:00Z", Claim: strings.Repeat("<", 400)}
	small := first
	small.ID, small.ObservedAt, small.Claim = "c", "2025-01-01T00:00:00Z", "Pay < cap."
	rows := func(a, b Fact) string {
		t.Helper()
		raw, err := json.Marshal([]contextRecord{a.promptRecord(), b.promptRecord()})
		requireNoError(t, err)
		return string(raw)
	}
	// The evidence budget reserves one more byte than the encoded array.
	padding := promptEvidenceBytes - 1 - len(rows(first, small))
	small.Claim += strings.Repeat("<", padding/6) + strings.Repeat("x", padding%6)
	newest := small
	newest.ID, newest.ObservedAt, newest.Claim = "b", "2025-01-03T00:00:00Z", small.Claim+"!"
	s := Snapshot{small, newest, first}
	changes := []model.Diff{{OldPath: p, NewPath: p}}
	shown, text := s.ForReview([]string{p}, nil, changes)
	_, data, ok := strings.Cut(text, "\n")
	if !ok || data != rows(first, small) || len(shown) != 2 || shown[0].ID != first.ID || shown[1].ID != small.ID {
		t.Fatal("the larger middle record displaced a later exact fit or changed the delivered evidence")
	}
	shown, text = s.ReviewHistory(changes, len(reviewHistoryIntro)+promptEvidenceBytes)
	if text != reviewHistoryIntro+rows(newest, first) || len(shown) != 2 || shown[0].ID != newest.ID || shown[1].ID != first.ID {
		t.Fatal("ordinary review did not use its own recency order and exact byte limit")
	}
}

func BenchmarkSnapshotReview(b *testing.B) {
	const p = "billing/charge.go"
	changes := []model.Diff{{OldPath: p, NewPath: p, Diff: "@@ -1 +1 @@\n-charge(1)\n+charge(2)"}}
	facts := make(Snapshot, 128)
	for i := range facts {
		id := strconv.Itoa(i)
		facts[i] = Fact{ID: id, Scope: p, Source: p, Category: CategoryBusinessRule, Authority: AuthorityConfirmed,
			contextStatus: StatusCurrent, Claim: "Charges must be positive.",
			Citations: []Citation{
				{Kind: "code", Path: p, CurrentPath: p, Quote: "if amount > 0 {"},
				{Kind: "discussion", Path: p, Reference: id, ObservedAt: "2025-01-02T03:04:05Z", Quote: "Reject non-positive charges."},
			}}
	}
	for _, n := range []int{8, len(facts)} {
		b.Run("ForReview/"+strconv.Itoa(n), func(b *testing.B) {
			for b.Loop() {
				facts[:n].ForReview([]string{p}, nil, changes)
			}
		})
		b.Run("ReviewHistory/"+strconv.Itoa(n), func(b *testing.B) {
			for b.Loop() {
				facts[:n].ReviewHistory(changes, 8000)
			}
		})
	}
}

func TestReviewHistoryRoutesChangedContractWithoutPromotingDeletedEvidence(t *testing.T) {
	repo := newKnowledgeRepo(t)
	const p = "billing/fees.py"
	const before = "    return 0 if pickup else 4"
	const after = "    return 4"
	repo.write(p, "def fee(pickup):\n"+before+"\n")
	base := repo.commit("Waive charges for pickup")
	discovered, err := base.Discover(t.Context(), DiscoverOptions{Paths: []string{p}}, func(_ context.Context, _ string, corpus string) (string, error) {
		var sources []discoverySource
		requireNoError(t, json.Unmarshal([]byte(corpus), &sources))
		for _, s := range sources {
			if s.Kind == "code" && s.Path == p {
				raw, err := json.Marshal(map[string]any{"records": []discoveryRule{{
					Category: CategoryBusinessRule, Scope: p, Claim: "Pickup has no charge.",
					Citations: []discoveryQuote{{Source: s.ID, Quote: before}},
				}}})
				return string(raw), err
			}
		}
		t.Fatal("missing fee implementation")
		return "", nil
	})
	if err != nil || len(discovered.Facts) != 1 {
		t.Fatalf("discover: %v %v", err, discovered.RejectionReasons)
	}
	repo.write(p, "def fee(pickup):\n"+after+"\n")
	head := repo.commit("Charge for every delivery")
	s, err := head.ReviewSnapshot(t.Context(), base.Commit, discovered.Facts)
	requireNoError(t, err)
	change := model.Diff{OldPath: p, NewPath: p, Diff: "@@ -2 +2 @@\n-" + before + "\n+" + after}
	shown, packet := s.ReviewHistory([]model.Diff{change}, 12000)
	if len(shown) != 1 || shown[0].ContextStatus() != StatusTransition || shown[0].Claim != "" ||
		len(shown[0].Citations) != 0 || !strings.Contains(packet, `"base_claim":"Pickup has no charge."`) ||
		!strings.Contains(packet, `"side":"left"`) || strings.Contains(packet, before) {
		t.Fatalf("base-only rule was lost or promoted: %s (%+v)", packet, s)
	}
	if strings.Contains(packet, `"base_commit":`) || strings.Contains(packet, `"base_scope":`) ||
		!strings.Contains(packet, `"revision":"`+base.Commit+`"`) || !strings.Contains(packet, `"scope":"`+p+`"`) {
		t.Fatal("a repeated base was duplicated or lost")
	}
	s[0].baseCommit = "distinct-accepted-revision"
	if _, text := s.ReviewHistory([]model.Diff{change}, 12000); !strings.Contains(text, `"base_commit":"distinct-accepted-revision"`) {
		t.Fatal("lost the distinct accepted revision")
	}
	change.Diff = "@@ -20 +20 @@\n-pass\n+return"
	if _, packet := s.ReviewHistory([]model.Diff{change}, 12000); packet != "" {
		t.Fatal("a different hunk received the base-only rule")
	}
}

func TestReviewHistoryDiscoveryNeedsScopedEvidence(t *testing.T) {
	f := Fact{ID: "charge", Origin: "discovery", Category: CategoryBusinessRule, Scope: "billing", Source: "billing/fee.go",
		Authority: AuthorityInferred, contextStatus: StatusCandidate, Claim: "Apply the minimum once.", Identifiers: []string{"MinimumFee"},
		Citations: []Citation{{Kind: "code", CurrentPath: "billing/fee.go", CurrentStartLine: 12, CurrentEndLine: 12, Quote: "func MinimumFee() int { return 7 }"}}}
	check := func(f Fact, p, code string, want bool) {
		t.Helper()
		change := model.Diff{OldPath: p, NewPath: p, Diff: "@@ -1 +1 @@\n-x\n+" + code, NewFileContent: code}
		shown, packet := (Snapshot{f}).ReviewHistory([]model.Diff{change}, 12000)
		if (len(shown) == 1) != want || want && (shown[0].Authority != AuthorityInferred || strings.Contains(packet, "verified_connection")) {
			t.Fatalf("%s, %s: %s", p, code, packet)
		}
	}
	check(f, "billing/pay.go", "var charge = MinimumFee()", true)
	check(f, "billing/pay.go", "// MinimumFee()", false)
	check(f, "other/pay.go", "var charge = MinimumFee()", false)
	check(f, "billing/pay.go", "var charge = OtherMinimumFee()", false)
	for _, status := range []string{StatusChanged, StatusConflict, StatusRejected, StatusExpired} {
		f.contextStatus = status
		check(f, "billing/pay.go", "var charge = MinimumFee()", false)
	}
}

func TestCrossFileDiscoveryPrioritizesTwoLiveWitnesses(t *testing.T) {
	const a, b = "billing/charge.go", "billing/export.go"
	local := Fact{ID: "local", Scope: a, Source: a, Claim: "Amounts are integers.",
		Category: CategoryDomainConstraint, Origin: "discovery", contextStatus: StatusCandidate, Authority: AuthorityInferred,
		Identifiers: []string{"Amount"}, Citations: []Citation{{Kind: "code", CurrentPath: a, CurrentStartLine: 1, CurrentEndLine: 1, Quote: "type Amount int"}}}
	both := local
	both.ID, both.Scope, both.Claim = "both", "billing", "Both sides use the same units."
	both.Citations = append(slices.Clone(local.Citations), Citation{Kind: "code", CurrentPath: b, CurrentStartLine: 3, CurrentEndLine: 3, Quote: "var total Amount"})
	check := func(f Fact, paths, names []string, want string) {
		t.Helper()
		s := (Snapshot{local, f}).SelectForChange(paths, names)
		if len(s) < 1 || s[0].ID != want {
			t.Fatalf("expected %s first, got %+v", want, s)
		}
	}
	check(both, []string{a, b}, []string{"Amount"}, "both")
	check(both, []string{a}, []string{"Amount"}, "local")
	check(both, []string{a, b}, nil, "local")
	both.Citations[1].Kind = "history"
	check(both, []string{a, b}, []string{"Amount"}, "local")
}

func TestReviewHistorySourceForNewFile(t *testing.T) {
	repo := newKnowledgeRepo(t)
	repo.write("jobs/runner.py", "def run(): return True\n")
	base := repo.commit("Add runner")
	const p = "jobs/limits.py"
	const quote = "    return count <= 12"
	repo.write(p, "def accepts(count):\n"+quote+"\n")
	head := repo.commit("Add explicit capacity predicate")
	const stamp = "2025-01-02T03:04:05Z"
	cutoff := time.Date(2025, 1, 3, 0, 0, 0, 0, time.UTC)
	comment := Discussion{ID: "note/new-file", Path: p, OriginalRevision: head.Commit, StartLine: 2, EndLine: 2,
		UpdatedAt: stamp, URL: "https://example.org/reviews/1#comment-2", Body: "The carrier accepts exactly 12.\nKeep the inclusive comparison."}
	wrong := comment
	wrong.ID, wrong.SourceQuote = "wrong-anchor", "    return count < 12"
	result, err := base.Discover(t.Context(), DiscoverOptions{AsOf: cutoff, Paths: []string{p}, Discussions: []Discussion{comment, wrong}},
		func(_ context.Context, _, corpus string) (string, error) {
			if strings.Contains(corpus, comment.Body) || strings.Contains(corpus, comment.ID) {
				t.Fatal("proposal-only discussion entered accepted-base rule extraction")
			}
			return `{"records":[]}`, nil
		})
	if err != nil || len(result.DiscussionSources) != 1 || result.DiscussionSources[0].DiscussionAnchor == nil {
		t.Fatalf("expected one independently recorded source, got %+v (%v)", result, err)
	}
	file := filepath.Join(t.TempDir(), "observations.sqlite")
	store, err := Open(t.Context(), file, "review-history", true)
	requireNoError(t, err)
	requireNoError(t, store.Save(t.Context(), result.DiscussionObservations()))
	requireNoError(t, store.Close())
	store, err = Open(t.Context(), file, "review-history", false)
	requireNoError(t, err)
	defer store.Close()
	facts := storedFacts(t, store)
	t.Run("corrupted stored evidence cannot authorize a first-pass note", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			corrupt func(*Fact)
		}{
			{"another source file", func(f *Fact) { f.DiscussionAnchor.Path = "jobs/runner.py" }},
			{"different original text", func(f *Fact) { f.DiscussionAnchor.Quote = "    return count == 12" }},
			{"different original file", func(f *Fact) { f.SourceHash = Digest([]byte("changed file")) }},
			{"different discussion body", func(f *Fact) { f.DiscussionBody += " This condition always applies." }},
		} {
			t.Run(tc.name, func(t *testing.T) {
				f := result.DiscussionSources[0]
				anchor := *f.DiscussionAnchor
				f.DiscussionAnchor = &anchor
				tc.corrupt(&f)
				target := head
				target.Now = cutoff
				checked, err := target.CheckReview(t.Context(), base.Commit, []Fact{f})
				if err != nil || len(checked) != 1 {
					t.Fatalf("checking the stored record: %+v, %v", checked, err)
				}
				shown, _ := ReviewSnapshot(checked).ReviewHistory([]model.Diff{{NewPath: p}}, 8000)
				if checked[0].Status == StatusDiscussionSource || len(shown) != 0 {
					t.Fatalf("corrupted source reached the ordinary review: %+v", checked)
				}
			})
		}
	})
	view := func(before, after Tree, oldPath string) (Snapshot, []historyDiscussion) {
		t.Helper()
		after.Now = cutoff
		checked, err := after.CheckReview(t.Context(), before.Commit, facts)
		requireNoError(t, err)
		snapshot := ReviewSnapshot(checked)
		if snapshot.ForPaths([]string{p}) != "" {
			t.Fatal("proposal-specific or prior-side text entered the established verification path")
		}
		shown, packet := snapshot.ReviewHistory([]model.Diff{{OldPath: oldPath, NewPath: p,
			Diff: repo.git("diff", "--no-color", before.Commit, after.Commit, "--", p)}}, 8000)
		return shown, decodeReviewHistory(t, packet)
	}
	shown, records := view(base, head, "")
	if len(shown) != 1 || len(records) != 1 || records[0].Reference != comment.ID || records[0].Body != comment.Body ||
		records[0].URL != comment.URL || records[0].Original == nil || records[0].Original.Revision != head.Commit ||
		records[0].Current == nil || records[0].Current.Side != "right" || records[0].Current.Start != 2 ||
		shown[0].Authority != AuthorityHistorical || shown[0].IsDecision() {
		t.Fatalf("incorrect scope or original source after reopening the store: %+v (%+v)", records, shown)
	}

	repo.write(p, "# Carrier capacity.\ndef accepts(count):\n"+quote+"\n")
	shifted := repo.commit("Context above the predicate")
	_, records = view(base, shifted, "")
	if len(records) != 1 || records[0].Current.Start != 3 || records[0].Current.Revision != shifted.Commit {
		t.Fatalf("unrelated edits did not project the original source line: %+v", records)
	}

	repo.write(p, "# Carrier capacity.\ndef accepts(count):\n    return count < 10\n")
	replaced := repo.commit("Change the capacity comparison")
	_, records = view(shifted, replaced, p)
	if len(records) != 1 || records[0].Current.Side != "left" || records[0].Current.Revision != shifted.Commit {
		t.Fatalf("replaced comparison should have evidence only on the accepted side: %+v", records)
	}
	if _, records := view(base, replaced, ""); len(records) != 0 {
		t.Fatalf("unrelated old statement was attributed to replacement code: %+v", records)
	}
	repo.git("checkout", "--detach", base.Commit)
	repo.write(p, "def accepts(count):\n"+quote+"\n")
	sibling := repo.commit("Different proposal shares the same expression")
	if _, records := view(base, sibling, ""); len(records) != 0 {
		t.Fatalf("unaccepted sibling was treated as evidence: %+v", records)
	}

	// A squash can land the exact cited code without retaining the original
	// proposal commit. Training at that accepted version proves the connection.
	landed := discoverWithoutRules(t, sibling, DiscoverOptions{AsOf: cutoff, Scope: p, Discussions: []Discussion{comment}})
	repo.write(p, "# Keep the documented limit.\ndef accepts(count):\n"+quote+"\n")
	target := repo.commit("Document the landed comparison")
	target.Now = cutoff
	checked, err := target.CheckReview(t.Context(), sibling.Commit, landed.DiscussionSources)
	requireNoError(t, err)
	_, packet := ReviewSnapshot(checked).ReviewHistory([]model.Diff{{OldPath: p, NewPath: p,
		Diff: repo.git("diff", "--no-color", sibling.Commit, target.Commit, "--", p)}}, 8000)
	landedRecords := decodeReviewHistory(t, packet)
	if len(landedRecords) != 1 || landedRecords[0].Original.Revision != head.Commit || landedRecords[0].Current.Start != 3 {
		t.Fatalf("a proven squash did not retain the original source and current line: %+v", landedRecords)
	}
}

func TestVersionedFileReviewWithoutAnExecutableLine(t *testing.T) {
	repo := newKnowledgeRepo(t)
	repo.write("runner.py", "def run(): return True\n")
	base := repo.commit("Add runner")
	const p = "limits.py"
	repo.write(p, "def accepts(count):\n\n    return count <= 12\n")
	head := repo.commit("Add capacity policy")
	head.Now = time.Date(2025, 1, 3, 0, 0, 0, 0, time.UTC)
	note := Discussion{ID: "file-review", Path: p, OriginalRevision: head.Commit, UpdatedAt: "2025-01-02T03:04:05Z",
		Body: "The capacity limit includes the last available slot."}
	blank := note
	blank.ID, blank.StartLine, blank.EndLine = "blank-separator", 2, 2
	missing, falseQuote := blank, blank
	missing.ID, missing.StartLine, missing.EndLine = "outside-file", 20, 20
	falseQuote.ID, falseQuote.SourceQuote = "false-quote", "    return True"
	result, err := base.Discover(t.Context(), DiscoverOptions{Paths: []string{p}, AsOf: head.Now,
		Discussions: []Discussion{note, blank, missing, falseQuote}}, func(_ context.Context, _, corpus string) (string, error) {
		if strings.Contains(corpus, note.Body) {
			t.Fatal("a file that exists only on the proposal supplied an accepted-base constraint")
		}
		return `{"records":[]}`, nil
	})
	if err != nil || len(result.DiscussionSources) != 2 {
		t.Fatalf("expected two file-level discussions, got %+v, %v", result.DiscussionSources, err)
	}
	checked, err := head.CheckReview(t.Context(), base.Commit, result.DiscussionObservations())
	requireNoError(t, err)
	snapshot := ReviewSnapshot(checked)
	if text := snapshot.ForPaths([]string{p}); text != "" {
		t.Fatalf("file-level history supplied a binding rule: %s", text)
	}
	shown, packet := snapshot.ReviewHistory([]model.Diff{{NewPath: p}}, 8000)
	rows := decodeReviewHistory(t, packet)
	if len(shown) != 2 || len(rows) != 2 {
		t.Fatalf("file-level history missing from the actual review: %s", packet)
	}
	for _, row := range rows {
		if row.Body != note.Body || row.Original == nil || row.Original.Revision != head.Commit || row.Current == nil ||
			row.Current.Path != p || row.Current.Revision != head.Commit || row.Current.Start != 0 ||
			row.Reference == blank.ID && row.Original.Start != 2 {
			t.Fatalf("a file binding lost its origin or invented a verified code line: %+v", row)
		}
	}
	repo.write(p, "def accepts(count):\n    return 0 < count <= 12\n")
	later := repo.commit("Handle empty requests")
	later.Now = head.Now
	checked, err = later.CheckReview(t.Context(), head.Commit, result.DiscussionSources)
	requireNoError(t, err)
	if shown, _ := ReviewSnapshot(checked).ReviewHistory([]model.Diff{{NewPath: p, OldPath: p}}, 8000); len(shown) != 2 {
		t.Fatalf("the previously verified file was lost when an accepted line changed: %+v", checked)
	}
	repo.git("checkout", "--detach", base.Commit)
	repo.write(p, "def completely_different(): return False\n")
	sibling := repo.commit("Independent proposal")
	sibling.Now = head.Now
	checked, err = sibling.CheckReview(t.Context(), base.Commit, result.DiscussionSources)
	requireNoError(t, err)
	if shown, _ := ReviewSnapshot(checked).ReviewHistory([]model.Diff{{NewPath: p}}, 8000); len(shown) > 0 {
		t.Fatalf("the same filename in an unrelated proposal inherited a review: %+v", shown)
	}
}

func TestReviewHistoryLegacyProposalAndCompleteRecords(t *testing.T) {
	repo := newKnowledgeRepo(t)
	repo.write("existing.py", "def existing(): return True\n")
	base := repo.commit("Add existing implementation")
	const p = "introduced.py"
	repo.write(p, "def introduced(): return True\n")
	head := repo.commit("Add the proposal implementation")
	const stamp = "2025-01-02T03:04:05Z"
	head.Now = time.Date(2025, 1, 3, 0, 0, 0, 0, time.UTC)
	const body = "Explanation from the original review.\nThis detail refers to the cited proposal."
	result := discoverWithoutRules(t, head, DiscoverOptions{AsOf: head.Now, Discussions: []Discussion{
		{ID: "legacy", Path: p, UpdatedAt: stamp, Body: body},
	}})
	if len(result.DiscussionSources) != 1 || result.DiscussionSources[0].DiscussionAnchor != nil {
		t.Fatalf("expected one legacy observation bound to the reviewed commit: %+v", result.DiscussionSources)
	}
	source := result.DiscussionSources[0]
	checked, err := head.CheckReview(t.Context(), base.Commit, []Fact{source})
	requireNoError(t, err)
	changes := []model.Diff{{NewPath: p, Diff: "@@ -0,0 +1 @@\n+def introduced(): return True"}}
	snapshot := ReviewSnapshot(checked)
	if len(snapshot) != 1 || snapshot.ForPaths([]string{p}) != "" {
		t.Fatalf("incorrect proposal-only status for a legacy observation: %+v", snapshot)
	}
	shown, packet := snapshot.ReviewHistory(changes, 8000)
	records := decodeReviewHistory(t, packet)
	if len(shown) != 1 || len(records) != 1 || records[0].Body != body || records[0].InspectedRevision != head.Commit {
		t.Fatalf("legacy body was lost: %+v", records)
	}
	if _, other := snapshot.ReviewHistory([]model.Diff{{NewPath: "other/introduced.py"}}, 8000); other != "" {
		t.Fatalf("a same-named file inherited the historical context: %s", other)
	}
	short := snapshot[0]
	long := short
	long.ID, long.DiscussionBody, long.ObservedAt = "long", strings.Repeat("a", 2000), "2025-01-03T00:00:00Z"
	shown, packet = (Snapshot{short, long}).ReviewHistory(changes, len(packet))
	if len(shown) != 1 || shown[0].ID != short.ID || decodeReviewHistory(t, packet)[0].Body != body {
		t.Fatalf("a long observation displaced the complete shorter record: %s", packet)
	}
	if (Snapshot{short}).Identity() == (Snapshot{long}).Identity() {
		t.Fatal("resume identity does not distinguish historical text")
	}
	long = short
	long.DiscussionBody += "\nA revised detail."
	if (Snapshot{short}).Identity() == (Snapshot{long}).Identity() {
		t.Fatal("a body-only change must invalidate resume")
	}
}

func TestReviewHistoryIncludesCompleteLinkedReply(t *testing.T) {
	const p = "jobs/review.py"
	const rev = "1111111111111111111111111111111111111111"
	const when = "2025-01-02T03:04:05Z"
	reply := Fact{ID: "reply", Source: p, Scope: p, Revision: rev, ObservedAt: when,
		Finding: strings.Repeat("Check the original claim. ", 64), Reason: strings.Repeat("Read the current caller. ", 64),
		contextStatus: StatusHistorical, ReviewID: "review/5",
		ReviewReply: &ReviewReply{ID: "reply-7", ReplyTo: "comment-5", URL: "https://example.org/review/5#reply-7",
			OriginalURL: "https://example.org/review/5#comment-5", OriginalRevision: rev, StartLine: 1, EndLine: 2, PublishedAt: when},
		Citations: []Citation{{Path: p, Revision: rev, StartLine: 3, EndLine: 4}},
	}
	changes := []model.Diff{{OldPath: p, NewPath: p, Diff: "@@ -3 +3,2 @@\n-old\n+new\n+context"}}
	shown, packet := (Snapshot{reply}).ReviewHistory(changes, 10000)
	records := decodeReviewHistory(t, packet)
	if len(shown) != 1 || len(records) != 1 || records[0].OriginalComment != reply.Finding || records[0].Reply != reply.Reason ||
		records[0].OriginalURL != reply.ReviewReply.OriginalURL || records[0].Original.Revision != rev || records[0].Current.Start != 3 {
		t.Fatalf("a linked reply was clipped or lost its source: %+v", records)
	}
	hunk := ReviewReplyHunk{Submitted: Citation{Path: p, Revision: rev, StartLine: 3, EndLine: 3, Quote: "old"},
		Current: Citation{Path: p, Revision: "2222222222222222222222222222222222222222", StartLine: 3, EndLine: 3, Quote: "new"}}
	reply.ReviewReply.Change = &ReviewReplyChange{Hunks: []ReviewReplyHunk{hunk}}
	full := (Snapshot{reply}).HistoryPacket(changes, 10000)
	if full.Limited || len(full.PartialIDs) != 0 {
		t.Fatal("reported a complete correction as partial")
	}
	updatedRecords := decodeReviewHistory(t, full.HistoryText())
	if len(updatedRecords) != 1 || len(updatedRecords[0].ChangesSinceReply) != 1 || updatedRecords[0].ChangesSinceReply[0] != hunk {
		t.Fatalf("revision-specific code at reply time and review time was lost: %+v", updatedRecords)
	}
	compact := (Snapshot{reply}).HistoryPacket(changes, len(packet))
	if compact.HistoryText() != packet || !compact.Limited || !slices.Equal(compact.PartialIDs, []string{reply.ID}) {
		t.Fatal("a large change displaced a correction that fit with its original source locations")
	}
	omitted := (Snapshot{reply}).HistoryPacket(changes, len(packet)-1)
	if !omitted.Limited || len(omitted.Facts) != 0 || len(omitted.PartialIDs) != 0 || omitted.HistoryText() != "" {
		t.Fatal("an incomplete original comment was attributed to the reviewer")
	}
}

func TestReviewHistoryIncludesManualDecisionOnlyInItsReview(t *testing.T) {
	repo := newKnowledgeRepo(t)
	const p = "limits.py"
	repo.write(p, "def accepts(count):\n    return count < 12\n")
	base := repo.commit("Add the original predicate")
	repo.write(p, "def accepts(count):\n    return count <= 12\n")
	head := repo.commit("Use the documented capacity")
	const reviewID = "checkout-review-7"
	const finding = "The upper limit should be exclusive."
	const reason = "A carrier can load exactly 12 parcels."
	fact, err := head.DecideWithCitation(t.Context(), p, p, reviewID, finding, reason, 2, 2)
	requireNoError(t, err)
	store := testStore(t)
	if err = store.Save(t.Context(), []Fact{fact}); err != nil {
		t.Fatal(err)
	}
	view := func(after Tree, review string) []historyDiscussion {
		t.Helper()
		facts, err := store.List(t.Context(), review, "")
		requireNoError(t, err)
		checked, err := after.CheckReview(t.Context(), base.Commit, facts)
		requireNoError(t, err)
		_, packet := ReviewSnapshot(checked).ReviewHistory([]model.Diff{{OldPath: p, NewPath: p,
			Diff: repo.git("diff", "--no-color", base.Commit, after.Commit, "--", p)}}, 8000)
		return decodeReviewHistory(t, packet)
	}
	if got := view(head, "different-review"); len(got) != 0 {
		t.Fatalf("another review saw the private decision: %+v", got)
	}
	got := view(head, reviewID)
	if len(got) != 1 || got[0].ReviewID != reviewID || got[0].OriginalComment != finding || got[0].DecisionReason != reason ||
		got[0].SourceRevision != head.Commit || got[0].Original.Start != 2 || got[0].Current.Start != 2 || got[0].Current.Revision != head.Commit {
		t.Fatalf("early decision lost its review, rationale or current source: %+v", got)
	}
	repo.write(p, "def accepts(count):\n    return count <= 8\n")
	if got := view(repo.commit("Reduce the available capacity"), reviewID); len(got) != 0 {
		t.Fatalf("a decision about the previous operation was reused after its code changed: %+v", got)
	}
}

func TestReviewHistoryRequiresVerifiedCrossFileEdit(t *testing.T) {
	const source, linked, other = "service/source.py", "service/use.py", "service/other.py"
	const revision = "2222222222222222222222222222222222222222"
	const ref = "original-note"
	witness := Citation{Kind: "code", Path: linked, Reference: ref, Symbol: "dispatch", CurrentPath: linked, CurrentStartLine: 3, CurrentEndLine: 5}
	dated := Fact{ID: "original-discussion", Scope: source, Source: source, Category: CategoryDiscussionSource, Authority: AuthorityHistorical,
		contextStatus: StatusDiscussionSource, DiscussionBody: "The dispatch path handles the retry budget.", reviewRevision: revision,
		Citations: []Citation{{Kind: "discussion", Path: source, Reference: ref}}, ScopeWitnesses: []Citation{witness}}
	candidate := Fact{ID: "candidate-rule", Scope: source, Source: source, Category: CategoryBusinessRule, Authority: AuthorityInferred,
		contextStatus: StatusCandidate, Claim: "Retry after a temporary failure", reviewRevision: revision,
		AcceptedCall: &AcceptedCall{CallerPath: linked, Caller: "dispatch", CalleePath: source, Callee: "try_send"},
		Citations:    []Citation{witness},
	}
	unrelated := dated
	unrelated.ID = "unchecked-symbol"
	unrelated.Citations = []Citation{{Kind: "discussion", Path: source, Reference: "different-note"}}
	changes := []model.Diff{{OldPath: linked, NewPath: linked, Diff: "@@ -3,3 +3,3 @@\n def dispatch():\n-    retry(3)\n+    retry(4)\n     return True"}}
	shown, packet := (Snapshot{dated, candidate, unrelated}).ReviewHistory(changes, 12000)
	if len(shown) != 2 || !strings.Contains(packet, dated.DiscussionBody) || !strings.Contains(packet, candidate.Claim) ||
		strings.Contains(packet, unrelated.ID) || shown[0].Scope != source || shown[1].Authority != AuthorityInferred {
		t.Fatalf("incorrect cross-file evidence or widened scope: %+v\n%s", shown, packet)
	}
	records := decodeReviewHistory(t, packet)
	if records[0].Connection == nil || records[0].Connection.Path != linked || records[0].Connection.Revision != revision {
		t.Fatalf("cross-file discussion did not identify its verified linkage: %+v", records)
	}
	for _, change := range []model.Diff{
		{OldPath: other, NewPath: other, Diff: changes[0].Diff},
		{OldPath: linked, NewPath: linked, Diff: "@@ -3,4 +3,4 @@\n def dispatch():\n     retry(3)\n     return True\n-# unrelated\n+# revised"},
	} {
		if _, packet := (Snapshot{dated, candidate}).ReviewHistory([]model.Diff{change}, 12000); packet != "" {
			t.Fatalf("same symbol or unchanged surrounding code is insufficient: %s", packet)
		}
	}
}

func decodeReviewHistory(t *testing.T, packet string) []historyDiscussion {
	t.Helper()
	if packet == "" {
		return nil
	}
	data, ok := strings.CutPrefix(packet, reviewHistoryIntro)
	if !ok {
		t.Fatalf("missing review history instructions: %s", packet)
	}
	var records []historyDiscussion
	if err := json.Unmarshal([]byte(data), &records); err != nil {
		t.Fatalf("invalid review history JSON: %v", err)
	}
	return records
}

func TestReviewHistoryRanksTheChangedOperationAndRetainsRuleScope(t *testing.T) {
	const file = "orders.go"
	changes := []model.Diff{{NewPath: file, OldPath: file, Diff: "@@ -10 +10 @@\n- oldTotal()\n+ newTotal()"}}
	anchored := Fact{ID: "fee-decision", Source: file, Scope: file, Category: CategoryDiscussionSource,
		contextStatus: StatusDiscussionSource, DiscussionBody: "Reduced shipping applies to prepaid orders.",
		Citations:   []Citation{{Kind: "discussion", Path: file, Reference: "r1", Landing: &DiscussionLanding{OriginalStart: 7, OriginalEnd: 7}}},
		historySide: "right", historyWitness: &Citation{Path: file, StartLine: 10, EndLine: 10}}
	distant := anchored
	distant.ID, distant.historyWitness = "separate-operation", &Citation{Path: file, StartLine: 50, EndLine: 50}
	current := Fact{ID: "charge-cap", Scope: file, Source: "policy.yml", Category: CategoryBusinessRule,
		contextStatus: StatusCurrent, Authority: AuthorityConfirmed, Claim: "Card charges have a maximum."}
	external := current
	external.ID, external.Scope = "other-scope", "other.go"
	external.ScopeWitnesses = []Citation{{Kind: "code", Path: file, CurrentPath: file, CurrentStartLine: 10, CurrentEndLine: 10, Symbol: "newTotal"}}
	schema := Fact{ID: "tax-rate", Scope: file, Source: "tax.json", Category: CategorySchema, Keyword: "const",
		Property: "region", Value: json.RawMessage(`"local"`), contextStatus: StatusVerified}
	all := Snapshot{distant, current, schema, anchored, external}
	shown, packet := all.ReviewHistory(changes, 16000)
	if len(shown) != 5 || shown[0].ID != anchored.ID || shown[1].ID != external.ID || shown[1].ContextStatus() != StatusCandidate ||
		shown[4].ID != distant.ID || external.ContextStatus() != StatusCurrent {
		t.Fatalf("a file-level lead or out-of-scope rule took priority over changed code: %+v", shown)
	}
	records := decodeReviewHistory(t, packet)
	if records[0].Original == nil || records[0].Original.Start != 7 || records[0].Current.Start != 10 {
		t.Fatalf("the historical and current locations were confused: %+v", records[0])
	}
	binary := changes[0]
	binary.IsBinary = true
	if shown, _ := all.ReviewHistory([]model.Diff{binary}, 16000); len(shown) != 0 {
		t.Fatal("a binary file matched code evidence")
	}
	if shown, _ := all.ReviewHistory(changes, len(reviewHistoryIntro)); len(shown) != 0 {
		t.Fatal("a record was marked as delivered without space for it")
	}
}

func TestReviewHistoryFindsFeedbackRuleByAffectedIdentifier(t *testing.T) {
	const source = "billing/rounding.go"
	const caller = "billing/import.go"
	const commentID = "original-review/reply-7"
	const observation = "2025-04-01T00:00:00Z"
	const contract = "RoundAmount keeps the ledger precision for imported charges."
	learned := Fact{
		ID: "import-rounding", Scope: "billing", Source: source,
		Category: CategoryDomainConstraint, Authority: AuthorityInferred,
		contextStatus: StatusCandidate, Claim: contract, Identifiers: []string{"RoundAmount"},
		Citations: []Citation{
			{Kind: "code", Path: source, CurrentPath: source, CurrentStartLine: 3, CurrentEndLine: 3,
				Quote: "func RoundAmount(amount Amount) Amount { return amount }"},
			{Kind: "discussion", Path: "obsolete/import.go", Reference: commentID, ObservedAt: observation,
				Quote: "The import should keep the same precision as the ledger."},
		},
	}
	change := model.Diff{
		NewPath: caller, OldPath: caller,
		Diff:           "@@ -3 +3 @@\n-func importCharge(a Amount) Amount { return a }\n+func importCharge(a Amount) Amount { return RoundAmount(a) }",
		NewFileContent: "package billing\n\nfunc importCharge(a Amount) Amount { return RoundAmount(a) }\n",
	}
	t.Run("new caller in the evidenced scope", func(t *testing.T) {
		shown, packet := (Snapshot{learned}).ReviewHistory([]model.Diff{change}, 12000)
		if len(shown) != 1 || shown[0].ContextStatus() != StatusCandidate ||
			!strings.Contains(packet, contract) || !strings.Contains(packet, commentID) ||
			strings.Contains(packet, "verified_connection") {
			t.Fatalf("wanted a sourced candidate without asserting a verified connection: %s", packet)
		}
	})
	t.Run("file scope remains narrow when a separate test links the operation", func(t *testing.T) {
		fileScoped := learned
		fileScoped.Scope = source
		if shown, _ := (Snapshot{fileScoped}).ReviewHistory([]model.Diff{change}, 12000); len(shown) != 0 {
			t.Fatal("a file-scoped rule entered a sibling change without independent evidence")
		}
		fileScoped.Citations = slices.Clone(fileScoped.Citations)
		fileScoped.Citations = append(fileScoped.Citations, Citation{
			Kind: "test", Path: "billing/rounding_test.go", CurrentPath: "billing/rounding_test.go",
			Quote: "if got := RoundAmount(12.75); got != 12.75 {",
		})
		shown, _ := (Snapshot{fileScoped}).ReviewHistory([]model.Diff{change}, 12000)
		if len(shown) != 1 || shown[0].Scope != source || shown[0].ContextStatus() != StatusCandidate {
			t.Fatalf("shared current evidence did not route the candidate without widening scope: %+v", shown)
		}
		fileScoped.Citations[2].Quote = "if got := RefundAmount(12.75); got != 12.75 {"
		if shown, _ := (Snapshot{fileScoped}).ReviewHistory([]model.Diff{change}, 12000); len(shown) != 0 {
			t.Fatal("a separate witness for a different operation expanded routing")
		}
	})
	for _, tc := range []struct {
		name string
		edit func(*Fact, *model.Diff)
	}{
		{"unrelated component", func(_ *Fact, change *model.Diff) {
			change.NewPath, change.OldPath = "shipping/import.go", "shipping/import.go"
		}},
		{"comment mentions the identifier", func(_ *Fact, change *model.Diff) {
			change.Diff = "@@ -3 +3 @@\n-// Old explanation\n+// RoundAmount is used by billing."
			change.NewFileContent = "package billing\n\n// RoundAmount is used by billing.\n"
		}},
		{"partial name", func(_ *Fact, change *model.Diff) {
			change.Diff = strings.ReplaceAll(change.Diff, "RoundAmount", "PreRoundAmount")
			change.NewFileContent = strings.ReplaceAll(change.NewFileContent, "RoundAmount", "PreRoundAmount")
		}},
		{"ordinary inferred rule", func(f *Fact, _ *model.Diff) {
			f.Citations = f.Citations[:1]
		}},
		{"current witness absent", func(f *Fact, _ *model.Diff) {
			f.Citations[0].CurrentPath = ""
		}},
		{"contract changed", func(f *Fact, _ *model.Diff) {
			f.contextStatus = StatusChanged
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate, edited := learned, change
			candidate.Citations = append([]Citation(nil), learned.Citations...)
			tc.edit(&candidate, &edited)
			if shown, packet := (Snapshot{candidate}).ReviewHistory([]model.Diff{edited}, 12000); len(shown) != 0 {
				t.Fatalf("unrelated or unsupported rule entered ordinary review: %s", packet)
			}
		})
	}
}
