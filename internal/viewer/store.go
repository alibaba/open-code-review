// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// Package viewer provides a read-only WebUI for browsing session records
// produced by open-code-review runs. It scans JSONL files under
// $HOME/.opencodereview/sessions/, parses them, and exposes structured data.
package viewer

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/alibaba/open-code-review/internal/ocrhome"
	"github.com/alibaba/open-code-review/internal/session"
)

// SessionsRoot returns the root directory where session JSONL files are stored.
func SessionsRoot() (string, error) {
	home, err := ocrhome.Dir()
	if err != nil {
		return "", fmt.Errorf("resolve OCR home: %w", err)
	}
	return filepath.Join(home, "sessions"), nil
}

// RepoInfo represents a discovered repository from the sessions directory.
type RepoInfo struct {
	EncodedPath  string // encoded directory name on disk
	SessionCount int
	LastModified time.Time
}

// DiscoverRepos walks the sessions root and returns one entry per subdirectory.
func DiscoverRepos(root string) ([]RepoInfo, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read sessions dir: %w", err)
	}

	var repos []RepoInfo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		repoDir := filepath.Join(root, e.Name())
		info := RepoInfo{EncodedPath: e.Name()}

		subEntries, err := os.ReadDir(repoDir)
		if err != nil {
			continue
		}
		for _, se := range subEntries {
			if strings.HasSuffix(se.Name(), ".jsonl") {
				info.SessionCount++
				if fi, err := se.Info(); err == nil {
					if fi.ModTime().After(info.LastModified) {
						info.LastModified = fi.ModTime()
					}
				}
			}
		}
		if info.SessionCount > 0 {
			repos = append(repos, info)
		}
	}

	sort.Slice(repos, func(i, j int) bool {
		return repos[i].LastModified.After(repos[j].LastModified)
	})
	return repos, nil
}

// SessionSummary is built from session_start and session_end records.
type SessionSummary struct {
	AnalysisEnabled bool
	SessionID       string
	Timestamp       time.Time
	CWD             string
	GitBranch       string
	Model           string
	ReviewMode      string
	DiffFrom        string
	DiffTo          string
	DiffCommit      string
	FilesReviewed   []string
	DurationSec     float64
	FileCount       int
	LLMFailures     int
	CommentCount    int
	Aborted         bool
	Running         bool
	Legacy          bool
	TerminalState   string
	SelectedCount   int
	CompletedCount  int
	ReusedCount     int
	FailedCount     int
	WaivedCount     int
	RunManifest     *session.RunManifest
}

// ListSessions returns lightweight summaries for all sessions in a repo subdir.
func ListSessions(root, encodedRepo string) ([]SessionSummary, error) {
	return listSessions(root, encodedRepo, true)
}

func listSessions(root, encodedRepo string, indexed bool) ([]SessionSummary, error) {
	repoDir := filepath.Join(root, encodedRepo)
	// Load before enumerating journals so a stale directory listing cannot
	// prune entries published by another reader after the scan began.
	var buffer *bufio.Reader
	var cache *session.SummaryIndex[SessionSummary]
	if indexed {
		// A listing parses journals serially. Reuse one JSONL buffer.
		buffer = bufio.NewReaderSize(nil, 64<<10)
		cache = session.ViewerIndex(repoDir, func(r io.Reader, id string, s *SessionSummary) (bool, error) {
			return readListingSummary(r, id, s, buffer)
		}, func(s *SessionSummary, running, aborted bool) { s.Running, s.Aborted = running, aborted })
	}
	entries, err := os.ReadDir(repoDir)
	if err != nil {
		return nil, fmt.Errorf("read repo dir: %w", err)
	}

	var summaries []SessionSummary
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		sessionID := strings.TrimSuffix(e.Name(), ".jsonl")
		path := filepath.Join(repoDir, e.Name())
		var s SessionSummary
		// Avoid sampling and snapshot writes for cheap, small journals.
		if cache != nil && largeJournal(e) {
			row, readErr := cache.Lookup(path, sessionID)
			if readErr != nil {
				continue
			}
			s = *row
		} else {
			s, err = peekSessionBuffered(path, buffer)
			if err != nil {
				continue // skip unreadable files
			}
		}
		summaries = append(summaries, s)
	}

	if cache != nil {
		cache.Save(repoDir)
	}
	// Timestamp alone is not a total order: two sessions can share one
	// (same second, or both zero for an aborted run before its first
	// timestamped record). sessions.html pairs row i with row i+1 as
	// "compare", so an order that reshuffles on ties makes that pairing
	// non-deterministic across renders. SessionID breaks the tie so the
	// order is deterministic across calls, not just stable within one sort.
	sort.Slice(summaries, func(i, j int) bool {
		if !summaries[i].Timestamp.Equal(summaries[j].Timestamp) {
			return summaries[i].Timestamp.After(summaries[j].Timestamp)
		}
		return summaries[i].SessionID > summaries[j].SessionID
	})
	return summaries, nil
}

