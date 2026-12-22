// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/ocrhome"
)

var sessionSubDir = "sessions"

// jsonlWriter streams session records to a JSONL file under
// $HOME/.opencodereview/sessions/<encoded-repo-path>/<session-id>.jsonl.
// It is safe for concurrent use by multiple goroutines.
type jsonlWriter struct {
	mu              sync.Mutex
	sessionID       string
	repoDir         string
	gitBranch       string
	model           string
	llmSource       string
	reviewMode      string
	diffFrom        string
	diffTo          string
	diffCommit      string
	scanPaths       []string
	resumedFrom     string
	analysisEnabled bool
	isTrace         bool
	file            *os.File
	lockFile        *os.File
	writer          *bufio.Writer
	lastUUID        string // tracks chain of records via parentUuid
	writtenBlobs    map[string]bool
}

// newJSONLWriter creates and opens a new JSONL writer for the given session.
func newJSONLWriter(sessionID, repoDir, gitBranch, model string, opts SessionOptions) (*jsonlWriter, error) {
	jw := &jsonlWriter{
		sessionID:       sessionID,
		repoDir:         repoDir,
		gitBranch:       gitBranch,
		model:           model,
		llmSource:       opts.LLMSource,
		reviewMode:      opts.ReviewMode,
		diffFrom:        opts.DiffFrom,
		diffTo:          opts.DiffTo,
		diffCommit:      opts.DiffCommit,
		scanPaths:       append([]string(nil), opts.ScanPaths...),
		resumedFrom:     opts.ResumedFrom,
		analysisEnabled: opts.AnalysisEnabled,
		isTrace:         opts.tracePath != "",
		writtenBlobs:    make(map[string]bool),
	}
	var err error
	if opts.tracePath != "" {
		err = jw.openFile(opts.tracePath, os.O_EXCL)
	} else {
		err = jw.open()
	}
	if err != nil {
		return nil, err
	}
	return jw, nil
}

func generateUUID() string {
	b := make([]byte, 16)
	_, err := io.ReadFull(rand.Reader, b)
	if err != nil {
		// Fallback — extremely unlikely but keeps things working without panics.
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 1
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func encodeRepoPath(p string) string {
	if p == "" {
		return "empty"
	}

	vol := filepath.VolumeName(p)
	p = p[len(vol):]
	p = strings.TrimLeft(p, "/\\")
	p = strings.ReplaceAll(p, "/", "-")
	p = strings.ReplaceAll(p, "\\", "-")
	vol = strings.ReplaceAll(vol, ":", "_")

	result := vol + p
	if result == "" {
		return "empty"
	}
	return result
}

func (jw *jsonlWriter) open() error {
	home, err := ocrhome.Dir()
	if err != nil {
		return fmt.Errorf("resolve OCR home: %w", err)
	}

	sessionDir := filepath.Join(home, sessionSubDir, encodeRepoPath(jw.repoDir))
	if err := os.MkdirAll(sessionDir, 0700); err != nil {
		return fmt.Errorf("create session dir: %w", err)
	}

	filename := filepath.Join(sessionDir, jw.sessionID+".jsonl")
	lockPath := sessionLockPath(filename)
	lf, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return fmt.Errorf("open session lock: %w", err)
	}
	if err := lockExclusive(lf); err != nil {
		lf.Close()
		os.Remove(lockPath)
		return fmt.Errorf("lock session: %w", err)
	}
	if err := jw.openFile(filename, os.O_EXCL); err != nil {
		lf.Close()
		os.Remove(lockPath)
		return err
	}

	jw.lockFile = lf
	return nil
}

func (jw *jsonlWriter) openFile(filename string, flags int) error {
	f, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|flags, 0600)
	if err != nil {
		return fmt.Errorf("open session file: %w", err)
	}
	jw.file = f
	jw.writer = bufio.NewWriter(f)
	return nil
}

