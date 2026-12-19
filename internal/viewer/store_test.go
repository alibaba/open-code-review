// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package viewer

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/session"
)

func writeJSONL(t *testing.T, path string, lines ...string) {
	t.Helper()
	var content string
	for _, l := range lines {
		content += l + "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestBuildGroupingIndex(t *testing.T) {
	// The list mirrors buildFileList([%d] ) + formatDiffEntry (STATUS   path (+N/-M))
	// across every status, plus a path with a space to prove the "(+N/-M)" anchor.
	content := "Group the following changed files:\n\n" +
		"[0] ADDED   internal/auth/handler.go (+10/-0)\n" +
		"[1] MODIFIED   internal/auth/handler_test.go (+5/-2)\n" +
		"[2] RENAMED   cmd/app/main.go (+2/-1)\n" +
		"[3] DELETED   docs/old notes.md (+0/-7)\n\n" +
		"Respond with a JSON array"
	msgs := []any{
		map[string]any{"role": "system", "content": "You are a file grouping assistant."},
		map[string]any{"role": "user", "content": content},
	}
	index := buildGroupingIndex(msgs)
	want := map[int]string{
		0: "internal/auth/handler.go",
		1: "internal/auth/handler_test.go",
		2: "cmd/app/main.go",
		3: "docs/old notes.md",
	}
	if len(index) != len(want) {
		t.Fatalf("got %d entries, want %d: %v", len(index), len(want), index)
	}
	for k, v := range want {
		if index[k] != v {
			t.Errorf("index[%d] = %q, want %q", k, index[k], v)
		}
	}

	if buildGroupingIndex(nil) != nil {
		t.Error("nil messages should yield nil index")
	}
	if buildGroupingIndex([]any{map[string]any{"role": "user", "content": "no file list here"}}) != nil {
		t.Error("content without a file list should yield nil index")
	}
}

func TestBuildGroupingIndex_IgnoresSystemMessage(t *testing.T) {
	// Only the user message's list may seed the map. A worked example living in
	// the system prompt (which users can reword onto its own line) must not
	// pollute the index — otherwise an out-of-range index would render as a bogus
	// path instead of "#idx".
	msgs := []any{
		map[string]any{"role": "system", "content": "e.g.\n[0] MODIFIED   bogus/from-prompt.go (+1/-1)\n"},
		map[string]any{"role": "user", "content": "[0] MODIFIED   real/file.go (+2/-1)\n"},
	}
	index := buildGroupingIndex(msgs)
	if index[0] != "real/file.go" {
		t.Errorf("index[0] = %q, want the user message's path (system example must be ignored)", index[0])
	}
}

func TestParseGroupingGroups(t *testing.T) {
	t.Run("plain index JSON", func(t *testing.T) {
		groups, ok := parseGroupingGroups(`[{"label":"auth","files":[0,1]},{"label":"docs","files":[2]}]`)
		if !ok {
			t.Fatal("expected ok")
		}
		if len(groups) != 2 || groups[0].Label != "auth" || len(groups[0].Files) != 2 || groups[0].Files[1] != 1 {
			t.Errorf("unexpected parse: %+v", groups)
		}
	})
	t.Run("markdown fenced", func(t *testing.T) {
		groups, ok := parseGroupingGroups("```json\n" + `[{"label":"all","files":[0,1]}]` + "\n```")
		if !ok || len(groups) != 1 || len(groups[0].Files) != 2 {
			t.Errorf("fenced parse failed: ok=%v groups=%+v", ok, groups)
		}
	})
	t.Run("legacy path-string response is not index-shaped", func(t *testing.T) {
		// Sessions recorded before the index switch had "files" as path strings.
		if _, ok := parseGroupingGroups(`[{"label":"auth","files":["a.go","b.go"]}]`); ok {
			t.Error("path-string files should report ok=false so the viewer falls back to raw text")
		}
	})
	t.Run("garbage", func(t *testing.T) {
		if _, ok := parseGroupingGroups("not json at all"); ok {
			t.Error("non-JSON should report ok=false")
		}
	})
	t.Run("truncated response is not index-shaped", func(t *testing.T) {
		// One-shot Unmarshal of a cut-off array fails, so the viewer falls back to
		// the raw text — the same call the backend recorded.
		if _, ok := parseGroupingGroups(`[{"label":"g1","files":[0,1]},{"label":"g2","fil`); ok {
			t.Error("a truncated response should report ok=false")
		}
	})
}

func TestGroupingToolSession(t *testing.T) {
	view, err := readSession(strings.NewReader(`
{"type":"llm_request","filePath":"__grouping__","taskType":"grouping_task","messages":[{"role":"user","content":"[0] MODIFIED   a.go (+1/-1)\n[1] ADDED   b.go (+2/-0)\n"}]}
{"type":"llm_response","filePath":"__grouping__","taskType":"grouping_task","tool_calls":[{"name":"submit_review_groups","arguments":"{\"groups\":[{\"label\":\"pair\",\"files\":[1,0]}]}"}]}
`), "grouping")
	if err != nil {
		t.Fatal(err)
	}
	card := view.SessionTasks[0].Tasks[GroupingTask][0]
	groups := groupingView(card)
	if !card.ToolCalls[0].Ok || len(groups) != 1 || groups[0].Label != "pair" || len(groups[0].Files) != 2 || groups[0].Files[0].Path != "b.go" {
		t.Fatalf("tool calls = %+v, groups = %+v", card.ToolCalls, groups)
	}
	card.ToolCalls[0].Arguments = "invalid"
	card.ResponseContent = `[{"label":"ignore","files":[0]}]`
	if groupingView(card) != nil {
		t.Fatal("expected no groups for invalid tool arguments")
	}
}

func TestGroupingView(t *testing.T) {
	req := []any{map[string]any{"role": "user", "content": "" +
		"[0] MODIFIED   a.go (+1/-1)\n" +
		"[1] MODIFIED   b.go (+2/-0)\n"}}

	t.Run("resolves indices to paths, flags out-of-range", func(t *testing.T) {
		card := &TaskCard{
			RequestMessages: req,
			ResponseContent: `[{"label":"g","files":[0,1,9]}]`,
		}
		views := groupingView(card)
		if len(views) != 1 || len(views[0].Files) != 3 {
			t.Fatalf("unexpected views: %+v", views)
		}
		if !views[0].Files[0].Resolved || views[0].Files[0].Path != "a.go" {
			t.Errorf("file 0 = %+v, want resolved a.go", views[0].Files[0])
		}
		if views[0].Files[2].Resolved {
			t.Errorf("index 9 should be unresolved, got %+v", views[0].Files[2])
		}
	})
	t.Run("nil when request list missing", func(t *testing.T) {
		card := &TaskCard{ResponseContent: `[{"label":"g","files":[0]}]`}
		if groupingView(card) != nil {
			t.Error("missing request list should yield nil (fall back to raw)")
		}
	})
	t.Run("nil when response not index-shaped", func(t *testing.T) {
		card := &TaskCard{RequestMessages: req, ResponseContent: `[{"label":"g","files":["a.go"]}]`}
		if groupingView(card) != nil {
			t.Error("legacy path response should yield nil (fall back to raw)")
		}
	})
	t.Run("nil card", func(t *testing.T) {
		if groupingView(nil) != nil {
			t.Error("nil card should yield nil")
		}
	})
	t.Run("nil when no referenced index resolves (format drift)", func(t *testing.T) {
		// Request list parses (index != nil) but every index the response cites is
		// out of range: the list shape drifted from what the response indexes into,
		// so a wall of "#idx" would mislead — fall back to raw instead.
		card := &TaskCard{RequestMessages: req, ResponseContent: `[{"label":"g","files":[8,9]}]`}
		if groupingView(card) != nil {
			t.Error("all-unresolved indices should yield nil (fall back to raw)")
		}
	})
}

func TestDiscoverRepos_Empty(t *testing.T) {
	root := t.TempDir()
	repos, err := DiscoverRepos(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 0 {
		t.Errorf("expected 0 repos, got %d", len(repos))
	}
}

func TestDiscoverRepos_NonExistentDir(t *testing.T) {
	repos, err := DiscoverRepos("/nonexistent/path/abc123")
	if err != nil {
		t.Fatal(err)
	}
	if repos != nil {
		t.Errorf("expected nil for non-existent dir, got %v", repos)
	}
}

func TestDiscoverRepos_SkipsFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "stray.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	repos, err := DiscoverRepos(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 0 {
		t.Errorf("expected 0 repos, got %d", len(repos))
	}
}

