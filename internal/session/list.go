// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/alibaba/open-code-review/internal/ocrhome"
)

type AnalysisOptions struct {
	Enabled bool `json:"enabled"`
}

// Summary is a compact digest of one persisted session, suitable for
// listing recent runs.
type Summary struct {
	Analysis       *AnalysisOptions `json:"analysis,omitempty"`
	SessionID      string           `json:"session_id"`
	FilePath       string           `json:"file_path"`
	RepoDir        string           `json:"repo_dir"`
	GitBranch      string           `json:"git_branch,omitempty"`
	Model          string           `json:"model,omitempty"`
	ReviewMode     string           `json:"review_mode,omitempty"`
	DiffFrom       string           `json:"diff_from,omitempty"`
	DiffTo         string           `json:"diff_to,omitempty"`
	DiffCommit     string           `json:"diff_commit,omitempty"`
	ResumedFrom    string           `json:"resumed_from,omitempty"`
	StartTime      time.Time        `json:"start_time"`
	EndTime        time.Time        `json:"end_time,omitempty"`
	Duration       time.Duration    `json:"duration_ns,omitempty"`
	SelectedFiles  int              `json:"selected_files"`
	CompletedFiles int              `json:"completed_files"`
	FailedFiles    int              `json:"failed_files"`
	ReusedFiles    int              `json:"reused_files"`
	WaivedFiles    int              `json:"waived_files"`
	TotalComments  int              `json:"total_comments"`
	LLMFailures    int64            `json:"llm_failures"`
	Aborted        bool             `json:"aborted"`
	Running        bool             `json:"running"`
	Legacy         bool             `json:"legacy"`
	RunManifest    *RunManifest     `json:"run_manifest,omitempty"`

	// ResumeLineage is present only for a run that resumed another, and records
	// which run it continued and across which provider and model.
	ResumeLineage *ResumeLineage `json:"resume_lineage,omitempty"`
	checkpoints   map[string]ItemDetail
}

// ItemDetail describes one file-level record within a session, used by `ocr session show`.
type ItemDetail struct {
	Type            string    `json:"type"`
	Timestamp       time.Time `json:"timestamp"`
	FilePath        string    `json:"file_path"`
	OldPath         string    `json:"old_path,omitempty"`
	NewPath         string    `json:"new_path,omitempty"`
	Fingerprint     string    `json:"fingerprint,omitempty"`
	Comments        int       `json:"comments"`
	SourceSessionID string    `json:"source_session_id,omitempty"`
	Error           string    `json:"error,omitempty"`
}

// summaryRecord is a superset of resumeRecord that also carries session_end fields.
type summaryRecord struct {
	Analysis        *AnalysisOptions `json:"analysis"`
	Type            string           `json:"type"`
	SessionID       string           `json:"sessionId"`
	Timestamp       string           `json:"timestamp"`
	Cwd             string           `json:"cwd"`
	GitBranch       string           `json:"gitBranch"`
	Model           string           `json:"model"`
	ReviewMode      string           `json:"reviewMode"`
	DiffFrom        string           `json:"diffFrom"`
	DiffTo          string           `json:"diffTo"`
	DiffCommit      string           `json:"diffCommit"`
	ResumedFrom     string           `json:"resumedFrom"`
	FilePath        string           `json:"filePath"`
	OldPath         string           `json:"oldPath"`
	NewPath         string           `json:"newPath"`
	Fingerprint     string           `json:"fingerprint"`
	SourceSessionID string           `json:"sourceSessionId"`
	Error           string           `json:"error"`
	Comments        json.RawMessage  `json:"comments"`
	FilesReviewed   []string         `json:"files_reviewed"`
	DurationSeconds float64          `json:"duration_seconds"`
	LLMFailures     int64            `json:"llm_failures"`
	RunManifest     *RunManifest     `json:"run_manifest"`
	SchemaVersion   string           `json:"schema_version"`
	RunID           string           `json:"run_id"`
	ParentRunID     string           `json:"parent_run_id"`
	SourceProvider  string           `json:"source_provider"`
	SourceModel     string           `json:"source_model"`
	TargetProvider  string           `json:"target_provider"`
	TargetModel     string           `json:"target_model"`
}

// SessionsDir returns the on-disk directory that holds JSONL session files
// for a given repository. It does not create the directory.
func SessionsDir(repoDir string) (string, error) {
	home, err := ocrhome.Dir()
	if err != nil {
		return "", fmt.Errorf("resolve OCR home: %w", err)
	}
	return filepath.Join(home, sessionSubDir, encodeRepoPath(repoDir)), nil
}

// ListSessions enumerates all persisted sessions for the given repository
// directory, sorted by StartTime descending (most recent first). Missing
// directories return an empty slice with no error.
func ListSessions(repoDir string) ([]Summary, error) {
	return listSessions(repoDir, false)
}

