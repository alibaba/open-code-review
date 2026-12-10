// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func BenchmarkProviderEnumerate(b *testing.B) {
	for _, fixture := range []struct {
		name        string
		count, size int
		binary      bool
	}{
		{"tiny_text", 2048, 80, false},
		{"small_text", 1024, 512, false},
		{"large_text", 128, 65536, false},
		{"binary", 128, 65536, true},
	} {
		b.Run(fixture.name, func(b *testing.B) {
			repo := b.TempDir()
			data := bytes.Repeat([]byte("x"), fixture.size)
			data[len(data)-1] = '\n'
			if fixture.binary {
				data[0] = 0
			}
			for i := 0; i < fixture.count; i++ {
				if err := os.WriteFile(filepath.Join(repo, fmt.Sprintf("source_%04d.txt", i)), data, 0o600); err != nil {
					b.Fatal(err)
				}
			}
			for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
				cmd := exec.Command("git", args...)
				cmd.Dir = repo
				if output, err := cmd.CombinedOutput(); err != nil {
					b.Fatalf("git %v: %v: %s", args, err, output)
				}
			}
			provider := NewProvider(repo, nil, nil, 0)
			ctx := context.Background()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				items, err := provider.Enumerate(ctx)
				if err != nil {
					b.Fatal(err)
				}
				if len(items) != fixture.count {
					b.Fatalf("got %d items, want %d", len(items), fixture.count)
				}
			}
		})
	}
}