func (jw *jsonlWriter) closeLockLocked() {
	if jw.lockFile != nil {
		_ = jw.lockFile.Close()
		jw.lockFile = nil
	}
}

func (jw *jsonlWriter) writeRecordLocked(rec map[string]any) error {
	data, err := json.Marshal(rec)
	if err != nil {
		fmt.Printf("[ocr session] failed to marshal record: %v\n", err)
		return err
	}
	if _, err := jw.writer.Write(data); err != nil {
		return err
	}
	if err := jw.writer.WriteByte('\n'); err != nil {
		return err
	}
	return nil
}

// WriteSessionStart writes the initial session_start record.
func (jw *jsonlWriter) WriteSessionStart(startTime time.Time) string {
	uuid := generateUUID()
	rec := map[string]any{
		"uuid":       uuid,
		"parentUuid": nil,
		"type":       "session_start",
		"sessionId":  jw.sessionID,
		"timestamp":  startTime.UTC().Format(time.RFC3339),
		"cwd":        jw.repoDir,
		"gitBranch":  jw.gitBranch,
		"model":      jw.model,
	}
	if jw.llmSource != "" {
		rec["llmSource"] = jw.llmSource
	}
	if jw.analysisEnabled {
		rec["analysis"] = AnalysisOptions{Enabled: true}
	}
	if jw.reviewMode != "" {
		rec["reviewMode"] = jw.reviewMode
	}
	if jw.diffFrom != "" {
		rec["diffFrom"] = jw.diffFrom
	}
	if jw.diffTo != "" {
		rec["diffTo"] = jw.diffTo
	}
	if jw.diffCommit != "" {
		rec["diffCommit"] = jw.diffCommit
	}
	if jw.reviewMode == ReviewModeFullScan {
		rec["scanPaths"] = append([]string{}, jw.scanPaths...)
	}
	if jw.resumedFrom != "" {
		rec["resumedFrom"] = jw.resumedFrom
	}

	jw.mu.Lock()
	defer jw.mu.Unlock()
	if err := jw.writeRecordLocked(rec); err != nil {
		fmt.Printf("[ocr session] failed to write session_start: %v\n", err)
	}
	// Flush now so a reader can see the run, and its metadata, before the
	// first checkpoint. The buffer would otherwise hold this record through
	// a long model request.
	if jw.writer != nil {
		jw.writer.Flush()
	}
	jw.lastUUID = uuid
	return uuid
}

// WriteReviewItemDone writes a file-level resume checkpoint for a completed diff.
func (jw *jsonlWriter) WriteReviewItemDone(filePath, oldPath, newPath, fingerprint string, comments []model.LlmComment) string {
	return jw.writeReviewItemRecord("review_item_done", filePath, oldPath, newPath, fingerprint, "", "", comments)
}

// WriteReviewItemReused writes a checkpoint reused from a previous session.
func (jw *jsonlWriter) WriteReviewItemReused(filePath, oldPath, newPath, fingerprint, sourceSessionID string, comments []model.LlmComment) string {
	return jw.writeReviewItemRecord("review_item_reused", filePath, oldPath, newPath, fingerprint, sourceSessionID, "", comments)
}

// WriteReviewItemFailed writes a file-level checkpoint for a failed diff.
func (jw *jsonlWriter) WriteReviewItemFailed(filePath, oldPath, newPath, fingerprint, errorMsg string) string {
	return jw.writeReviewItemRecord("review_item_failed", filePath, oldPath, newPath, fingerprint, "", errorMsg, nil)
}

