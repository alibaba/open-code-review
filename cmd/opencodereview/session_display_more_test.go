// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/session"
)

// TestDisplayMode covers the empty and non-empty branches.
func TestDisplayMode(t *testing.T) {
	if got := displayMode(""); got != "-" {
		t.Errorf("displayMode(\"\") = %q, want -", got)
	}
	if got := displayMode("range"); got != "range" {
		t.Errorf("displayMode(range) = %q, want range", got)
	}
}

// TestDescribeRange covers each review-mode branch plus the fallthrough.
func TestDescribeRange(t *testing.T) {
	tests := []struct {
		name    string
		summary session.Summary
		want    string
	}{
		{
			name:    "range with endpoints",
			summary: session.Summary{ReviewMode: session.ReviewModeRange, DiffFrom: "a", DiffTo: "b"},
			want:    "a..b",
		},
		{
			name:    "range without endpoints",
			summary: session.Summary{ReviewMode: session.ReviewModeRange},
			want:    "-",
		},
		{
			name:    "commit",
			summary: session.Summary{ReviewMode: session.ReviewModeCommit, DiffCommit: "abc123"},
			want:    "abc123",
		},
		{
			name:    "commit without value",
			summary: session.Summary{ReviewMode: session.ReviewModeCommit},
			want:    "-",
		},
		{
			name:    "other mode",
			summary: session.Summary{},
			want:    "-",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := describeRange(tt.summary); got != tt.want {
				t.Errorf("describeRange() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestDescribeStart covers the zero-time and formatted branches.
func TestDescribeStart(t *testing.T) {
	if got := describeStart(session.Summary{}); got != "-" {
		t.Errorf("describeStart(zero) = %q, want -", got)
	}
	s := session.Summary{}
	s.StartTime = s.StartTime.AddDate(2024, 0, 0) // any non-zero time
	if got := describeStart(s); got == "-" {
		t.Error("describeStart(non-zero) should not be -")
	}
}

// TestDescribeFilesNoManifest covers the branch where RunManifest is nil.
func TestDescribeFilesNoManifest(t *testing.T) {
	s := session.Summary{CompletedFiles: 3}
	if got := describeFiles(s); got != "3" {
		t.Errorf("describeFiles(no manifest) = %q, want 3", got)
	}
	s.ReusedFiles = 2
	if got := describeFiles(s); got != "5 (reused 2)" {
		t.Errorf("describeFiles(reused) = %q, want 5 (reused 2)", got)
	}
}

// TestCompleteEnum verifies the closure returns the provided values with the
// no-file-completion directive.
func TestCompleteEnum(t *testing.T) {
	fn := completeEnum("a", "b", "c")
	values, directive := fn(nil, nil, "")
	if len(values) != 3 || values[0] != "a" {
		t.Errorf("completeEnum values = %v, want [a b c]", values)
	}
	if directive == 0 {
		t.Error("expected a non-zero shell completion directive")
	}
}

func TestPrintSessionDetailFailedFiles(t *testing.T) {
	summary := &session.Summary{
		SessionID:   "sess1",
		ReviewMode:  session.ReviewModeCommit,
		DiffCommit:  "abc1234",
		FailedFiles: 1,
	}
	items := []session.ItemDetail{
		{Type: "done", FilePath: "ok.go", Comments: 2},
		{Type: "failed", FilePath: "bad.go", Error: "provider error:\nrate limited, retry later"},
	}
	got := captureStdout(t, func() { printSessionDetail(os.Stdout, summary, items) })
	for _, want := range []string{
		"Failed files:",
		"bad.go",
		"error: provider error: rate limited, retry later",
		"Re-run: ocr review --resume sess1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("session show output missing %q\ngot:\n%s", want, got)
		}
	}
}

func TestPrintSessionDetailFailedFilesScanMode(t *testing.T) {
	summary := &session.Summary{
		SessionID:  "sess2",
		ReviewMode: session.ReviewModeFullScan,
	}
	items := []session.ItemDetail{
		{Type: "failed", FilePath: "big.go", Error: "context deadline exceeded"},
	}
	got := captureStdout(t, func() { printSessionDetail(os.Stdout, summary, items) })
	if !strings.Contains(got, "Re-run: ocr scan --resume sess2") {
		t.Errorf("scan session hint wrong, got:\n%s", got)
	}
}

func TestPrintSessionDetailNoFailedFilesSection(t *testing.T) {
	summary := &session.Summary{SessionID: "sess3", ReviewMode: session.ReviewModeCommit, DiffCommit: "abc"}
	items := []session.ItemDetail{{Type: "done", FilePath: "ok.go"}}
	got := captureStdout(t, func() { printSessionDetail(os.Stdout, summary, items) })
	if strings.Contains(got, "Failed files:") {
		t.Errorf("healthy session printed a Failed files section:\n%s", got)
	}
}

// TestPrintSessionDetailFailedFilesNoRecords checks a manifest-only failure
// still prints the block when the session has no item records at all.
func TestPrintSessionDetailFailedFilesNoRecords(t *testing.T) {
	summary := &session.Summary{
		SessionID:     "sess6",
		ReviewMode:    session.ReviewModeCommit,
		SelectedFiles: 1,
		FailedFiles:   1,
		RunManifest: &session.RunManifest{
			SchemaVersion: session.ManifestSchemaVersion,
			Coverage: session.Coverage{
				Failed: []session.CoverageItem{
					{ItemID: "i1", Path: "swept.go", Fingerprint: "fp-s", Classification: session.FailureTimeout, Reason: "no terminal outcome recorded"},
				},
			},
		},
	}
	got := captureStdout(t, func() { printSessionDetail(os.Stdout, summary, nil) })
	if !strings.Contains(got, "Failed files:") || !strings.Contains(got, "swept.go") {
		t.Errorf("manifest-only failure missing the block, got:\n%s", got)
	}
}

func TestSingleLine(t *testing.T) {
	if got := singleLine("a\n b\t\tc\n\nd"); got != "a b c d" {
		t.Errorf("singleLine = %q", got)
	}
	if got := singleLine("already flat"); got != "already flat" {
		t.Errorf("singleLine = %q", got)
	}
}

// TestPrintSessionDetailFailedFilesManifest pins the manifest as the failed
// files block's source of truth: a failure the manifest recorded without a
// checkpoint record still shows up, and a file the manifest completed is not
// listed even though its failed record is in the stream.
func TestPrintSessionDetailFailedFilesManifest(t *testing.T) {
	summary := &session.Summary{
		SessionID:      "sess4",
		ReviewMode:     session.ReviewModeCommit,
		DiffCommit:     "abc1234",
		SelectedFiles:  2,
		CompletedFiles: 1,
		FailedFiles:    1,
		RunManifest: &session.RunManifest{
			SchemaVersion: session.ManifestSchemaVersion,
			Coverage: session.Coverage{
				Completed: []session.CoverageItem{
					{ItemID: "i1", Path: "done.go", Fingerprint: "fp-d"},
				},
				Failed: []session.CoverageItem{
					{ItemID: "i2", Path: "swept.go", Fingerprint: "fp-s", Classification: session.FailureTimeout, Reason: "no terminal outcome recorded"},
				},
			},
		},
	}
	items := []session.ItemDetail{
		{Type: "done", FilePath: "done.go", Fingerprint: "fp-d"},
		{Type: "failed", FilePath: "done.go", Fingerprint: "fp-d", Error: "earlier failure, later completed"},
		{Type: "failed", FilePath: "swept.go", Fingerprint: "fp-s", Error: "context deadline exceeded", Timestamp: time.Date(2026, 6, 14, 13, 0, 0, 0, time.UTC)},
	}
	got := captureStdout(t, func() { printSessionDetail(os.Stdout, summary, items) })
	for _, want := range []string{
		"Failed files:",
		"swept.go",
		"error: context deadline exceeded", // record error wins over manifest reason
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q\ngot:\n%s", want, got)
		}
	}
	// done.go appears in the record-based Files table, but the Failed files
	// block must list only manifest coverage — check the block's own slice.
	block := got[strings.Index(got, "Failed files:"):]
	if strings.Contains(block, "done.go") || strings.Contains(block, "earlier failure, later completed") {
		t.Errorf("a manifest-completed file must not be listed as failed:\n%s", block)
	}
}

// TestPrintSessionDetailFailedFilesManifestReason checks the swept-file case:
// no matching record, so the manifest's redacted reason stands in.
func TestPrintSessionDetailFailedFilesManifestReason(t *testing.T) {
	summary := &session.Summary{
		SessionID:     "sess5",
		ReviewMode:    session.ReviewModeCommit,
		SelectedFiles: 1,
		FailedFiles:   1,
		RunManifest: &session.RunManifest{
			SchemaVersion: session.ManifestSchemaVersion,
			Coverage: session.Coverage{
				Failed: []session.CoverageItem{
					{ItemID: "i1", Path: "swept.go", Fingerprint: "fp-s", Classification: session.FailureTimeout, Reason: "no terminal outcome recorded"},
				},
			},
		},
	}
	got := captureStdout(t, func() { printSessionDetail(os.Stdout, summary, nil) })
	if !strings.Contains(got, "error: no terminal outcome recorded") {
		t.Errorf("swept file missing manifest reason, got:\n%s", got)
	}
}

// TestFailedFilesForDisplayEmptyManifestFailed keeps an all-green manifest
// session from printing an empty block even when stale failed records exist.
func TestFailedFilesForDisplayEmptyManifestFailed(t *testing.T) {
	summary := &session.Summary{
		RunManifest: &session.RunManifest{
			SchemaVersion: session.ManifestSchemaVersion,
			Coverage:      session.Coverage{},
		},
	}
	items := []session.ItemDetail{{Type: "failed", FilePath: "a.go", Fingerprint: "fp-a", Error: "boom"}}
	if got := failedFilesForDisplay(summary, items); got != nil {
		t.Errorf("failedFilesForDisplay = %+v, want nil for an empty manifest failed set", got)
	}
}
