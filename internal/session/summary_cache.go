// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Bump the affected filename version when the Viewer or CLI changes its
// summary schema or record interpretation. Bump stampFormat for changes
// to the shared journal fingerprint or snapshot encoding.
const viewerCacheName = ".ocr-viewer-v1.cache"
const summaryCacheName = ".ocr-list-v1.cache"
const stampFormat = "v2/" + runtime.GOOS
const maxSnapshotSize = 16 << 20 // Includes the checksum.
const sampleSize = 1024

// Keep the existing CLI wire format. Viewer summaries have a different schema.
func snapshotFormat(name string) string {
	if name == viewerCacheName {
		return "viewer/" + stampFormat
	}
	return stampFormat
}

type identity struct {
	Device, File uint64
	Changed      int64
}

type journalStamp struct {
	identity
	Size, Modified int64
	Edges          uint32
}

// Query the open journal so even a cache hit requires read access. A caller
// can restore mtime after rewriting a journal, so include change time too.
func stampJournal(f *os.File) (journalStamp, bool) {
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return journalStamp{}, false
	}
	id, ok := journalIdentity(f, info)
	if !ok || id.File == 0 || id.Changed == 0 {
		return journalStamp{}, false
	}
	// A same-tick rewrite can preserve every timestamp. Sample both ends
	// without moving the parser's cursor. Edits confined to the middle
	// still rely on the metadata changing.
	var buf [sampleSize]byte
	n := min(info.Size(), int64(len(buf)))
	first := n
	if info.Size() > sampleSize {
		first = sampleSize / 2
	}
	if _, err := f.ReadAt(buf[:first], 0); err != nil {
		return journalStamp{}, false
	}
	if n > first {
		if _, err := f.ReadAt(buf[first:n], info.Size()-(n-first)); err != nil {
			return journalStamp{}, false
		}
	}
	return journalStamp{id, info.Size(), info.ModTime().UnixNano(), crc32.ChecksumIEEE(buf[:n])}, true
}

type cachedSummary = cacheEntry[Summary]
type summaryCache = SummaryIndex[Summary]
type cacheEntry[T any] struct {
	Stamp   journalStamp
	Summary T
}

// SummaryIndex holds one listing pass and its prior snapshot.
type SummaryIndex[T any] struct {
	name        string
	parse       func(*os.File, string) (*T, bool, error)
	valid       func(*T, string) bool
	Format      string
	Repo        string
	Entries     map[string]cacheEntry[T]
	cacheBefore int64
	dirty       bool
	parsed      []string
	source      os.FileInfo
	previous    map[string]cacheEntry[T]
}

func loadSummaryCache(dir, repo string) *summaryCache {
	c := loadIndex[Summary](dir, repo, summaryCacheName)
	if c != nil {
		c.valid = func(s *Summary, path string) bool { return s.FilePath == path }
		c.parse = func(f *os.File, id string) (*Summary, bool, error) {
			s, err := readOpenSummary(f, id, repo, nil)
			return s, err == nil && !s.Running && !s.Aborted, err
		}
	}
	return c
}

// ViewerIndex keeps Viewer data separate from the CLI snapshot.
func ViewerIndex[T any](dir string, read func(io.Reader, string, *T) (bool, error), state func(*T, bool, bool)) *SummaryIndex[T] {
	c := loadIndex[T](dir, dir, viewerCacheName)
	if c != nil {
		c.parse = func(f *os.File, id string) (*T, bool, error) {
			s := new(T)
			running, aborted, err := readWithLiveness(f, func(r io.Reader) (bool, error) { return read(r, id, s) })
			state(s, running, aborted)
			return s, !running && !aborted, err
		}
	}
	return c
}

func loadIndex[T any](dir, repo, name string) *SummaryIndex[T] {
	c := readSummarySnapshot[T](dir, name)
	if c == nil {
		return nil
	}
	format := snapshotFormat(name)
	if c.Format == format && c.Repo == repo {
		c.previous = c.Entries
	}
	c.Format = format
	c.name = name
	c.Repo = repo
	c.Entries = make(map[string]cacheEntry[T])
	c.cacheBefore = time.Now().Add(-time.Second).UnixNano()
	return c
}

