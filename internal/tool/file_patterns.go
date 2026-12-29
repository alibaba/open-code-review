// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import "fmt"

// FilePatternsTypeError is returned when file_patterns is neither a string
// nor an array of strings. A missing or nil value is not an error and means
// there is no pathspec (search the whole allowed set).
const FilePatternsTypeError = "file_patterns must be a string or an array of strings"

// NormalizeFilePatterns accepts both the documented array form and a single
// string, which models sometimes send instead. Illegal types, and arrays that
// contain a non-string element, return an error that names file_patterns.
func NormalizeFilePatterns(value any) ([]string, error) {
	if value == nil {
		return nil, nil
	}
	switch typed := value.(type) {
	case string:
		return []string{typed}, nil
	case []string:
		out := make([]string, len(typed))
		copy(out, typed)
		return out, nil
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%s", FilePatternsTypeError)
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%s", FilePatternsTypeError)
	}
}
