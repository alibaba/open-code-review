// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package viewer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/session"
)

func indexJournal(size int) string {
	return `{"type":"session_start","timestamp":"2026-11-17T00:00:00Z"}
` + strings.Repeat(`{"type":"llm_response","content":"`+strings.Repeat("x", size)+`"}
`, 16) + `{"type":"review_item_done","comments":[{}]}
{"type":"session_end","files_reviewed":["a.go"],"duration_seconds":12,"run_manifest":{"schema_version":"ocr.run-manifest/v1","terminal_state":"complete","operation":"review"}}
`
}

const viewerSnapshot = ".ocr-viewer-v1.cache"

func BenchmarkViewerIndex(b *testing.B) {
	for _, n := range []int{64, 500} {
		d := b.TempDir()
		size := 128
		if n == 64 {
			size = 65536
		}
		data := []byte(indexJournal(size))
		for i := 0; i < n; i++ {
			if err := os.WriteFile(filepath.Join(d, fmt.Sprintf("%03d.jsonl", i)), data, 0600); err != nil {
				b.Fatal(err)
			}
		}
		time.Sleep(1100 * time.Millisecond)
		for _, mode := range []string{"scan", "cold", "warm", "changed"} {
			b.Run(fmt.Sprintf("%d/%s", n, mode), func(b *testing.B) {
				list := func() {
					rows, err := listSessions(d, ".", mode != "scan")
					if err != nil || len(rows) != n {
						b.Fatal(len(rows), err)
					}
				}
				if mode == "warm" || mode == "changed" {
					list()
				}
				b.ReportAllocs()
				for b.Loop() {
					if mode == "cold" || mode == "changed" {
						b.StopTimer()
						if mode == "cold" {
							if err := os.Remove(filepath.Join(d, viewerSnapshot)); err != nil && !os.IsNotExist(err) {
								b.Fatal(err)
							}
						} else if err := os.WriteFile(filepath.Join(d, "000.jsonl"), data, 0600); err != nil {
							b.Fatal(err)
						}
						b.StartTimer()
					}
					list()
				}
			})
		}
	}
}

func TestViewerIndex(t *testing.T) {
	t.Setenv("OCR_HOME", t.TempDir())
	repo := t.TempDir()
	live := session.New(repo, "main", strings.Repeat("a", 70000), session.SessionOptions{})
	t.Cleanup(func() { session.CloseWithoutFinalize(live) })
	d := filepath.Dir(sessionFilePath(t, repo, live.SessionID))
	put := func(id, data string) {
		if err := os.WriteFile(filepath.Join(d, id+".jsonl"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	x := indexJournal(5000)
	put("a", x)
	put("z", x)
	put("tail", x+"bad\n")
	put("partial", strings.Split(x, `{"type":"session_end"`)[0])
	put("mixed", strings.Replace(x, `"type":"session_end"`, `"type":"session_end","sessionId":"other"`, 1))
	check := func() {
		want, err := listSessions(d, ".", false)
		if err != nil {
			t.Error(err)
			return
		}
		got, err := ListSessions(d, ".")
		if slices.ContainsFunc(got, func(s SessionSummary) bool { return s.SessionID == "mixed" }) {
			t.Error("listed a journal with a conflicting session ID")
		}
		if err != nil || !reflect.DeepEqual(want, got) {
			t.Errorf("indexed rows differ from scan (%d vs %d): %v", len(got), len(want), err)
		}
	}
	time.Sleep(1100 * time.Millisecond)
	check()
	check()
	path := filepath.Join(d, viewerSnapshot)
	snapshot, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skip("journal identity unavailable")
	}
	if err != nil {
		t.Fatal(err)
	}
	var saved struct{ Entries map[string]json.RawMessage }
	if len(snapshot) < 4 || json.Unmarshal(snapshot[4:], &saved) != nil || len(saved.Entries) != 2 || saved.Entries["a"] == nil || saved.Entries["z"] == nil {
		t.Fatal("expected only completed journals")
	}
	put("a", strings.Replace(x, "12,", "13,", 1))
	put("new", x)
	if err := os.Remove(filepath.Join(d, "z.jsonl")); err != nil {
		t.Fatal(err)
	}
	check()
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	// Compare concurrent reads with a stable baseline. On Windows a rename
	// can briefly prevent opening the replaced journal. Only that row may
	// be absent, and it must match the baseline whenever it is readable.
	want, err := listSessions(d, ".", false)
	if err != nil {
		t.Fatal(err)
	}
	withoutNew := slices.DeleteFunc(slices.Clone(want), func(s SessionSummary) bool { return s.SessionID == "new" })
	if len(withoutNew) != len(want)-1 {
		t.Fatal("missing replacement journal in baseline")
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 6 {
			tmp := filepath.Join(d, "rewrite.tmp")
			if err := os.WriteFile(tmp, []byte(x), 0600); err != nil {
				t.Error(err)
				return
			}
			// Windows can deny replacement until concurrent readers close the file.
			deadline := time.Now().Add(2 * time.Second)
			for {
				err := os.Rename(tmp, filepath.Join(d, "new.jsonl"))
				if err == nil {
					break
				}
				if !os.IsPermission(err) || time.Now().After(deadline) {
					t.Error(err)
					return
				}
				time.Sleep(time.Millisecond)
			}
		}
	})
	for range 8 {
		wg.Go(func() {
			got, err := ListSessions(d, ".")
			if err != nil || (!reflect.DeepEqual(got, want) && !reflect.DeepEqual(got, withoutNew)) {
				t.Errorf("unexpected rows during replacement (%d vs %d): %v", len(got), len(want), err)
			}
		})
	}
	wg.Wait()
	got, err := ListSessions(d, ".")
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("rows after replacement (%d vs %d): %v", len(got), len(want), err)
	}
}