// ListSessionsCached reuses completed summaries for the CLI list command.
func ListSessionsCached(repoDir string) ([]Summary, error) {
	return listSessions(repoDir, canCacheSummaries)
}

func listSessions(repoDir string, cached bool) ([]Summary, error) {
	dir, err := SessionsDir(repoDir)
	if err != nil {
		return nil, err
	}
	// Bind publication to the snapshot preceding this directory scan.
	var cache *summaryCache
	if cached {
		cache = loadSummaryCache(dir, repoDir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			// Empty, not nil: a nil slice marshals to JSON null, so
			// `session list --json` answered null for a repository with no
			// sessions directory while answering [] for one whose directory
			// exists but is empty. The two states are the same answer.
			return []Summary{}, nil
		}
		return nil, fmt.Errorf("read sessions dir %q: %w", dir, err)
	}
	summaries := make([]Summary, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		sessionID := strings.TrimSuffix(name, ".jsonl")
		path := filepath.Join(dir, name)
		var summary *Summary
		if cache != nil {
			summary, err = cache.lookup(path, sessionID)
		} else {
			summary, err = loadSummaryFromFile(path, sessionID, repoDir)
		}
		if err != nil {
			continue
		}
		summaries = append(summaries, *summary)
	}
	if cache != nil {
		cache.save(dir)
	}
	sort.Slice(summaries, func(i, j int) bool {
		return summaries[i].StartTime.After(summaries[j].StartTime)
	})
	return summaries, nil
}

// LoadSummary loads a single session's Summary. Errors when the session
// file is missing or unreadable.
func LoadSummary(repoDir, sessionID string) (*Summary, error) {
	path, err := SessionFilePath(repoDir, sessionID)
	if err != nil {
		return nil, err
	}
	return loadSummaryFromFile(path, sessionID, repoDir)
}

// LoadDetail returns the summary plus per-file item records for one session.
func LoadDetail(repoDir, sessionID string) (*Summary, []ItemDetail, error) {
	path, err := SessionFilePath(repoDir, sessionID)
	if err != nil {
		return nil, nil, err
	}
	return LoadDetailAt(path, sessionID, repoDir)
}

// LoadDetailAt reads a session found by its saved path, even when its original
// checkout no longer exists or its metadata does not record a repository.
func LoadDetailAt(path, sessionID, fallbackRepoDir string) (*Summary, []ItemDetail, error) {
	var items []ItemDetail
	itemIndex := make(map[string]int)
	summary, err := readSummary(path, sessionID, fallbackRepoDir, func(rec summaryRecord) {
		if item, ok := recordToItem(rec); ok {
			if item.Fingerprint != "" {
				if index, exists := itemIndex[item.Fingerprint]; exists {
					items[index] = item
					return
				}
				itemIndex[item.Fingerprint] = len(items)
			}
			items = append(items, item)
		}
	})
	if err != nil {
		return nil, nil, err
	}
	return summary, items, nil
}

func loadSummaryFromFile(path, sessionID, repoDir string) (*Summary, error) {
	return readSummary(path, sessionID, repoDir, nil)
}

func readSummary(path, sessionID, repoDir string, visit func(summaryRecord)) (*Summary, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open session %q: %w", path, err)
	}
	defer file.Close()
	return readOpenSummary(file, sessionID, repoDir, visit)
}

func readOpenSummary(file *os.File, sessionID, repoDir string, visit func(summaryRecord)) (*Summary, error) {
	path := file.Name()
	summary := &Summary{
		SessionID: sessionID,
		FilePath:  path,
		RepoDir:   repoDir,
		Aborted:   true,
	}
	var err error
	summary.Running, summary.Aborted, err = readWithLiveness(file, func(reader io.Reader) (bool, error) {
		readErr := readSessionRecords(reader, path, func(rec summaryRecord) {
			applyRecordToSummary(summary, rec)
			if visit != nil {
				visit(rec)
			}
		})
		return !summary.Aborted, readErr
	})
	if err != nil {
		return nil, err
	}
	summary.checkpoints = nil
	if summary.SessionID == "" {
		summary.SessionID = sessionID
	}
	return summary, nil
}

func walkSessionFile(path string, apply func(summaryRecord)) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open session %q: %w", path, err)
	}
	defer f.Close()

	return readSessionRecords(f, path, apply)
}

func readSessionRecords(source io.Reader, path string, apply func(summaryRecord)) error {
	reader := bufio.NewReader(source)
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 {
			var rec summaryRecord
			if err := json.Unmarshal(line, &rec); err == nil {
				apply(rec)
			}
		}
		if readErr == io.EOF {
			return nil
		}
		if readErr != nil {
			return fmt.Errorf("read session %q: %w", path, readErr)
		}
	}
}