func (jw *jsonlWriter) writeReviewItemRecord(recordType, filePath, oldPath, newPath, fingerprint, sourceSessionID, errorMsg string, comments []model.LlmComment) string {
	uuid := generateUUID()

	jw.mu.Lock()
	defer jw.mu.Unlock()
	rec := map[string]any{
		"uuid":        uuid,
		"parentUuid":  jw.lastUUID,
		"type":        recordType,
		"sessionId":   jw.sessionID,
		"timestamp":   time.Now().UTC().Format(time.RFC3339),
		"filePath":    filePath,
		"oldPath":     oldPath,
		"newPath":     newPath,
		"fingerprint": fingerprint,
		"model":       jw.model,
	}
	if len(comments) > 0 {
		rec["comments"] = comments
	}
	if sourceSessionID != "" {
		rec["sourceSessionId"] = sourceSessionID
	}
	if errorMsg != "" {
		rec["error"] = errorMsg
	}
	if err := jw.writeRecordLocked(rec); err != nil {
		fmt.Printf("[ocr session] failed to write %s: %v\n", recordType, err)
	}
	if jw.writer != nil {
		jw.writer.Flush()
	}
	jw.lastUUID = uuid
	return uuid
}

// WriteLLMRequest writes a request entry with the resolved messages.
// For non-grouping tasks, messages are stored as content-addressed blobs
// referenced by message_refs to avoid quadratic JSONL growth. GroupingTask
// keeps full inline messages because the viewer reads them directly.
// trace.jsonl always keeps inline messages.
func (jw *jsonlWriter) WriteLLMRequest(filePath string, taskType TaskType, requestNo int, messages any) string {
	uuid := generateUUID()

	jw.mu.Lock()
	defer jw.mu.Unlock()
	rec := map[string]any{
		"uuid":       uuid,
		"parentUuid": jw.lastUUID,
		"type":       "llm_request",
		"sessionId":  jw.sessionID,
		"timestamp":  time.Now().UTC().Format(time.RFC3339),
		"filePath":   filePath,
		"taskType":   string(taskType),
		"request_no": requestNo,
	}

	if taskType == GroupingTask || jw.isTrace {
		rec["messages"] = messages
	} else if refs, ok := jw.internMessages(messages); ok {
		rec["message_refs"] = refs
	} else {
		rec["messages"] = messages
	}

	if err := jw.writeRecordLocked(rec); err != nil {
		fmt.Printf("[ocr session] failed to write llm_request: %v\n", err)
	}
	jw.lastUUID = uuid
	return uuid
}

// internMessages hashes each message and writes unseen ones as message_blob
// records, returning the ordered list of blob IDs for the message slice.
// Returns false when messages is not a []persistMsg or when any blob write
// fails, in which case the caller should fall back to inline messages.
func (jw *jsonlWriter) internMessages(messages any) ([]string, bool) {
	msgs, ok := messages.([]persistMsg)
	if !ok {
		return nil, false
	}
	refs := make([]string, 0, len(msgs))
	for _, m := range msgs {
		id, err := messageBlobID(m)
		if err != nil {
			return nil, false
		}
		if !jw.writtenBlobs[id] {
			if err := jw.writeMessageBlobLocked(id, m); err != nil {
				return nil, false
			}
			jw.writtenBlobs[id] = true
		}
		refs = append(refs, id)
	}
	return refs, true
}

// messageBlobID computes a collision-resistant content hash for a message.
// Uses SHA-256 truncated to 16 bytes (128 bits) — collision probability is
// negligible for session-scoped deduplication.
func messageBlobID(m persistMsg) (string, error) {
	data, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16]), nil
}

// writeMessageBlobLocked writes a message_blob record for a unique message.
// Blobs participate in the parentUuid chain like all other records.
func (jw *jsonlWriter) writeMessageBlobLocked(id string, m persistMsg) error {
	uuid := generateUUID()
	rec := map[string]any{
		"uuid":       uuid,
		"parentUuid": jw.lastUUID,
		"type":       "message_blob",
		"sessionId":  jw.sessionID,
		"id":         id,
		"message":    m,
	}
	if err := jw.writeRecordLocked(rec); err != nil {
		return err
	}
	jw.lastUUID = uuid
	return nil
}

