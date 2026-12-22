// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/stdout"
)

func (a *Agent) applyResume(diffs []model.Diff) []model.Diff {
	resume := a.args.Resume
	if resume == nil {
		return diffs
	}

	mode := a.reviewMode()
	toDispatch := make([]model.Diff, 0, len(diffs))
	var reused int64
	for _, d := range diffs {
		if d.IsDeleted {
			toDispatch = append(toDispatch, d)
			continue
		}
		// ReusableItem, not Item: coverage lives in the parent manifest, so a
		// checkpoint line the parent's manifest did not settle as completed or
		// reused is not evidence of anything and its file is reviewed again.
		parent, equivalent := a.args.WorkspaceSnapshot.ReusableParentDiff(d)
		item, ok := resume.ReusableItem(reviewItemFingerprint(mode, parent))
		if !equivalent || !ok {
			toDispatch = append(toDispatch, d)
			continue
		}
		for _, cm := range item.Comments {
			a.args.CommentCollector.Add(cm)
		}
		a.session.RecordReviewItemReused(effectivePath(d), d.OldPath, d.NewPath, reviewItemFingerprint(mode, d), resume.SessionID, item.Comments)
		a.markReused(d)
		reused++
	}

	rerun := countDispatchable(toDispatch)
	a.resumeInfo = &ResumeInfo{
		ResumedFrom:   resume.SessionID,
		ReusedFiles:   reused,
		RerunFiles:    rerun,
		PreviousModel: resume.Model,
		CurrentModel:  a.args.Model,
	}
	fmt.Fprintf(stdout.Writer(), "[ocr] Resume %s: reusing %d file(s), reviewing %d file(s)\n", resume.SessionID, reused, rerun)
	return toDispatch
}

func countDispatchable(diffs []model.Diff) int64 {
	var n int64
	for _, d := range diffs {
		if !d.IsDeleted {
			n++
		}
	}
	return n
}

func (a *Agent) reviewMode() string {
	if a.args.ReviewMode != "" {
		return a.args.ReviewMode
	}
	return reviewModeString(a.args.From, a.args.To, a.args.Commit)
}

func reviewItemFingerprint(mode string, d model.Diff) string {
	// The patch splitter can leave extra line endings on the final file in a
	// multi-file patch. Unified diff content lines always carry a marker, so
	// trimming CR/LF here removes only that position-dependent delimiter.
	diffText := strings.TrimRight(d.Diff, "\r\n")
	if d.WorkspaceRegularAddition {
		diffText = strings.TrimSuffix(diffText, "\n\\ No newline at end of file")
	}
	sum := sha256.Sum256([]byte(mode + "\x00" + d.OldPath + "\x00" + d.NewPath + "\x00" + diffText))
	return fmt.Sprintf("%x", sum)
}

func resumedFromSession(resume *session.ResumeState) string {
	if resume == nil {
		return ""
	}
	return resume.SessionID
}
