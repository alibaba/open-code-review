// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package verifytask

import (
	"github.com/alibaba/open-code-review/internal/codescope"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/tool"
)

type Input struct {
	Comparison Comparison
	Background string
	Comments   []model.LlmComment
}

type Comparison struct {
	Mode       tool.ReviewMode
	Resolution diff.InputResolution
	Snapshot   *diff.WorkspaceSnapshot
	tools      *codescope.Tools
	Inventory  []diff.Change
}

type Verdict struct {
	ID          string `json:"id"`
	Fact        string `json:"fact"`
	DuplicateOf string `json:"duplicate_of,omitempty"`
}

type Decision struct {
	Verdict
	Action string
}

func (store *ledger) decisions() map[int]Decision {
	decisions := make(map[int]Decision, len(store.verdicts))
	for index, candidate := range store.candidates {
		item, ok := store.verdicts[candidate.ID]
		if !ok {
			continue
		}
		action := "keep"
		switch {
		case item.DuplicateOf != "":
			if !store.verdicts[item.DuplicateOf].isRepresentative() {
				continue
			}
			action = "duplicate"
		case item.Fact == "refuted":
			action = "reject"
		}
		decisions[index] = Decision{Verdict: item, Action: action}
	}
	return decisions
}
