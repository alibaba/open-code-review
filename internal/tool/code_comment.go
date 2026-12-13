// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"github.com/alibaba/open-code-review/internal/model"
)

const (
	codeCommentCategoryBug             = "bug"
	codeCommentCategorySecurity        = "security"
	codeCommentCategoryPerformance     = "performance"
	codeCommentCategoryMaintainability = "maintainability"
	codeCommentCategoryTest            = "test"
	codeCommentCategoryStyle           = "style"
	codeCommentCategoryDocumentation   = "documentation"
	codeCommentCategoryOther           = "other"

	codeCommentSeverityCritical = "critical"
	codeCommentSeverityHigh     = "high"
	codeCommentSeverityMedium   = "medium"
	codeCommentSeverityLow      = "low"
)

var validCodeCommentCategories = map[string]struct{}{
	codeCommentCategoryBug:             {},
	codeCommentCategorySecurity:        {},
	codeCommentCategoryPerformance:     {},
	codeCommentCategoryMaintainability: {},
	codeCommentCategoryTest:            {},
	codeCommentCategoryStyle:           {},
	codeCommentCategoryDocumentation:   {},
	codeCommentCategoryOther:           {},
}

var validCodeCommentSeverities = map[string]struct{}{
	codeCommentSeverityCritical: {},
	codeCommentSeverityHigh:     {},
	codeCommentSeverityMedium:   {},
	codeCommentSeverityLow:      {},
}

// CommentNoneUsableMsg reports a parsed batch with no usable comments.
const CommentNoneUsableMsg = "Error: none of the 'comments' entries could be filed; each entry needs a non-empty 'content' and a 'path' (or the reviewed file's path). Re-send the finding with those fields."

// CodeCommentProvider submits review comments to the per-Agent CommentCollector.
type CodeCommentProvider struct {
	Collector *CommentCollector
}

func (p *CodeCommentProvider) Tool() Tool { return CodeComment }

func (p *CodeCommentProvider) Execute(_ context.Context, args map[string]any) (string, error) {
	if p.Collector == nil {
		return "Error: comment collector is not configured", nil
	}

	comments, errMsg := ParseComments(args)
	if errMsg != "" {
		return errMsg, nil
	}
	if len(comments) == 0 {
		return CommentNoneUsableMsg, nil
	}

	for i := range comments {
		p.Collector.Add(comments[i])
	}
	return CommentSucceed, nil
}

// ParseCommentsWithPath is like ParseComments but uses defaultPath as a fallback
// when individual comment objects omit the path field.
//
// repair is non-nil when `comments` arrived as a serialized string that only
// parsed after the deterministic repair (see comment_args_repair.go). It reports a
// schema violation, not a change to the findings: a repair is accepted only when
// no recovered value looks cut short.
func ParseCommentsWithPath(args map[string]any, defaultPath string) (comments []model.LlmComment, repair *CommentRepair, errMsg string) {
	entries, repair, errMsg := ParseCommentEntries(args, defaultPath)
	for _, entry := range entries {
		if entry.RejectionCode == "" {
			comments = append(comments, entry.Comment)
		}
	}
	return comments, repair, errMsg
}

// ParseComments extracts LlmComment entries from tool call arguments without writing
// to the Collector. Returns parsed comments and an error message (empty on success).
//
// The repair description is discarded because this path has no warning channel
// today. A future caller that starts carrying real traffic should switch to
// ParseCommentsWithPath rather than inherit silent repairs.
func ParseComments(args map[string]any) ([]model.LlmComment, string) {
	comments, _, errMsg := ParseCommentsWithPath(args, "")
	return comments, errMsg
}

// CommentEntry keeps the position of a submitted finding in the tool arguments.
type CommentEntry struct {
	Index         int
	Comment       model.LlmComment
	RejectionCode string
	Reason        string
}

// ParseCommentEntries preserves malformed entries when the original array can
// still be read. The review can report their disposition without retrying them.
func ParseCommentEntries(args map[string]any, defaultPath string) ([]CommentEntry, *CommentRepair, string) {
	var rawComments []any
	var repair *CommentRepair
	if arr, ok := args["comments"].([]any); ok && len(arr) > 0 {
		rawComments = arr
	} else if s, ok := args["comments"].(string); ok && s != "" {
		if err := json.Unmarshal([]byte(s), &rawComments); err != nil {
			// A string here is a schema violation that in practice fails to
			// parse and takes the whole batch with it. Try the repair first.
			entries, rep := parseRepairedComments(s)
			if entries == nil {
				// Keep "invalid character" as the parser produced it: that
				// phrasing is what leads the model to regenerate the batch,
				// while naming the schema violation instead makes it resend the
				// same broken string.
				return nil, nil, fmt.Sprintf("Error: failed to parse 'comments' JSON string: %v", err)
			}
			rawComments = entries
			repair = rep
		}
	}
	if len(rawComments) == 0 {
		raw, _ := json.Marshal(args)
		return nil, nil, fmt.Sprintf("Error: 'comments' array is required. Got args: %s", string(raw))
	}

	entries := make([]CommentEntry, 0, len(rawComments))
	for index, raw := range rawComments {
		obj, ok := raw.(map[string]any)
		if !ok {
			entries = append(entries, CommentEntry{Index: index, RejectionCode: "comment_entry_not_object", Reason: "The submitted entry was not a comment object."})
			continue
		}

		cm := model.LlmComment{}

		if content, ok := obj["content"].(string); ok {
			cm.Content = content
		}
		if suggestion, ok := obj["suggestion_code"].(string); ok {
			cm.SuggestionCode = suggestion
		}
		if existing, ok := obj["existing_code"].(string); ok {
			cm.ExistingCode = existing
		}
		if thinking, ok := obj["thinking"].(string); ok {
			cm.Thinking = thinking
		}
		if category, ok := obj["category"].(string); ok {
			cm.Category = normalizeCodeCommentCategory(category)
		}
		if severity, ok := obj["severity"].(string); ok {
			cm.Severity = normalizeCodeCommentSeverity(severity)
		}
		if pathVal, ok := obj["path"].(string); ok && pathVal != "" {
			cm.Path = normalizeCommentPath(pathVal)
		}
		if cm.Path == "" {
			cm.Path = normalizeCommentPath(defaultPath)
		}

		entry := CommentEntry{Index: index, Comment: cm}
		switch {
		case cm.Path == "" && cm.Content == "":
			entry.RejectionCode, entry.Reason = "comment_required_fields_missing", "The submitted comment had neither a usable path nor a body."
		case cm.Path == "":
			entry.RejectionCode, entry.Reason = "comment_path_missing", "The submitted comment had no usable path."
		case cm.Content == "":
			entry.RejectionCode, entry.Reason = "comment_body_missing", "The submitted comment had no usable body."
		}
		entries = append(entries, entry)
	}
	return entries, repair, ""
}

func normalizeCommentPath(p string) string {
	if p == "" {
		return ""
	}
	p = strings.ReplaceAll(p, "\\", "/")
	p = path.Clean(p)
	if p == "." {
		return ""
	}
	return strings.TrimPrefix(p, "/")
}

func normalizeCodeCommentCategory(category string) string {
	normalized := strings.ToLower(category)
	if _, ok := validCodeCommentCategories[normalized]; ok {
		return normalized
	}
	return codeCommentCategoryOther
}

func normalizeCodeCommentSeverity(severity string) string {
	normalized := strings.ToLower(severity)
	if _, ok := validCodeCommentSeverities[normalized]; ok {
		return normalized
	}
	return codeCommentSeverityLow
}