func largeJournal(e os.DirEntry) bool {
	info, err := e.Info()
	return err == nil && info.Size() >= 64<<10
}

// peekSession checks record IDs without building the full conversation.
func peekSession(path string) (SessionSummary, error) {
	return peekSessionBuffered(path, nil)
}

func peekSessionBuffered(path string, buffer *bufio.Reader) (SessionSummary, error) {
	var summary SessionSummary
	var err error
	summary.Running, summary.Aborted, err = session.ReadWithLiveness(path, func(reader io.Reader) (bool, error) {
		id := strings.TrimSuffix(filepath.Base(path), ".jsonl")
		return readListingSummary(reader, id, &summary, buffer)
	})
	return summary, err
}

func readListingSummary(r io.Reader, id string, s *SessionSummary, buffer *bufio.Reader) (bool, error) {
	*s = SessionSummary{SessionID: id, Aborted: true}
	if buffer != nil {
		buffer.Reset(r)
		r = buffer
	}
	err := peekRecords(r, s)
	return !s.Aborted, err
}

func peekRecords(reader io.Reader, summary *SessionSummary) error {
	var endLine []byte
	err := readSessionRecords(reader, summary.SessionID, func(line []byte, header recordHeader) {
		endLine = nil
		switch header.Type {
		case "session_end":
			endLine = line
		case "session_start":
			var rec map[string]any
			if json.Unmarshal(line, &rec) == nil {
				applySessionStart(summary, rec)
			}
		case "review_item_done", "review_item_reused":
			var rec struct{ Comments []json.RawMessage }
			if json.Unmarshal(line, &rec) == nil {
				summary.CommentCount += len(rec.Comments)
			}
		}
	})
	if err != nil {
		return err
	}
	if endLine != nil {
		var rec map[string]any
		if json.Unmarshal(endLine, &rec) == nil {
			applySessionEnd(summary, rec)
		}
	}
	return nil
}

type recordHeader struct {
	Type      string
	SessionID string `json:"sessionId"`
	FilePath  string
	TaskType  TaskType
	RequestNo int `json:"request_no"`
}

// A nil visitor checks the record IDs without collecting any report content.
func readSessionRecords(reader io.Reader, sessionID string, visit func([]byte, recordHeader)) error {
	return readJSONLLines(reader, func(line []byte) error {
		var header recordHeader
		err := json.Unmarshal(line, &header)
		if header.SessionID != "" && header.SessionID != sessionID {
			return fmt.Errorf("%w: %s", session.ErrSessionNotFound, sessionID)
		}
		// A malformed tail after session_end must prevent caching the journal.
		if err != nil {
			header = recordHeader{}
		}
		if visit != nil {
			visit(line, header)
		}
		return nil
	})
}

// readJSONLLines visits each physical JSONL record without bufio.Scanner's
// fixed token ceiling. session_end embeds the complete run manifest and can
// legitimately exceed the former 10 MiB scanner limit on very large reviews.
// Each record owns its buffer, so visit may retain it after returning.
func readJSONLLines(r io.Reader, visit func([]byte) error) error {
	reader := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil && err != io.EOF {
			// A non-EOF error may leave a partial record in line.
			return err
		}
		if len(line) > 0 {
			if visitErr := visit(line); visitErr != nil {
				return visitErr
			}
		}
		if err == io.EOF {
			return nil
		}
	}
}

// ReviewComment represents a single code review finding from a session.
type ReviewComment struct {
	FilePath       string
	Content        string
	SuggestionCode string
	ExistingCode   string
	StartLine      int
	EndLine        int
	Category       string // bug, security, performance, maintainability, test, style, documentation, other
	Severity       string // critical, high, medium, low
	MarkID         string `json:"-"`
}

