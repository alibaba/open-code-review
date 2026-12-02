// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	JournalEncodingJSONL = "jsonl"
	JournalEncodingGzip  = "gzip"
	journalSuffix        = ".jsonl"
	gzipJournalSuffix    = ".jsonl.gz"
	journalMemberBytes   = 4 << 20
)

func journalSuffixFor(encoding string) string {
	if encoding == JournalEncodingGzip {
		return gzipJournalSuffix
	}
	return journalSuffix
}

// JournalStem is the common path stem for a session, its lock and its reports.
func JournalStem(path string) string {
	if stem, ok := strings.CutSuffix(path, gzipJournalSuffix); ok {
		return stem
	}
	return strings.TrimSuffix(path, journalSuffix)
}

func isCompressedJournal(path string) bool {
	return strings.HasSuffix(path, gzipJournalSuffix)
}

// JournalID identifies a supported session filename without its format suffix.
func JournalID(name string) (string, bool) {
	id := JournalStem(name)
	return id, id != "" && id != name
}

// JournalEntries selects one filename per session ID, preferring JSONL.
func JournalEntries(directory string, entries []os.DirEntry) []os.DirEntry {
	selected := make(map[string]os.DirEntry)
	for _, entry := range entries {
		id, ok := JournalID(entry.Name())
		if entry.IsDir() || !ok {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			if info, err := os.Stat(filepath.Join(directory, entry.Name())); err != nil || info.IsDir() {
				continue
			}
		}
		if selected[id] == nil || !isCompressedJournal(entry.Name()) {
			selected[id] = entry
		}
	}
	result := make([]os.DirEntry, 0, len(selected))
	for _, entry := range entries {
		id, ok := JournalID(entry.Name())
		if canonical := selected[id]; ok && canonical != nil && canonical.Name() == entry.Name() {
			result = append(result, entry)
		}
	}
	return result
}

// FindJournalPath returns the persisted journal path or the legacy JSONL path
// when this session does not yet exist. Callers open the returned path to read it.
func FindJournalPath(directory, sessionID string) (string, error) {
	if err := ValidateSessionID(sessionID); err != nil {
		return "", err
	}
	plain := filepath.Join(directory, sessionID+journalSuffix)
	if info, err := os.Stat(plain); err == nil {
		if !info.IsDir() {
			return plain, nil
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	compressed := filepath.Join(directory, sessionID+gzipJournalSuffix)
	if _, err := os.Stat(compressed); !os.IsNotExist(err) {
		return compressed, err
	}
	return plain, nil
}

// OpenJournal takes ownership of file and decodes a compressed journal as JSONL.
func OpenJournal(file *os.File) io.ReadCloser {
	if !isCompressedJournal(file.Name()) {
		return file
	}
	return &compressedJournalReader{input: bufio.NewReader(file), file: file, lineEnded: true}
}

type compressedJournalReader struct {
	input     *bufio.Reader
	file      *os.File
	stream    gzip.Reader
	member    bytes.Buffer
	readErr   error
	started   bool
	lineEnded bool
}

func (r *compressedJournalReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for r.member.Len() == 0 && r.readErr == nil {
		r.readErr = r.readMember()
	}
	if r.readErr != nil {
		return 0, r.readErr
	}
	return r.member.Read(p)
}

func (r *compressedJournalReader) readMember() error {
	if err := r.stream.Reset(r.input); err != nil {
		if err == io.EOF && !r.lineEnded {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	r.started = true
	r.stream.Multistream(false)
	// Release bytes only after the member checksum succeeds. A partial last
	// member can contain a complete-looking checkpoint or terminal record.
	if _, err := io.Copy(&r.member, io.LimitReader(&r.stream, journalMemberBytes+1)); err != nil {
		return err
	}
	if r.member.Len() > journalMemberBytes {
		return fmt.Errorf("gzip journal member exceeds %d bytes", journalMemberBytes)
	}
	if data := r.member.Bytes(); len(data) > 0 {
		r.lineEnded = data[len(data)-1] == '\n'
	}
	return nil
}

func (r *compressedJournalReader) Close() error {
	if !r.started {
		return r.file.Close()
	}
	return errors.Join(r.stream.Close(), r.file.Close())
}

type compressedJournalWriter struct {
	file   *os.File
	stream *gzip.Writer
	bytes  int
}

func (w *compressedJournalWriter) Write(p []byte) (int, error) {
	written := 0
	for len(p) > 0 {
		n, err := w.stream.Write(p[:min(len(p), journalMemberBytes-w.bytes)])
		written += n
		w.bytes += n
		if err != nil {
			return written, err
		}
		p = p[n:]
		if w.bytes == journalMemberBytes {
			if err := w.finishMember(); err != nil {
				return written, err
			}
		}
	}
	return written, nil
}

func (w *compressedJournalWriter) finishMember() error {
	if w.bytes == 0 {
		return nil
	}
	if err := w.stream.Close(); err != nil {
		return err
	}
	w.stream.Reset(w.file)
	w.bytes = 0
	return nil
}

func openJournal(path string) (io.ReadCloser, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return OpenJournal(file), nil
}

func isUnsealedJournal(path string, ended bool, err error) bool {
	// A torn final member is expected for a live or interrupted session. The
	// reader has already withheld its contents, including its checkpoints.
	return !ended && isCompressedJournal(path) && errors.Is(err, io.ErrUnexpectedEOF)
}
