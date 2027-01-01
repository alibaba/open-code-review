//go:build linux || darwin || windows

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func cacheFixture(t testing.TB) (string, string) {
	t.Helper()
	t.Setenv("OCR_HOME", t.TempDir())
	repo := t.TempDir()
	dir, err := SessionsDir(repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return repo, dir
}

func cacheStart(repo string) string {
	return fmt.Sprintf(`{"type":"session_start","gitBranch":"main","cwd":%q,"timestamp":"2026-01-01T00:00:00Z"}`+"\n", repo)
}

const cacheEnd = `{"type":"session_end"}` + "\n"

func TestSummaryCache(t *testing.T) {
	repo, dir := cacheFixture(t)
	recorded := repo + string(os.PathSeparator)
	path := filepath.Join(dir, "a.jsonl")
	cache := filepath.Join(dir, summaryCacheName)
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func() {
		t.Helper()
		want, err := ListSessions(repo)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ListSessionsCached(repo)
		if err != nil {
			t.Fatal(err)
		}
		a, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(got)
		if err != nil || !bytes.Equal(a, b) {
			t.Fatalf("cached %s (%v), want %s", b, err, a)
		}
	}
	write(path, cacheStart(recorded)+"broken\n")
	check()
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatal("cached unfinished session")
	}
	write(path, cacheStart(recorded)+cacheEnd)
	check()
	check()
	if runtime.GOOS != "windows" {
		info, err := os.Stat(cache)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0077 != 0 {
			t.Fatalf("cache permissions: %v", info.Mode())
		}
	}
	c := loadSummaryCache(dir, repo)
	if s, err := c.Lookup(path, "a"); err != nil || c.dirty || len(c.Entries) != 1 || s.RepoDir != recorded {
		t.Fatalf("expected hit: %v", err)
	}
	old, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	write(path, strings.Replace(cacheStart(recorded), "main", "test", 1)+cacheEnd)
	if err := os.Chtimes(path, old.ModTime(), old.ModTime()); err != nil {
		t.Fatal(err)
	}
	check()
	write(cache, "corrupt")
	check()
	if len(loadSummaryCache(dir, repo).previous) != 1 {
		t.Fatal("cache not rebuilt")
	}
	write(filepath.Join(dir, "b.jsonl"), cacheEnd)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check()
	if _, ok := loadSummaryCache(dir, repo).previous["b"]; !ok {
		t.Fatal("same-count replacement missing")
	}
	if err := os.Remove(filepath.Join(dir, "b.jsonl")); err != nil {
		t.Fatal(err)
	}
	check()
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatal("deleted session retained")
	}
	write(path, cacheEnd)
	check()
	if len(loadSummaryCache(dir, repo).previous) != 1 {
		t.Fatal("new session missing")
	}
	if err := os.Remove(cache); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(cache, 0700); err != nil {
		t.Fatal(err)
	}
	check()
}

func TestSummaryCacheLive(t *testing.T) {
	repo, dir := cacheFixture(t)
	sh := New(repo, "main", "model", SessionOptions{})
	defer sh.Finalize()
	rows, err := ListSessionsCached(repo)
	if err != nil || len(rows) != 1 || !rows[0].Running {
		t.Fatalf("live: %v %v", rows, err)
	}
	if _, err := os.Stat(filepath.Join(dir, summaryCacheName)); !os.IsNotExist(err) {
		t.Fatal("cached active session")
	}
	if err := sh.Finalize(); err != nil {
		t.Fatal(err)
	}
	rows, err = ListSessionsCached(repo)
	if err != nil || len(rows) != 1 || rows[0].Running || rows[0].Aborted {
		t.Fatalf("completed: %v %v", rows, err)
	}
	if err := DeleteSession(repo, sh.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, summaryCacheName)); !os.IsNotExist(err) {
		t.Fatal("cache retained after deletion")
	}
}