func TestDiscoverRepos_FindsRepos(t *testing.T) {
	root := t.TempDir()

	repoA := filepath.Join(root, "repo-a")
	repoB := filepath.Join(root, "repo-b")
	if err := os.MkdirAll(repoA, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(repoB, 0755); err != nil {
		t.Fatal(err)
	}

	writeJSONL(t, filepath.Join(repoA, "session1.jsonl"),
		`{"type":"session_start","timestamp":"2025-01-01T10:00:00Z"}`)
	writeJSONL(t, filepath.Join(repoA, "session2.jsonl"),
		`{"type":"session_start","timestamp":"2025-01-02T10:00:00Z"}`)
	writeJSONL(t, filepath.Join(repoB, "session3.jsonl"),
		`{"type":"session_start","timestamp":"2025-01-03T10:00:00Z"}`)

	// Ensure repo-b's file has a strictly later mtime so sort-by-ModTime is deterministic.
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(repoB, "session3.jsonl"), future, future); err != nil {
		t.Fatal(err)
	}

	repos, err := DiscoverRepos(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 2 {
		t.Fatalf("expected 2 repos, got %d", len(repos))
	}
	if repos[0].EncodedPath != "repo-b" {
		t.Errorf("expected most recent repo first, got %q", repos[0].EncodedPath)
	}
	if repos[1].SessionCount != 2 {
		t.Errorf("repo-a session count = %d, want 2", repos[1].SessionCount)
	}
}

func TestDiscoverRepos_SkipsDirsWithNoJSONL(t *testing.T) {
	root := t.TempDir()
	emptyRepo := filepath.Join(root, "empty-repo")
	if err := os.MkdirAll(emptyRepo, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(emptyRepo, "readme.txt"), []byte("hi"), 0644); err != nil {
		t.Fatal(err)
	}

	repos, err := DiscoverRepos(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 0 {
		t.Errorf("expected 0 repos for dir with no .jsonl, got %d", len(repos))
	}
}

func TestListSessions(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "myrepo")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	writeJSONL(t, filepath.Join(repoDir, "aaa.jsonl"),
		`{"type":"session_start","timestamp":"2025-03-01T09:00:00Z","cwd":"/home/user/proj","gitBranch":"main","model":"gpt-4","reviewMode":"workspace"}`,
		`{"type":"session_end","duration_seconds":120.5,"files_reviewed":["a.go","b.go"],"llm_failures":1}`)

	writeJSONL(t, filepath.Join(repoDir, "bbb.jsonl"),
		`{"type":"session_start","timestamp":"2025-03-02T10:00:00Z","cwd":"/home/user/proj","gitBranch":"feat","model":"claude","reviewMode":"commit","diffCommit":"abc123"}`,
		`{"type":"session_end","duration_seconds":60.0,"files_reviewed":["c.go"],"llm_failures":0}`)

	// Non-jsonl file should be skipped
	if err := os.WriteFile(filepath.Join(repoDir, "notes.txt"), []byte("ignored"), 0644); err != nil {
		t.Fatal(err)
	}

	sessions, err := ListSessions(root, "myrepo")
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(sessions))
	}

	// Should be sorted newest first
	if sessions[0].SessionID != "bbb" {
		t.Errorf("expected newest session first, got %q", sessions[0].SessionID)
	}
	if sessions[0].Model != "claude" {
		t.Errorf("Model = %q", sessions[0].Model)
	}
	if sessions[0].ReviewMode != "commit" {
		t.Errorf("ReviewMode = %q", sessions[0].ReviewMode)
	}
	if sessions[0].DiffCommit != "abc123" {
		t.Errorf("DiffCommit = %q", sessions[0].DiffCommit)
	}
	if sessions[0].DurationSec != 60.0 {
		t.Errorf("DurationSec = %f", sessions[0].DurationSec)
	}
	if sessions[0].FileCount != 1 {
		t.Errorf("FileCount = %d", sessions[0].FileCount)
	}

	if sessions[1].SessionID != "aaa" {
		t.Errorf("second session = %q", sessions[1].SessionID)
	}
	if sessions[1].LLMFailures != 1 {
		t.Errorf("LLMFailures = %d", sessions[1].LLMFailures)
	}
}

