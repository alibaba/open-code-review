// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"strconv"
	"testing"
)

func BenchmarkCommentPaths(b *testing.B) {
	paths := make([]string, 500)
	for i := range paths {
		paths[i] = "src/file" + strconv.Itoa(i) + ".go"
	}
	b.ReportAllocs()
	for b.Loop() {
		c := NewCommentCollector()
		for range 3 {
			for _, path := range paths {
				c.Add(cm(path, "note"))
			}
		}
		for _, path := range paths {
			if len(c.CommentsForPath(path)) != 3 {
				b.Fatal(path)
			}
		}
	}
}
