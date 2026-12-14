// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// Package viewer provides a read-only WebUI for browsing session records
// produced by open-code-review runs. It scans JSONL files under
// $HOME/.opencodereview/sessions/, parses them, and exposes structured data.
package viewer

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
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
	repoDir := filepath.Join(root, encodedRepo)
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
		s, err := peekSession(filepath.Join(repoDir, e.Name()))
		if err != nil {
			continue // skip unreadable files
		}
		s.SessionID = sessionID
		summaries = append(summaries, s)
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

// peekSession reads the first record, all review_item records (for comment
// count), and the last record of a JSONL file.
func peekSession(path string) (SessionSummary, error) {
	summary := SessionSummary{Aborted: true}
	var err error
	summary.Running, summary.Aborted, err = session.ReadWithLiveness(path, func(reader io.Reader) (bool, error) {
		readErr := peekRecords(reader, &summary)
		return !summary.Aborted, readErr
	})
	return summary, err
}

func peekRecords(reader io.Reader, summary *SessionSummary) error {
	var lastLine []byte
	readErr := readJSONLLines(reader, func(line []byte) {
		lastLine = line

		if summary.Timestamp.IsZero() {
			var rec map[string]any
			if err := json.Unmarshal(line, &rec); err != nil {
				return
			}
			applySessionStart(summary, rec)
			return
		}

		// Count comments from review_item_done/reused records
		if len(line) > 0 && (bytes.Contains(line, []byte(`"review_item_done"`)) || bytes.Contains(line, []byte(`"review_item_reused"`))) {
			var rec map[string]any
			if err := json.Unmarshal(line, &rec); err == nil {
				if comments, ok := rec["comments"].([]any); ok {
					summary.CommentCount += len(comments)
				}
			}
		}
	})

	if len(lastLine) > 0 {
		var rec map[string]any
		if err := json.Unmarshal(lastLine, &rec); err == nil {
			if typ, _ := rec["type"].(string); typ == "session_end" {
				applySessionEnd(summary, rec)
			}
		}
	}
	return readErr
}

