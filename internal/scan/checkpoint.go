// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package scan

import (
	"crypto/sha256"
	"fmt"

	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/stdout"
)

type scanEntry struct {
	item        *model.ScanItem
	fingerprint string
}

func (a *Agent) indexItems() {
	if len(a.items) == 0 {
		return
	}
	a.byPath = make(map[string]scanEntry, len(a.items))
	for i, it := range a.items {
		// Preserve first-match content lookup and last-write fingerprint semantics.
		entry := a.byPath[it.Path]
		if entry.item == nil {
			entry.item = &a.items[i]
		}
		entry.fingerprint = scanItemFingerprint(it)
		a.byPath[it.Path] = entry
	}
}

func (a *Agent) scanItemFingerprint(it model.ScanItem) string {
	if a != nil {
		if entry, ok := a.byPath[it.Path]; ok {
			return entry.fingerprint
		}
	}
	return scanItemFingerprint(it)
}

func (a *Agent) initResumeInfo(items []model.ScanItem) {
	resume := a.args.Resume
	if resume == nil {
		return
	}
	var reused int64
	var rerun int64
	for _, it := range items {
		if _, ok := resume.Item(a.scanItemFingerprint(it)); ok {
			reused++
		} else {
			rerun++
		}
	}
	a.resumeInfo = &session.ResumeInfo{
		ResumedFrom:   resume.SessionID,
		ReusedFiles:   reused,
		RerunFiles:    rerun,
		PreviousModel: resume.Model,
		CurrentModel:  a.args.Model,
	}
	fmt.Fprintf(stdout.Writer(), "[ocr] Resume %s: reusing %d file(s), reviewing %d file(s)\n", resume.SessionID, reused, rerun)
}

func (a *Agent) resumeItem(fingerprint string) (session.ResumeItem, bool) {
	if a.args.Resume == nil {
		return session.ResumeItem{}, false
	}
	return a.args.Resume.Item(fingerprint)
}

func scanItemFingerprint(it model.ScanItem) string {
	sum := sha256.Sum256([]byte(session.ReviewModeFullScan + "\x00" + it.Path + "\x00" + it.Content))
	return fmt.Sprintf("%x", sum)
}

func resumedFromSession(resume *session.ResumeState) string {
	if resume == nil {
		return ""
	}
	return resume.SessionID
}

// lookupDiff returns the synthetic Diff for a path, used by reviewtask.Runner
// to resolve code_comment line numbers against the scanned file content.
func (a *Agent) lookupDiff(path string) *model.Diff {
	if a.byPath != nil {
		return a.byPath[path].item.AsDiff()
	}
	for i := range a.items {
		if a.items[i].Path == path {
			return a.items[i].AsDiff()
		}
	}
	return nil
}

type batchCheckpoint struct {
	item             model.ScanItem
	reused           bool
	originalComments []model.LlmComment
}

// recordBatchCheckpoints persists safe per-file comments after batch dedup.
// New same-file groups use the canonical result. Reused items keep their source
// checkpoint, and cross-file groups keep raw per-file comments so invalidating
// one file cannot erase another file's finding on resume.
func (a *Agent) recordBatchCheckpoints(
	checkpoints []batchCheckpoint,
	batchStart int,
	dedupCheckpoints map[string][]model.LlmComment,
) {
	if len(checkpoints) == 0 {
		return
	}
	if a.args.CommentWorkerPool != nil {
		a.args.CommentWorkerPool.Await()
	}
	finalCommentsByPath := groupCommentsByPath(a.args.CommentCollector.Since(batchStart))
	for _, checkpoint := range checkpoints {
		fingerprint := a.scanItemFingerprint(checkpoint.item)
		comments := finalCommentsByPath[checkpoint.item.Path]
		if checkpoint.reused {
			comments = checkpoint.originalComments
			sourceSessionID := ""
			if a.args.Resume != nil {
				sourceSessionID = a.args.Resume.SessionID
			}
			a.session.RecordReviewItemReused(checkpoint.item.Path, checkpoint.item.Path, checkpoint.item.Path,
				fingerprint, sourceSessionID, comments)
			continue
		}
		if dedupCheckpoints != nil {
			comments = dedupCheckpoints[checkpoint.item.Path]
		}
		a.session.RecordReviewItemDone(checkpoint.item.Path, checkpoint.item.Path, checkpoint.item.Path, fingerprint, comments)
	}
}

func groupCommentsByPath(comments []model.LlmComment) map[string][]model.LlmComment {
	byPath := make(map[string][]model.LlmComment)
	for _, comment := range comments {
		byPath[comment.Path] = append(byPath[comment.Path], comment)
	}
	return byPath
}
