// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package knowledge

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/model"
)

func discoverWithoutRules(t *testing.T, tree Tree, opts DiscoverOptions) DiscoveryResult {
	t.Helper()
	result, err := tree.Discover(t.Context(), opts, func(context.Context, string, string) (string, error) {
		return `{"records":[]}`, nil
	})
	if err != nil || len(result.Facts) != 0 {
		t.Fatalf("empty extraction: %+v, %v", result, err)
	}
	return result
}

func TestDiscussionEditionsAcrossRevisions(t *testing.T) {
	repo := newKnowledgeRepo(t)
	repo.write("code", "one")
	base := repo.commit("base")
	repo.write("code", "two")
	accepted := repo.commit("accepted")
	repo.write("code", "three")
	head := repo.commit("head")
	repo.git("checkout", "-q", "--detach", base.Commit)
	repo.write("code", "other")
	sibling := repo.commit("other")
	t.Run("share only proven history", func(t *testing.T) {
		r := newRechecker(t.Context(), head)
		r.reviewBase = accepted.Commit
		origin := r.atRevision(accepted.Commit)
		if !r.ancestor(accepted.Commit) {
			t.Fatal("expected the accepted commit to precede head")
		}
		r.confirmAncestors(map[string]bool{base.Commit: true, accepted.Commit: true})
		if !r.reachable[base.Commit] || !origin.reachable[base.Commit] || r.ancestor(sibling.Commit) {
			t.Fatal("unexpected shared ancestry")
		}
		if reachable, known := origin.reachable[sibling.Commit]; !known || reachable {
			t.Fatal("a commit outside head cannot be an ancestor of its base")
		}
		r.confirmAncestors(map[string]bool{base.Commit: true, head.Commit: true})
		if !r.ancestor(head.Commit) || origin.ancestor(head.Commit) {
			t.Fatal("a mixed batch must still distinguish head-only history")
		}
		missing := strings.Repeat("e", 40)
		r.ancestor(missing)
		if _, known := origin.reachable[missing]; known {
			t.Fatal("failed Git read treated as an ancestry proof")
		}
	})
	t.Run("divergent base", func(t *testing.T) {
		r := newRechecker(t.Context(), head)
		r.reviewBase = sibling.Commit
		if r.ancestor(sibling.Commit) {
			t.Fatal("expected divergent history")
		}
		r.confirmAncestors(map[string]bool{base.Commit: true, accepted.Commit: true})
		if !r.reachable[accepted.Commit] || r.atRevision(sibling.Commit).ancestor(accepted.Commit) {
			t.Fatal("head-only history was shared with a divergent base")
		}
	})
	note := func(revision string) Fact {
		return Fact{Category: CategoryDiscussionSource, Revision: head.Commit, ObservedAt: "2025-01-01T00:00:00Z",
			Citations: []Citation{{Kind: "discussion", Reference: revision, Revision: revision}}}
	}
	facts := []Fact{note(base.Commit), note(accepted.Commit)}
	for _, other := range []string{"", sibling.Commit, strings.Repeat("e", 40)} {
		input := facts
		if other != "" {
			input = append(input, note(other))
		}
		editions := newRechecker(t.Context(), head).discussionEditions(input)
		if len(editions.latest) != 2 || !editions.admits(facts[0]) || !editions.admits(facts[1]) {
			t.Fatalf("accepted history changed with %q: %+v", other, editions.latest)
		}
	}
}

func TestDiscoveryUsesRepairedFeedbackWithIndependentCurrentEvidence(t *testing.T) {
	const p, testPath = "shipping/shipment.go", "shipping/shipment_test.go"
	const original = "\treturn paid || reserved"
	const body = "Reservation or payment alone cannot authorize shipment."
	const testLine = "\tif CanShip(true, false) || CanShip(false, true) || !CanShip(true, true) {"
	repo := newKnowledgeRepo(t)
	repo.write(p, "package shipping\n\nfunc CanShip(paid, reserved bool) bool {\n"+original+"\n}\n")
	old := repo.commit("Initial shipment authorization")
	repo.write(p, "package shipping\n\nfunc CanShip(paid, reserved bool) bool {\n\treturn paid && reserved\n}\n")
	repo.write(testPath, "package shipping\n\nimport \"testing\"\n\nfunc TestCanShip(t *testing.T) {\n"+testLine+"\n\t\tt.Fatal(\"both payment and reservation are required\")\n\t}\n}\n")
	tree := repo.commit("Require both payment and reservation")
	repo.write(p, "package shipping\n\nfunc CanShip(paid, reserved bool) bool {\n\treturn false\n}\n")
	proposal := repo.commit("Propose pausing all shipments")
	cutoff := time.Date(2025, 5, 4, 0, 0, 0, 0, time.UTC)
	tree.Now = cutoff
	note := Discussion{ID: "shipping-authorization", Path: p, OriginalRevision: old.Commit, StartLine: 4, EndLine: 4, Body: body,
		UpdatedAt: cutoff.Add(-48 * time.Hour).Format(time.RFC3339)}
	expired := note
	expired.ID, expired.Body, expired.ExpiresAt = "expired", "Expired shipment feedback.", cutoff.Format(time.RFC3339)
	future := note
	future.ID, future.Body, future.UpdatedAt = "future", "Future shipment feedback.", cutoff.Add(time.Hour).Format(time.RFC3339)
	unmerged := note
	unmerged.ID, unmerged.Body, unmerged.Revision, unmerged.OriginalRevision = "unmerged", "Unaccepted shipment proposal.", proposal.Commit, proposal.Commit
	detached := unmerged
	detached.ID, detached.Body, detached.Revision = "detached", "Unbound shipment proposal.", ""
	opts := DiscoverOptions{Scope: "shipping", AsOf: cutoff, Discussions: []Discussion{note, expired, future, unmerged, detached}}
	var calls int
	result, err := tree.Discover(t.Context(), opts, func(_ context.Context, _ string, corpus string) (string, error) {
		calls++
		var input []discoverySource
		requireNoError(t, json.Unmarshal([]byte(corpus), &input))
		var discussionID, testID string
		for _, source := range input {
			if source.Kind == "discussion" {
				if source.Reference != note.ID || source.Text != note.Body {
					t.Fatalf("ineligible discussion entered extraction: %+v", source)
				}
				discussionID = source.ID
			}
			if source.Kind == "test" && strings.Contains(source.Text, testLine) {
				testID = source.ID
			}
			if strings.Contains(source.Text, "return false") {
				t.Fatalf("proposal-only code entered extraction: %+v", source)
			}
		}
		if discussionID == "" || testID == "" {
			t.Fatalf("missing historical feedback or current test evidence: %s", corpus)
		}
		return fmt.Sprintf(`{"records":[
			{"category":"business-rule","claim":"A shipment requires payment and a reservation.","scope":"shipping","identifiers":["CanShip"],"citations":[{"source":%q,"quote":%q},{"source":%q,"quote":%q}]},
			{"category":"business-rule","claim":"The original discussion alone is authoritative.","scope":"shipping","citations":[{"source":%q,"quote":%q}]}
		]}`, discussionID, body, testID, testLine, discussionID, body), nil
	})
	if err != nil || calls != 1 || len(result.Facts) != 1 || result.Rejected != 1 ||
		!slices.Contains(result.RejectionReasons, "record 2: missing current code, test or configuration evidence") {
		t.Fatalf("discovery did not require independent current evidence: %+v (%v, %d calls)", result, err, calls)
	}
	rule := result.Facts[0]
	if rule.Authority != AuthorityInferred || rule.Source != testPath || len(rule.Citations) != 2 ||
		rule.Citations[0].Reference != note.ID || rule.Citations[0].Quote != body || rule.Citations[1].Revision != tree.Commit {
		t.Fatalf("incorrect evidence for inferred rule: %+v", rule)
	}
	db := testStore(t)
	requireNoError(t, db.Save(t.Context(), append(result.DiscussionObservations(), rule)))
	if !slices.ContainsFunc(checkedFacts(t, tree, storedFacts(t, db)), func(c Checked) bool {
		return c.ID == discussionSourceID(note.ID) && c.Status == StatusHistorical && c.DiscussionAnchor != nil && c.DiscussionAnchor.Quote == original
	}) {
		t.Fatal("the verified original discussion did not remain available as history")
	}
	status := func(tr Tree) string {
		for _, c := range checkedFacts(t, tr, storedFacts(t, db)) {
			if c.Claim == rule.Claim {
				return c.Status
			}
		}
		return ""
	}
	if got := status(tree); got != StatusCandidate {
		t.Fatalf("inferred rule with current proof: %q", got)
	}
	excluded := tree
	excluded.AllowPath = func(path string) bool { return path != p }
	if got := status(excluded); got == StatusCandidate || got == StatusCurrent {
		t.Fatalf("rule survived a source exclusion: %q", got)
	}
	edit := note
	edit.Body, edit.UpdatedAt = "Correction to the authorization requirement.", cutoff.Add(time.Hour).Format(time.RFC3339)
	editedTree := tree
	editedTree.Now = cutoff.Add(time.Hour)
	requireNoError(t, db.Save(t.Context(), discoverWithoutRules(t, editedTree, DiscoverOptions{AsOf: editedTree.Now, Discussions: []Discussion{edit}}).DiscussionObservations()))
	if got := status(editedTree); got != StatusSuperseded {
		t.Fatalf("editing original evidence left the old rule active: %q", got)
	}
	requireNoError(t, db.Revoke(t.Context(), discussionSourceID(note.ID)))
	if got := status(tree); got != "" {
		t.Fatalf("withdrawn source's rule is still stored for review: %q", got)
	}
}

