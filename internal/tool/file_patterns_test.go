// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"slices"
	"testing"
)

func TestNormalizeFilePatterns(t *testing.T) {
	t.Parallel()

	t.Run("nil means no pathspec", func(t *testing.T) {
		got, err := NormalizeFilePatterns(nil)
		if err != nil {
			t.Fatalf("nil file_patterns should be allowed, got %v", err)
		}
		if got != nil {
			t.Fatalf("got %q, want nil", got)
		}
	})

	t.Run("string", func(t *testing.T) {
		got, err := NormalizeFilePatterns("pkg/")
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, []string{"pkg/"}) {
			t.Fatalf("got %q, want [pkg/]", got)
		}
	})

	t.Run("array", func(t *testing.T) {
		got, err := NormalizeFilePatterns([]any{"pkg/", "*.go"})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, []string{"pkg/", "*.go"}) {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("typed string array", func(t *testing.T) {
		got, err := NormalizeFilePatterns([]string{"pkg/"})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, []string{"pkg/"}) {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("empty array", func(t *testing.T) {
		got, err := NormalizeFilePatterns([]any{})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 0 {
			t.Fatalf("got %q, want empty slice", got)
		}
	})

	for _, test := range []struct {
		name  string
		value any
	}{
		{name: "number", value: float64(1)},
		{name: "int", value: 1},
		{name: "object", value: map[string]any{"pkg": true}},
		{name: "bool", value: true},
		{name: "array with number", value: []any{"pkg/", float64(1)}},
		{name: "array with object", value: []any{map[string]any{"pkg": true}}},
	} {
		t.Run("illegal "+test.name, func(t *testing.T) {
			got, err := NormalizeFilePatterns(test.value)
			if err == nil {
				t.Fatalf("got %q, want %s", got, FilePatternsTypeError)
			}
			if err.Error() != FilePatternsTypeError {
				t.Fatalf("got error %q, want %q", err, FilePatternsTypeError)
			}
			if got != nil {
				t.Fatalf("got patterns %q, want nil", got)
			}
		})
	}
}