func TestPeekSession(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.jsonl")
	writeJSONL(t, path,
		`{"type":"session_start","timestamp":"2025-06-15T14:30:00Z","cwd":"/repo","gitBranch":"dev","model":"gpt-4o","reviewMode":"range","diffFrom":"a1b2","diffTo":"c3d4"}`,
		`{"type":"llm_request","filePath":"main.go","taskType":"main_task","request_no":1}`,
		`{"type":"llm_response","filePath":"main.go","taskType":"main_task","content":"looks good"}`,
		`{"type":"session_end","duration_seconds":45.2,"files_reviewed":["main.go","util.go"],"llm_failures":2}`)

	s, err := peekSession(path)
	if err != nil {
		t.Fatal(err)
	}

	expected := time.Date(2025, 6, 15, 14, 30, 0, 0, time.UTC)
	if !s.Timestamp.Equal(expected) {
		t.Errorf("Timestamp = %v, want %v", s.Timestamp, expected)
	}
	if s.CWD != "/repo" {
		t.Errorf("CWD = %q", s.CWD)
	}
	if s.GitBranch != "dev" {
		t.Errorf("GitBranch = %q", s.GitBranch)
	}
	if s.Model != "gpt-4o" {
		t.Errorf("Model = %q", s.Model)
	}
	if s.ReviewMode != "range" {
		t.Errorf("ReviewMode = %q", s.ReviewMode)
	}
	if s.DiffFrom != "a1b2" {
		t.Errorf("DiffFrom = %q", s.DiffFrom)
	}
	if s.DiffTo != "c3d4" {
		t.Errorf("DiffTo = %q", s.DiffTo)
	}
	if s.DurationSec != 45.2 {
		t.Errorf("DurationSec = %f", s.DurationSec)
	}
	if len(s.FilesReviewed) != 2 {
		t.Errorf("FilesReviewed = %v", s.FilesReviewed)
	}
	if s.LLMFailures != 2 {
		t.Errorf("LLMFailures = %d", s.LLMFailures)
	}
	if s.FileCount != 2 {
		t.Errorf("FileCount = %d", s.FileCount)
	}
}