func storedFacts(t *testing.T, db *Store) []Fact {
	t.Helper()
	facts, err := db.List(t.Context(), "", "")
	requireNoError(t, err)
	return facts
}

func TestEmptyStoredDiscussionSourceCitations(t *testing.T) {
	repo := newKnowledgeRepo(t)
	repo.write("queue.py", "def dispatch(): return True\n")
	tree := repo.commit("accept dispatch")
	db := testStore(t)
	requireNoError(t, db.Save(t.Context(), []Fact{{Category: CategoryDiscussionSource, Authority: AuthorityHistorical, Origin: "discovery", Scope: "queue.py", Source: "queue.py", Revision: tree.Commit, ObservedAt: "2025-04-01T12:00:00Z"}}))
	if got := checkedFacts(t, tree, storedFacts(t, db)); len(got) != 0 {
		t.Fatalf("incomplete discussion source was admitted: %+v", got)
	}
}

func TestDirectDiscussionSourcesWithoutExtractedRule(t *testing.T) {
	ctx := t.Context()
	repo := newKnowledgeRepo(t)
	const path = "jobs/dispatch.py"
	repo.write(path, "def dispatch(event):\n    return event.name\n")
	repo.write("jobs/worker.py", "def start(): return 1\n")
	repo.write("notes.md", "A reference manual\n")
	repo.write("private.py", "def private(): return True\n")
	base := repo.commit("implement dispatcher")
	const before = "2024-01-17T10:00:00Z"
	const after = "2024-04-17T10:00:00Z"
	cutoff := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	base.Now = cutoff
	base.AllowPath = func(p string) bool { return p != "private.py" }
	one := Discussion{ID: "mr:12/note:1", Body: "Deliver the event before the worker closes.\r\nPreserve its displayed name.", Path: path,
		UpdatedAt: before, Revision: base.Commit, URL: "https://example.org/p/merge_requests/12#note_1"}
	two := Discussion{ID: "mr:12/note:2", Body: "Deliver the event only after the worker closes.", Path: path, UpdatedAt: before}
	notes := []Discussion{one, two, one,
		{ID: "future", Body: "Later note", Path: path, UpdatedAt: after},
		{ID: "undated", Body: "Undated", Path: path}, {ID: "unscoped", Body: "No file named", UpdatedAt: before},
		{ID: "manual", Body: "Manual only", Path: "notes.md", UpdatedAt: before},
		{ID: "private", Body: "Private file", Path: "private.py", UpdatedAt: before},
		{ID: "unknown", Body: "Missing file", Path: "missing.py", UpdatedAt: before},
		{ID: "pasted", Body: "api_key = 'actualCredential123'", Path: path, UpdatedAt: before},
	}
	result := discoverWithoutRules(t, base, DiscoverOptions{Paths: []string{path}, Discussions: notes, AsOf: cutoff})
	if len(result.DiscussionSources) != 2 {
		t.Fatalf("expected just two independently scoped discussions, got %+v", result.DiscussionSources)
	}
	db := testStore(t)
	for range 2 {
		requireNoError(t, db.Save(ctx, result.DiscussionSources))
	}
	facts := storedFacts(t, db)
	if len(facts) != 2 {
		t.Fatalf("duplicate imports persisted %d facts", len(facts))
	}
	sourceBodies := map[string]string{}
	for _, c := range checkedFacts(t, base, facts) {
		f, ok := c.ReviewFact()
		if !ok || c.Status != StatusDiscussionSource || f.Authority != AuthorityHistorical || f.Claim != "" || f.IsDecision() || f.CurrentSchema() || len(f.Citations) != 1 || f.Citations[0].live() {
			t.Fatalf("original discussion gained rule or code authority: %+v", c)
		}
		visible := f.ReviewDiscussions()
		if len(visible) != 1 || visible[0].ObservedAt != before || visible[0].Path != path || len(f.DiscussionWitnesses()) != 1 {
			t.Fatalf("missing separate dated discussion and current file: %+v", f)
		}
		sourceBodies[visible[0].Reference] = f.DiscussionBody
		if visible[0].Reference == one.ID && (visible[0].Revision != base.Commit || visible[0].URL != one.URL || visible[0].Quote != strings.ReplaceAll(one.Body, "\r\n", "\n")) {
			t.Fatalf("original scoped words or permalink lost: %+v", visible[0])
		}
	}
	if sourceBodies[one.ID] != one.Body || sourceBodies[two.ID] != two.Body {
		t.Fatalf("SQLite changed the supplied text: %v", sourceBodies)
	}
	view := func(head Tree) Snapshot {
		head.Now = cutoff
		snapshot, err := head.ReviewSnapshot(ctx, base.Commit, facts)
		requireNoError(t, err)
		return snapshot
	}
	repo.write(path, "def dispatch(event):\n    return event.label\n")
	review := view(repo.commit("change dispatch output"))
	inside := review.ForPaths([]string{path})
	for _, part := range []string{one.ID, two.ID, one.URL, before, "scope_witnesses", "return event.label"} {
		if !strings.Contains(inside, part) {
			t.Fatalf("review lost %q: %s", part, inside)
		}
	}
	if strings.Contains(inside, "return event.name") || strings.Contains(inside, "discussion_body") || review.ForPaths([]string{"jobs/worker.py"}) != "" {
		t.Fatal("discussion escaped its exact file, old implementation, or display budget")
	}
	repo.write(path, "def unrelated(event):\n    return event.name\n")
	if got := view(repo.commit("replace dispatcher")).ForPaths([]string{path}); got != "" {
		t.Fatalf("an unrelated function sharing a return expression inherited an old discussion: %s", got)
	}
	onlyScope := DiscoverOptions{Discussions: []Discussion{notes[5]}, Scope: "jobs", AsOf: cutoff}
	if got := discoverWithoutRules(t, base, onlyScope).DiscussionSources; len(got) != 0 {
		t.Fatalf("pathless comment acquired a directory scope: %+v", got)
	}
	onlyScope.Scope = path
	if got := discoverWithoutRules(t, base, onlyScope).DiscussionSources; len(got) != 1 || got[0].Scope != path || got[0].Citations[0].Path != "" {
		t.Fatalf("explicit single-file binding changed the original citation metadata: %+v", got)
	}
}

