// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package verifytask

import (
	"context"

	"github.com/alibaba/open-code-review/internal/codescope"
	"github.com/alibaba/open-code-review/internal/diff"
)

func PrepareComparison(ctx context.Context, input codescope.Input, changes diff.DiffSet) (Comparison, error) {
	paths, err := codescope.New(ctx, input)
	if err != nil {
		return Comparison{}, err
	}
	tools, err := paths.Tools(changes.Included)
	if err != nil {
		return Comparison{}, err
	}
	return Comparison{
		Mode: input.Mode, Resolution: input.Resolution, Snapshot: input.Snapshot,
		tools: tools, Inventory: changes.ChangeInventory(input.Snapshot, paths.Describe),
	}, ctx.Err()
}
