// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestLoadComparisonScanCoverage(t *testing.T) {
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	const scanStart = `{"type":"session_start","reviewMode":"full_scan","scanPaths":["src","skipped.go"]}`
	const emptyScopeStart = `{"type":"session_start","reviewMode":"full_scan","scanPaths":[]}`
	const end = `{"type":"session_end","files_reviewed":["skipped.go"]}`
	tests := []struct {
		name    string
		records []string
		want    ScanCoverage
		aborted bool
	}{
		{
			name: "interrupted scan retracts only the matching fingerprint",
			records: []string{
				scanStart,
				`{"type":"review_item_done","filePath":"src/./no-comments.go","fingerprint":"done"}`,
				`{"type":"review_item_reused","newPath":"src/reused.go","fingerprint":"reused","sourceSessionId":"prior"}`,
				`{"type":"review_item_done","filePath":"src/retracted.go","fingerprint":"first"}`,
				`{"type":"review_item_done","filePath":"src/retracted.go","fingerprint":"second"}`,
				`{"type":"review_item_failed","filePath":"src/retracted.go","fingerprint":"second"}`,
				`{"type":"review_item_done","filePath":"src/dropped.go","fingerprint":"dropped"}`,
				`{"type":"review_item_failed","fingerprint":"dropped"}`,
				`{"type":"review_item_failed","filePath":"src/recovered.go","fingerprint":"third"}`,
				`{"type":"review_item_done","filePath":"src/recovered.go","fingerprint":"fourth"}`,
				`{"type":"review_item_failed","filePath":"src/no-comments.go","fingerprint":42}`,
				`{"type":"review_item_failed","filePath":"src/no-comments.go"}`,
				`{"type":"review_item_done","filePath":"src/retracted.go","fingerprint":""}`,
				`{"type":"review_item_done","filePath":".","fingerprint":"invalid-path"}`,
				`{"type":"review_item_done","fingerprint":"missing-path"}`,
				`{"type":"review_item_failed","filePath":"src/no-comments.go",`,
			},
			want:    ScanCoverage{"done": "src/no-comments.go", "reused": "src/reused.go", "first": "src/retracted.go", "fourth": "src/recovered.go"},
			aborted: true,
		},
		{
			name: "all failed",
			records: []string{
				scanStart,
				`{"type":"review_item_failed","filePath":"skipped.go","fingerprint":"failed"}`,
				end,
			},
			want: ScanCoverage{},
		},
		{
			name:    "empty scope marker without successful checkpoints",
			records: []string{emptyScopeStart, end},
			want:    ScanCoverage{},
		},
		{
			name:    "interrupted before any checkpoint",
			records: []string{emptyScopeStart},
			want:    ScanCoverage{},
			aborted: true,
		},
		{
			name: "legacy scan has no checkpoint format marker",
			records: []string{
				`{"type":"session_start","reviewMode":"full_scan"}`,
				end,
			},
		},
		{
			name:    "null scope is not a format marker",
			records: []string{`{"type":"session_start","reviewMode":"full_scan","scanPaths":null}`, end},
		},
		{
			name:    "non-array scope is not a format marker",
			records: []string{`{"type":"session_start","reviewMode":"full_scan","scanPaths":"src"}`, end},
		},
		{
			name:    "scope must contain strings",
			records: []string{`{"type":"session_start","reviewMode":"full_scan","scanPaths":[null]}`, end},
		},
		{
			name:    "scope marker belongs to scan mode",
			records: []string{`{"type":"session_start","reviewMode":"workspace","scanPaths":[]}`, end},
		},
	}
	dir, err := SessionsDir(repoDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const id = "scan"
			if err := os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte(strings.Join(tt.records, "\n")+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			comparison, err := LoadComparison(repoDir, id)
			if err != nil {
				t.Fatal(err)
			}
			if got := comparison.scan; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("scan coverage = %#v, want %#v", got, tt.want)
			}
			if comparison.Summary.Aborted != tt.aborted {
				t.Errorf("aborted = %v, want %v", comparison.Summary.Aborted, tt.aborted)
			}
		})
	}
	if _, err := LoadComparison(repoDir, "missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing session error = %v, want ErrNotExist", err)
	}
}