func readSummarySnapshot[T any](dir, name string) *SummaryIndex[T] {
	path := filepath.Join(dir, name)
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return &SummaryIndex[T]{}
	}
	if err != nil || !fi.Mode().IsRegular() {
		return nil
	}
	return decodeSnapshot[T](path, fi)
}

func decodeSnapshot[T any](path string, fi os.FileInfo) *SummaryIndex[T] {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	c := &SummaryIndex[T]{}
	defer f.Close()
	c.source, err = f.Stat()
	if err != nil || !c.source.Mode().IsRegular() || !os.SameFile(fi, c.source) || fi.Size() != c.source.Size() || !fi.ModTime().Equal(c.source.ModTime()) {
		return nil
	}
	if fi.Size() > maxSnapshotSize {
		return c
	}
	b, err := io.ReadAll(io.LimitReader(f, maxSnapshotSize+1))
	if err != nil || len(b) > maxSnapshotSize {
		return nil
	}
	var old SummaryIndex[T]
	if len(b) > 4 && binary.LittleEndian.Uint32(b) == crc32.ChecksumIEEE(b[4:]) &&
		json.Unmarshal(b[4:], &old) == nil {
		c.Format, c.Repo, c.Entries = old.Format, old.Repo, old.Entries
	}
	return c
}

// Lookup reads or reuses a completed journal.
func (c *SummaryIndex[T]) Lookup(path, id string) (*T, error) {
	if c.parse == nil || c.Entries == nil {
		return nil, fmt.Errorf("uninitialized summary index")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open session %q: %w", path, err)
	}
	defer f.Close()
	before, ok := stampJournal(f)
	// A change time rounded down to seconds can cover multiple writes.
	// Wait out that tick before trusting a partially sampled journal.
	stable := ok && (before.Size <= sampleSize || before.Changed < c.cacheBefore)
	if entry, found := c.previous[id]; stable && found && entry.Stamp == before && (c.valid == nil || c.valid(&entry.Summary, path)) {
		c.Entries[id] = entry
		return &entry.Summary, nil
	}
	s, complete, err := c.parse(f, id)
	if err != nil {
		return nil, err
	}
	if stable && complete {
		if after, valid := stampJournal(f); valid && before == after {
			c.Entries[id] = cacheEntry[T]{before, *s}
			c.parsed = append(c.parsed, id)
			c.dirty = true
		}
	}
	return s, nil
}

// Save serializes publication so a slow scan cannot replace a newer snapshot.
func (c *SummaryIndex[T]) Save(dir string) bool {
	name := c.name
	if name == "" || (!c.dirty && len(c.Entries) == len(c.previous)) {
		return false
	}
	path := filepath.Join(dir, name)
	// Unlinking the guard could split concurrent publishers across two locks.
	guard, err := os.OpenFile(path+".guard", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return false
	}
	defer guard.Close()
	if !tryPublishLock(guard) {
		return false
	}
	defer unlock(guard)
	current, err := os.Lstat(path)
	if c.source == nil {
		if !os.IsNotExist(err) {
			return false
		}
	} else if err != nil || !os.SameFile(c.source, current) || !current.ModTime().Equal(c.source.ModTime()) || current.Size() != c.source.Size() {
		return false
	}
	// A first scan can race a deletion before there is a snapshot to prune.
	for _, id := range c.parsed {
		if _, err := os.Stat(filepath.Join(dir, id+".jsonl")); err != nil {
			delete(c.Entries, id)
		}
	}
	// Only the guard holder uses this name. Reclaim an interrupted write
	// without sweeping unrelated files or following symlinks.
	tmpPath := path + ".tmp"
	if info, err := os.Lstat(tmpPath); err == nil && info.Mode().IsRegular() {
		_ = os.Remove(tmpPath)
	}
	if len(c.Entries) == 0 {
		return os.Remove(path) == nil
	}
	data, err := json.Marshal(c)
	if err != nil || len(data) > maxSnapshotSize-4 {
		return false
	}
	tmp, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return false
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(binary.LittleEndian.AppendUint32(nil, crc32.ChecksumIEEE(data)))
	if err == nil {
		_, err = tmp.Write(data)
	}
	if closeErr := tmp.Close(); err == nil && closeErr == nil {
		// Publication is optional. Keep the old snapshot if replacement fails.
		return os.Rename(tmp.Name(), path) == nil
	}
	return false
}