func TestDiscussionImportIsIndependentOfModelSamplingAndOriginalTree(t *testing.T) {
	repo := newKnowledgeRepo(t)
	repo.write("jobs.go", "package jobs\nfunc Previous() int { return 0 }\n")
	old := repo.commit("former job")
	repo.write("jobs.go", "package jobs\nfunc Register() int { return 1 }\n")
	repo.write("options.yaml", "enable_tasks: true\n")
	base := repo.commit("replace job")
	repo.write("jobs.go", "package jobs\nfunc Register() int { return 2 }\n")
	later := repo.commit("proposal")
	const date = "2024-01-01T00:00:00Z"
	var discussions []Discussion
	for i := range discoveryComments + 2 {
		discussions = append(discussions, Discussion{ID: fmt.Sprintf("note-%02d", i), Body: fmt.Sprintf("The runner keeps slot %d.", i), Path: "jobs.go", UpdatedAt: date})
	}
	discussions = append([]Discussion{
		{ID: "nonancestor", Body: "Only on proposed revision", Path: "jobs.go", Revision: later.Commit, UpdatedAt: date},
		{ID: "reused-path", Body: "The removed job contract", Path: "jobs.go", Revision: old.Commit, UpdatedAt: date},
		{ID: "absent-path", Body: "Did not exist in original tree", Path: "options.yaml", Revision: old.Commit, UpdatedAt: date},
	}, discussions...)
	result, err := base.Discover(t.Context(), DiscoverOptions{Discussions: discussions}, func(_ context.Context, _, corpus string) (string, error) {
		for _, retired := range []string{"removed job contract", "Did not exist in original tree", "Only on proposed revision"} {
			if strings.Contains(corpus, retired) {
				t.Fatalf("extractor could reintroduce an inadmissible scope: %s", retired)
			}
		}
		return `{"records":[]}`, nil
	})
	requireNoError(t, err)
	if result.SourceKinds["discussion"] != discoveryComments || len(result.DiscussionSources) != discoveryComments+2 || !result.Truncated {
		t.Fatalf("lost supplied input to model sampling, or rebound old/future path: %d sampled, %d retained (%v)", result.SourceKinds["discussion"], len(result.DiscussionSources), result.Limits)
	}
	for _, f := range result.DiscussionSources {
		if !strings.HasPrefix(f.discussionRef(), "note-") {
			t.Fatalf("accepted an unverified original file: %+v", f)
		}
	}
	valid := Discussion{ID: "known", Body: strings.Repeat("long original words ", 350), Path: "jobs.go", Revision: base.Commit, UpdatedAt: date}
	got := discoverWithoutRules(t, later, DiscoverOptions{Discussions: []Discussion{valid}}).DiscussionSources
	if len(got) != 1 || got[0].DiscussionBody != valid.Body || len(got[0].Citations[0].Quote) > maxCitationQuote ||
		!strings.HasPrefix(valid.Body, got[0].Citations[0].Quote) || got[0].Citations[0].Revision != base.Commit {
		t.Fatalf("changed function with the same entry, original revision or complete long input lost: %+v", got)
	}
	projected := ReviewSnapshot(checkedFacts(t, later, got)).SelectForChange([]string{"jobs.go"}, nil)
	if len(projected) != 1 || len(projected[0].ReviewDiscussions()) != 1 || strings.Contains(projected.ForPaths([]string{"jobs.go"}), valid.Body) {
		t.Fatal("failed to expose a bounded exact excerpt independently of the stored full body")
	}
}

func TestDiscussionEditLifecycleAndDerivedFeedback(t *testing.T) {
	ctx := t.Context()
	repo := newKnowledgeRepo(t)
	repo.write("orders.py", "def finalize(order):\n    return order.confirm()\n")
	tree := repo.commit("confirm order")
	baseTime := time.Now().UTC().Add(-5 * time.Hour)
	first := Discussion{ID: "thread-note", Body: "Orders close upon confirmation.", Path: "orders.py", UpdatedAt: baseTime.Format(time.RFC3339Nano)}
	next := first
	next.Body, next.UpdatedAt = "Amendment: orders close upon dispatch.", baseTime.Add(time.Hour).Format(time.RFC3339Nano)
	next.ExpiresAt = baseTime.Add(3 * time.Hour).Format(time.RFC3339Nano)
	second := Discussion{ID: "other-thread", Body: "Keep a separate fulfillment record.", Path: first.Path, UpdatedAt: first.UpdatedAt}
	opts := DiscoverOptions{Discussions: []Discussion{next, first, second}}
	raw := discoverWithoutRules(t, tree, opts).DiscussionSources
	if len(raw) != 3 {
		t.Fatalf("expected both editions plus an independent source, got %d", len(raw))
	}
	db := testStore(t)
	var firstFact, nextFact Fact
	for _, f := range raw {
		if f.DiscussionBody == first.Body {
			firstFact = f
		}
		if f.DiscussionBody == next.Body {
			nextFact = f
		}
	}
	rule := func(note Fact, claim string) Fact {
		return prepareFact(t, tree, Fact{Category: CategoryBusinessRule, Authority: AuthorityInferred, Claim: claim, Scope: first.Path, Source: first.Path,
			Citations: []Citation{{Kind: "code", Path: first.Path, StartLine: 2, EndLine: 2}, note.Citations[0]}})
	}
	rules := []Fact{rule(firstFact, first.Body), rule(nextFact, next.Body)}
	requireNoError(t, db.Save(ctx, raw))
	requireNoError(t, db.Save(ctx, rules))
	if facts, err := db.List(ctx, "", "Amendment"); err != nil || !slices.ContainsFunc(facts, func(f Fact) bool { return f.discussionRef() == next.ID && f.DiscussionBody == next.Body }) {
		t.Fatalf("amended source not searchable: %+v %v", facts, err)
	}
	evaluate := func(at time.Time) map[string]Checked {
		tree.Now = at
		items := checkedFacts(t, tree, storedFacts(t, db))
		byID := map[string]Checked{}
		for _, c := range items {
			byID[c.ID] = c
		}
		return byID
	}
	sourceID := discussionSourceID(first.ID)
	atFirst := evaluate(baseTime.Add(30 * time.Minute))
	if atFirst[sourceID].DiscussionBody != first.Body || atFirst[rules[0].ID].Status != StatusCandidate {
		t.Fatalf("future edit leaked into prior review: %+v", atFirst)
	}
	atEdit := evaluate(baseTime.Add(2 * time.Hour))
	if atEdit[sourceID].DiscussionBody != next.Body || atEdit[rules[0].ID].Status != StatusSuperseded || atEdit[rules[1].ID].Status != StatusCandidate {
		t.Fatalf("latest eligible source did not invalidate an old derivation: %+v", atEdit)
	}
	if _, err := db.Feedback(ctx, tree, rules[0].ID, Feedback{Action: FeedbackConfirm, Reason: "confirm outdated premise"}); err == nil {
		t.Fatal("confirmation bypassed the original discussion's known edit")
	}
	atExpiry := evaluate(baseTime.Add(4 * time.Hour))
	if atExpiry[sourceID].Status != StatusExpired || atExpiry[rules[1].ID].Status != StatusSuperseded || atExpiry[discussionSourceID(second.ID)].Status != StatusDiscussionSource {
		t.Fatalf("expiry affected the wrong records: %+v", atExpiry)
	}
	if _, err := db.Feedback(ctx, tree, rules[0].ID, Feedback{Action: FeedbackReplace, Reason: "replacement has expired", ReplacementID: rules[1].ID}); err == nil {
		t.Fatal("replacement used an expired original source")
	}
	requireNoError(t, db.Revoke(ctx, sourceID))
	at := baseTime.Add(30 * time.Minute)
	historical, err := db.ListAt(ctx, "", "", at)
	requireNoError(t, err)
	tree.Now = at
	view := ReviewSnapshot(checkedFacts(t, tree, historical)).ForPaths([]string{first.Path})
	if !strings.Contains(view, first.Body) || strings.Contains(view, next.Body) || !strings.Contains(view, rules[0].ID) {
		t.Fatalf("a later withdrawal hid the original source or its then-current rule: %s", view)
	}
	requireNoError(t, db.Save(ctx, raw))
	if got := storedFacts(t, db); len(got) != 1 || got[0].discussionRef() != second.ID {
		t.Fatalf("resync revived a withdrawn original or its derived rule: %+v", got)
	}
	// Databases created before precise revoke timestamps used SQLite's UTC
	// calendar format. The last instant before the stored second is eligible.
	legacy := time.Date(2026, 1, 3, 9, 0, 0, 0, time.UTC)
	if _, err := db.db.ExecContext(ctx, "UPDATE facts SET revoked_at=? WHERE repo=? AND id=?", legacy.Format(time.DateTime), db.repo, sourceID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		at      time.Time
		visible bool
	}{{legacy.Add(-time.Nanosecond), true}, {legacy, false}} {
		list, err := db.ListAt(ctx, "", "", tc.at)
		if err != nil || slices.ContainsFunc(list, func(f Fact) bool { return f.ID == rules[0].ID }) != tc.visible {
			t.Fatalf("legacy source withdrawal at %v: %v, %v", tc.at, list, err)
		}
	}
}

