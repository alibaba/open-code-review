// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package intent

import (
	"bytes"
	"encoding/json"
)

// UnmarshalJSON accepts review either as an object or as a JSON string that
// holds the object. Models sometimes encode the nested review object as a
// string inside submit_intent arguments; rejecting that aborts the review
// before it starts. Unknown fields inside the object are still rejected.
func (r *rawReview) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var encoded string
		if err := json.Unmarshal(trimmed, &encoded); err != nil {
			return err
		}
		trimmed = bytes.TrimSpace([]byte(encoded))
	}
	type plainReview rawReview
	var out plainReview
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return err
	}
	if err := ensureEOF(dec); err != nil {
		return err
	}
	*r = rawReview(out)
	return nil
}
