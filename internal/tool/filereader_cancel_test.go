// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestFileReaderWorkspaceStopsReadingAfterCancellation(t *testing.T) {
	for _, deadline := range []bool{false, true} {
		name := "cancel"
		if deadline {
			name = "deadline"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				dir := t.TempDir()
				content := strings.Repeat("source line\n", 4096)
				if err := os.WriteFile(filepath.Join(dir, "large.go"), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
				reader := &FileReader{RepoDir: dir, Mode: ModeWorkspace}
				ctx, cancel := context.WithCancel(context.Background())
				stop := cancel
				wantErr := context.Canceled
				if deadline {
					cancel()
					ctx, cancel = context.WithTimeout(context.Background(), time.Second)
					stop = func() { time.Sleep(time.Second) }
					wantErr = context.DeadlineExceeded
				}
				defer cancel()

				err := reader.read(ctx, "large.go", func(source io.Reader) error {
					prefix := make([]byte, 512)
					if _, err := io.ReadFull(source, prefix); err != nil {
						t.Fatal(err)
					}
					if string(prefix) != content[:len(prefix)] {
						t.Fatal("first read did not return the actual file contents")
					}
					stop()
					<-ctx.Done()
					// Read and ReadLines consume this same workspace reader. Once
					// cancelled, neither should drain the remaining file to EOF.
					n, err := io.Copy(io.Discard, source)
					if n != 0 || !errors.Is(err, wantErr) {
						t.Errorf("read after cancellation = %d bytes, %v; want 0 bytes, %v", n, err, wantErr)
					}
					return err
				})
				if !errors.Is(err, wantErr) {
					t.Errorf("read error = %v, want %v", err, wantErr)
				}
			})
		})
	}
}
