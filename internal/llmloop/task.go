// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llmloop

import (
	"context"

	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/session"
)

type ToolAction int

const (
	Continue ToolAction = iota
	Complete
	Fail
)

type ToolOutcome struct {
	Content string
	Action  ToolAction
}

type ToolExecutor func(context.Context, string, llm.ToolCall, *session.TaskRecord, string) ToolOutcome

// ParallelToolExecutor handles consecutive eligible calls and returns one
// outcome per call in request order. A batch error ends the current task.
type ParallelToolExecutor interface {
	CanRunInParallel(name string) bool
	ExecuteParallel(context.Context, string, []llm.ToolCall, *session.TaskRecord) ([]ToolOutcome, error)
}

type ToolCallResult struct {
	ToolCallID string
	Name       string
	Result     string
}

type MessageTemplate struct {
	Role    string
	Content string
}

type CompressionPolicy struct {
	Messages        []MessageTemplate
	SummaryTemplate string
}

type GracePolicy struct {
	Messages     []llm.Message
	Tools        []llm.ToolDef
	ReportErrors bool
}

type Task struct {
	MainTaskType         session.TaskType
	ToolDefs             []llm.ToolDef
	ExecuteTool          ToolExecutor
	ParallelTools        ParallelToolExecutor
	MaxRounds            int
	MaxContextTokens     int
	MaxCompletionTokens  int
	EmptyResponseMessage string
	Compression          CompressionPolicy
	Grace                GracePolicy
}

type RunResult struct {
	Completed  bool
	StopReason MainLoopStop
}
