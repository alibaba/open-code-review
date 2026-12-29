// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package diff

import (
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func BenchmarkResolveExcerpt(b *testing.B) {
	body := strings.Repeat("\twork()\r\n\r\n", 5000) + "return result\n"
	patch := "@@ -1,1 +1,5001 @@\n-old\n" + strings.Repeat("+work()\n", 5000) + "+return result\n"
	for _, tc := range []struct {
		name, patch, content, excerpt string
		start                         int
	}{
		{"file", "", body, "work()\nreturn result", 9999},
		{"hunk", patch, body, "work()\nreturn result", 5000},
		{"deleted", patch, body, "old", 1},
		{"missing", patch, body, "absent", 0},
	} {
		b.Run(tc.name, func(b *testing.B) {
			d := model.Diff{Diff: tc.patch, NewFileContent: tc.content}
			b.ReportAllocs()
			for b.Loop() {
				cm := model.LlmComment{ExistingCode: tc.excerpt}
				if ok := ResolveComment(&cm, &d); ok != (tc.start != 0) || cm.StartLine != tc.start {
					b.Fatal(cm)
				}
			}
		})
	}
}
