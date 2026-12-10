// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This is the v1 shape produced by the early uncommitted diff-context build,
// before v2 schema selection and planning provenance existed.
const earlyBuildV1DiffPerFileSessionEnd = `{"type":"session_end","run_manifest":{"schema_version":"ocr.run-manifest/v1","run_id":"early-run","operation":"review","terminal_state":"complete","repository":{},"input":{"mode":"workspace"},"execution":{"context_mode":"diff","grouping_mode":"per_file"},"coverage":{"selected":[{"item_id":"a","path":"a.go"}],"completed":[{"item_id":"a","path":"a.go"}],"reused":[],"failed":[],"waived":[],"excluded":[]},"elapsed_ms":1}}`

func TestManifestDefaultSchemaBytesRemainStable(t *testing.T) {
	const want = `{"schema_version":"ocr.run-manifest/v1","run_id":"run-1","operation":"review","terminal_state":"skipped","repository":{},"input":{"mode":"workspace"},"execution":{"provider":"provider","model":"model","rule_config_sha256":"rules"},"coverage":{"selected":[],"completed":[],"reused":[],"failed":[],"waived":[],"excluded":[]},"elapsed_ms":0}`
	for _, tc := range []struct {
		name      string
		execution ManifestExecution
	}{
		{name: "implicit defaults", execution: ManifestExecution{
			Provider: "provider", Model: "model", RuleConfigSHA256: "rules",
		}},
		{name: "explicit defaults", execution: ManifestExecution{
			Provider: "provider", Model: "model", RuleConfigSHA256: "rules",
			ContextMode: ContextModeRepo, GroupingMode: GroupingModeDefault,
			PlanningMode: PlanningModeDefault,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newBuilderWith()
			b.SetExecution(tc.execution)
			manifest := mustFinalize(t, b)
			got, err := json.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want {
				t.Fatalf("default manifest bytes changed:\n got %s\nwant %s", got, want)
			}
		})
	}
}

func TestManifestNonDefaultExecutionUsesV2Schema(t *testing.T) {
	for _, tc := range []struct {
		name      string
		execution ManifestExecution
	}{
		{name: "diff context", execution: ManifestExecution{ContextMode: ContextModeDiff}},
		{name: "per-file grouping", execution: ManifestExecution{GroupingMode: GroupingModePerFile}},
		{name: "disabled planning", execution: ManifestExecution{PlanningMode: PlanningModeDisabled}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newBuilderWith()
			b.SetExecution(tc.execution)
			manifest := mustFinalize(t, b)
			if manifest.SchemaVersion != ManifestSchemaVersionV2 {
				t.Fatalf("schema_version = %q, want %q", manifest.SchemaVersion, ManifestSchemaVersionV2)
			}
			data, err := json.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
			var decoded RunManifest
			if err := json.Unmarshal(data, &decoded); err != nil {
				t.Fatalf("current parser rejected v2 manifest: %v", err)
			}
			if decoded.Execution != tc.execution {
				t.Fatalf("execution round trip = %+v, want %+v", decoded.Execution, tc.execution)
			}
		})
	}
}

func TestManifestCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name       string
		schema     string
		execution  ManifestExecution
		compatible bool
	}{
		{name: "v1 legacy defaults", schema: ManifestSchemaVersion, compatible: true},
		{name: "v1 explicit defaults", schema: ManifestSchemaVersion, execution: ManifestExecution{
			ContextMode: ContextModeRepo, GroupingMode: GroupingModeDefault, PlanningMode: PlanningModeDefault,
		}, compatible: true},
		{name: "v1 diff context", schema: ManifestSchemaVersion, execution: ManifestExecution{ContextMode: ContextModeDiff}},
		{name: "v1 per-file grouping", schema: ManifestSchemaVersion, execution: ManifestExecution{GroupingMode: GroupingModePerFile}},
		{name: "v1 disabled planning", schema: ManifestSchemaVersion, execution: ManifestExecution{PlanningMode: PlanningModeDisabled}},
		{name: "v2 defaults", schema: ManifestSchemaVersionV2, compatible: true},
		{name: "v2 explicit defaults", schema: ManifestSchemaVersionV2, execution: ManifestExecution{
			ContextMode: ContextModeRepo, GroupingMode: GroupingModeDefault, PlanningMode: PlanningModeDefault,
		}, compatible: true},
		{name: "v2 non-default execution", schema: ManifestSchemaVersionV2, execution: ManifestExecution{
			ContextMode: ContextModeDiff, GroupingMode: GroupingModePerFile, PlanningMode: PlanningModeDisabled,
		}, compatible: true},
		{name: "v2 corrupted context", schema: ManifestSchemaVersionV2, execution: ManifestExecution{ContextMode: "corrupted"}},
		{name: "v2 corrupted grouping", schema: ManifestSchemaVersionV2, execution: ManifestExecution{GroupingMode: "corrupted"}},
		{name: "v2 corrupted planning", schema: ManifestSchemaVersionV2, execution: ManifestExecution{PlanningMode: "corrupted"}},
		{name: "unknown schema", schema: "ocr.run-manifest/v99"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manifest := &RunManifest{SchemaVersion: tc.schema, Execution: tc.execution}
			if got := IsManifestCompatible(manifest); got != tc.compatible {
				t.Fatalf("IsManifestCompatible() = %v, want %v", got, tc.compatible)
			}
		})
	}
	if IsManifestCompatible(nil) {
		t.Fatal("nil manifest must not be compatible")
	}
}

