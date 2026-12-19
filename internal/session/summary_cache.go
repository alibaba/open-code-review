// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"os"
	"path/filepath"
	"runtime"
)

const canCacheSummaries = runtime.GOOS == "linux" || runtime.GOOS == "darwin" || runtime.GOOS == "windows"

// Bump the version when the summary format or record interpretation changes.
const summaryCacheName = ".ocr-list-v1.cache"

type identity struct {
	Device, File uint64
	Changed      int64
}

type journalStamp struct {
	identity
	Size, Modified int64
}

// Query the open journal so even a cache hit requires read access. A caller
// can restore mtime after rewriting a journal, so include change time too.
func stampJournal(f *os.File) (journalStamp, bool) {
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return journalStamp{}, false
	}
	id, ok := journalIdentity(f, info)
	return journalStamp{id, info.Size(), info.ModTime().UnixNano()}, ok
}

type cachedSummary struct {
	Stamp   journalStamp
	Summary Summary
}

type summaryCache struct {
	Repo     string
	Entries  map[string]cachedSummary
	dirty    bool
	previous map[string]cachedSummary
}

func loadSummaryCache(dir, repo string) *summaryCache {
	path := filepath.Join(dir, summaryCacheName)
	var c summaryCache
	if fi, err := os.Lstat(path); err == nil && fi.Mode().IsRegular() {
		b, err := os.ReadFile(path)
		if err == nil && len(b) > 4 && binary.LittleEndian.Uint32(b) == crc32.ChecksumIEEE(b[4:]) &&
			json.Unmarshal(b[4:], &c) == nil && c.Repo == repo && c.Entries != nil {
			c.previous = c.Entries
			c.Entries = make(map[string]cachedSummary, len(c.previous))
			return &c
		}
	}
	return &summaryCache{Repo: repo, Entries: make(map[string]cachedSummary)}
}

func (c *summaryCache) lookup(path, id string) (*Summary, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	before, ok := stampJournal(f)
	if !ok {
		return readOpenSummary(f, id, c.Repo, nil)
	}
	if entry, found := c.previous[id]; found && entry.Stamp == before && entry.Summary.FilePath == path {
		c.Entries[id] = entry
		return &entry.Summary, nil
	}
	s, err := readOpenSummary(f, id, c.Repo, nil)
	if err == nil && !s.Running && !s.Aborted {
		if after, valid := stampJournal(f); valid && before == after {
			c.Entries[id] = cachedSummary{before, *s}
			c.dirty = true
			return s, nil
		}
	}
	return s, err
}

// Publish a complete snapshot or leave the previous cache intact. Concurrent
// lists may lose cache hits, but every reader validates each journal again.
func (c *summaryCache) save(dir string) {
	if !c.dirty && len(c.Entries) == len(c.previous) {
		return
	}
	path := filepath.Join(dir, summaryCacheName)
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
