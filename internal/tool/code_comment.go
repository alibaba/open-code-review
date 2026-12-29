// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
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
// A non-nil repair reports a recovered serialized batch or a single complete
// comment sent without the enclosing array.
func ParseCommentsWithPath(args map[string]any, defaultPath string) (comments []model.LlmComment, repair *CommentRepair, errMsg string) {
	batch, errMsg := ParseCommentBatch(args, defaultPath, false)
	return batch.Comments, batch.Repair, errMsg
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

type CommentBatch struct {
	Comments     []model.LlmComment
	Repair       *CommentRepair
	InvalidPaths int
}

func ParseCommentBatch(args map[string]any, taskKey string, multiFile bool) (CommentBatch, string) {
	var batch CommentBatch
	var rawComments []any
	rawBatch, hasBatch := args["comments"]
	if !hasBatch && isFlatCodeComment(args) {
		rawComments = []any{args}
		batch.Repair = &CommentRepair{WrappedSingle: true}
	} else if arr, ok := rawBatch.([]any); ok && len(arr) > 0 {
		rawComments = arr
	} else if s, ok := rawBatch.(string); ok && s != "" {
		if err := json.Unmarshal([]byte(s), &rawComments); err != nil {
			// A string here is a schema violation that in practice fails to
			// parse and takes the whole batch with it. Try the repair first.
			entries, rep := parseRepairedComments(s)
			if entries == nil {
				// Keep "invalid character" as the parser produced it: that
				// phrasing is what leads the model to regenerate the batch,
				// while naming the schema violation instead makes it resend the
				// same broken string.
				return batch, fmt.Sprintf("Error: failed to parse 'comments' JSON string: %v", err)
			}
			rawComments = entries
			batch.Repair = rep
		}
	}
	if len(rawComments) == 0 {
		raw, _ := json.Marshal(args)
		return batch, fmt.Sprintf("Error: 'comments' array is required. Got args: %s", string(raw))
	}

	for _, raw := range rawComments {
		obj, ok := raw.(map[string]any)
		if !ok {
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
		if cm.Content == "" {
			continue
		}
		rawPath, provided := obj["path"]
		pathValue, _ := rawPath.(string)
		cm.Path = normalizeCommentPath(pathValue)
		if cm.Path == "" && !multiFile {
			cm.Path = normalizeCommentPath(taskKey)
		}
		if cm.Path == "" && (provided || !multiFile) {
			batch.InvalidPaths++
			continue
		}
		batch.Comments = append(batch.Comments, cm)
	}
	return batch, ""
}

// Even without a slash, a Windows drive prefix is relative to that drive, not the repository.
var commentPathRootOrDrive = regexp.MustCompile(`^([A-Za-z]:|[/\\])`)

// Only recover a missing envelope. The usual path and metadata fallbacks
// would make an incomplete tool call look like a complete finding.
func isFlatCodeComment(args map[string]any) bool {
	for field, raw := range args {
		_, known := knownCommentFields[field]
		if _, ok := raw.(string); !ok || !known {
			return false
		}
	}

	content, _ := args["content"].(string)
	existing, _ := args["existing_code"].(string)
	if strings.TrimSpace(content) == "" || strings.TrimSpace(existing) == "" {
		return false
	}
	pathValue, _ := args["path"].(string)
	// Cleaning can erase a leading root or expose a drive prefix after "./".
	if commentPathRootOrDrive.MatchString(pathValue) || strings.ContainsRune(pathValue, '\x00') {
		return false
	}
	p := normalizeCommentPath(pathValue)
	if strings.TrimSpace(p) == "" || !fs.ValidPath(p) || commentPathRootOrDrive.MatchString(p) {
		return false
	}
	category, _ := args["category"].(string)
	severity, _ := args["severity"].(string)
	_, validCategory := validCodeCommentCategories[category]
	_, validSeverity := validCodeCommentSeverities[severity]
	return validCategory && validSeverity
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