func applyRecordToSummary(s *Summary, rec summaryRecord) {
	ts := parseRecordTime(rec.Timestamp)
	switch rec.Type {
	case "session_start":
		s.Analysis = rec.Analysis
		if rec.SessionID != "" {
			s.SessionID = rec.SessionID
		}
		if rec.Cwd != "" {
			s.RepoDir = rec.Cwd
		}
		s.GitBranch = rec.GitBranch
		s.Model = rec.Model
		s.ReviewMode = rec.ReviewMode
		s.DiffFrom = rec.DiffFrom
		s.DiffTo = rec.DiffTo
		s.DiffCommit = rec.DiffCommit
		s.ResumedFrom = rec.ResumedFrom
		if !ts.IsZero() {
			s.StartTime = ts
		}
	case "resume_lineage":
		// Unknown lineage schemas are ignored rather than half-read: a version
		// this build does not understand may not mean these fields at all.
		if rec.SchemaVersion != ResumeLineageSchemaVersion {
			return
		}
		s.ResumeLineage = &ResumeLineage{
			Type:           rec.Type,
			SchemaVersion:  rec.SchemaVersion,
			RunID:          rec.RunID,
			ParentRunID:    rec.ParentRunID,
			SourceProvider: rec.SourceProvider,
			SourceModel:    rec.SourceModel,
			TargetProvider: rec.TargetProvider,
			TargetModel:    rec.TargetModel,
		}
	case "review_item_done", "review_item_reused", "review_item_failed":
		item, _ := recordToItem(rec)
		if item.Fingerprint != "" {
			if s.checkpoints == nil {
				s.checkpoints = make(map[string]ItemDetail)
			}
			if previous, ok := s.checkpoints[item.Fingerprint]; ok {
				applyItemCounts(s, previous, -1)
			}
			s.checkpoints[item.Fingerprint] = item
		}
		applyItemCounts(s, item, 1)
	case "session_end":
		s.Aborted = false
		if rec.RunManifest != nil && rec.RunManifest.SchemaVersion == ManifestSchemaVersion {
			m := rec.RunManifest.cloned()
			s.RunManifest = &m
			s.SelectedFiles = len(m.Coverage.Selected)
			s.CompletedFiles = len(m.Coverage.Completed)
			s.ReusedFiles = len(m.Coverage.Reused)
			s.FailedFiles = len(m.Coverage.Failed)
			s.WaivedFiles = len(m.Coverage.Waived)
		} else {
			// A completed session without a known v1 manifest is legacy. Keep the
			// checkpoint-derived counts, but never infer a v1 complete state.
			s.Legacy = true
			if s.CompletedFiles == 0 && s.ReusedFiles == 0 && s.FailedFiles == 0 && len(rec.FilesReviewed) > 0 {
				s.CompletedFiles = len(rec.FilesReviewed)
			}
			s.SelectedFiles = s.CompletedFiles + s.ReusedFiles + s.FailedFiles
		}
		if !ts.IsZero() {
			s.EndTime = ts
		}
		if rec.DurationSeconds > 0 {
			s.Duration = time.Duration(rec.DurationSeconds * float64(time.Second))
		} else if !s.EndTime.IsZero() && !s.StartTime.IsZero() {
			s.Duration = s.EndTime.Sub(s.StartTime)
		}
		s.LLMFailures = rec.LLMFailures
	}
}

func applyItemCounts(s *Summary, item ItemDetail, delta int) {
	switch item.Type {
	case "done":
		s.CompletedFiles += delta
		s.TotalComments += delta * item.Comments
	case "reused":
		s.ReusedFiles += delta
		s.TotalComments += delta * item.Comments
	case "failed":
		s.FailedFiles += delta
	}
}

func recordToItem(rec summaryRecord) (ItemDetail, bool) {
	switch rec.Type {
	case "review_item_done", "review_item_reused", "review_item_failed":
	default:
		return ItemDetail{}, false
	}
	kind := strings.TrimPrefix(rec.Type, "review_item_")
	filePath := rec.FilePath
	if filePath == "" {
		filePath = rec.NewPath
	}
	return ItemDetail{
		Type:            kind,
		Timestamp:       parseRecordTime(rec.Timestamp),
		FilePath:        filePath,
		OldPath:         rec.OldPath,
		NewPath:         rec.NewPath,
		Fingerprint:     rec.Fingerprint,
		Comments:        countCommentsRaw(rec.Comments),
		SourceSessionID: rec.SourceSessionID,
		Error:           rec.Error,
	}, true
}

func countCommentsRaw(raw json.RawMessage) int {
	if len(raw) == 0 {
		return 0
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(raw, &arr); err != nil {
		return 0
	}
	return len(arr)
}

func parseRecordTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}
	return time.Time{}
}

// LoadSummaryAt reads one session summary from an exact file path.
//
// LoadSummary derives the path from a repository, which the global id search
// deliberately does not have: it found the file first and learns the repository
// from the record inside it. fallbackRepoDir is only used when the file carries
// no cwd of its own.
func LoadSummaryAt(path, sessionID, fallbackRepoDir string) (*Summary, error) {
	return loadSummaryFromFile(path, sessionID, fallbackRepoDir)
}