// ViewSession holds fully parsed records for one session.
type ViewSession struct {
	Summary      SessionSummary
	TokenUsage   TokenUsageSummary
	requests     []*TaskCard
	Files        []*FileGroup     // ordered by file path
	SessionTasks []*FileGroup     // session-level tasks (grouping, etc.) separated from file-level
	Comments     []*ReviewComment // review findings from review_item_done/reused records
}

// TokenUsageSummary aggregates token counts across the session.
type TokenUsageSummary struct {
	TotalPromptTokens     int
	TotalCompletionTokens int
	TotalCacheReadTokens  int
	TotalCacheWriteTokens int
	RequestCount          int
	FileTokenBreakdown    []FileTokenUsage
}

// FileTokenUsage tracks token totals for a single file within a session.
type FileTokenUsage struct {
	FilePath         string
	PromptTokens     int
	CompletionTokens int
	CacheReadTokens  int
	CacheWriteTokens int
}

// FileGroup aggregates records for a single file.
type FileGroup struct {
	FilePath string
	Tasks    map[TaskType][]*TaskCard
}

// TaskType mirrors session.TaskType.
type TaskType string

const (
	PlanTask              TaskType = "plan_task"
	MainTask              TaskType = "main_task"
	MemoryCompressionTask TaskType = "memory_compression_task"
	ReLocationTask        TaskType = "re_location_task"
	GroupingTask          TaskType = "grouping_task"
)

var sessionLevelPaths = map[string]bool{
	"__grouping__": true,
}

func isSessionLevelPath(fp string) bool {
	return sessionLevelPaths[fp]
}

// TaskCard links an LLM request with its response and tool calls.
type TaskCard struct {
	TaskType         TaskType
	RequestMessages  any // preserved for display
	RequestNo        int
	ResponseContent  string
	ReasoningContent string // the model's reasoning/thinking text for this turn, if the provider exposed any
	ToolCalls        []ToolCallInfo
	DurationMs       int64
	Error            string
	Model            string
	PromptTokens     int
	CompletionTokens int
	CacheReadTokens  int
	CacheWriteTokens int
}

// ToolCallInfo summarizes a single tool call.
type ToolCallInfo struct {
	Name       string
	Arguments  string
	Result     string
	Ok         bool
	DurationMs int64
}

// GroupingFileRef is one file inside a grouping group, resolved from the integer
// index the model returned back to its path. Resolved is false when the index
// named no file in the request's list — rendered as "#<idx>" so an auditor sees
// the anomaly rather than a silently dropped entry.
type GroupingFileRef struct {
	Index    int
	Path     string
	Resolved bool
}

// GroupingGroupView is one semantic group as shown in the viewer: the model's
// label plus its files resolved back to paths. It represents the grouping LLM
// call's *proposed* partition — the record this card holds.
type GroupingGroupView struct {
	Label string
	Files []GroupingFileRef
}

// groupingFileListRe matches one line of the numbered file list buildFileList
// emits into the grouping request, e.g. "[0] MODIFIED   internal/x.go (+12/-3)".
// Anchor the path at the line counts, not the end of the line: paths may
// contain spaces and formatDiffEntry may append a mode change.
var groupingFileListRe = regexp.MustCompile(`(?m)^\[(\d+)\][ \t]+\S+[ \t]+(.+?)[ \t]+\(\+\d+/-\d+\)(?: \[mode: [0-7]{6} -> [0-7]{6}\])?[ \t]*\r?$`)

// buildGroupingIndex scans the grouping request messages for the numbered file
// list and returns an index→path map. reqMessages is the raw JSONL value
// (a []any of map[string]any with a string "content"). Returns nil if nothing
// parses, which makes groupingView fall back to the raw response text.
func buildGroupingIndex(reqMessages any) map[int]string {
	msgs, ok := reqMessages.([]any)
	if !ok {
		return nil
	}
	index := make(map[int]string)
	for _, m := range msgs {
		mm, ok := m.(map[string]any)
		if !ok {
			continue
		}
		// Examples in custom system prompts must not override the actual file list.
		if role, _ := mm["role"].(string); role != "user" {
			continue
		}
		content, ok := mm["content"].(string)
		if !ok {
			continue
		}
		for _, match := range groupingFileListRe.FindAllStringSubmatch(content, -1) {
			idx, err := strconv.Atoi(match[1])
			if err != nil {
				continue
			}
			index[idx] = match[2]
		}
	}
	if len(index) == 0 {
		return nil
	}
	return index
}