func TestPeekSession_MissingFile(t *testing.T) {
	_, err := peekSession("/nonexistent/path/session.jsonl")
	if err == nil {
		t.Error("expected error for missing file")
	}
}

func TestPeekSession_NoSessionEnd(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "partial.jsonl")
	writeJSONL(t, path,
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`)

	s, err := peekSession(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.CWD != "/x" {
		t.Errorf("CWD = %q", s.CWD)
	}
	if s.DurationSec != 0 {
		t.Errorf("DurationSec should be 0 without session_end, got %f", s.DurationSec)
	}
	if s.FileCount != 0 {
		t.Errorf("FileCount should be 0 without session_end, got %d", s.FileCount)
	}
	if !s.Aborted || s.Legacy {
		t.Fatalf("unfinished session flags = aborted:%v legacy:%v", s.Aborted, s.Legacy)
	}
}

func TestPeekAndLoadSessionLiveness(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	repoDir := t.TempDir()

	t.Run("running", func(t *testing.T) {
		sh := session.New(repoDir, "main", "test-model", session.SessionOptions{AnalysisEnabled: true})
		// Release the live writer when this subtest returns, before the parent
		// TempDir cleanup. Finalize would write session_end and clear Running.
		// Windows cannot delete a session file that still has an open handle.
		t.Cleanup(func() { session.CloseWithoutFinalize(sh) })
		path := sessionFilePath(t, repoDir, sh.SessionID)
		s, err := peekSession(path)
		if err != nil {
			t.Fatalf("peekSession: %v", err)
		}
		if s.Aborted || !s.Running {
			t.Fatalf("live peek flags = aborted:%v running:%v", s.Aborted, s.Running)
		}
		if s.Model != "test-model" {
			t.Fatalf("live peek model = %q", s.Model)
		}
		root, encoded := splitSessionPath(path)
		vs, err := LoadSession(root, encoded, sh.SessionID)
		if err != nil {
			t.Fatalf("LoadSession: %v", err)
		}
		if vs.Summary.Aborted || !vs.Summary.Running {
			t.Fatalf("live load flags = aborted:%v running:%v", vs.Summary.Aborted, vs.Summary.Running)
		}
		if !s.AnalysisEnabled || !vs.Summary.AnalysisEnabled {
			t.Fatal("analysis metadata missing before first checkpoint")
		}
		runtime.KeepAlive(sh)
	})

	t.Run("aborted", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "partial.jsonl")
		writeJSONL(t, path, `{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`)
		s, err := peekSession(path)
		if err != nil {
			t.Fatalf("peekSession: %v", err)
		}
		if !s.Aborted || s.Running {
			t.Fatalf("interrupted peek flags = aborted:%v running:%v", s.Aborted, s.Running)
		}
		root, encoded := splitSessionPath(path)
		vs, err := LoadSession(root, encoded, "partial")
		if err != nil {
			t.Fatalf("LoadSession: %v", err)
		}
		if !vs.Summary.Aborted || vs.Summary.Running {
			t.Fatalf("interrupted load flags = aborted:%v running:%v", vs.Summary.Aborted, vs.Summary.Running)
		}
	})

	t.Run("completed", func(t *testing.T) {
		sh := session.New(repoDir, "main", "test-model", session.SessionOptions{})
		if err := sh.Finalize(); err != nil {
			t.Fatalf("Finalize: %v", err)
		}
		path := sessionFilePath(t, repoDir, sh.SessionID)
		s, err := peekSession(path)
		if err != nil {
			t.Fatalf("peekSession: %v", err)
		}
		if s.Aborted || s.Running {
			t.Fatalf("completed peek flags = aborted:%v running:%v", s.Aborted, s.Running)
		}
	})
}

func sessionFilePath(t *testing.T, repoDir, sessionID string) string {
	t.Helper()
	summary, err := session.LoadSummary(repoDir, sessionID)
	if err != nil {
		t.Fatalf("LoadSummary: %v", err)
	}
	return summary.FilePath
}

func splitSessionPath(path string) (root, encoded string) {
	dir := filepath.Dir(path)
	return filepath.Dir(dir), filepath.Base(dir)
}

func TestPeekSessionUsesV1ManifestCoverage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "manifest.jsonl")
	writeJSONL(t, path,
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z","cwd":"/x","model":"m"}`,
		`{"type":"session_end","duration_seconds":2,"files_reviewed":["legacy.go"],"run_manifest":{"schema_version":"ocr.run-manifest/v1","run_id":"run-1","operation":"review","terminal_state":"partial","repository":{},"input":{"mode":"workspace"},"execution":{},"coverage":{"selected":[{"item_id":"a","path":"a.go"},{"item_id":"b","path":"b.go"}],"completed":[{"item_id":"a","path":"a.go"}],"reused":[],"failed":[{"item_id":"b","path":"b.go","classification":"provider"}],"waived":[]},"elapsed_ms":2000}}`)

	s, err := peekSession(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Aborted || s.Legacy || s.RunManifest == nil {
		t.Fatalf("manifest flags = aborted:%v legacy:%v manifest:%v", s.Aborted, s.Legacy, s.RunManifest)
	}
	if s.TerminalState != "partial" || s.FileCount != 2 || s.SelectedCount != 2 || s.CompletedCount != 1 || s.FailedCount != 1 {
		t.Fatalf("manifest summary = %+v", s)
	}
}

func TestPeekSessionUnknownManifestIsLegacy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "future.jsonl")
	writeJSONL(t, path,
		`{"type":"session_start","timestamp":"2025-01-01T00:00:00Z"}`,
		`{"type":"session_end","files_reviewed":["a.go"],"run_manifest":{"schema_version":"ocr.run-manifest/v2","terminal_state":"complete"}}`)
	s, err := peekSession(path)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Legacy || s.RunManifest != nil || s.FileCount != 1 {
		t.Fatalf("future schema summary = %+v", s)
	}
}

