// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package reviewtask

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/alibaba/open-code-review/internal/telemetry"
	"go.opentelemetry.io/otel/trace"
)

// RunPhase records one auxiliary request. Callers own prompt budgets,
// response interpretation and the fallback when this optional phase fails.
func (r *Runner) RunPhase(ctx context.Context, key string, kind session.TaskType, messages []llm.Message, tools []llm.ToolDef) (*llm.ChatResponse, error) {
	history := r.deps.Session
	rec := history.GetOrCreateFileSession(key).AppendTaskRecord(kind, messages)
	ctx = llm.ContextWithSessionKey(ctx, llm.SessionTaskKey(history.SessionID, string(kind), key))
	started := time.Now()
	reqCtx := r.RequestContext(ctx, key, kind, rec.RequestNo)
	var span trace.Span
	if r.deps.TracePhases {
		_, span = telemetry.StartLLMSpan(ctx, r.deps.Model)
	}
	resp, err := r.deps.LLMClient.CompletionsWithCtx(reqCtx, llm.ChatRequest{
		Model:     r.deps.Model,
		Messages:  messages,
		Tools:     tools,
		MaxTokens: r.deps.Template.CompletionTokenLimit(),
	})
	elapsed := time.Since(started)
	if span != nil {
		var tokens int64
		if err == nil && resp.Usage != nil {
			tokens = resp.Usage.TotalTokens
		}
		telemetry.RecordLLMResult(span, elapsed, tokens, err)
		span.End()
	}
	if err != nil {
		rec.SetError(err, elapsed)
		return nil, err
	}
	rec.SetResponse(resp, elapsed)
	r.RecordUsage(resp.Usage)
	return resp, nil
}

// RenderMessages substitutes once so placeholder text in user content stays literal.
func RenderMessages(raw []template.ChatMessage, pairs ...string) []llm.Message {
	replacer := strings.NewReplacer(pairs...)
	messages := make([]llm.Message, len(raw))
	for i, m := range raw {
		messages[i] = llm.NewTextMessage(m.Role, replacer.Replace(m.Content))
	}
	return messages
}

// CommentsJSON is the prompt wire format shared by review filtering and scan dedup.
func CommentsJSON(comments []model.LlmComment) string {
	type item struct {
		ID           string `json:"id"`
		Path         string `json:"path"`
		Content      string `json:"content"`
		ExistingCode string `json:"existing_code,omitempty"`
	}
	items := make([]item, len(comments))
	for i, cm := range comments {
		items[i] = item{fmt.Sprintf("c-%d", i), cm.Path, cm.Content, cm.ExistingCode}
	}
	data, _ := json.Marshal(items)
	return string(data)
}
