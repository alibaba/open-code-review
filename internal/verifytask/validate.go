// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package verifytask

import (
	"errors"
	"fmt"
	"strings"
)

type ledger struct {
	candidates []candidate
	known      map[string]bool
	verdicts   map[string]Verdict
}

func newLedger(candidates []candidate) *ledger {
	known := make(map[string]bool, len(candidates))
	for _, item := range candidates {
		known[item.ID] = true
	}
	return &ledger{candidates: candidates, known: known, verdicts: make(map[string]Verdict)}
}

func (store *ledger) submit(items []Verdict) (bool, error) {
	if len(items) == 0 {
		return false, fmt.Errorf("submit at least one verdict")
	}
	counts := map[string]int{}
	for _, item := range items {
		counts[item.ID]++
	}
	var problems []error
	for _, item := range items {
		if !store.known[item.ID] || counts[item.ID] != 1 {
			problems = append(problems, fmt.Errorf("unknown or repeated candidate ID %q", item.ID))
			continue
		}
		if err := store.validate(item); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", item.ID, err))
			continue
		}
		store.verdicts[item.ID] = item
	}
	for _, candidate := range store.candidates {
		item := store.verdicts[candidate.ID]
		if target, ok := store.verdicts[item.DuplicateOf]; ok && !target.isRepresentative() {
			problems = append(problems, fmt.Errorf("revise %s: %s must be a supported, retained representative", item.ID, target.ID))
		}
	}
	if err := errors.Join(problems...); err != nil {
		return false, err
	}
	return len(store.verdicts) == len(store.candidates), nil
}

func (item Verdict) isRepresentative() bool {
	return item.Fact == "supported" && item.DuplicateOf == ""
}

func (store *ledger) validate(item Verdict) error {
	if strings.TrimSpace(item.Reason) == "" {
		return fmt.Errorf("a reason is required")
	}
	switch item.Fact {
	case "supported", "refuted", "uncertain":
	default:
		return fmt.Errorf("invalid fact %q", item.Fact)
	}
	if target := item.DuplicateOf; target != "" && (item.Fact != "supported" || !store.known[target] || target == item.ID) {
		return fmt.Errorf("invalid duplicate_of %q", target)
	}
	return nil
}