func TestReadSessionFailedFiles(t *testing.T) {
	lines := []string{
		`{"type":"session_start","timestamp":"2025-06-10T08:00:00Z","cwd":"/x","reviewMode":"commit"}`,
		`{"type":"review_item_failed","timestamp":"2025-06-10T08:01:00Z","filePath":"a.go","newPath":"a.go","fingerprint":"fp-a","error":"quota exceeded"}`,
		`{"type":"review_item_failed","timestamp":"2025-06-10T08:02:00Z","filePath":"b.go","newPath":"b.go","fingerprint":"fp-b","error":"timeout"}`,
		// a.go was retried and succeeded: its failure is superseded.
		`{"type":"review_item_done","timestamp":"2025-06-10T08:03:00Z","filePath":"a.go","fingerprint":"fp-a","comments":[]}`,
		// b.go was retried and failed again: one entry, latest error wins.
		`{"type":"review_item_failed","timestamp":"2025-06-10T08:04:00Z","filePath":"b.go","newPath":"b.go","fingerprint":"fp-b","error":"timeout after 3 retries"}`,
		// c.go succeeded first and failed later: the failure retracts the checkpoint.
		`{"type":"review_item_done","timestamp":"2025-06-10T08:05:00Z","filePath":"c.go","fingerprint":"fp-c","comments":[]}`,
		`{"type":"review_item_failed","timestamp":"2025-06-10T08:06:00Z","filePath":"c.go","newPath":"c.go","fingerprint":"fp-c","error":"context cancelled"}`,
		// A record without a fingerprint cannot be superseded; it stays listed.
		`{"type":"review_item_failed","timestamp":"2025-06-10T08:07:00Z","filePath":"legacy.go","error":"legacy failure"}`,
		`{"type":"session_end","duration_seconds":10,"llm_failures":3}`,
	}
	vs, err := readSession(strings.NewReader(strings.Join(lines, "\n")+"\n"), "sess1")
	if err != nil {
		t.Fatalf("readSession: %v", err)
	}
	if len(vs.FailedFiles) != 3 {
		t.Fatalf("FailedFiles = %+v, want 3 entries", vs.FailedFiles)
	}
	want := []struct {
		path, fingerprint, errMsg string
	}{
		{"b.go", "fp-b", "timeout after 3 retries"},
		{"c.go", "fp-c", "context cancelled"},
		{"legacy.go", "", "legacy failure"},
	}
	for i, w := range want {
		got := vs.FailedFiles[i]
		if got.FilePath != w.path || got.Fingerprint != w.fingerprint || got.Error != w.errMsg {
			t.Errorf("FailedFiles[%d] = {%s %s %q}, want {%s %s %q}", i, got.FilePath, got.Fingerprint, got.Error, w.path, w.fingerprint, w.errMsg)
		}
	}
	if vs.FailedFiles[0].Timestamp.IsZero() {
		t.Error("FailedFiles[0] timestamp not parsed")
	}
}