func TestListSessions_MissingDirReturnsEmptySlice(t *testing.T) {
	tmpHome := t.TempDir()
	setTestHome(t, tmpHome)

	got, err := ListSessions(t.TempDir())
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("expected empty result, got %d entries", len(got))
	}
	// A nil slice marshals to JSON null, so a caller handing the result straight
	// to an encoder could tell "no sessions directory" apart from "empty
	// sessions directory" — the asymmetry this test exists to prevent.
	if got == nil {
		t.Error("expected a non-nil empty slice, got nil")
	}
	if b, err := json.Marshal(got); err != nil || string(b) != "[]" {
		t.Errorf("json.Marshal = %s, %v; want [], nil", b, err)
	}
}

func TestListSessions_SortsAndAggregates(t *testing.T) {
	tmpHome := t.TempDir()
	setTestHome(t, tmpHome)
	repoDir := t.TempDir()

	older := writeTestSession(t, repoDir, "feature-a", "commit-x", []model.LlmComment{
		{Path: "a.go", Content: "one"},
	}, 1, 0, true)
	time.Sleep(1100 * time.Millisecond)
	newer := writeTestSession(t, repoDir, "feature-a", "commit-y", []model.LlmComment{
		{Path: "b.go", Content: "one"},
		{Path: "b.go", Content: "two"},
	}, 2, 1, false)

	got, err := ListSessions(repoDir)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(got))
	}
	if got[0].SessionID != newer {
		t.Errorf("expected newest first, got %q vs %q", got[0].SessionID, newer)
	}
	if got[1].SessionID != older {
		t.Errorf("expected older second, got %q", got[1].SessionID)
	}

	if !got[0].Aborted {
		t.Errorf("newest session was interrupted; expected Aborted=true")
	}
	if got[1].Aborted {
		t.Errorf("older session was finalized; expected Aborted=false")
	}
	if got[0].TotalComments != 2 {
		t.Errorf("newest TotalComments = %d, want 2", got[0].TotalComments)
	}
	if got[0].FailedFiles != 1 {
		t.Errorf("newest FailedFiles = %d, want 1", got[0].FailedFiles)
	}
	if got[0].CompletedFiles != 2 {
		t.Errorf("newest CompletedFiles = %d, want 2", got[0].CompletedFiles)
	}
}

func TestLoadDetail_ReturnsItems(t *testing.T) {
	tmpHome := t.TempDir()
	setTestHome(t, tmpHome)
	repoDir := t.TempDir()

	sh := New(repoDir, "main", "test-model", SessionOptions{
		ReviewMode: ReviewModeCommit,
		DiffCommit: "abc123",
	})
	sh.RecordReviewItemDone("a.go", "a.go", "a.go", "fp-a", []model.LlmComment{{Path: "a.go", Content: "note"}})
	sh.RecordReviewItemReused("b.go", "b.go", "b.go", "fp-b", "prior-session", []model.LlmComment{{Path: "b.go", Content: "cached"}})
	sh.RecordReviewItemFailed("c.go", "c.go", "c.go", "fp-c", "boom")
	sh.Finalize()

	summary, items, err := LoadDetail(repoDir, sh.SessionID)
	if err != nil {
		t.Fatalf("LoadDetail: %v", err)
	}
	if summary.CompletedFiles != 1 || summary.ReusedFiles != 1 || summary.FailedFiles != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	if summary.TotalComments != 2 {
		t.Errorf("TotalComments = %d, want 2", summary.TotalComments)
	}
	if summary.Aborted {
		t.Errorf("summary should not be aborted after Finalize")
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(items))
	}
	byType := map[string]ItemDetail{}
	for _, it := range items {
		byType[it.Type] = it
	}
	if reused := byType["reused"]; reused.SourceSessionID != "prior-session" {
		t.Errorf("reused source = %q, want prior-session", reused.SourceSessionID)
	}
	if failed := byType["failed"]; failed.Error != "boom" {
		t.Errorf("failed error = %q, want boom", failed.Error)
	}
	if done := byType["done"]; done.Comments != 1 {
		t.Errorf("done comments = %d, want 1", done.Comments)
	}
}

func TestLoadSummary_FallsBackToSessionEndFilesReviewed(t *testing.T) {
	tmpHome := t.TempDir()
	setTestHome(t, tmpHome)
	repoDir := t.TempDir()

	sh := New(repoDir, "main", "test-model", SessionOptions{
		ReviewMode: ReviewModeWorkspace,
	})
	sh.GetOrCreateFileSession("legacy-a.go")
	sh.GetOrCreateFileSession("legacy-b.go")
	sh.Finalize()

	summary, items, err := LoadDetail(repoDir, sh.SessionID)
	if err != nil {
		t.Fatalf("LoadDetail: %v", err)
	}
	if summary.CompletedFiles != 2 {
		t.Fatalf("CompletedFiles = %d, want 2", summary.CompletedFiles)
	}
	if summary.ReusedFiles != 0 || summary.FailedFiles != 0 {
		t.Fatalf("unexpected checkpoint counts: %+v", summary)
	}
	if len(items) != 0 {
		t.Fatalf("legacy session should not synthesize item details, got %d", len(items))
	}
	if !summary.Legacy || summary.RunManifest != nil {
		t.Fatalf("legacy summary flags = legacy:%v manifest:%v", summary.Legacy, summary.RunManifest)
	}
}