func TestSummaryCacheDeletePreservesOtherHits(t *testing.T) {
	repo, dir := cacheFixture(t)
	a := New(repo, "main", "model", SessionOptions{})
	b := New(repo, "dev", "model", SessionOptions{})
	for _, sh := range []*SessionHistory{a, b} {
		if err := sh.Finalize(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ListSessionsCached(repo); err != nil {
		t.Fatal(err)
	}
	if err := DeleteSession(repo, a.SessionID); err != nil {
		t.Fatal(err)
	}
	c := loadSummaryCache(dir, repo)
	if len(c.previous) != 1 || c.previous[b.SessionID].Summary.SessionID != b.SessionID {
		t.Fatal("deletion discarded the other completed session")
	}
	if err := DeleteSession(repo, b.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, summaryCacheName)); !os.IsNotExist(err) {
		t.Fatal("last entry retained")
	}
}

func TestSummaryCacheUnstampable(t *testing.T) {
	repo, dir := cacheFixture(t)
	path := filepath.Join(dir, "done.jsonl")
	if err := os.WriteFile(path, []byte(cacheEnd), 0600); err != nil {
		t.Fatal(err)
	}
	c := loadSummaryCache(dir, repo)
	if _, err := c.Lookup(os.DevNull, "empty"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Lookup(path, "done"); err != nil {
		t.Fatal(err)
	}
	if !c.Save(dir) || len(loadSummaryCache(dir, repo).previous) != 1 {
		t.Fatal("uncacheable journal blocked completed session")
	}
}

func TestSummaryCacheTruncated(t *testing.T) {
	repo, dir := cacheFixture(t)
	path := filepath.Join(dir, "a.jsonl")
	if err := os.WriteFile(path, []byte(cacheStart(repo)+`{"type":"session_en`), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(sessionLockPath(path), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := lockExclusive(f); err != nil {
		t.Fatal(err)
	}
	for _, held := range []bool{true, false} {
		if !held {
			unlock(f)
		}
		rows, err := ListSessionsCached(repo)
		if err != nil || len(rows) != 1 || rows[0].Running != held || rows[0].Aborted == held {
			t.Fatalf("held=%v: %+v %v", held, rows, err)
		}
		if _, err := os.Stat(filepath.Join(dir, summaryCacheName)); !os.IsNotExist(err) {
			t.Fatal("cached truncated session")
		}
	}
}

func TestSummaryCachePublication(t *testing.T) {
	repo, dir := cacheFixture(t)
	path := filepath.Join(dir, "a.jsonl")
	cache := filepath.Join(dir, summaryCacheName)
	write := func(branch string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(strings.Replace(cacheStart(repo), "main", branch, 1)+cacheEnd), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func() *summaryCache {
		t.Helper()
		c := loadSummaryCache(dir, repo)
		c.cacheBefore = time.Now().Add(time.Hour).UnixNano()
		if _, err := c.Lookup(path, "a"); err != nil {
			t.Fatal(err)
		}
		return c
	}
	write("main")
	stale := read()
	write("next")
	read().Save(dir)
	stale.Save(dir)
	if got := loadSummaryCache(dir, repo).previous["a"].Summary.GitBranch; got != "next" {
		t.Errorf("stale publisher won: %q", got)
	}
	empty := loadSummaryCache(dir, repo)
	write("last")
	stale = read()
	write("done")
	read().Save(dir)
	stale.Save(dir)
	if empty.Save(dir) {
		t.Fatal("stale empty scan removed newer snapshot")
	}
	if got := loadSummaryCache(dir, repo).previous["a"].Summary.GitBranch; got != "done" {
		t.Errorf("lost update: %q", got)
	}

	// A failed journal must not block publication of healthy changes.
	write("fail")
	partial := read()
	if _, err := partial.Lookup(filepath.Join(dir, "missing.jsonl"), "missing"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	partial.Save(dir)
	if got := loadSummaryCache(dir, repo).previous["a"].Summary.GitBranch; got != "fail" {
		t.Errorf("lost healthy update: %q", got)
	}
	guard, err := os.OpenFile(cache+".guard", os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer guard.Close()
	if !tryPublishLock(guard) {
		t.Fatal("expected free publication lock")
	}
	write("busy")
	read().Save(dir)
	if got := loadSummaryCache(dir, repo).previous["a"].Summary.GitBranch; got != "fail" {
		t.Fatalf("published while locked: %q", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	removeSessionSidecars(path)
	if _, err := os.Stat(cache); err != nil {
		t.Errorf("delete bypassed publication lock: %v", err)
	}
	unlock(guard)
	if rows, err := ListSessionsCached(repo); err != nil || len(rows) != 0 {
		t.Fatalf("deleted journal returned: %v %v", rows, err)
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatal("stale snapshot not pruned")
	}
	write("next")
	if !read().Save(dir) {
		t.Fatal("publisher could not reacquire released guard")
	}
}

func TestSummarySnapshotReplaced(t *testing.T) {
	_, dir := cacheFixture(t)
	path := filepath.Join(dir, summaryCacheName)
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if decodeSnapshot[Summary](path, info) != nil {
		t.Fatal("accepted a replacement cache")
	}
}

func TestSummaryCacheAppend(t *testing.T) {
	repo, dir := cacheFixture(t)
	path := filepath.Join(dir, "a.jsonl")
	pad := strings.Repeat(" ", 1024) + "\n"
	data := cacheStart(repo) + pad + cacheEnd + pad
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	c := loadSummaryCache(dir, repo)
	c.cacheBefore = time.Now().Add(time.Hour).UnixNano()
	if _, err := c.Lookup(path, "a"); err != nil {
		t.Fatal(err)
	}
	old := c.Entries["a"]
	if old.Stamp.Changed < time.Now().Add(-time.Minute).UnixNano() || old.Stamp.Changed > c.cacheBefore {
		t.Fatal("expected Unix nanosecond change time")
	}
	if err := os.WriteFile(path, []byte(data+`{"type":"review_item_failed"}`+"\n"+pad), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	stamp, ok := stampJournal(f)
	f.Close()
	if !ok || stamp.Edges != old.Stamp.Edges {
		t.Fatal("expected equal edges")
	}
	old.Stamp.identity = stamp.identity
	old.Stamp.Modified = stamp.Modified
	c.previous = map[string]cachedSummary{"a": old}
	s, err := c.Lookup(path, "a")
	if err != nil || s.FailedFiles != 1 {
		t.Fatalf("missed appended record: %v %v", s, err)
	}
}

func TestSummaryCacheStampCollision(t *testing.T) {
	repo, dir := cacheFixture(t)
	path := filepath.Join(dir, "a.jsonl")
	pad := strings.Repeat(" ", 1024) + "\n"
	for _, part := range []string{"start", "middle", "end"} {
		data := cacheStart(repo) + pad + `{"type":"review_item_done","comments":[{}]}` + "\n" + pad + cacheEnd
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		c := loadSummaryCache(dir, repo)
		c.cacheBefore = time.Now().Add(time.Hour).UnixNano()
		if _, err := c.Lookup(path, "a"); err != nil {
			t.Fatal(err)
		}
		old := c.Entries["a"]
		switch part {
		case "start":
			data = strings.Replace(data, "main", "next", 1)
		case "middle":
			data = strings.Replace(data, "[{}]", "[  ]", 1)
		case "end":
			data = strings.Replace(data, "session_end", "session_bad", 1)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		stamp, ok := stampJournal(f)
		f.Close()
		if !ok {
			t.Fatal("missing journal metadata")
		}
		// Simulate a filesystem reporting identical metadata for both writes.
		old.Stamp.identity = stamp.identity
		old.Stamp.Modified = stamp.Modified
		if part == "middle" {
			if old.Stamp != stamp || old.Summary.TotalComments != 1 {
				t.Fatal("expected matching stamp and one cached comment")
			}
			c.cacheBefore = stamp.Changed
		}
		c.Entries = make(map[string]cachedSummary)
		c.previous = map[string]cachedSummary{"a": old}
		s, err := c.Lookup(path, "a")
		if err != nil {
			t.Fatal(err)
		}
		if part == "middle" && (s.TotalComments != 0 || len(c.Entries) != 0) {
			t.Fatal("reused or cached a same-tick middle edit")
		}
		if part == "start" && s.GitBranch != "next" || part == "end" && !s.Aborted {
			t.Errorf("stale %s record", part)
		}
	}
}

func TestSummaryCacheForeignFormat(t *testing.T) {
	repo, dir := cacheFixture(t)
	path := filepath.Join(dir, "a.jsonl")
	if err := os.WriteFile(path, []byte(cacheEnd), 0600); err != nil {
		t.Fatal(err)
	}
	c := loadSummaryCache(dir, repo)
	if _, err := c.Lookup(path, "a"); err != nil {
		t.Fatal(err)
	}
	// v2 could supply the listing repository for a journal without a cwd.
	c.Format = "v2/" + runtime.GOOS
	entry := c.Entries["a"]
	entry.Summary.RepoDir = repo
	c.Entries["a"] = entry
	c.Save(dir)
	if _, err := os.Stat(filepath.Join(dir, summaryCacheName)); err != nil {
		t.Fatal(err)
	}
	if len(loadSummaryCache(dir, repo).previous) != 0 {
		t.Fatal("loaded incompatible stamp format")
	}
}

func TestSummaryCacheInterruptedPublish(t *testing.T) {
	repo, dir := cacheFixture(t)
	path := filepath.Join(dir, summaryCacheName)
	if err := os.WriteFile(path+".tmp", []byte("interrupted"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.jsonl"), []byte(cacheEnd), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ListSessionsCached(repo); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("interrupted write left behind")
	}
	if len(loadSummaryCache(dir, repo).previous) != 1 {
		t.Fatal("did not recover")
	}
}

func BenchmarkSessionListing(b *testing.B) {
	repo, dir := cacheFixture(b)
	data := []byte(cacheStart(repo) + `{"type":"llm_request","content":"` + strings.Repeat("x", 128<<10) + `"}` + "\n" + cacheEnd)
	for i := range 32 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.jsonl", i)), data, 0600); err != nil {
			b.Fatal(err)
		}
	}
	// Benchmark settled history, outside the timestamp collision window.
	time.Sleep(time.Second)
	for _, mode := range []string{"scan", "cold", "warm", "changed"} {
		b.Run(mode, func(b *testing.B) {
			if _, err := ListSessionsCached(repo); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if mode == "cold" {
					if err := os.Remove(filepath.Join(dir, summaryCacheName)); err != nil {
						b.Fatal(err)
					}
				}
				if mode == "changed" {
					if err := os.WriteFile(filepath.Join(dir, "0.jsonl"), data, 0600); err != nil {
						b.Fatal(err)
					}
				}
				rows, err := listSessions(repo, mode != "scan")
				if err != nil || len(rows) != 32 {
					b.Fatalf("got %d sessions: %v", len(rows), err)
				}
			}
		})
	}
}
func TestSummaryCacheUnreadable(t *testing.T) {
	repo, dir := cacheFixture(t)
	good := filepath.Join(dir, "good.jsonl")
	bad := filepath.Join(dir, "bad.jsonl")
	if err := os.WriteFile(good, []byte(cacheStart(repo)+cacheEnd), 0600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "target")
	if err := os.Symlink(target, bad); err != nil {
		t.Skip(err)
	}
	for i := 0; i < 2; i++ {
		if i == 1 {
			// Make the failed ID a previous hit before breaking its link again.
			if err := os.WriteFile(target, []byte(cacheStart(repo)+cacheEnd), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := ListSessionsCached(repo); err != nil || len(loadSummaryCache(dir, repo).previous) != 2 {
				t.Fatal("missing warm entries", err)
			}
			if err := os.Remove(target); err != nil {
				t.Fatal(err)
			}
		}
		rows, err := ListSessionsCached(repo)
		if err != nil || len(rows) != 1 || rows[0].SessionID != "good" {
			t.Fatalf("%v %v", rows, err)
		}
		c := loadSummaryCache(dir, repo)
		if _, err := c.Lookup(good, "good"); err != nil || c.dirty || len(c.previous) != 1 {
			t.Fatal("healthy journal missed", err)
		}
	}
}

func TestSummaryCacheDeleteBeforeFirstSave(t *testing.T) {
	repo, dir := cacheFixture(t)
	sh := New(repo, "main", "model", SessionOptions{})
	if err := sh.Finalize(); err != nil {
		t.Fatal(err)
	}
	c := loadSummaryCache(dir, repo)
	if _, err := c.Lookup(filepath.Join(dir, sh.SessionID+".jsonl"), sh.SessionID); err != nil || !c.dirty {
		t.Fatal("expected new entry", err)
	}
	if err := DeleteSession(repo, sh.SessionID); err != nil {
		t.Fatal(err)
	}
	c.Save(dir)
	if _, err := os.Stat(filepath.Join(dir, summaryCacheName)); !os.IsNotExist(err) {
		t.Fatal("published deleted journal")
	}
}

func TestSummaryCacheOversized(t *testing.T) {
	repo, dir := cacheFixture(t)
	sh := New(repo, "main", "model", SessionOptions{})
	if err := sh.Finalize(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, summaryCacheName)
	c := loadSummaryCache(dir, repo)
	c.Repo = strings.Repeat("x", maxSnapshotSize)
	c.Entries["a"] = cachedSummary{}
	c.dirty = true
	if c.Save(dir) {
		t.Fatal("published oversized snapshot")
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, maxSnapshotSize+1); err != nil {
		t.Fatal(err)
	}
	if rows, err := ListSessionsCached(repo); err != nil || len(rows) != 1 || rows[0].SessionID != sh.SessionID {
		t.Fatalf("%v %v", rows, err)
	}
	if err := os.Truncate(path, maxSnapshotSize+1); err != nil {
		t.Fatal(err)
	}
	if err := DeleteSession(repo, sh.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("oversized snapshot retained")
	}
}

func TestSnapshotPayloadIsolation(t *testing.T) {
	_, dir := cacheFixture(t)
	path := filepath.Join(dir, "a.jsonl")
	if err := os.WriteFile(path, []byte(cacheEnd), 0600); err != nil {
		t.Fatal(err)
	}
	cli := loadSummaryCache(dir, dir)
	if _, err := cli.Lookup(path, "a"); err != nil || !cli.Save(dir) {
		t.Fatal("CLI snapshot", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, summaryCacheName))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, viewerCacheName), data, 0600); err != nil {
		t.Fatal(err)
	}
	if len(loadIndex[json.RawMessage](dir, dir, viewerCacheName).previous) != 0 {
		t.Fatal("Viewer accepted CLI entries with a matching directory and stamp")
	}
}

func TestPruneForeignSnapshot(t *testing.T) {
	repo, dir := cacheFixture(t)
	c := loadSummaryCache(dir, repo)
	c.Format = "future"
	c.Entries["other"] = cachedSummary{}
	c.dirty = true
	if !c.Save(dir) {
		t.Fatal("snapshot setup failed")
	}
	path := filepath.Join(dir, summaryCacheName)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	removeSessionSidecars(filepath.Join(dir, "deleted.jsonl"))
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
		t.Fatal("unrelated deletion discarded foreign snapshot", err)
	}
}

func TestUninitializedIndexLookup(t *testing.T) {
	_, dir := cacheFixture(t)
	path := filepath.Join(dir, "a.jsonl")
	if err := os.WriteFile(path, []byte(cacheEnd), 0600); err != nil {
		t.Fatal(err)
	}
	var c SummaryIndex[Summary]
	if _, err := c.Lookup(path, "a"); err == nil {
		t.Fatal("uninitialized lookup succeeded")
	}
}