func TestSmallViewerJournalSkipsSnapshot(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "tiny.jsonl"), []byte(indexJournal(128)), 0600); err != nil {
		t.Fatal(err)
	}
	rows, err := ListSessions(d, ".")
	if err != nil || len(rows) != 1 || rows[0].SessionID != "tiny" {
		t.Fatal(rows, err)
	}
	if _, err := os.Stat(filepath.Join(d, viewerSnapshot)); !os.IsNotExist(err) {
		t.Fatalf("unexpected snapshot: %v", err)
	}
}

func TestViewerIndexReadOnly(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "large.jsonl"), []byte(indexJournal(5000)), 0600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	want, err := listSessions(d, ".", false)
	if err != nil || len(want) != 1 {
		t.Fatal(want, err)
	}
	if err := os.Chmod(d, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(d, 0755); err != nil {
			t.Error(err)
		}
	})
	guard := filepath.Join(d, viewerSnapshot+".guard")
	// Windows and privileged users may still write to a 0555 directory.
	// Block the guard with a directory there to exercise publication failure.
	if err := os.Mkdir(guard, 0700); err != nil && !os.IsPermission(err) {
		t.Fatal(err)
	}
	got, err := ListSessions(d, ".")
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("read-only listing differs from scan: %v", err)
	}
	if _, err := os.Stat(filepath.Join(d, viewerSnapshot)); !os.IsNotExist(err) {
		t.Fatalf("expected no snapshot: %v", err)
	}
}

func TestViewerIndexDeletePreservesOtherHits(t *testing.T) {
	t.Setenv("OCR_HOME", t.TempDir())
	repo := t.TempDir()
	create := func(branch string) string {
		sh := session.New(repo, branch, strings.Repeat("x", 70000), session.SessionOptions{})
		if err := sh.Finalize(); err != nil {
			t.Fatal(err)
		}
		return sh.SessionID
	}
	a, b := create("main"), create("dev")
	d := filepath.Dir(sessionFilePath(t, repo, a))
	time.Sleep(1100 * time.Millisecond)
	rows, err := ListSessions(d, ".")
	if err != nil || len(rows) != 2 {
		t.Fatal("expected two sessions", len(rows), err)
	}
	path := filepath.Join(d, viewerSnapshot)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("journal identity unavailable")
	}
	if err := session.DeleteSession(repo, a); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct{ Entries map[string]json.RawMessage }
	if len(data) < 4 || json.Unmarshal(data[4:], &saved) != nil || len(saved.Entries) != 1 || saved.Entries[b] == nil {
		t.Fatal("deletion must prune only the deleted journal")
	}
	got, err := ListSessions(d, ".")
	want := slices.DeleteFunc(rows, func(s SessionSummary) bool { return s.SessionID == a })
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("remaining summary changed: %v", err)
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("remaining entry required a snapshot rebuild", err)
	}
}
