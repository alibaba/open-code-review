// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewtask

import (
	"errors"
	"fmt"

	"github.com/alibaba/open-code-review/internal/session"
)

// FinishSession preserves both causes when delivery and execution fail together.
func FinishSession(history *session.SessionHistory, runErr error) error {
	if err := history.Finalize(); err != nil {
		delivery := fmt.Errorf("finalize session: %w", err)
		if runErr == nil {
			return delivery
		}
		return errors.Join(runErr, delivery)
	}
	return runErr
}
