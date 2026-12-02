// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
)

func TestGzipJournalPreservesLiveAndSealedRecords(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	history := New(repoDir, "feature", "provider-model", SessionOptions{
		ReviewMode: ReviewModeRange, DiffFrom: "main", DiffTo: "feature", JournalEncoding: JournalEncodingGzip,
	})
	t.Cleanup(func() { CloseWithoutFinalize(history) })
	payload := strings.Repeat("a product tool response\n", 5000)
	history.GetOrCreateFileSession("review.go").AppendTaskRecord(MainTask, []llm.Message{
		{Role: "tool", Content: payload},
	})
	history.RecordReviewItemDone("review.go", "review.go", "review.go", "review-fingerprint", []model.LlmComment{
		{Path: "review.go", Content: "Retained finding"},
	})

	summary, items, err := LoadDetail(repoDir, history.SessionID)
	if err != nil || !summary.Running || summary.Aborted || len(items) != 1 || items[0].Type != "done" {
		t.Fatalf("live summary = %+v, items = %+v, err = %v", summary, items, err)
	}
	if !strings.HasSuffix(summary.FilePath, ".jsonl.gz") {
		t.Fatalf("journal path = %q", summary.FilePath)
	}
	info, err := os.Stat(summary.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() >= int64(len(payload))/3 {
		t.Fatalf("journal before finalization = %d bytes, raw tool content = %d bytes", info.Size(), len(payload))
	}
	if err := history.Finalize(); err != nil {
		t.Fatal(err)
	}

	summaries, err := ListSessions(repoDir)
	if err != nil || len(summaries) != 1 || summaries[0].SessionID != history.SessionID || summaries[0].Running || summaries[0].Aborted {
		t.Fatalf("sealed summaries = %+v, err = %v", summaries, err)
	}
	comments, err := LoadComments(repoDir, history.SessionID)
	if err != nil || len(comments) != 1 || comments[0].Content != "Retained finding" {
		t.Fatalf("comments = %+v, err = %v", comments, err)
	}
	replayed, err := LoadReviewResumeState(repoDir, history.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	item, ok := replayed.Item("review-fingerprint")
	if !replayed.Closed || !ok || item.FilePath != "review.go" || len(item.Comments) != 1 {
		t.Fatalf("resume replay = %+v, item = %+v", replayed, item)
	}
	encoded, err := os.ReadFile(summary.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{"session_start", "llm_request", "review_item_done", "session_end", strings.ReplaceAll(payload, "\n", `\n`)} {
		if !bytes.Contains(raw, []byte(fragment)) {
			t.Errorf("decompressed journal was missing a record or its content")
		}
	}
	locations, err := FindSessionsByID(history.SessionID)
	if err != nil || len(locations) != 1 || locations[0].Path != summary.FilePath {
		t.Fatalf("locations = %+v, err = %v", locations, err)
	}
	if err := DeleteSessionAt(locations[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(summary.FilePath); !os.IsNotExist(err) {
		t.Fatalf("deleted journal stat error = %v", err)
	}
}

func TestGzipJournalRetainsCheckpointsWhenTerminalMemberIsTruncated(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	history := New(repoDir, "feature", "model", SessionOptions{JournalEncoding: JournalEncodingGzip})
	t.Cleanup(func() { CloseWithoutFinalize(history) })
	payload := strings.Repeat("request context\n", 400_000)
	history.GetOrCreateFileSession("review.go").AppendTaskRecord(MainTask, []llm.Message{
		{Role: "user", Content: payload},
	})
	history.RecordReviewItemDone("review.go", "review.go", "review.go", "fingerprint", nil)
	if err := history.Finalize(); err != nil {
		t.Fatal(err)
	}
	path, err := SessionFilePath(repoDir, history.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	damaged := bytes.Clone(original)
	damaged[len(damaged)-8] ^= 1
	if err := os.WriteFile(path, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSummary(repoDir, history.SessionID); !errors.Is(err, gzip.ErrChecksum) {
		t.Fatalf("damaged journal error = %v, want gzip checksum error", err)
	}
	if err := os.WriteFile(path, original[:len(original)-8], 0600); err != nil {
		t.Fatal(err)
	}
	summaries, err := ListSessions(repoDir)
	if err != nil || len(summaries) != 1 || !summaries[0].Aborted || summaries[0].Running {
		t.Fatalf("truncated journal summaries = %+v, err = %v", summaries, err)
	}
	state, err := LoadReviewResumeState(repoDir, history.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	item, ok := state.Item("fingerprint")
	if state.Closed || !ok || item.FilePath != "review.go" {
		t.Fatalf("resume state = %+v, item = %+v", state, item)
	}
}

func TestJournalAliasesRepresentOneSession(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	history := New(repoDir, "feature", "model", SessionOptions{})
	t.Cleanup(func() { CloseWithoutFinalize(history) })
	if err := history.Finalize(); err != nil {
		t.Fatal(err)
	}
	path, err := SessionFilePath(repoDir, history.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".gz", compressed.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	summaries, err := ListSessions(repoDir)
	if err != nil || len(summaries) != 1 || summaries[0].FilePath != path {
		t.Fatalf("session aliases summaries = %+v, err = %v", summaries, err)
	}
	locations, err := ListAllSessionIDs()
	if err != nil || len(locations) != 1 || locations[0].Path != path {
		t.Fatalf("session aliases locations = %+v, err = %v", locations, err)
	}
	t.Run("dangling JSONL alias", func(t *testing.T) {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, plain, 0600); err != nil {
				t.Fatal(err)
			}
		})
		if err := os.Symlink(filepath.Join(filepath.Dir(path), "missing.jsonl"), path); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		summaries, err := ListSessions(repoDir)
		if err != nil || len(summaries) != 1 || summaries[0].FilePath != path+".gz" {
			t.Fatalf("gzip hidden by dangling alias: summaries = %+v, err = %v", summaries, err)
		}
	})
	if err := DeleteSessionAt(locations[0]); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{path, path + ".gz"} {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Errorf("stat %s error = %v, want not found", filepath.Base(file), err)
		}
	}
}