func TestReadSessionNoFailedFiles(t *testing.T) {
	lines := []string{
		`{"type":"session_start","timestamp":"2025-06-10T08:00:00Z","cwd":"/x","reviewMode":"commit"}`,
		`{"type":"review_item_done","timestamp":"2025-06-10T08:01:00Z","filePath":"a.go","fingerprint":"fp-a","comments":[]}`,
		`{"type":"session_end","duration_seconds":10,"llm_failures":0}`,
	}
	vs, err := readSession(strings.NewReader(strings.Join(lines, "\n")+"\n"), "sess1")
	if err != nil {
		t.Fatalf("readSession: %v", err)
	}
	if len(vs.FailedFiles) != 0 {
		t.Fatalf("FailedFiles = %+v, want none", vs.FailedFiles)
	}
}

// TestReadSessionFailedFilesManifestAuthoritative pins the manifest as the
// failed set's source of truth: Finalize sweeps undecided items into failed
// and stopped groups can mark files failed without a checkpoint record, so a
// manifest session's list is the manifest's failed coverage, not the record
// replay. Records only contribute error text and timestamps.
func TestReadSessionFailedFilesManifestAuthoritative(t *testing.T) {
	lines := []string{
		`{"type":"session_start","timestamp":"2025-06-10T08:00:00Z","cwd":"/x","reviewMode":"commit"}`,
		`{"type":"review_item_failed","timestamp":"2025-06-10T08:01:00Z","filePath":"a.go","newPath":"a.go","fingerprint":"fp-a","error":"provider error: rate limited"}`,
		// This failure is not in the manifest's failed set: the file later
		// completed, so the manifest (and the list) must not report it.
		`{"type":"review_item_failed","timestamp":"2025-06-10T08:02:00Z","filePath":"dropped.go","newPath":"dropped.go","fingerprint":"fp-drop","error":"transient"}`,
		`{"type":"review_item_done","timestamp":"2025-06-10T08:03:00Z","filePath":"dropped.go","newPath":"dropped.go","fingerprint":"fp-drop","comments":[]}`,
		// b.go was swept into failed by Finalize without a checkpoint record;
		// its manifest reason carries the failure summary.
		`{"type":"session_end","duration_seconds":10,"llm_failures":1,"run_manifest":{"schema_version":"ocr.run-manifest/v1","run_id":"run-1","operation":"review","terminal_state":"partial","repository":{},"input":{"mode":"commit"},"execution":{},"coverage":{"selected":[{"item_id":"i1","path":"a.go","fingerprint":"fp-a"},{"item_id":"i2","path":"b.go","fingerprint":"fp-b"}],"completed":[],"reused":[],"failed":[{"item_id":"i2","path":"b.go","fingerprint":"fp-b","classification":"timeout","reason":"swept: no terminal outcome recorded"},{"item_id":"i1","path":"a.go","fingerprint":"fp-a","classification":"provider","reason":"provider failure"}],"waived":[]},"elapsed_ms":10000}}`,
	}
	vs, err := readSession(strings.NewReader(strings.Join(lines, "\n")+"\n"), "sess1")
	if err != nil {
		t.Fatalf("readSession: %v", err)
	}
	if len(vs.FailedFiles) != 2 {
		t.Fatalf("FailedFiles = %+v, want the 2 manifest failed items", vs.FailedFiles)
	}
	// b.go was swept in without a record: the manifest reason stands in, no
	// timestamp.
	if vs.FailedFiles[0].FilePath != "b.go" || vs.FailedFiles[0].Error != "swept: no terminal outcome recorded" {
		t.Errorf("FailedFiles[0] = %+v, want b.go with the manifest reason", vs.FailedFiles[0])
	}
	if !vs.FailedFiles[0].Timestamp.IsZero() {
		t.Error("FailedFiles[0] has no record, so its timestamp must stay zero")
	}
	// a.go has a replayed record: its full error text and timestamp are attached.
	if vs.FailedFiles[1].FilePath != "a.go" || vs.FailedFiles[1].Error != "provider error: rate limited" {
		t.Errorf("FailedFiles[1] = %+v, want a.go with the record's error text", vs.FailedFiles[1])
	}
	if vs.FailedFiles[1].Timestamp.IsZero() {
		t.Error("FailedFiles[1] timestamp not attached from the record")
	}
}