// groupingResponseView mirrors one element of the grouping LLM response (label
// plus integer file indices) as the viewer consumes it.
type groupingResponseView struct {
	Label string `json:"label"`
	Files []int  `json:"files"`
}

// parseGroupingGroups reads historical sessions recorded before tool submission.
func parseGroupingGroups(content string) (groups []groupingResponseView, ok bool) {
	content = strings.TrimSpace(content)
	if strings.HasPrefix(content, "```") {
		lines := strings.Split(content, "\n")
		if len(lines) >= 2 {
			lines = lines[1:]
		}
		if len(lines) > 0 && strings.HasPrefix(strings.TrimSpace(lines[len(lines)-1]), "```") {
			lines = lines[:len(lines)-1]
		}
		content = strings.Join(lines, "\n")
	}
	if err := json.Unmarshal([]byte(content), &groups); err != nil {
		return nil, false
	}
	return groups, true
}

// groupingView resolves a grouping task card into a path-labelled view of the
// model's proposed groups, or nil when either side is missing/unparseable (the
// template then falls back to the raw response text).
func groupingView(card *TaskCard) []GroupingGroupView {
	if card == nil {
		return nil
	}
	var groups []groupingResponseView
	switch {
	case len(card.ToolCalls) == 0:
		groups, _ = parseGroupingGroups(card.ResponseContent)
	case len(card.ToolCalls) == 1 && card.ToolCalls[0].Name == "submit_review_groups":
		var submission struct {
			Groups []groupingResponseView `json:"groups"`
		}
		if json.Unmarshal([]byte(card.ToolCalls[0].Arguments), &submission) != nil {
			return nil
		}
		groups = submission.Groups
	}
	if len(groups) == 0 {
		return nil
	}
	index := buildGroupingIndex(card.RequestMessages)
	if index == nil {
		return nil
	}
	views := make([]GroupingGroupView, 0, len(groups))
	anyResolved := false
	for _, g := range groups {
		gv := GroupingGroupView{Label: g.Label, Files: make([]GroupingFileRef, 0, len(g.Files))}
		for _, idx := range g.Files {
			path, resolved := index[idx]
			anyResolved = anyResolved || resolved
			gv.Files = append(gv.Files, GroupingFileRef{Index: idx, Path: path, Resolved: resolved})
		}
		views = append(views, gv)
	}
	// The request list matched the regex (index != nil) yet not one referenced
	// index resolved: the list format has drifted from what the response indexes
	// into. Rendering every file as "#idx" would be more misleading than the raw
	// response, so fall back to it.
	if !anyResolved {
		return nil
	}
	return views
}