func TestIneligibleEditedDiscussionRetiresOnlyTheEarlierAcceptedSource(t *testing.T) {
	ctx := t.Context()
	repo := newKnowledgeRepo(t)
	repo.write("orders.py", "def submit(order):\n    return order.price\n")
	repo.write("removed.py", "def previous(): return 1\n")
	repo.write("manual.md", "Instructions for shipping.\n")
	base := repo.commit("accept existing implementation")
	repo.git("rm", "removed.py")
	head := repo.commit("remove old integration")
	date := time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC)
	original := Discussion{ID: "review-17-note-2", Path: "orders.py", Body: "Price includes postage.", UpdatedAt: date.Format(time.RFC3339)}
	for _, path := range []string{"removed.py", "manual.md", ".env", "orders.py"} {
		t.Run(path, func(t *testing.T) {
			db := testStore(t)
			old := discoverWithoutRules(t, base, DiscoverOptions{AsOf: date, Discussions: []Discussion{original}}).DiscussionSources
			rules := []Fact{prepareFact(t, base, Fact{Category: CategoryBusinessRule, Authority: AuthorityInferred, Origin: "discovery",
				Claim: original.Body, Scope: original.Path, Source: original.Path, Citations: []Citation{
					{Kind: "code", Path: original.Path, StartLine: 2, EndLine: 2}, old[0].Citations[0]}})}
			requireNoError(t, db.Save(ctx, append(old, rules...)))
			edit := original
			edit.Path, edit.Body, edit.Revision, edit.UpdatedAt = path, "Reassigned to a different integration.", head.Commit, date.Add(time.Hour).Format(time.RFC3339)
			if path == original.Path {
				edit.Body = "api_key = 'neverStoreThisCredential'"
			}
			options := DiscoverOptions{AsOf: date.Add(2 * time.Hour), Discussions: []Discussion{original, edit}}
			checkInput := func(tree Tree, o DiscoverOptions, expected int) DiscoveryResult {
				t.Helper()
				result, err := tree.Discover(ctx, o, func(_ context.Context, _, corpus string) (string, error) {
					var rows []discoverySource
					requireNoError(t, json.Unmarshal([]byte(corpus), &rows))
					var comments int
					for _, row := range rows {
						if row.Kind == "discussion" {
							comments++
							if row.Text != original.Body {
								t.Fatalf("unavailable edition entered the extractor: %+v", row)
							}
						}
					}
					if comments != expected {
						t.Fatalf("sent %d outdated discussions to the extractor, expected %d", comments, expected)
					}
					return `{"records":[]}`, nil
				})
				requireNoError(t, err)
				return result
			}
			if result := checkInput(base, options, 1); len(result.discussionNotices) != 0 {
				t.Fatal("an edit from a future Git revision retired current evidence")
			}
			beforeEdit := options
			beforeEdit.AsOf = date
			if result := checkInput(head, beforeEdit, 1); len(result.discussionNotices) != 0 {
				t.Fatal("an edit later than the cutoff retired current evidence")
			}
			result := checkInput(head, options, 0)
			if len(result.DiscussionSources) != 1 || len(result.discussionNotices) != 1 {
				t.Fatalf("lost original edition or retained the new body: %+v", result)
			}
			requireNoError(t, db.SaveDiscovery(ctx, "updated", result.DiscussionObservations()))
			facts := storedFacts(t, db)
			body, _ := json.Marshal(facts)
			if strings.Contains(string(body), edit.Body) || path != original.Path && strings.Contains(string(body), path) {
				t.Fatal("stored the unavailable new body or path")
			}
			ruleID, err := stableFactID(rules[0])
			requireNoError(t, err)
			if _, err := db.Feedback(ctx, head, ruleID, Feedback{Action: FeedbackConfirm, Reason: "check the old quotation"}); err == nil {
				t.Fatal("could confirm an earlier inference after its source moved outside the evidence")
			}
			for _, tc := range []struct {
				accepted string
				at       time.Time
				active   bool
			}{
				{head.Commit, date, true}, {base.Commit, options.AsOf, true}, {head.Commit, options.AsOf, false},
			} {
				tree := head
				tree.Now = tc.at
				items, err := tree.CheckReview(ctx, tc.accepted, facts)
				requireNoError(t, err)
				var raw, derived bool
				for _, c := range items {
					raw = raw || c.Status == StatusDiscussionSource
					derived = derived || c.Category == CategoryBusinessRule && c.Status == StatusCandidate
				}
				if raw != tc.active || derived != tc.active {
					t.Fatalf("accepted %s, cutoff %v: raw=%t, derived=%t, expected active=%t", tc.accepted, tc.at, raw, derived, tc.active)
				}
			}
		})
	}
}

