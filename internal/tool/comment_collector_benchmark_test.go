// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"fmt"
	"strconv"
	"testing"
)

func BenchmarkCommentPaths(b *testing.B) {
	for _, tc := range []struct{ paths, commentsPerPath int }{
		{1, 1}, {5, 1}, {32, 1}, {64, 1}, {128, 1}, {500, 3},
	} {
		b.Run(fmt.Sprintf("%d-paths/%d-per-path", tc.paths, tc.commentsPerPath), func(b *testing.B) {
			paths := make([]string, tc.paths)
			for i := range paths {
				paths[i] = "src/file" + strconv.Itoa(i) + ".go"
			}
			b.ReportAllocs()
			for b.Loop() {
				c := NewCommentCollector()
				for range tc.commentsPerPath {
					for _, path := range paths {
						c.Add(cm(path, "note"))
					}
				}
				for _, path := range paths {
					if len(c.CommentsForPath(path)) != tc.commentsPerPath {
						b.Fatal(path)
					}
				}
			}
		})
	}
}