// WriteLLMResponse writes a response entry with model, content, reasoning, tool calls, and usage.
func (jw *jsonlWriter) WriteLLMResponse(filePath string, taskType TaskType, content, reasoningContent string, toolCalls []map[string]any, model string, usage TokenUsage, duration time.Duration, nativePayload any) string {
	uuid := generateUUID()

	jw.mu.Lock()
	defer jw.mu.Unlock()
	rec := map[string]any{
		"uuid":        uuid,
		"parentUuid":  jw.lastUUID,
		"type":        "llm_response",
		"sessionId":   jw.sessionID,
		"timestamp":   time.Now().UTC().Format(time.RFC3339),
		"filePath":    filePath,
		"taskType":    string(taskType),
		"model":       model,
		"content":     content,
		"tool_calls":  toolCalls,
		"duration_ms": duration.Milliseconds(),
		"usage": map[string]int{
			"prompt_tokens":      usage.PromptTokens,
			"completion_tokens":  usage.CompletionTokens,
			"cache_read_tokens":  usage.CacheReadTokens,
			"cache_write_tokens": usage.CacheWriteTokens,
		},
	}
	if reasoningContent != "" {
		rec["reasoning_content"] = reasoningContent
	}
	if nativePayload != nil {
		rec["native_payload"] = nativePayload
	}
	if err := jw.writeRecordLocked(rec); err != nil {
		fmt.Printf("[ocr session] failed to write llm_response: %v\n", err)
	}
	jw.lastUUID = uuid
	return uuid
}

// WriteLLMError writes an llm_error entry recording a failed LLM request.
func (jw *jsonlWriter) WriteLLMError(filePath string, taskType TaskType, requestNo int, errorMsg string, duration time.Duration) string {
	uuid := generateUUID()

	jw.mu.Lock()
	defer jw.mu.Unlock()
	rec := map[string]any{
		"uuid":        uuid,
		"parentUuid":  jw.lastUUID,
		"type":        "llm_error",
		"sessionId":   jw.sessionID,
		"timestamp":   time.Now().UTC().Format(time.RFC3339),
		"filePath":    filePath,
		"taskType":    string(taskType),
		"request_no":  requestNo,
		"error":       errorMsg,
		"duration_ms": duration.Milliseconds(),
	}
	if jw.llmSource != "" {
		rec["llmSource"] = jw.llmSource
	}
	if err := jw.writeRecordLocked(rec); err != nil {
		fmt.Printf("[ocr session] failed to write llm_error: %v\n", err)
	}
	jw.lastUUID = uuid
	return uuid
}

// WriteToolCall writes a tool call result entry.
func (jw *jsonlWriter) WriteToolCall(filePath string, taskType TaskType, toolName, arguments, result string, ok bool, duration time.Duration) string {
	uuid := generateUUID()

	jw.mu.Lock()
	defer jw.mu.Unlock()
	rec := map[string]any{
		"uuid":        uuid,
		"parentUuid":  jw.lastUUID,
		"type":        "tool_call",
		"sessionId":   jw.sessionID,
		"timestamp":   time.Now().UTC().Format(time.RFC3339),
		"filePath":    filePath,
		"taskType":    string(taskType),
		"tool_name":   toolName,
		"arguments":   arguments,
		"result":      result,
		"ok":          ok,
		"duration_ms": duration.Milliseconds(),
	}
	if err := jw.writeRecordLocked(rec); err != nil {
		fmt.Printf("[ocr session] failed to write tool_call: %v\n", err)
	}
	jw.lastUUID = uuid
	return uuid
}