func TestLoadSummaryPrefersV1RunManifest(t *testing.T) {
	tmpHome := t.TempDir()
	setTestHome(t, tmpHome)
	repoDir := t.TempDir()

	sh := New(repoDir, "main", "test-model", SessionOptions{
		ReviewMode: ReviewModeWorkspace,
		Operation:  OperationReview,
	})
	b := sh.Manifest()
	b.SetInput(ManifestInput{Mode: InputModeWorkspace})
	items := []CoverageItem{
		{ItemID: "a", Path: "a.go"},
		{ItemID: "b", Path: "b.go"},
		{ItemID: "c", Path: "c.go"},
		{ItemID: "d", Path: "d.go"},
	}
	for _, item := range items {
		if err := b.RegisterSelected(item); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.SealSelected(); err != nil {
		t.Fatal(err)
	}
	if err := b.MarkCompleted("a"); err != nil {
		t.Fatal(err)
	}
	if err := b.MarkReused("b"); err != nil {
		t.Fatal(err)
	}
	if err := b.MarkFailed("c", FailureProvider, "provider request failed"); err != nil {
		t.Fatal(err)
	}
	if err := b.MarkWaived("d", "accepted by user"); err != nil {
		t.Fatal(err)
	}
	manifest, err := b.Finalize(time.Second)
	if err != nil {
		t.Fatal(err)
	}
	sh.SetFinalManifest(&manifest)
	if err := sh.Finalize(); err != nil {
		t.Fatal(err)
	}

	summary, err := LoadSummary(repoDir, sh.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Legacy || summary.Aborted || summary.RunManifest == nil {
		t.Fatalf("summary flags = legacy:%v aborted:%v manifest:%v", summary.Legacy, summary.Aborted, summary.RunManifest)
	}
	if summary.RunManifest.TerminalState != StatePartial {
		t.Fatalf("terminal_state = %q", summary.RunManifest.TerminalState)
	}
	if summary.SelectedFiles != 4 || summary.CompletedFiles != 1 || summary.ReusedFiles != 1 || summary.FailedFiles != 1 || summary.WaivedFiles != 1 {
		t.Fatalf("coverage counts = %+v", summary)
	}
}

func TestLoadSummaryIgnoresUnknownManifestVersion(t *testing.T) {
	tmpHome := t.TempDir()
	setTestHome(t, tmpHome)
	repoDir := t.TempDir()

	sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeWorkspace})
	sh.SetFinalManifest(&RunManifest{SchemaVersion: "ocr.run-manifest/v999", TerminalState: StateComplete})
	if err := sh.Finalize(); err != nil {
		t.Fatal(err)
	}
	summary, err := LoadSummary(repoDir, sh.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if !summary.Legacy || summary.RunManifest != nil {
		t.Fatalf("unknown schema must be treated as legacy: %+v", summary)
	}
}

func TestLoadSummary_MissingFile(t *testing.T) {
	tmpHome := t.TempDir()
	setTestHome(t, tmpHome)
	if _, err := LoadSummary(t.TempDir(), "nonexistent"); err == nil {
		t.Fatal("expected error for missing session")
	}
}

// writeTestSession creates a real JSONL session using the persistence layer
// so tests exercise the same on-disk format that ListSessions consumes.
// It returns the session id.
func writeTestSession(t *testing.T, repoDir, from, to string, comments []model.LlmComment, doneCount, failedCount int, finalize bool) string {
	t.Helper()
	sh := New(repoDir, "main", "test-model", SessionOptions{
		ReviewMode: ReviewModeRange,
		DiffFrom:   from,
		DiffTo:     to,
	})
	for i := range doneCount {
		filePath := filepath.Base(t.TempDir()) + ".go"
		var perFile []model.LlmComment
		if i < len(comments) {
			perFile = []model.LlmComment{comments[i]}
		}
		sh.RecordReviewItemDone(filePath, filePath, filePath, "fp-"+filePath, perFile)
	}
	for range failedCount {
		filePath := "failed-" + filepath.Base(t.TempDir()) + ".go"
		sh.RecordReviewItemFailed(filePath, filePath, filePath, "fp-fail-"+filePath, "test error")
	}
	if finalize {
		sh.Finalize()
	} else {
		// Simulate an aborted run: flush the writer without emitting session_end.
		if sh.persist != nil {
			sh.persist.mu.Lock()
			if sh.persist.writer != nil {
				sh.persist.writer.Flush()
			}
			if sh.persist.file != nil {
				_ = sh.persist.file.Close()
			}
			if sh.persist.lockFile != nil {
				_ = sh.persist.lockFile.Close()
				sh.persist.lockFile = nil
			}
			sh.persist.writer = nil
			sh.persist.file = nil
			sh.persist.mu.Unlock()
		}
	}
	return sh.SessionID
}

func TestSessionLivenessRunningAbortedCompleted(t *testing.T) {
	tmpHome := t.TempDir()
	setTestHome(t, tmpHome)
	repoDir := t.TempDir()

	t.Run("running", func(t *testing.T) {
		sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeCommit})
		// Release the live writer when this subtest returns, before the parent
		// TempDir cleanup. Finalize would write session_end and clear Running.
		// Windows cannot delete a session file that still has an open handle.
		t.Cleanup(func() {
			if sh.persist != nil {
				sh.persist.flushAndClose()
			}
		})
		got, err := ListSessions(repoDir)
		if err != nil {
			t.Fatalf("ListSessions: %v", err)
		}
		var live *Summary
		for i := range got {
			if got[i].SessionID == sh.SessionID {
				live = &got[i]
				break
			}
		}
		if live == nil {
			t.Fatal("live session missing from list")
		}
		if live.Aborted || !live.Running {
			t.Fatalf("live session flags = aborted:%v running:%v", live.Aborted, live.Running)
		}
		if live.Model != "test-model" {
			t.Fatalf("live session model = %q, want metadata flushed while the run is open", live.Model)
		}
		detail, _, err := LoadDetail(repoDir, sh.SessionID)
		if err != nil {
			t.Fatalf("LoadDetail: %v", err)
		}
		if detail.Aborted || !detail.Running {
			t.Fatalf("live detail flags = aborted:%v running:%v", detail.Aborted, detail.Running)
		}
		// The writer must stay reachable until the reads above finish: the
		// process holding the session lock is this test.
		runtime.KeepAlive(sh)
	})

	t.Run("aborted", func(t *testing.T) {
		id := writeTestSession(t, repoDir, "a", "b", nil, 0, 0, false)
		summary, err := LoadSummary(repoDir, id)
		if err != nil {
			t.Fatalf("LoadSummary: %v", err)
		}
		if !summary.Aborted || summary.Running {
			t.Fatalf("interrupted session flags = aborted:%v running:%v", summary.Aborted, summary.Running)
		}
	})

	t.Run("completed", func(t *testing.T) {
		sh := New(repoDir, "main", "test-model", SessionOptions{ReviewMode: ReviewModeCommit})
		if err := sh.Finalize(); err != nil {
			t.Fatalf("Finalize: %v", err)
		}
		summary, err := LoadSummary(repoDir, sh.SessionID)
		if err != nil {
			t.Fatalf("LoadSummary: %v", err)
		}
		if summary.Aborted || summary.Running {
			t.Fatalf("completed session flags = aborted:%v running:%v", summary.Aborted, summary.Running)
		}
	})
}

