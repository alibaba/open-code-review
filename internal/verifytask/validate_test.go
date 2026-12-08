// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package verifytask

import "testing"

func TestValidateSubmissions(t *testing.T) {
	store := newLedger([]candidate{{ID: "c0"}, {ID: "c1"}, {ID: "c2"}})
	valid := Verdict{ID: "c0", Fact: "supported", Reason: "parse returns success on an empty input"}
	for _, items := range [][]Verdict{
		nil, {valid, valid}, {{ID: "c7"}}, {{ID: "c0", Fact: "supported"}}, {{ID: "c0", Fact: "reject", Reason: "why"}},
		{{ID: "c0", Fact: "refuted", Reason: " \t"}}, {{ID: "c0", Fact: "uncertain"}},
		{{ID: "c0", Fact: "uncertain", Reason: "why", DuplicateOf: "c1"}},
		{{ID: "c0", Fact: "refuted", Reason: "why", DuplicateOf: "c1"}},
		{{ID: "c0", Fact: "supported", Reason: "why", DuplicateOf: "c0"}},
		{{ID: "c0", Fact: "supported", Reason: "why", DuplicateOf: "c99"}},
	} {
		if _, err := store.submit(items); err == nil || len(store.verdicts) != 0 {
			t.Fatalf("invalid batch %+v: %v", items, err)
		}
	}
	caller := valid
	caller.DuplicateOf = "c1"
	root := valid
	root.ID = "c1"
	last := Verdict{ID: "c2", Fact: "refuted", Reason: "parse checks the length before indexing the input"}
	if done, err := store.submit([]Verdict{caller, last}); done || err != nil {
		t.Fatalf("pending representative: %v %v", done, err)
	}
	if decisions := store.decisions(); len(decisions) != 1 || decisions[2].ID != "c2" {
		t.Fatalf("only the independent verdict can apply: %+v", decisions)
	}
	for _, wrongTarget := range []Verdict{{ID: "c1", Fact: "uncertain", Reason: "unknown"}, {ID: "c1", Fact: "supported", Reason: "chain", DuplicateOf: "c2"}, {ID: "c1", Fact: "supported", Reason: "cycle", DuplicateOf: "c0"}} {
		if _, err := store.submit([]Verdict{caller, wrongTarget, last}); err == nil {
			t.Fatal(wrongTarget)
		}
		if _, applied := store.decisions()[0]; applied {
			t.Fatalf("accepted a duplicate with invalid representative: %+v", wrongTarget)
		}
	}
	if done, err := store.submit([]Verdict{root}); !done || err != nil {
		t.Fatalf("repair: %v %v", done, err)
	}
	if decisions := store.decisions(); decisions[0].Action != "duplicate" || decisions[0].DuplicateOf != "c1" || decisions[1].Action != "keep" || decisions[2].Action != "reject" {
		t.Fatal(decisions)
	}
}