// safeSegment validates that s is safe to use as a single path component and
// returns it unchanged. Every caller must join the returned value, not its
// own copy of s: a validate-then-use-the-original-variable shape leaves the
// join sourced from the untrusted argument, which static path-injection
// analysis (this codebase's CodeQL scan included) cannot tell apart from a
// join with no check at all. Returning the checked value is what makes the
// join provably downstream of the check.
func safeSegment(s string) (string, error) {
	if s == "" || strings.Contains(s, "..") || strings.ContainsAny(s, `/\`) {
		return "", fmt.Errorf("invalid path segment: %q", s)
	}
	return s, nil
}

// LoadSession fully parses a JSONL file into a ViewSession.
func LoadSession(root, encodedRepo, sessionID string) (*ViewSession, error) {
	encodedRepo, err := safeSegment(encodedRepo)
	if err != nil {
		return nil, err
	}
	sessionID, err = safeSegment(sessionID)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(root, encodedRepo, sessionID+".jsonl")
	var vs *ViewSession
	running, aborted, err := session.ReadWithLiveness(path, func(reader io.Reader) (bool, error) {
		var readErr error
		vs, readErr = readSession(reader, sessionID)
		if readErr != nil {
			return false, readErr
		}
		return !vs.Summary.Aborted, nil
	})
	if err != nil {
		return nil, err
	}
	vs.Summary.Running, vs.Summary.Aborted = running, aborted
	return vs, nil
}

func readSession(reader io.Reader, sessionID string) (*ViewSession, error) {
	vs := &ViewSession{Files: make([]*FileGroup, 0)}
	vs.Summary.Aborted = true
	fileIndex := make(map[string]*FileGroup)
	markOccurrences := make(map[string]int)
	type requestKey struct {
		file string
		task TaskType
		no   int
	}
	pending := make(map[requestKey]*TaskCard)
	// A later numbered result can displace a provisional legacy match.
	legacy := make(map[*TaskCard][]*TaskCard)
	matchLegacy := func(key requestKey, cards []*TaskCard) *TaskCard {
		for i, card := range slices.Backward(cards) {
			key.no = card.RequestNo
			if _, matched := legacy[card]; !matched && pending[key] == card {
				// Only earlier requests can take this result if it is displaced.
				legacy[card] = cards[:i]
				return card
			}
		}
		return nil
	}

	readErr := readSessionRecords(reader, sessionID, func(line []byte, header recordHeader) {
		if header.Type == "" {
			return
		}
		if header.Type == "llm_request" {
			card := &TaskCard{TaskType: header.TaskType, RequestNo: header.RequestNo}
			if header.TaskType == GroupingTask {
				var request struct{ Messages any }
				if json.Unmarshal(line, &request) == nil {
					card.RequestMessages = request.Messages
				}
			}
			group := fileIndex[header.FilePath]
			if group == nil {
				group = &FileGroup{FilePath: header.FilePath, Tasks: make(map[TaskType][]*TaskCard)}
				fileIndex[header.FilePath] = group
				vs.Files = append(vs.Files, group)
			}
			group.Tasks[header.TaskType] = append(group.Tasks[header.TaskType], card)
			vs.requests = append(vs.requests, card)
			pending[requestKey{header.FilePath, header.TaskType, header.RequestNo}] = card
			return
		}
		var rec map[string]any
		if err := json.Unmarshal(line, &rec); err != nil {
			return // skip malformed lines
		}
		switch header.Type {
		case "session_start":
			applySessionStart(&vs.Summary, rec)

		case "llm_response", "llm_error":
			errText, _ := rec["error"].(string)
			if header.Type == "llm_error" && strings.TrimSpace(errText) == "" {
				return
			}
			key := requestKey{header.FilePath, header.TaskType, header.RequestNo}
			card := pending[key]
			if _, numbered := rec["request_no"]; !numbered {
				group := fileIndex[key.file]
				if group == nil {
					return
				}
				card = matchLegacy(key, group.Tasks[key.task])
				if card == nil {
					return
				}
			} else {
				if key.no <= 0 || card == nil {
					return
				}
				delete(pending, key)
				if earlier, matched := legacy[card]; matched {
					delete(legacy, card)
					if prev := matchLegacy(key, earlier); prev != nil {
						no, messages := prev.RequestNo, prev.RequestMessages
						*prev = *card
						prev.RequestNo, prev.RequestMessages = no, messages
					}
					*card = TaskCard{TaskType: card.TaskType, RequestNo: card.RequestNo, RequestMessages: card.RequestMessages}
				}
			}
			card.Error = errText
			if d, ok := rec["duration_ms"].(float64); ok {
				card.DurationMs = int64(d)
			}
			if header.Type == "llm_error" {
				return
			}
			card.ResponseContent, _ = rec["content"].(string)
			card.ReasoningContent, _ = rec["reasoning_content"].(string)
			card.Model, _ = rec["model"].(string)
			if usage, ok := rec["usage"].(map[string]any); ok {
				if v, ok := usage["prompt_tokens"].(float64); ok {
					card.PromptTokens = int(v)
				}
				if v, ok := usage["completion_tokens"].(float64); ok {
					card.CompletionTokens = int(v)
				}
				if v, ok := usage["cache_read_tokens"].(float64); ok {
					card.CacheReadTokens = int(v)
				}
				if v, ok := usage["cache_write_tokens"].(float64); ok {
					card.CacheWriteTokens = int(v)
				}
			}

			if tcs, ok := rec["tool_calls"].([]any); ok {
				for _, tc := range tcs {
					if tm, ok := tc.(map[string]any); ok {
						name, _ := tm["name"].(string)
						args, _ := tm["arguments"].(string)
						info := ToolCallInfo{Name: name, Arguments: args}
						if name == "task_done" {
							info.Ok = taskDoneSucceeded(args)
						} else if card.TaskType == GroupingTask && name == "submit_review_groups" {
							info.Ok = true
						} else if name == "report_incorrect_comments" || name == "approve_all_comments" {
							info.Ok = true
						}
						card.ToolCalls = append(card.ToolCalls, info)
					}
				}
			}

		case "tool_call":
			toolName, _ := rec["tool_name"].(string)
			result, _ := rec["result"].(string)
			okVal := true
			if b, hasOk := rec["ok"].(bool); hasOk {
				okVal = b
			}
			fp, _ := rec["filePath"].(string)
			tt, _ := rec["taskType"].(string)
			durationMs := int64(0)
			if d, ok2 := rec["duration_ms"].(float64); ok2 {
				durationMs = int64(d)
			}

			fg := fileIndex[fp]
			if fg != nil {
				cards := fg.Tasks[TaskType(tt)]
				if len(cards) > 0 {
					card := cards[len(cards)-1]
					for ti := range card.ToolCalls {
						// Older session records omitted tool_name, so retain
						// positional matching only for those records.
						if (toolName == "" || card.ToolCalls[ti].Name == toolName) &&
							card.ToolCalls[ti].Result == "" && !card.ToolCalls[ti].Ok {
							card.ToolCalls[ti].Result = result
							card.ToolCalls[ti].Ok = okVal
							card.ToolCalls[ti].DurationMs = durationMs
							break
						}
					}
				}
			}

		case "review_item_done", "review_item_reused":
			fp, _ := rec["filePath"].(string)
			recUUID, _ := rec["uuid"].(string)
			if comments, ok := rec["comments"].([]any); ok {
				for ci, c := range comments {
					cm, ok := c.(map[string]any)
					if !ok {
						continue
					}
					rc := &ReviewComment{FilePath: fp}
					if v, ok := cm["path"].(string); ok && v != "" {
						rc.FilePath = v
					}
					if v, ok := cm["content"].(string); ok {
						rc.Content = v
					}
					if v, ok := cm["suggestion_code"].(string); ok {
						rc.SuggestionCode = v
					}
					if v, ok := cm["existing_code"].(string); ok {
						rc.ExistingCode = v
					}
					if v, ok := cm["start_line"].(float64); ok {
						rc.StartLine = int(v)
					}
					if v, ok := cm["end_line"].(float64); ok {
						rc.EndLine = int(v)
					}
					if v, ok := cm["category"].(string); ok {
						rc.Category = v
					}
					if v, ok := cm["severity"].(string); ok {
						rc.Severity = v
					}
					rc.MarkID = commentMarkID(recUUID, ci, rc, markOccurrences)
					vs.Comments = append(vs.Comments, rc)
				}
			}

		case "session_end":
			applySessionEnd(&vs.Summary, rec)
		}
	})
	if readErr != nil {
		return nil, readErr
	}

	// Aggregate token usage across all task cards
	fileBreakdown := make([]FileTokenUsage, 0, len(vs.Files))
	for _, fg := range vs.Files {
		ft := FileTokenUsage{FilePath: fg.FilePath}
		for _, cards := range fg.Tasks {
			for _, c := range cards {
				vs.TokenUsage.TotalPromptTokens += c.PromptTokens
				vs.TokenUsage.TotalCompletionTokens += c.CompletionTokens
				vs.TokenUsage.TotalCacheReadTokens += c.CacheReadTokens
				vs.TokenUsage.TotalCacheWriteTokens += c.CacheWriteTokens
				if c.ResponseContent != "" || c.PromptTokens > 0 {
					vs.TokenUsage.RequestCount++
				}
				ft.PromptTokens += c.PromptTokens
				ft.CompletionTokens += c.CompletionTokens
				ft.CacheReadTokens += c.CacheReadTokens
				ft.CacheWriteTokens += c.CacheWriteTokens
			}
		}
		fileBreakdown = append(fileBreakdown, ft)
	}
	sort.Slice(fileBreakdown, func(i, j int) bool {
		return fileBreakdown[i].PromptTokens+fileBreakdown[i].CompletionTokens > fileBreakdown[j].PromptTokens+fileBreakdown[j].CompletionTokens
	})
	vs.TokenUsage.FileTokenBreakdown = fileBreakdown

	// Separate session-level virtual paths from real file paths.
	realFiles := make([]*FileGroup, 0, len(vs.Files))
	for _, fg := range vs.Files {
		if isSessionLevelPath(fg.FilePath) {
			vs.SessionTasks = append(vs.SessionTasks, fg)
		} else {
			realFiles = append(realFiles, fg)
		}
	}
	vs.Files = realFiles

	sort.Slice(vs.Files, func(i, j int) bool {
		return vs.Files[i].FilePath < vs.Files[j].FilePath
	})

	vs.Summary.SessionID = sessionID
	vs.Summary.CommentCount = len(vs.Comments)
	return vs, nil
}

// commentMarkID returns a stable identity for one comment within an immutable
// session file. Records carry a top-level uuid: uuid#commentIndex is exact,
// collision-free, and identical on every reload. Legacy records without a
// uuid fall back to a sha256 over every comment field plus an occurrence
// counter, so exact duplicate comments still get distinct identities.
func commentMarkID(recordUUID string, commentIndex int, rc *ReviewComment, occurrences map[string]int) string {
	if recordUUID != "" {
		return fmt.Sprintf("%s#%d", recordUUID, commentIndex)
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%d\x00%d\x00%s\x00%s",
		rc.FilePath, rc.Content, rc.SuggestionCode, rc.ExistingCode,
		rc.StartLine, rc.EndLine, rc.Category, rc.Severity)))
	key := hex.EncodeToString(sum[:])
	n := occurrences[key]
	occurrences[key] = n + 1
	return fmt.Sprintf("%s#%d", key, n)
}

func applySessionStart(summary *SessionSummary, rec map[string]any) {
	ts, _ := rec["timestamp"].(string)
	summary.Timestamp, _ = time.Parse(time.RFC3339, ts)
	summary.CWD, _ = rec["cwd"].(string)
	summary.GitBranch, _ = rec["gitBranch"].(string)
	summary.Model, _ = rec["model"].(string)
	summary.ReviewMode, _ = rec["reviewMode"].(string)
	summary.DiffFrom, _ = rec["diffFrom"].(string)
	summary.DiffTo, _ = rec["diffTo"].(string)
	summary.DiffCommit, _ = rec["diffCommit"].(string)
	options, _ := rec["analysis"].(map[string]any)
	summary.AnalysisEnabled, _ = options["enabled"].(bool)
}

func applySessionEnd(summary *SessionSummary, rec map[string]any) {
	summary.Aborted = false
	if dur, ok := rec["duration_seconds"].(float64); ok {
		summary.DurationSec = dur
	}
	if files, ok := rec["files_reviewed"].([]any); ok {
		summary.FilesReviewed = make([]string, 0, len(files))
		for _, fv := range files {
			if s, ok := fv.(string); ok {
				summary.FilesReviewed = append(summary.FilesReviewed, s)
			}
		}
	}
	if f, ok := rec["llm_failures"].(float64); ok {
		summary.LLMFailures = int(f)
	}

	if raw, ok := rec["run_manifest"]; ok {
		data, err := json.Marshal(raw)
		if err == nil {
			var manifest session.RunManifest
			if err := json.Unmarshal(data, &manifest); err == nil && manifest.SchemaVersion == session.ManifestSchemaVersion {
				summary.RunManifest = &manifest
				summary.TerminalState = string(manifest.TerminalState)
				summary.FilesReviewed = filesReviewedFromSelected(manifest.Coverage.Selected)
				summary.SelectedCount = len(manifest.Coverage.Selected)
				summary.CompletedCount = len(manifest.Coverage.Completed)
				summary.ReusedCount = len(manifest.Coverage.Reused)
				summary.FailedCount = len(manifest.Coverage.Failed)
				summary.WaivedCount = len(manifest.Coverage.Waived)
				summary.FileCount = summary.SelectedCount
			}
		}
	}
	if summary.RunManifest == nil {
		summary.Legacy = true
		summary.FileCount = len(summary.FilesReviewed)
	}
}

func filesReviewedFromSelected(selected []session.CoverageItem) []string {
	files := make([]string, 0, len(selected))
	for _, item := range selected {
		files = append(files, item.Path)
	}
	return files
}

func taskDoneSucceeded(arguments string) bool {
	var args map[string]any
	if err := json.Unmarshal([]byte(arguments), &args); err != nil {
		return false
	}
	state, hasState := args["state"]
	if !hasState {
		return true
	}
	stateString, ok := state.(string)
	return ok && stateString == "DONE"
}