// WriteResumeLineage writes the one resume_lineage record of a resumed run.
// Readers that do not know this event type ignore it, so it costs older tooling
// nothing.
func (jw *jsonlWriter) WriteResumeLineage(l *ResumeLineage) string {
	uuid := generateUUID()

	jw.mu.Lock()
	defer jw.mu.Unlock()
	rec := map[string]any{
		"uuid":            uuid,
		"parentUuid":      jw.lastUUID,
		"type":            l.Type,
		"sessionId":       jw.sessionID,
		"timestamp":       time.Now().UTC().Format(time.RFC3339),
		"schema_version":  l.SchemaVersion,
		"run_id":          l.RunID,
		"parent_run_id":   l.ParentRunID,
		"source_provider": l.SourceProvider,
		"source_model":    l.SourceModel,
		"target_provider": l.TargetProvider,
		"target_model":    l.TargetModel,
	}
	if err := jw.writeRecordLocked(rec); err != nil {
		fmt.Printf("[ocr session] failed to write resume_lineage: %v\n", err)
	}
	// Flushed like the checkpoint records are, and for the same reason: the point
	// of lineage is to survive a run that dies. Left buffered it would only reach
	// disk when the first item completes, which is exactly the window where a run
	// is most likely to die instead.
	if jw.writer != nil {
		jw.writer.Flush()
	}
	jw.lastUUID = uuid
	return uuid
}

// WriteSessionEnd writes the final session_end summary record and closes the
// file. When manifest is non-nil it is embedded under "run_manifest", and when
// retryReport is non-nil under "llm_retry_report"; session_end is the last
// physical record of the stream and neither gets a record of its own. A nil
// retryReport is the normal case, not a loss. The record is flushed before the
// file is closed. Any marshal, flush or close error is returned so the caller can
// surface it as a delivery error rather than silently losing the manifest.
func (jw *jsonlWriter) WriteSessionEnd(duration time.Duration, filesReviewed []string, llmFailures int64, manifest *RunManifest, retryReport *llm.RetryReport) error {
	uuid := generateUUID()

	jw.mu.Lock()
	defer jw.mu.Unlock()
	// Drop the liveness lock when this function returns. On success
	// session_end is flushed first, so a reader sees the terminal record.
	// On failure the session file is already closed and the run is not live.
	defer jw.closeLockLocked()
	rec := map[string]any{
		"uuid":             uuid,
		"parentUuid":       jw.lastUUID,
		"type":             "session_end",
		"sessionId":        jw.sessionID,
		"timestamp":        time.Now().UTC().Format(time.RFC3339),
		"files_reviewed":   filesReviewed,
		"duration_seconds": duration.Seconds(),
		"llm_failures":     llmFailures,
	}
	if manifest != nil {
		rec["run_manifest"] = manifest
	}
	if retryReport != nil {
		rec["llm_retry_report"] = retryReport
	}
	jw.lastUUID = uuid

	// Marshal explicitly (not via writeRecordLocked) so a marshal failure on the
	// final record is reported rather than swallowed.
	data, err := json.Marshal(rec)
	if err != nil {
		if jw.writer != nil {
			jw.writer.Flush()
		}
		if jw.file != nil {
			jw.file.Close()
		}
		return fmt.Errorf("marshal session_end: %w", err)
	}

	var writeErr error
	if jw.writer != nil {
		if _, err := jw.writer.Write(data); err != nil {
			writeErr = fmt.Errorf("write session_end: %w", err)
		} else if err := jw.writer.WriteByte('\n'); err != nil {
			writeErr = fmt.Errorf("write session_end: %w", err)
		} else if err := jw.writer.Flush(); err != nil {
			writeErr = fmt.Errorf("flush session_end: %w", err)
		}
	}
	if jw.file != nil {
		if err := jw.file.Close(); err != nil && writeErr == nil {
			writeErr = fmt.Errorf("close session file: %w", err)
		}
	}
	return writeErr
}

func (jw *jsonlWriter) flushAndClose() {
	jw.mu.Lock()
	defer jw.mu.Unlock()
	if jw.writer != nil {
		jw.writer.Flush()
	}
	if jw.file != nil {
		jw.file.Close()
	}
	jw.closeLockLocked()
}