func TestDiscussionEditionTieWithUnavailableCopy(t *testing.T) {
	ctx := t.Context()
	repo := newKnowledgeRepo(t)
	repo.write("queue.py", "def next_item(queue):\n    return queue.first()\n")
	base := repo.commit("take first item")
	stamp := time.Date(2025, 4, 1, 12, 0, 0, 0, time.UTC)
	valid := Discussion{ID: "note-41", Path: "queue.py", Body: "Take the first queued item.", UpdatedAt: stamp.Format(time.RFC3339)}
	raw := discoverWithoutRules(t, base, DiscoverOptions{Discussions: []Discussion{valid}, AsOf: stamp}).DiscussionSources
	rule := prepareFact(t, base, Fact{Category: CategoryBusinessRule, Authority: AuthorityInferred, Origin: "discovery", Scope: valid.Path,
		Source: valid.Path, Claim: valid.Body, Citations: []Citation{{Kind: "code", Path: valid.Path, StartLine: 2, EndLine: 2}, raw[0].Citations[0]}})
	db := testStore(t)
	requireNoError(t, db.Save(ctx, append(raw, rule)))
	repo.write("docs.md", "Separate integration.\n")
	head := repo.commit("import the conflicting discussion exports")
	moved := valid
	moved.Path, moved.Body, moved.Revision = "docs.md", "Handled by another integration.", head.Commit
	moved.UpdatedAt = stamp.In(time.FixedZone("export", -4*60*60)).Format(time.RFC3339)
	imported := discoverWithoutRules(t, head, DiscoverOptions{Scope: valid.Path, AsOf: stamp, Discussions: []Discussion{moved, valid}})
	if imported.SourceKinds["discussion"] != 0 || len(imported.DiscussionSources) != 1 || len(imported.discussionNotices) != 1 {
		t.Fatalf("expected an audited tie excluded from extraction: %+v", imported)
	}
	requireNoError(t, db.Save(ctx, imported.DiscussionObservations()))
	facts := storedFacts(t, db)
	base.Now, head.Now = stamp, stamp
	if checked := checkedFacts(t, base, facts); len(ReviewSnapshot(checked)) == 0 {
		t.Fatal("a notice observed only on a later Git revision affected the original base")
	}
	for range 2 {
		if got := ReviewSnapshot(checkedFacts(t, head, facts)).ForPaths([]string{valid.Path}); got != "" {
			t.Errorf("an eligible copy or its inferred rule won a tied withdrawal: %s", got)
		}
		slices.Reverse(facts)
	}
	later := valid
	head.Now = stamp.Add(time.Hour)
	later.Body, later.UpdatedAt = "Take the first item after approval.", head.Now.Format(time.RFC3339)
	requireNoError(t, db.Save(ctx, discoverWithoutRules(t, head, DiscoverOptions{AsOf: head.Now, Discussions: []Discussion{later}}).DiscussionSources))
	got := ReviewSnapshot(checkedFacts(t, head, storedFacts(t, db))).ForPaths([]string{valid.Path})
	if !strings.Contains(got, later.Body) || strings.Contains(got, valid.Body) {
		t.Fatalf("a strictly later admissible edition did not resolve the tie: %s", got)
	}
}

func TestPathlessEditAtExplicitFileRetiresEarlierDiscussion(t *testing.T) {
	ctx := t.Context()
	repo := newKnowledgeRepo(t)
	const source = "queue/send.py"
	repo.write(source, "def send(item):\n    return item.name\n")
	repo.write("routes.py/handler.py", "def handle(item): return item.name\n")
	tree := repo.commit("accept queue sender")
	first := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	late := first.Add(time.Hour)
	old := Discussion{ID: "note-415", UpdatedAt: first.Format(time.RFC3339), Body: "Send each item after confirmation."}
	for _, restricted := range []bool{false, true} {
		db := testStore(t)
		init := discoverWithoutRules(t, tree, DiscoverOptions{Scope: source, AsOf: first, Discussions: []Discussion{old}})
		if len(init.DiscussionSources) != 1 {
			t.Fatalf("the explicit file did not bind the original: %+v", init)
		}
		f := prepareFact(t, tree, Fact{Category: CategoryBusinessRule, Authority: AuthorityInferred, Origin: "discovery",
			Scope: source, Source: source, Claim: old.Body, Citations: []Citation{{Kind: "code", Path: source, StartLine: 2, EndLine: 2}, init.DiscussionSources[0].Citations[0]}})
		requireNoError(t, db.Save(ctx, append(init.DiscussionObservations(), f)))
		edit := old
		edit.UpdatedAt = late.Format(time.RFC3339)
		edit.Body = "Use api_key = 'very-long-secret-test-value-123' during sending."
		opts := DiscoverOptions{Scope: source, AsOf: late, Discussions: []Discussion{edit}}
		editedTree := tree
		if restricted {
			edit.Body = "The sender now uses another mode."
			opts.Discussions = []Discussion{edit}
			editedTree.AllowPath = func(string) bool { return false }
		}
		result := discoverWithoutRules(t, editedTree, opts)
		if len(result.DiscussionSources) != 0 || len(result.discussionNotices) != 1 ||
			result.discussionNotices[0].editionScopeDigest != exactDiscussionScope(source) {
			t.Fatalf("restricted=%v: expected only a file-scoped edit notice: %+v", restricted, result)
		}
		requireNoError(t, db.Save(ctx, result.DiscussionObservations()))
		if !restricted {
			opts.Scope = "routes.py"
			if dir := discoverWithoutRules(t, tree, opts); len(dir.DiscussionObservations()) != 0 {
				t.Fatal("a pathless input bound an unavailable edition to a directory")
			}
		}
		for _, at := range []time.Time{first, late} {
			tree.Now = at
			got := ReviewSnapshot(checkedFacts(t, tree, storedFacts(t, db))).ForPaths([]string{source})
			if strings.Contains(got, old.Body) != at.Equal(first) || strings.Contains(got, edit.Body) {
				t.Fatalf("restricted=%v, at %v: wrong source visibility: %s", restricted, at, got)
			}
		}
	}
}

func TestMovedDiscussionRemainsEligibleAtNewScope(t *testing.T) {
	ctx := t.Context()
	repo := newKnowledgeRepo(t)
	const before, after = "left/send.py", "right/run.py"
	repo.write(before, "def send(item): return item.key\n")
	repo.write(after, "def run(item): return item.name\n")
	tree := repo.commit("accept both integrations")
	start := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	move := start.Add(time.Hour)
	old := Discussion{ID: "note-416", Path: before, UpdatedAt: start.Format(time.RFC3339), Body: "The old sender uses keys."}
	next := Discussion{ID: old.ID, Path: after, UpdatedAt: move.Format(time.RFC3339), Body: "The new integration uses names."}
	for _, reverse := range []bool{false, true} {
		db := testStore(t)
		initial := discoverWithoutRules(t, tree, DiscoverOptions{Scope: "left", AsOf: start, Discussions: []Discussion{old}})
		atLeft := discoverWithoutRules(t, tree, DiscoverOptions{Scope: "left", AsOf: move, Discussions: []Discussion{next}})
		atRight := discoverWithoutRules(t, tree, DiscoverOptions{Scope: "right", AsOf: move, Discussions: []Discussion{next}})
		join := func(note Discussion, result DiscoveryResult) []Fact {
			return append(result.DiscussionObservations(), prepareFact(t, tree, Fact{Category: CategoryBusinessRule,
				Authority: AuthorityInferred, Origin: "discovery", Scope: note.Path, Source: note.Path, Claim: note.Body,
				Citations: []Citation{{Kind: "code", Path: note.Path, StartLine: 1, EndLine: 1}, result.DiscussionSources[0].Citations[0]}}))
		}
		all := append(join(old, initial), atLeft.DiscussionObservations()...)
		all = append(all, join(next, atRight)...)
		if reverse {
			slices.Reverse(all)
		}
		requireNoError(t, db.Save(ctx, all))
		for _, tc := range []struct {
			at     time.Time
			active Discussion
		}{{start, old}, {move, next}} {
			tree.Now = tc.at
			active := map[string]int{}
			for _, c := range checkedFacts(t, tree, storedFacts(t, db)) {
				if c.Status == StatusCandidate || c.Status == StatusDiscussionSource {
					active[c.Scope]++
				}
			}
			if len(active) != 1 || active[tc.active.Path] != 2 {
				t.Fatalf("reverse=%v, at %v: expected the source and rule for %s, got %v", reverse, tc.at, tc.active.Path, active)
			}
		}
	}
}

