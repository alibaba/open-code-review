//go:build linux || darwin || windows

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"bytes"
	"encoding/json"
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

const cacheStart = `{"type":"session_start","gitBranch":"main","cwd":"recorded-repo","timestamp":"2026-01-01T00:00:00Z"}` + "\n"
const cacheEnd = `{"type":"session_end"}` + "\n"

func TestSummaryCache(t *testing.T) {
	repo, dir := cacheFixture(t)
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
	write(path, cacheStart+"broken\n")
	check()
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Fatal("cached unfinished session")
	}
	write(path, cacheStart+cacheEnd)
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
	if s, err := c.lookup(path, "a"); err != nil || c.dirty || len(c.Entries) != 1 || s.RepoDir != "recorded-repo" {
		t.Fatalf("expected hit: %v", err)
	}
	old, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	write(path, strings.Replace(cacheStart, "main", "test", 1)+cacheEnd)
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
	check()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	check()
	if len(loadSummaryCache(dir, repo).previous) != 1 {
		t.Fatal("deleted session retained")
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

func BenchmarkSessionListing(b *testing.B) {
	repo, dir := cacheFixture(b)
	data := []byte(cacheStart + `{"type":"llm_request","content":"` + strings.Repeat("x", 128<<10) + `"}` + "\n" + cacheEnd)
	for i := range 32 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.jsonl", i)), data, 0600); err != nil {
			b.Fatal(err)
		}
	}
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
