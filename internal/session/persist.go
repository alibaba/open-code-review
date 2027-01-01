// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"bufio"
	"crypto/rand"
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
	file            *os.File
	lockFile        *os.File
	writer          *bufio.Writer
	lastUUID        string       // tracks chain of records via parentUuid
	msgPool         *messagePool // nil disables pooling (analysis traces, zero-value writers)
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
	}
	var err error
	if opts.tracePath != "" {
		err = jw.openFile(opts.tracePath, os.O_EXCL)
	} else {
		jw.msgPool = newMessagePool()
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

func (jw *jsonlWriter) writeRecordLocked(rec map[string]any) {
	if err := jw.writeRecordErrLocked(rec); err != nil {
		fmt.Printf("[ocr session] failed to write record: %v\n", err)
	}
}

func (jw *jsonlWriter) writeRecordErrLocked(rec map[string]any) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("marshal record: %w", err)
	}
	return jw.writeBytesErrLocked(data)
}

func (jw *jsonlWriter) writeBytesErrLocked(data []byte) error {
	if jw.writer == nil {
		return nil
	}
	if _, err := jw.writer.Write(data); err != nil {
		return fmt.Errorf("write record: %w", err)
	}
	if err := jw.writer.WriteByte('\n'); err != nil {
		return fmt.Errorf("write record newline: %w", err)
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
	jw.writeRecordLocked(rec)
	// Flush now so a reader can see the run, and its metadata, before the
	// first checkpoint. The buffer would otherwise hold this record through
	// a long model request.
	jw.writer.Flush()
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
	jw.writeRecordLocked(rec)
	if jw.writer != nil {
		jw.writer.Flush()
	}
	jw.lastUUID = uuid
	return uuid
}

// WriteLLMRequest writes a request entry with either inline messages (for
// grouping tasks and analysis traces) or content-addressed message_refs.
func (jw *jsonlWriter) WriteLLMRequest(filePath string, taskType TaskType, requestNo int, messages []requestMessage) string {
	uuid := generateUUID()

	var encoded []encodedMessage
	usePool := jw.msgPool != nil && taskType != GroupingTask
	if usePool {
		var err error
		encoded, err = encodeMessages(messages)
		if err != nil {
			usePool = false
		}
	}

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

	if usePool {
		type pendingBlob struct {
			digest [32]byte
			id     int
			data   []byte
		}
		refs := make([]int, len(encoded))
		pending := make([]pendingBlob, 0)
		staged := make(map[[32]byte]int)
		nextID := jw.msgPool.nextID
		marshalOK := true

		for i, em := range encoded {
			id, ok := jw.msgPool.ids[em.digest]
			if !ok {
				id, ok = staged[em.digest]
			}
			if !ok {
				id = nextID
				blobRec := map[string]any{
					"type":      "message_blob",
					"sessionId": jw.sessionID,
					"id":        id,
					"message":   em.raw,
				}
				data, err := json.Marshal(blobRec)
				if err != nil {
					fmt.Printf("[ocr session] failed to marshal message_blob: %v\n", err)
					marshalOK = false
					break
				}
				staged[em.digest] = id
				pending = append(pending, pendingBlob{digest: em.digest, id: id, data: data})
				nextID++
			}
			refs[i] = id
		}

		if marshalOK {
			writeFailed := false
			for _, pb := range pending {
				if err := jw.writeBytesErrLocked(pb.data); err != nil {
					fmt.Printf("[ocr session] failed to write message_blob: %v\n", err)
					writeFailed = true
					break
				}
				// Advance pool state only after the blob line is buffered so
				// later requests never reference an unwritten id.
				jw.msgPool.ids[pb.digest] = pb.id
				jw.msgPool.nextID = pb.id + 1
			}
			if writeFailed {
				// bufio.Writer retains the first I/O error, so do not emit a
				// request with dangling refs or attempt an inline fallback.
				return ""
			}
			rec["message_refs"] = refs
		} else {
			rec["messages"] = messages
		}
	} else {
		rec["messages"] = messages
	}

	if err := jw.writeRecordErrLocked(rec); err != nil {
		fmt.Printf("[ocr session] failed to write record: %v\n", err)
		return ""
	}
	if jw.writer != nil {
		// Flush each request so newly written message_blob entries and the
		// pending llm_request are immediately visible to readers before the
		// model call completes (compact message_refs records would otherwise
		// stay buffered across several retries in bufio.Writer's 4 KiB buffer).
		if err := jw.writer.Flush(); err != nil {
			fmt.Printf("[ocr session] failed to flush llm_request: %v\n", err)
			return ""
		}
	}
	jw.lastUUID = uuid
	return uuid
}

// WriteLLMResponse writes a response entry with model, content, reasoning, tool calls, and usage.
func (jw *jsonlWriter) WriteLLMResponse(filePath string, taskType TaskType, requestNo int, content, reasoningContent string, toolCalls []map[string]any, model string, usage TokenUsage, duration time.Duration, nativePayload any) string {
	uuid := generateUUID()

	jw.mu.Lock()
	defer jw.mu.Unlock()
	rec := map[string]any{
		"uuid":        uuid,
		"parentUuid":  jw.lastUUID,
		"type":        "llm_response",
		"request_no":  requestNo,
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
	jw.writeRecordLocked(rec)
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
	jw.writeRecordLocked(rec)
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
	jw.writeRecordLocked(rec)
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
	jw.writeRecordLocked(rec)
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