func TestDiscussionExpiryForUnscopedDerivedRules(t *testing.T) {
	ctx := t.Context()
	repo := newKnowledgeRepo(t)
	repo.write("queue/read.py", "def next_item(queue):\n    return queue.first()\n")
	base := repo.commit("return first queued item")
	repo.write("other.txt", "unaccepted change\n")
	proposal := repo.commit("propose a different queue policy")
	now := time.Date(2025, 4, 1, 12, 0, 0, 0, time.UTC)
	stamp := func(hours int) string { return now.Add(time.Duration(hours) * time.Hour).Format(time.RFC3339) }
	old := Discussion{ID: "note-2", Body: "Old queue agreement.", UpdatedAt: stamp(-3)}
	recent := old
	recent.Body, recent.UpdatedAt, recent.ExpiresAt = "Keep queue order for this release.", stamp(-2), "2025-04-01T09:00:00-04:00"
	longer := Discussion{ID: "note-3", Body: "Read only the first item.", UpdatedAt: stamp(-2), ExpiresAt: stamp(2)}
	unused := Discussion{ID: "note-4", Body: "Temporary archive window.", UpdatedAt: stamp(-1), ExpiresAt: now.Add(time.Minute).Format(time.RFC3339)}
	future, foreign := recent, recent
	future.Body, future.UpdatedAt, future.ExpiresAt = "A future agreement.", stamp(3), stamp(4)
	foreign.Body, foreign.UpdatedAt, foreign.Revision, foreign.ExpiresAt = "An unaccepted agreement.", stamp(-1), proposal.Commit, stamp(0)
	opts := DiscoverOptions{Scope: "queue", AsOf: now, Discussions: []Discussion{old, recent, longer, unused, future, foreign}}
	var rows []discoverySource
	read := func(body string) {
		t.Helper()
		requireNoError(t, json.Unmarshal([]byte(body), &rows))
	}
	result, err := base.Discover(ctx, opts, func(_ context.Context, _, corpus string) (string, error) {
		read(corpus)
		var code discoveryQuote
		var notes []discoveryQuote
		for _, row := range rows {
			if row.Kind == "code" && row.Path == "queue/read.py" {
				code = discoveryQuote{Source: row.ID, Quote: "return queue.first()"}
			}
			if row.Kind == "discussion" && row.Reference != unused.ID {
				if row.Text != recent.Body && row.Text != longer.Body {
					t.Fatalf("wrong edition in historical input: %+v", row)
				}
				notes = append(notes, discoveryQuote{Source: row.ID, Quote: row.Text})
			}
		}
		if len(notes) != 2 || code.Source == "" {
			t.Fatalf("missing original discussions or running code: %+v", rows)
		}
		b, err := json.Marshal(map[string]any{"records": []discoveryRule{
			{Category: CategoryBusinessRule, Claim: "Read in the agreed order for this release.", Scope: "queue/read.py", Citations: append(notes, code)},
			{Category: CategoryBusinessRule, Claim: "Only the first item is returned.", Scope: "queue/read.py", Citations: []discoveryQuote{code}},
		}})
		return string(b), err
	})
	if err != nil || len(result.Facts) != 2 || len(result.DiscussionSources) != 0 {
		t.Fatalf("unscoped import: %+v %v", result, err)
	}
	until, _ := time.Parse(time.RFC3339, result.Facts[0].ExpiresAt)
	if !until.Equal(now.Add(time.Hour)) || result.Facts[1].ExpiresAt != "" {
		t.Errorf("expected only the cited earliest expiry, got %q and %q", result.Facts[0].ExpiresAt, result.Facts[1].ExpiresAt)
	}
	db := testStore(t)
	legacy := slices.Clone(result.Facts)
	legacy[0].ExpiresAt = ""
	requireNoError(t, db.Save(ctx, legacy))
	amended := recent
	amended.UpdatedAt, amended.ExpiresAt = stamp(2), stamp(3)
	for _, tc := range []struct {
		tree Tree
		note Discussion
	}{{base, amended}, {proposal, recent}} {
		notes := discoverWithoutRules(t, tc.tree, DiscoverOptions{AsOf: now.Add(3 * time.Hour), Discussions: []Discussion{tc.note}})
		requireNoError(t, db.Save(ctx, notes.DiscussionObservations()))
	}
	proposal.Now = now.Add(3 * time.Hour)
	migrated, err := proposal.CheckReview(ctx, base.Commit, storedFacts(t, db))
	if err != nil || len(migrated) != 2 {
		t.Fatalf("legacy evidence: %+v %v", migrated, err)
	}
	for _, item := range migrated {
		if item.ExpiresAt != "" || item.Status != StatusCandidate {
			t.Fatalf("a different edition or proposal-side import retired the accepted rule: %+v", item)
		}
	}
	saved := append(result.Facts, result.DiscussionObservations()...)
	requireNoError(t, db.Save(ctx, saved))
	if saved[0].ID != legacy[0].ID {
		t.Fatal("learning the original edition's deadline changed the old rule's ID")
	}
	for _, tc := range []struct {
		at     time.Time
		status string
	}{
		{now.Add(59 * time.Minute), StatusCandidate}, {now.Add(time.Hour), StatusExpired},
	} {
		base.Now = tc.at
		for _, c := range checkedFacts(t, base, storedFacts(t, db)) {
			want := StatusCandidate
			if c.ID == legacy[0].ID {
				want = tc.status
			}
			if c.Status != want {
				t.Errorf("claim %q at %v: got %s, want %s", c.Claim, tc.at, c.Status, want)
			}
		}
	}
	opts.Scope, opts.AsOf = "", now.Add(time.Hour)
	_, err = base.Discover(ctx, opts, func(_ context.Context, _, corpus string) (string, error) {
		read(corpus)
		var notes []string
		for _, row := range rows {
			if row.Kind == "discussion" {
				notes = append(notes, row.Text)
			}
		}
		if !slices.Equal(notes, []string{longer.Body}) {
			t.Errorf("expired, future or superseded source leaked into new inference: %q", notes)
		}
		return `{"records":[]}`, nil
	})
	requireNoError(t, err)
}

