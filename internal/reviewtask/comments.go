// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewtask

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
)

func (r *Runner) collectComments(ctx context.Context, comments []model.LlmComment, targets []model.Diff) {
	for i := range comments {
		cm := &comments[i]
		r.locateComment(ctx, cm, targets)
		r.deps.CommentCollector.Add(*cm)
	}
}

func (r *Runner) locateComment(ctx context.Context, cm *model.LlmComment, targets []model.Diff) {
	var d *model.Diff
	if r.deps.DiffLookup != nil {
		d = r.deps.DiffLookup(cm.Path)
	}
	if d != nil && diff.ResolveComment(cm, d) {
		return
	}
	// Even an unknown path can have a unique match elsewhere. Search before
	// asking the model, which may overwrite the original excerpt.
	if len(targets) > 1 {
		from := cm.Path
		if to, ok := diff.RelocateAcrossFiles(cm, targets); ok {
			r.RecordWarning("comment_refiled", to, fmt.Sprintf("comment filed against %s describes code in %s; re-filed", from, to))
			return
		}
	}
	if d != nil && r.deps.Template.ReLocationTask != nil {
		r.relocateComment(ctx, cm, d)
	}
}

func (r *Runner) relocateComment(ctx context.Context, cm *model.LlmComment, d *model.Diff) {
	// Session duration for relocation includes prompt construction.
	started := time.Now()
	messages := diff.BuildReLocationMessages(cm, d, r.deps.Template.ReLocationTask)
	if len(messages) == 0 {
		return
	}
	// The session and retry record belong to the comment's file, not its group.
	history := r.deps.Session
	rec := history.GetOrCreateFileSession(cm.Path).AppendTaskRecord(session.ReLocationTask, messages)
	ctx = llm.ContextWithSessionKey(ctx, llm.SessionTaskKey(history.SessionID, string(session.ReLocationTask), cm.Path))
	ctx = r.RequestContext(ctx, cm.Path, session.ReLocationTask, rec.RequestNo)
	_, resp := diff.ReLocateComment(ctx, cm, d, r.deps.LLMClient, messages, r.deps.Model, r.deps.Template.CompletionTokenLimit())
	if resp == nil {
		rec.SetError(errors.New("re-location LLM call failed"), time.Since(started))
		return
	}
	rec.SetResponse(resp, time.Since(started))
	r.RecordUsage(resp.Usage)
}