// TestOverlappingReadersDoNotMarkInactiveSessionRunning checks that one
// reader holding the liveness probe does not make other readers report an
// inactive session as running. The session is unfinished and its leftover
// sidecar is unlocked, so no exclusive writer exists. An exclusive writer
// still makes the probe report a live writer.
func TestOverlappingReadersDoNotMarkInactiveSessionRunning(t *testing.T) {
	tmpHome := t.TempDir()
	setTestHome(t, tmpHome)
	repoDir := t.TempDir()

	id := writeTestSession(t, repoDir, "a", "b", nil, 0, 0, false)
	summary, err := LoadSummary(repoDir, id)
	if err != nil {
		t.Fatalf("LoadSummary: %v", err)
	}
	if summary.FilePath == "" {
		t.Fatal("session file path is empty")
	}
	if !summary.Aborted || summary.Running {
		t.Fatalf("inactive session flags = aborted:%v running:%v", summary.Aborted, summary.Running)
	}

	t.Run("overlapping readers", func(t *testing.T) {
		probe, err := os.OpenFile(sessionLockPath(summary.FilePath), os.O_RDWR, 0)
		if err != nil {
			t.Fatalf("open lock: %v", err)
		}
		t.Cleanup(func() { probe.Close() })

		acquired, err := tryLock(probe)
		if err != nil {
			t.Fatalf("tryLock: %v", err)
		}
		if !acquired {
			t.Fatal("probe did not acquire the unlocked leftover sidecar")
		}
		t.Cleanup(func() { unlock(probe) })

		const readers = 8
		held := make([]bool, readers)
		var wg sync.WaitGroup
		wg.Add(readers)
		for i := 0; i < readers; i++ {
			go func(i int) {
				defer wg.Done()
				var probeErr error
				held[i], probeErr = sessionLockHeld(summary.FilePath)
				if probeErr != nil {
					t.Errorf("reader %d: %v", i, probeErr)
				}
			}(i)
		}
		wg.Wait()
		for i, running := range held {
			if running {
				t.Errorf("reader %d saw a live writer for an inactive session", i)
			}
		}
	})

	t.Run("exclusive writer", func(t *testing.T) {
		writer, err := os.OpenFile(sessionLockPath(summary.FilePath), os.O_RDWR, 0)
		if err != nil {
			t.Fatalf("open lock: %v", err)
		}
		t.Cleanup(func() { writer.Close() })
		if err := lockExclusive(writer); err != nil {
			t.Fatalf("lockExclusive: %v", err)
		}
		t.Cleanup(func() { unlock(writer) })
		if held, err := sessionLockHeld(summary.FilePath); err != nil || !held {
			t.Fatalf("probe with exclusive writer = %v, %v; want true, nil", held, err)
		}
	})
}