// TestReadSessionFailedFilesLegacySupersedeOrder checks the no-manifest path
// after the supersession rewrite: a done/reused retraction and a retry keep
// one entry per file, in first-failure order.
func TestReadSessionFailedFilesLegacySupersedeOrder(t *testing.T) {
	lines := []string{
		`{"type":"session_start","timestamp":"2025-06-10T08:00:00Z","cwd":"/x","reviewMode":"full_scan"}`,
		`{"type":"review_item_failed","timestamp":"2025-06-10T08:01:00Z","filePath":"a.go","newPath":"a.go","fingerprint":"fp-a","error":"first failure"}`,
		`{"type":"review_item_failed","timestamp":"2025-06-10T08:02:00Z","filePath":"b.go","newPath":"b.go","fingerprint":"fp-b","error":"b failed"}`,
		`{"type":"review_item_done","timestamp":"2025-06-10T08:03:00Z","filePath":"a.go","newPath":"a.go","fingerprint":"fp-a","comments":[]}`,
		`{"type":"review_item_failed","timestamp":"2025-06-10T08:04:00Z","filePath":"a.go","newPath":"a.go","fingerprint":"fp-a","error":"failed again"}`,
		`{"type":"session_end","duration_seconds":10}`,
	}
	vs, err := readSession(strings.NewReader(strings.Join(lines, "\n")+"\n"), "sess1")
	if err != nil {
		t.Fatalf("readSession: %v", err)
	}
	if len(vs.FailedFiles) != 2 {
		t.Fatalf("FailedFiles = %+v, want 2 entries", vs.FailedFiles)
	}
	// a.go's first failure was retracted by the done record; its remaining
	// failure is the 08:04 retry, so failure-event order is b.go then a.go.
	if vs.FailedFiles[0].FilePath != "b.go" || vs.FailedFiles[0].Error != "b failed" {
		t.Errorf("FailedFiles[0] = %+v, want b.go", vs.FailedFiles[0])
	}
	if vs.FailedFiles[1].FilePath != "a.go" || vs.FailedFiles[1].Error != "failed again" {
		t.Errorf("FailedFiles[1] = %+v, want a.go with the retry's error", vs.FailedFiles[1])
	}
}