// readJSONLLines visits each physical JSONL record without bufio.Scanner's
// fixed token ceiling. session_end embeds the complete run manifest and can
// legitimately exceed the former 10 MiB scanner limit on very large reviews.
// Each record owns its buffer, so visit may retain it after returning.
func readJSONLLines(r io.Reader, visit func([]byte)) error {
	reader := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		switch err {
		case nil:
			visit(line)
			continue
		case io.EOF:
			if len(line) > 0 {
				visit(line)
			}
			return nil
		default:
			// ReadBytes may return partial data together with a non-EOF error.
			// Discard it rather than presenting a corrupt fragment as a JSONL
			// record to callers.
			return err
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
	FailedFiles  []*FailedFile    // files whose review failed, in first-failure order
}

// FailedFile is one file whose review failed. For sessions with a v1 run
// manifest the failed set comes from manifest coverage — the single source of
// truth Finalize sweeps undecided items into — with error text and timestamps
// attached from the replayed review_item_failed records. Legacy and scan
// sessions have no manifest; their list is built from record replay, where a
// later review_item_done/reused for the same fingerprint supersedes the
// failure, mirroring the resume index: a failure there retracts the file's
// checkpoint and a success restores it, so the final list is the set of files
// a resumed run would have to review again.
type FailedFile struct {
	FilePath    string
	Fingerprint string
	Error       string
	Timestamp   time.Time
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
// call's *proposed* partition — the record this card holds. The final partition
// the reviewer actually used can differ, because enforceMaxFilesPerGroup and
// enforceGroupTokenBudget may re-split it afterwards; that is not part of this
// record (it surfaces only in the CLI `--format json` "groups" field).
type GroupingGroupView struct {
	Label string
	Files []GroupingFileRef
}

// groupingFileListRe matches one line of the numbered file list buildFileList
// emits into the grouping request, e.g. "[0] MODIFIED   internal/x.go (+12/-3)".
// It couples the viewer to buildFileList's "[%d] " prefix + formatDiffEntry's
// "STATUS   path (+N/-M)" shape (internal/agent/grouping.go, agent/agent.go);
// TestBuildGroupingIndex guards that coupling. The trailing "(+N/-M)" anchors
// the path capture so a path with spaces still resolves.
var groupingFileListRe = regexp.MustCompile(`(?m)^\[(\d+)\]\s+\S+\s+(.+?)\s+\(\+\d+/-\d+\)\s*$`)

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
		// Only the user message carries the actual file list. Scanning the system
		// prompt too would let its worked example (grouping_task_system.md's
		// "[0] MODIFIED path ...") — which users can reword onto its own line —
		// seed a bogus index→path entry that silently mislabels an out-of-range
		// index instead of showing it as "#idx".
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

// parseGroupingGroups parses the grouping LLM response into label + integer
// indices. It mirrors parseGroupingResponse's one-shot Unmarshal and
// markdown-fence stripping. ok is false when the content is not the index-shaped
// JSON — a parse failure, or (notably) a session recorded before the index
// switch whose "files" held path strings; the caller then keeps showing the raw
// response, which for those older sessions is already the readable path form.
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
	groups, ok := parseGroupingGroups(card.ResponseContent)
	if !ok {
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
		return !vs.Summary.Aborted, readErr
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
	var failedRecords []*FailedFile // first-failure order; a re-failure updates in place
	failedByFP := make(map[string]*FailedFile)
	superseded := make(map[*FailedFile]bool)

	readErr := readJSONLLines(reader, func(line []byte) {
		var header struct {
			Type      string
			FilePath  string
			TaskType  TaskType
			RequestNo int `json:"request_no"`
		}
		if json.Unmarshal(line, &header) != nil {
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
			return
		}
		var rec map[string]any
		if err := json.Unmarshal(line, &rec); err != nil {
			return // skip malformed lines
		}
		switch header.Type {
		case "session_start":
			applySessionStart(&vs.Summary, rec)

		case "llm_response":
			fp, _ := rec["filePath"].(string)
			content, _ := rec["content"].(string)
			reasoning, _ := rec["reasoning_content"].(string)
			durationMs := int64(0)
			if d, ok := rec["duration_ms"].(float64); ok {
				durationMs = int64(d)
			}
			model, _ := rec["model"].(string)
			errStr, _ := rec["error"].(string)

			promptTok := 0
			completionTok := 0
			cacheReadTok := 0
			cacheWriteTok := 0
			if usage, ok := rec["usage"].(map[string]any); ok {
				if v, ok := usage["prompt_tokens"].(float64); ok {
					promptTok = int(v)
				}
				if v, ok := usage["completion_tokens"].(float64); ok {
					completionTok = int(v)
				}
				if v, ok := usage["cache_read_tokens"].(float64); ok {
					cacheReadTok = int(v)
				}
				if v, ok := usage["cache_write_tokens"].(float64); ok {
					cacheWriteTok = int(v)
				}
			}

			tt, _ := rec["taskType"].(string)
			fg := fileIndex[fp]
			if fg != nil {
				cards := fg.Tasks[TaskType(tt)]
				if len(cards) > 0 && cards[len(cards)-1].ResponseContent == "" {
					card := cards[len(cards)-1]
					card.ResponseContent = content
					card.ReasoningContent = reasoning
					card.DurationMs = durationMs
					card.Model = model
					card.Error = errStr
					card.PromptTokens = promptTok
					card.CompletionTokens = completionTok
					card.CacheReadTokens = cacheReadTok
					card.CacheWriteTokens = cacheWriteTok
				}
			}

			// Also attach tool_calls to the same card
			if tcs, ok := rec["tool_calls"].([]any); ok && fg != nil {
				tt, _ := rec["taskType"].(string)
				cards := fg.Tasks[TaskType(tt)]
				if len(cards) > 0 {
					card := cards[len(cards)-1]
					for _, tc := range tcs {
						if tm, ok := tc.(map[string]any); ok {
							name, _ := tm["name"].(string)
							args, _ := tm["arguments"].(string)
							info := ToolCallInfo{Name: name, Arguments: args}
							if name == "task_done" {
								info.Ok = taskDoneSucceeded(args)
							} else if name == "report_incorrect_comments" || name == "approve_all_comments" {
								info.Ok = true
							}
							card.ToolCalls = append(card.ToolCalls, info)
						}
					}
				}
			}

		case "llm_error":
			fp, _ := rec["filePath"].(string)
			tt, _ := rec["taskType"].(string)
			errStr, _ := rec["error"].(string)
			durationMs := int64(0)
			if d, ok := rec["duration_ms"].(float64); ok {
				durationMs = int64(d)
			}

			fg := fileIndex[fp]
			if fg != nil {
				cards := fg.Tasks[TaskType(tt)]
				if len(cards) > 0 && cards[len(cards)-1].Error == "" {
					card := cards[len(cards)-1]
					card.Error = errStr
					card.DurationMs = durationMs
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
			// A success after a failure for the same fingerprint supersedes it:
			// the file is no longer among the ones a resumed run must redo. The
			// dropped entry is flagged and filtered after the walk, so a
			// retry-heavy session stays linear in the number of records.
			if fpKey, ok := rec["fingerprint"].(string); ok && fpKey != "" {
				if entry, ok := failedByFP[fpKey]; ok {
					superseded[entry] = true
					delete(failedByFP, fpKey)
				}
			}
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

		case "review_item_failed":
			filePath, _ := rec["filePath"].(string)
			if filePath == "" {
				filePath, _ = rec["newPath"].(string)
			}
			fingerprint, _ := rec["fingerprint"].(string)
			errMsg, _ := rec["error"].(string)
			var ts time.Time
			if s, ok := rec["timestamp"].(string); ok && s != "" {
				ts, _ = time.Parse(time.RFC3339, s)
			}
			entry := &FailedFile{FilePath: filePath, Fingerprint: fingerprint, Error: errMsg, Timestamp: ts}
			if fingerprint != "" {
				// A retry of the same file replaces its entry: one line per
				// file, carrying the latest attempt's error.
				if prev, ok := failedByFP[fingerprint]; ok {
					*prev = *entry
				} else {
					failedByFP[fingerprint] = entry
					failedRecords = append(failedRecords, entry)
				}
			} else {
				// No fingerprint to match a later done/reused against, so the
				// failure stays listed as recorded.
				failedRecords = append(failedRecords, entry)
			}

		case "session_end":
			applySessionEnd(&vs.Summary, rec)
		}
	})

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
	vs.FailedFiles = resolveFailedFiles(vs.Summary.RunManifest, failedRecords, superseded)
	return vs, readErr
}

// resolveFailedFiles picks the failed-file list's source of truth. A session
// with a v1 run manifest defers to manifest coverage: Finalize sweeps any
// still-undecided selected item into failed, and a group that stopped short
// can mark files failed without writing a checkpoint record, so record replay
// alone underreports exactly the partial runs users inspect. The replayed
// records then only contribute error text and timestamps. Legacy and scan
// sessions have no manifest; their list is the supersession-filtered replay.
func resolveFailedFiles(manifest *session.RunManifest, records []*FailedFile, superseded map[*FailedFile]bool) []*FailedFile {
	if manifest == nil {
		out := make([]*FailedFile, 0, len(records))
		for _, entry := range records {
			if !superseded[entry] {
				out = append(out, entry)
			}
		}
		return out
	}
	if len(manifest.Coverage.Failed) == 0 {
		return nil
	}
	// Latest replayed record per fingerprint and per path, in record order.
	latestByFP := make(map[string]*FailedFile, len(records))
	latestByPath := make(map[string]*FailedFile, len(records))
	for _, entry := range records {
		if entry.Fingerprint != "" {
			latestByFP[entry.Fingerprint] = entry
		}
		latestByPath[entry.FilePath] = entry
	}
	out := make([]*FailedFile, 0, len(manifest.Coverage.Failed))
	for _, item := range manifest.Coverage.Failed {
		path := item.Path
		if path == "" {
			path = item.OldPath
		}
		entry := &FailedFile{FilePath: path, Fingerprint: item.Fingerprint, Error: item.Reason}
		rec := latestByFP[item.Fingerprint]
		if rec == nil {
			rec = latestByPath[path]
		}
		if rec != nil {
			if rec.Error != "" {
				entry.Error = rec.Error
			}
			entry.Timestamp = rec.Timestamp
		}
		out = append(out, entry)
	}
	return out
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