func TestReadWithLivenessDuringFinalize(t *testing.T) {
	setTestHome(t, t.TempDir())
	for _, when := range []string{"before read", "after EOF"} {
		t.Run(when, func(t *testing.T) {
			repoDir := t.TempDir()
			history := New(repoDir, "main", "model", SessionOptions{})
			t.Cleanup(func() { CloseWithoutFinalize(history) })
			path, err := SessionFilePath(repoDir, history.SessionID)
			if err != nil {
				t.Fatal(err)
			}
			running, aborted, err := ReadWithLiveness(path, func(reader io.Reader) (bool, error) {
				if when == "before read" {
					if err := history.Finalize(); err != nil {
						return false, err
					}
				}
				var ended bool
				if err := readSessionRecords(reader, path, func(rec summaryRecord) {
					ended = ended || rec.Type == "session_end"
				}); err != nil {
					return false, err
				}
				if when == "after EOF" {
					return ended, history.Finalize()
				}
				return ended, nil
			})
			if err != nil || aborted || running != (when == "after EOF") {
				t.Fatalf("running=%v aborted=%v err=%v", running, aborted, err)
			}
			fresh, err := LoadSummary(repoDir, history.SessionID)
			if err != nil || fresh.Running || fresh.Aborted || !fresh.Legacy {
				t.Fatalf("finalized summary = %+v, %v", fresh, err)
			}
		})
	}
}

func TestLoadSummaryWithRestrictedLockPermissions(t *testing.T) {
	if os.Geteuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("requires unprivileged Unix file permissions")
	}
	setTestHome(t, t.TempDir())
	repoDir := t.TempDir()
	history := New(repoDir, "main", "model", SessionOptions{})
	t.Cleanup(func() { CloseWithoutFinalize(history) })
	path, err := SessionFilePath(repoDir, history.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sessionLockPath(path), 0o400); err != nil {
		t.Fatal(err)
	}
	live, err := LoadSummary(repoDir, history.SessionID)
	if err != nil || !live.Running || live.Aborted {
		t.Fatalf("read-only lock: summary=%+v err=%v", live, err)
	}
	if err := os.Chmod(sessionLockPath(path), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSummary(repoDir, history.SessionID); !os.IsPermission(err) {
		t.Fatalf("unreadable lock: got %v, want permission error", err)
	}
	if err := history.Finalize(); err != nil {
		t.Fatal(err)
	}
	terminal, err := LoadSummary(repoDir, history.SessionID)
	if err != nil || terminal.Running || terminal.Aborted || !terminal.Legacy {
		t.Fatalf("terminal record with unreadable lock: summary=%+v err=%v", terminal, err)
	}
}