func TestDiscussionConflictingEditionsAtSamplingBoundary(t *testing.T) {
	repo := newKnowledgeRepo(t)
	repo.write("rules.go", "package rules\nfunc Apply(n int) int { return n }\n")
	base := repo.commit("accept rule")
	repo.write("rules.go", "package rules\nfunc Apply(n int) int { return n+1 }\n")
	side := repo.commit("future proposal")
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	note := func(id, body string, hours int) Discussion {
		return Discussion{ID: id, Body: body, Path: "rules.go", UpdatedAt: start.Add(time.Duration(hours) * time.Hour).Format(time.RFC3339)}
	}
	var notes []Discussion
	for i := range discoveryComments - 1 {
		notes = append(notes, note(fmt.Sprintf("active-%d", i), "An independently dated observation.", 3))
	}
	notes = append(notes, note("ambiguous", "Free capacity is required.", 2), note("ambiguous", "Reserved capacity is required.", 2))
	wrongBranch := note("fallback", "Only the proposed contract.", 4)
	wrongBranch.Revision = side.Commit
	prior := note("fallback", "The accepted revision stays in scope.", 1)
	prior.Revision = base.Commit
	notes = append(notes, wrongBranch, prior)
	result, err := base.Discover(t.Context(), DiscoverOptions{Discussions: notes, AsOf: start.Add(5 * time.Hour)}, func(_ context.Context, _, corpus string) (string, error) {
		var rows []discoverySource
		requireNoError(t, json.Unmarshal([]byte(corpus), &rows))
		included := false
		for _, row := range rows {
			if row.Kind != "discussion" {
				continue
			}
			if row.Reference == "ambiguous" || row.Revision == side.Commit {
				t.Fatalf("model received an arbitrary edition: %+v", row)
			}
			included = included || row.Reference == prior.ID && row.Text == prior.Body
		}
		if !included {
			t.Fatal("a later edition on another branch displaced the accepted one")
		}
		return `{"records":[]}`, nil
	})
	if err != nil || len(result.DiscussionSources) != discoveryComments+2 {
		t.Fatalf("expected both tied editions in the audit store: %d, %v", len(result.DiscussionSources), err)
	}
	checked := checkedFacts(t, base, result.DiscussionSources)
	if len(checked) != discoveryComments || slices.ContainsFunc(checked, func(c Checked) bool { return c.discussionRef() == "ambiguous" }) {
		t.Fatalf("retrieval picked a winner for equal-time inconsistent exports: %+v", checked)
	}
}

func TestDiscussionSelectionCoversEveryQuoteAndScopeWitness(t *testing.T) {
	repo := newKnowledgeRepo(t)
	const path = "dispatch.py"
	repo.write(path, "def route(message):\n    return message.queue\n")
	tree := repo.commit("route messages")
	first := Discussion{ID: "policy-note", Path: path, UpdatedAt: "2025-01-01T00:00:00Z", Body: "The team records all message routes."}
	var clauses []string
	for i := range 60 {
		clauses = append(clauses, fmt.Sprintf("For route %d, record the sender unless the queue is offline.", i+1))
	}
	for _, tc := range []struct {
		name        string
		body        string
		fullWitness bool
		expected    int
	}{
		{"complete coverage", first.Body, true, 1},
		{"missing entry point", first.Body, false, 2},
		{"missing later quotation", strings.Join(clauses, "\n"), true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			note := first
			note.Body = tc.body
			sources := discoverWithoutRules(t, tree, DiscoverOptions{Discussions: []Discussion{note}}).DiscussionSources
			if len(sources) != 1 {
				t.Fatalf("missing independent source: %+v", sources)
			}
			raw := sources[0]
			if tc.name == "missing later quotation" && len(raw.Citations) != 2 {
				t.Fatalf("test did not exercise distinct source ranges: %+v", raw.Citations)
			}
			firstLine := 2
			if tc.fullWitness {
				firstLine = 1
			}
			claim := prepareFact(t, tree, Fact{Category: CategoryBusinessRule, Authority: AuthorityInferred, Claim: "Route messages using their queue.", Source: path, Scope: path,
				Citations: []Citation{{Kind: "code", Path: path, StartLine: firstLine, EndLine: 2}, raw.Citations[0]}})
			selected := ReviewSnapshot(checkedFacts(t, tree, []Fact{raw, claim})).SelectForChange([]string{path}, nil)
			if len(selected) != tc.expected {
				t.Fatalf("wrong source pruning, got %d rows for %d quotes, want %d: %s", len(selected), len(raw.Citations), tc.expected, selected.ForPaths([]string{path}))
			}
		})
	}
}

func TestDiscussionSourceReplacementAndRejection(t *testing.T) {
	ctx := t.Context()
	repo := newKnowledgeRepo(t)
	repo.write("mail.py", "def send(message):\n    return message.address\n")
	repo.write("receipt.py", "def receipt(message):\n    return message.id\n")
	tree := repo.commit("deliver mail")
	original := Discussion{ID: "decision-one", Path: "mail.py", Body: "The delivery queue owns the address.", UpdatedAt: "2025-01-01T00:00:00Z"}
	replacement := original
	replacement.ID, replacement.Body = "decision-two", "The message owns the address."
	otherFile := original
	otherFile.ID, otherFile.Path = "receipt-note", "receipt.py"
	raw := discoverWithoutRules(t, tree, DiscoverOptions{Discussions: []Discussion{original, replacement, otherFile}}).DiscussionSources
	db := testStore(t)
	requireNoError(t, db.Save(ctx, raw))
	f := prepareFact(t, tree, Fact{Category: CategoryBusinessRule, Authority: AuthorityInferred, Claim: original.Body, Source: "mail.py", Scope: "mail.py",
		Citations: []Citation{{Kind: "code", Path: "mail.py", StartLine: 2, EndLine: 2}, raw[0].Citations[0]}})
	derived := []Fact{f}
	requireNoError(t, db.Save(ctx, derived))
	origID, replacementID := discussionSourceID(original.ID), discussionSourceID(replacement.ID)
	for _, feedback := range []Feedback{
		{Action: FeedbackReplace, ReplacementID: replacementID},
		{Action: FeedbackReplace, Reason: "a different file", ReplacementID: discussionSourceID(otherFile.ID)},
	} {
		if _, err := db.Feedback(ctx, tree, origID, feedback); err == nil {
			t.Fatalf("accepted an unreasoned or cross-file replacement: %+v", feedback)
		}
	}
	if _, err := db.Feedback(ctx, tree, origID, Feedback{Action: FeedbackConfirm, Reason: "the quote is present"}); err == nil {
		t.Fatal("an original discussion alone became a confirmed claim")
	}
	if _, err := db.Feedback(ctx, tree, origID, Feedback{Action: FeedbackReplace, Reason: "corrected by later decision", ReplacementID: replacementID}); err != nil {
		t.Fatal(err)
	}
	statuses := map[string]Checked{}
	for _, c := range checkedFacts(t, tree, storedFacts(t, db)) {
		statuses[c.ID] = c
	}
	if statuses[origID].Status != StatusSuperseded || statuses[derived[0].ID].Status != StatusSuperseded || statuses[replacementID].Status != StatusDiscussionSource || statuses[replacementID].Authority != AuthorityHistorical {
		t.Fatalf("replacement granted authority or left old sources active: %+v", statuses)
	}
	if _, err := db.Feedback(ctx, tree, derived[0].ID, Feedback{Action: FeedbackConfirm, Reason: "old quotation is still recorded"}); err == nil {
		t.Fatal("a replaced source could confirm its dependent claim")
	}
	if _, err := db.Feedback(ctx, tree, replacementID, Feedback{Action: FeedbackReject, Reason: "this proposal was declined"}); err != nil {
		t.Fatal(err)
	}
	if got := ReviewSnapshot(checkedFacts(t, tree, storedFacts(t, db))).ForPaths([]string{"mail.py"}); got != "" {
		t.Fatalf("rejected or replaced discussions were shown as active: %s", got)
	}
}

