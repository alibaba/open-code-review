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
)

// Bump the version when the summary format or record interpretation changes.
const summaryCacheName = ".ocr-list-v1.cache"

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
	if !ok {
		return journalStamp{}, false
	}
	// A same-tick rewrite can preserve every timestamp. Sample both ends
	// without moving the parser's cursor. Edits confined to the middle
	// still rely on the metadata changing.
	var buf [1024]byte
	n := min(info.Size(), int64(len(buf)))
	first := min(n, 512)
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

type cachedSummary struct {
	Stamp   journalStamp
	Summary Summary
}

type summaryCache struct {
	Repo       string
	Entries    map[string]cachedSummary
	dirty      bool
	incomplete bool
	source     os.FileInfo
	previous   map[string]cachedSummary
}

func loadSummaryCache(dir, repo string) *summaryCache {
	path := filepath.Join(dir, summaryCacheName)
	c := &summaryCache{Repo: repo, Entries: make(map[string]cachedSummary)}
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return c
	}
	if err != nil || !fi.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	c.source, err = f.Stat()
	if err != nil {
		return nil
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return nil
	}
	var old summaryCache
	if len(b) > 4 && binary.LittleEndian.Uint32(b) == crc32.ChecksumIEEE(b[4:]) &&
		json.Unmarshal(b[4:], &old) == nil && old.Repo == repo {
		c.previous = old.Entries
	}
	return c
}

func (c *summaryCache) lookup(path, id string) (*Summary, error) {
	f, err := os.Open(path)
	if err != nil {
		c.incomplete = true
		return nil, fmt.Errorf("open session %q: %w", path, err)
	}
	defer f.Close()
	before, ok := stampJournal(f)
	if !ok {
		c.incomplete = true
		return readOpenSummary(f, id, c.Repo, nil)
	}
	if entry, found := c.previous[id]; found && entry.Stamp == before && entry.Summary.FilePath == path {
		c.Entries[id] = entry
		return &entry.Summary, nil
	}
	s, err := readOpenSummary(f, id, c.Repo, nil)
	if err != nil {
		c.incomplete = true
		return nil, err
	}
	if !s.Running && !s.Aborted {
		if after, valid := stampJournal(f); valid && before == after {
			c.Entries[id] = cachedSummary{before, *s}
			c.dirty = true
		} else {
			c.incomplete = true
		}
	}
	return s, nil
}

// Serialize only publication. A slow scan must not replace a newer snapshot.
func (c *summaryCache) save(dir string) {
	if c.incomplete || (!c.dirty && len(c.Entries) == len(c.previous)) {
		return
	}
	path := filepath.Join(dir, summaryCacheName)
	guard, err := os.OpenFile(path+".guard", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return
	}
	defer guard.Close()
	if !tryPublishLock(guard) {
		return
	}
	defer unlock(guard)
	current, err := os.Lstat(path)
	if c.source == nil {
		if !os.IsNotExist(err) {
			return
		}
	} else if err != nil || !os.SameFile(c.source, current) || !current.ModTime().Equal(c.source.ModTime()) || current.Size() != c.source.Size() {
		return
	}
	if len(c.Entries) == 0 {
		_ = os.Remove(path)
		return
	}
	data, err := json.Marshal(c)
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".ocr-list-*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(binary.LittleEndian.AppendUint32(nil, crc32.ChecksumIEEE(data)))
	if err == nil {
		_, err = tmp.Write(data)
	}
	if closeErr := tmp.Close(); err == nil && closeErr == nil {
		_ = os.Rename(tmp.Name(), path)
	}
}