func TestContextManifestCurrentResumeAndSummaryParsing(t *testing.T) {
	b := newBuilderWith("a")
	b.SetRepository(ManifestRepository{IdentitySHA256: "repo"})
	b.SetInput(ManifestInput{
		Mode: InputModeWorkspace, ResolvedBase: "base", SourceArtifactSHA256: "artifact",
	})
	b.SetExecution(ManifestExecution{
		Provider: "provider", Model: "model", RuleConfigSHA256: "rules",
		ContextMode: ContextModeDiff, GroupingMode: GroupingModePerFile,
	})
	if err := b.MarkCompleted("a"); err != nil {
		t.Fatal(err)
	}
	manifest := mustFinalize(t, b)
	line, err := json.Marshal(map[string]any{"type": "session_end", "run_manifest": manifest})
	if err != nil {
		t.Fatal(err)
	}

	state := &ResumeState{SessionID: "parent"}
	if err := state.applyResumeLine(line); err != nil {
		t.Fatalf("current resume parser rejected v2 manifest: %v", err)
	}
	err = state.ValidateResume(ResumeRequest{
		Identity: RunIdentity{
			Mode: InputModeWorkspace, ResolvedBase: "base", SourceArtifactSHA256: "artifact",
			RuleConfigSHA256: "rules", RepositorySHA256: "repo",
		},
		Provider: "provider", Model: "model",
		ContextMode: ContextModeDiff, GroupingMode: GroupingModePerFile,
	})
	if err != nil {
		t.Fatalf("current resume validation rejected matching v2 manifest: %v", err)
	}

	var record summaryRecord
	if err := json.Unmarshal(line, &record); err != nil {
		t.Fatal(err)
	}
	var summary Summary
	applyRecordToSummary(&summary, record)
	if summary.Legacy || summary.RunManifest == nil || summary.SelectedFiles != 1 {
		t.Fatalf("current summary parser did not accept v2 manifest: %+v", summary)
	}
}

func TestEarlyBuildV1DiffPerFileManifestIsRejectedForResume(t *testing.T) {
	state := &ResumeState{SessionID: "early-run"}
	if err := state.applyResumeLine([]byte(earlyBuildV1DiffPerFileSessionEnd)); err != nil {
		t.Fatalf("decode early-build session_end: %v", err)
	}
	err := state.ValidateResume(ResumeRequest{})
	if err == nil || !strings.Contains(err.Error(), "v1 non-default execution") ||
		!strings.Contains(err.Error(), ManifestSchemaVersionV2) {
		t.Fatalf("early-build v1 diff/per_file resume error = %v", err)
	}
}

func TestEarlyBuildV1DiffPerFileManifestIsQuarantinedBySessionReaders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "early.jsonl")
	if err := os.WriteFile(path, []byte(earlyBuildV1DiffPerFileSessionEnd+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	summary, _, err := LoadDetailAt(path, "early-run", "")
	if err != nil {
		t.Fatalf("LoadDetailAt: %v", err)
	}
	if !summary.Legacy || summary.RunManifest != nil {
		t.Fatalf("early-build v1 manifest was not quarantined: %+v", summary)
	}

	var record summaryRecord
	if err := json.Unmarshal([]byte(earlyBuildV1DiffPerFileSessionEnd), &record); err != nil {
		t.Fatal(err)
	}
	setTestHome(t, t.TempDir())
	history := New(t.TempDir(), "main", "model", SessionOptions{Operation: OperationReview})
	history.GetOrCreateFileSession("fallback.go")
	history.SetFinalManifest(record.RunManifest)
	if err := history.Finalize(); err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	records := readJSONLRecords(t, sessionJSONLPath(t, history.RepoDir, history.SessionID))
	files, ok := records[len(records)-1]["files_reviewed"].([]any)
	if !ok || len(files) != 1 || files[0] != "fallback.go" {
		t.Fatalf("history used quarantined manifest coverage: %#v", records[len(records)-1]["files_reviewed"])
	}
}

func TestPreChangeSchemaGateRejectsNonDefaultManifest(t *testing.T) {
	b := newBuilderWith()
	b.SetExecution(ManifestExecution{ContextMode: ContextModeDiff})
	manifest := mustFinalize(t, b)

	// This is the schema portion of the pre-change validateInputIdentity gate.
	preChangeValidateInputIdentity := func(m *RunManifest) error {
		if m.SchemaVersion != "ocr.run-manifest/v1" {
			return fmt.Errorf("unsupported manifest schema %q", m.SchemaVersion)
		}
		return nil
	}
	if err := preChangeValidateInputIdentity(&manifest); err == nil {
		t.Fatal("pre-change schema gate accepted a non-default context manifest")
	}
}