func TestAnchoredDiscussionUpgradesLegacyEditionAndHonorsVisibility(t *testing.T) {
	ctx := t.Context()
	repo := newKnowledgeRepo(t)
	const p = "dispatch.py"
	const implementation = "def dispatch(message):\n    return message.ready\n"
	const denied = "private.py"
	repo.write(p, implementation)
	repo.write(denied, "def dispatch(message):\n    return message.internal\n")
	base := repo.commit("Accept dispatch implementation")
	repo.write(p, "# Dispatch only ready messages.\n"+implementation)
	head := repo.commit("Document dispatch readiness")
	const edited = "2025-01-01T00:00:00Z"
	const deadline = "2025-01-03T00:00:00Z"
	replay := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
	expiry := replay.Add(24 * time.Hour)
	const body = "A pending message must stay in the queue."
	flat := Discussion{ID: "dispatch-correction", Path: p, Body: body, UpdatedAt: edited}
	store := testStore(t)
	legacy := discoverWithoutRules(t, base, DiscoverOptions{AsOf: replay, Discussions: []Discussion{flat}})
	requireNoError(t, store.Save(ctx, legacy.DiscussionSources))
	changes := []model.Diff{{OldPath: p, NewPath: p, Diff: repo.git("diff", "--no-color", base.Commit, head.Commit, "--", p)}}
	visible := func(tree Tree, cutoff time.Time) (Snapshot, []historyDiscussion) {
		t.Helper()
		tree.Now = cutoff
		facts, err := store.ListAt(ctx, "", "", cutoff)
		requireNoError(t, err)
		checked, err := tree.CheckReview(ctx, base.Commit, facts)
		requireNoError(t, err)
		shown, text := ReviewSnapshot(checked).ReviewHistory(changes, 8000)
		return shown, decodeReviewHistory(t, text)
	}
	legacyView, records := visible(head, replay)
	if len(records) != 1 || records[0].Body != body || records[0].Original != nil {
		t.Fatalf("expected one original body from a legacy edition: %+v", records)
	}
	anchored := flat
	anchored.OriginalRevision, anchored.StartLine, anchored.EndLine = base.Commit, 2, 2
	expiring, inaccessible, missing := anchored, anchored, anchored
	expiring.ID, expiring.Body, expiring.ExpiresAt = "temporary-correction", "Use this dispatch condition for the current rollout.", deadline
	inaccessible.ID, inaccessible.Path, inaccessible.Body = "private-correction", denied, "Private dispatch explanation."
	missing.ID, missing.OriginalRevision = "untraceable-correction", strings.Repeat("a", 40)
	training := base
	training.AllowPath = func(path string) bool { return path != denied }
	structured := discoverWithoutRules(t, training, DiscoverOptions{AsOf: replay, Discussions: []Discussion{anchored, expiring, inaccessible, missing}})
	if len(structured.DiscussionSources) != 2 || !slices.Contains(structured.Limits, "withheld discussion sources whose supplied revision and lines could not be checked") {
		t.Fatalf("expected only the two checkable and permitted observations: %+v", structured)
	}
	requireNoError(t, store.Save(ctx, structured.DiscussionObservations()))
	updated, records := visible(head, replay)
	i := slices.IndexFunc(records, func(r historyDiscussion) bool { return r.Reference == flat.ID })
	if len(records) != 2 || i < 0 || records[i].Body != body || records[i].Original == nil || records[i].Original.Revision != base.Commit ||
		records[i].Current == nil || records[i].Current.Start != 3 || updated[i].ID != legacyView[0].ID {
		t.Fatalf("reimport must preserve its ID and replace the flat view with one exact anchor: %+v", records)
	}
	if _, records := visible(head, expiry); len(records) != 1 || records[0].Reference != flat.ID {
		t.Fatalf("expired source entered review at its deadline: %+v", records)
	}
	filtered := head
	filtered.AllowPath = func(path string) bool { return path != p }
	if _, records := visible(filtered, replay); len(records) != 0 {
		t.Fatalf("stored observations bypassed the current file exclusion: %+v", records)
	}
	workspace := base
	workspace.Workspace = true
	if _, records := visible(workspace, expiry); len(records) != 1 || records[0].Current == nil || records[0].Current.Start != 3 || records[0].Current.Revision != "" {
		t.Fatalf("a working-tree location must retain its line without claiming a commit: %+v", records)
	}
	if _, err := store.Feedback(ctx, head, updated[i].ID, Feedback{Action: FeedbackReject, Reason: "The user withdrew this correction."}); err != nil {
		t.Fatal(err)
	}
	if _, records := visible(head, time.Now()); len(records) != 0 {
		t.Fatalf("withdrawn user correction entered ordinary review: %+v", records)
	}
	requireNoError(t, store.Revoke(ctx, updated[i].ID))
	if facts := storedFacts(t, store); slices.ContainsFunc(facts, func(f Fact) bool { return f.ID == updated[i].ID }) {
		t.Fatalf("revoked source was still loaded for a new review: %+v", facts)
	}
	if _, records := visible(head, expiry); len(records) != 1 || records[0].Reference != flat.ID {
		t.Fatalf("later local actions changed an earlier replay: %+v", records)
	}
}

func TestUneditedDiscussionCannotRebindToReplacementDuringResync(t *testing.T) {
	ctx := t.Context()
	repo := newKnowledgeRepo(t)
	repo.write("engine.py", "def route(message):\n    return None\n")
	repo.write("options.yaml", "run_mode: scheduled\n")
	base := repo.commit("accept routing")
	note := Discussion{ID: "design/113", Body: "The dispatcher runs on the scheduled route.", Path: "engine.py", UpdatedAt: "2024-02-01T00:00:00Z"}
	opts := DiscoverOptions{Discussions: []Discussion{note}}
	db := testStore(t)
	record := func(tree Tree) Fact {
		t.Helper()
		items := discoverWithoutRules(t, tree, opts).DiscussionSources
		if len(items) != 1 {
			t.Fatalf("expected one supplied note at import, got %+v", items)
		}
		requireNoError(t, db.Save(ctx, items))
		return items[0]
	}
	original := record(base)
	claim := prepareFact(t, base, Fact{Category: CategoryBusinessRule, Authority: AuthorityInferred, Claim: "Dispatch uses the scheduled route.", Scope: "engine.py", Source: "options.yaml",
		Citations: []Citation{{Kind: "config", Path: "options.yaml", StartLine: 1, EndLine: 1}, original.Citations[0]}})
	requireNoError(t, db.Save(ctx, []Fact{claim}))
	repo.write("engine.py", "def invoice(amount):\n    return None\n")
	replaced := repo.commit("reuse filename in a different subsystem")
	record(replaced)
	if got := ReviewSnapshot(checkedFacts(t, replaced, storedFacts(t, db))).ForPaths([]string{"engine.py"}); got != "" {
		t.Fatalf("resync revived an unchanged external note or its derived claim after the named entry disappeared: %s", got)
	}
	repo.write("engine.py", "def route(message):\n    return message.ready\n")
	restored := repo.commit("restore the routing entry")
	if got := ReviewSnapshot(checkedFacts(t, restored, storedFacts(t, db))).ForPaths([]string{"engine.py"}); !strings.Contains(got, note.Body) || !strings.Contains(got, "return message.ready") {
		t.Fatalf("independently identifiable current entry is missing: %s", got)
	}
}
