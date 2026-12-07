// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package viewer

import (
	"path/filepath"
	"testing"

	"github.com/alibaba/open-code-review/internal/session"
)

func TestEarlyBuildV1DiffPerFileManifestIsQuarantined(t *testing.T) {
	path := filepath.Join(t.TempDir(), "early.jsonl")
	writeJSONL(t, path,
		`{"type":"session_start","timestamp":"2026-01-01T00:00:00Z"}`,
		`{"type":"session_end","files_reviewed":["fallback.go"],"run_manifest":{"schema_version":"ocr.run-manifest/v1","run_id":"early-run","operation":"review","terminal_state":"complete","repository":{},"input":{"mode":"workspace"},"execution":{"context_mode":"diff","grouping_mode":"per_file"},"coverage":{"selected":[{"item_id":"a","path":"a.go"}],"completed":[{"item_id":"a","path":"a.go"}],"reused":[],"failed":[],"waived":[],"excluded":[]},"elapsed_ms":1}}`)

	summary, err := peekSession(path)
	if err != nil {
		t.Fatal(err)
	}
	if !summary.Legacy || summary.RunManifest != nil {
		t.Fatalf("early-build v1 manifest was not quarantined: %+v", summary)
	}
	if summary.FileCount != 1 || len(summary.FilesReviewed) != 1 || summary.FilesReviewed[0] != "fallback.go" {
		t.Fatalf("viewer did not retain legacy fallback coverage: %+v", summary)
	}
}

func TestApplySessionEndReadsContextManifest(t *testing.T) {
	manifest := session.RunManifest{
		SchemaVersion: session.ManifestSchemaVersionV2,
		TerminalState: session.StateComplete,
		Execution: session.ManifestExecution{
			ContextMode: session.ContextModeDiff, GroupingMode: session.GroupingModePerFile,
		},
		Coverage: session.Coverage{
			Selected:  []session.CoverageItem{{ItemID: "a", Path: "a.go"}},
			Completed: []session.CoverageItem{{ItemID: "a", Path: "a.go"}},
		},
	}
	var summary SessionSummary
	applySessionEnd(&summary, map[string]any{
		"files_reviewed": []any{"fallback.go"},
		"run_manifest":   manifest,
	})
	if summary.Legacy || summary.RunManifest == nil || summary.TerminalState != "complete" {
		t.Fatalf("viewer rejected v2 manifest: %+v", summary)
	}
	if summary.SelectedCount != 1 || summary.CompletedCount != 1 || len(summary.FilesReviewed) != 1 || summary.FilesReviewed[0] != "a.go" {
		t.Fatalf("viewer coverage = %+v", summary)
	}
}
