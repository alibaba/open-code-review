// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package verifytask

import "testing"

func TestInvalidRevisionPreservesPartialDecisions(test *testing.T) {
	store := newLedger([]candidate{{ID: "c0"}, {ID: "c1"}, {ID: "c2"}})
	initial := []Verdict{{ID: "c0", Fact: "supported"}, {ID: "c1", Fact: "supported", DuplicateOf: "c0"}}
	if done, err := store.submit(initial); err != nil || done {
		test.Fatalf("initial submission: done=%v err=%v", done, err)
	}
	for _, batch := range [][]Verdict{
		{{ID: "c0", Fact: "refuted"}},
		{{ID: "c2", Fact: "refuted"}, {ID: "unknown", Fact: "supported"}},
	} {
		if done, err := store.submit(batch); err == nil || done {
			test.Fatalf("accepted invalid batch: %+v", batch)
		}
		decisions := store.decisions()
		if len(decisions) != 2 || decisions[0].Action != "keep" || decisions[1].Action != "duplicate" || decisions[1].DuplicateOf != "c0" {
			test.Fatalf("failed submission changed decisions: %+v", decisions)
		}
	}
	if done, err := store.submit([]Verdict{{ID: "c0", Fact: "refuted"}, {ID: "c1", Fact: "supported"}, {ID: "c2", Fact: "uncertain"}}); err != nil || !done {
		test.Fatalf("valid revision: done=%v err=%v", done, err)
	}
}

func TestValidateSubmissions(t *testing.T) {
	store := newLedger([]candidate{{ID: "c0"}, {ID: "c1"}, {ID: "c2"}})
	valid := Verdict{ID: "c0", Fact: "supported"}
	for _, items := range [][]Verdict{
		nil, {valid, valid}, {{ID: "c7", Fact: "supported"}}, {{ID: "c0"}}, {{ID: "c0", Fact: "reject"}},
		{{ID: "c0", Fact: "uncertain", DuplicateOf: "c1"}},
		{{ID: "c0", Fact: "refuted", DuplicateOf: "c1"}},
		{{ID: "c0", Fact: "supported", DuplicateOf: "c0"}},
		{{ID: "c0", Fact: "supported", DuplicateOf: "c99"}},
	} {
		if _, err := store.submit(items); err == nil || len(store.verdicts) != 0 {
			t.Fatalf("invalid batch %+v: %v", items, err)
		}
	}
	caller := valid
	caller.DuplicateOf = "c1"
	root := valid
	root.ID = "c1"
	last := Verdict{ID: "c2", Fact: "refuted"}
	if done, err := store.submit([]Verdict{caller, last}); done || err != nil {
		t.Fatalf("pending representative: %v %v", done, err)
	}
	if decisions := store.decisions(); len(decisions) != 1 || decisions[2].ID != "c2" {
		t.Fatalf("only the independent verdict can apply: %+v", decisions)
	}
	for _, wrongTarget := range []Verdict{{ID: "c1", Fact: "uncertain"}, {ID: "c1", Fact: "supported", DuplicateOf: "c2"}, {ID: "c1", Fact: "supported", DuplicateOf: "c0"}} {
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
