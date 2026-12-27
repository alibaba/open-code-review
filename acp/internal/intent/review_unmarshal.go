// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package intent

import (
	"bytes"
	"encoding/json"
	"errors"
)

// UnmarshalJSON accepts review either as an object or as a JSON string that
// holds the object. Models sometimes encode the nested review object as a
// string inside submit_intent arguments; rejecting that aborts the review
// before it starts. Unknown fields inside the object are still rejected.
func (r *rawReview) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var encoded string
		if err := json.Unmarshal(data, &encoded); err != nil {
			return err
		}
		data = []byte(encoded)
	}

	// A pointer distinguishes JSON null from an empty object.
	type plainReview rawReview
	var out *plainReview
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return err
	}
	if out == nil {
		return errors.New("review must be a JSON object")
	}
	if err := ensureEOF(dec); err != nil {
		return err
	}
	*r = rawReview(*out)
	return nil
}
