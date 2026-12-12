// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/alibaba/open-code-review/internal/llm/pibridge"
)

// piDefaultTimeout bounds one Pi request when neither the caller's context nor
// the provider configuration sets a deadline. It matches the HTTP client's
// default so a hung provider cannot hold a review forever.
const piDefaultTimeout = 5 * time.Minute

// piTurn is the opaque and immutable Pi assistant message kept for replay. It
// travels through session history untouched; only Pi may interpret Message.
type piTurn struct {
	Message     json.RawMessage `json:"message"`
	ExtraTokens int             `json:"-"`
}

// piClient adapts the bridge to OCR's LLMClient contract. Each request starts
// and reaps its own bridge process; OCR keeps running the tools.
type piClient struct {
	providerID string
	model      string
	timeout    time.Duration
}

func newPiClient(ep ResolvedEndpoint) LLMClient {
	id, _, _ := pibridge.ProviderID(ep.Provider)
	return &piClient{providerID: id, model: ep.Model, timeout: ep.Timeout}
}

// piModelRequiredError is shared by the resolver and the client so both point
// at the same two commands.
func piModelRequiredError(provider string) error {
	return fmt.Errorf("Pi provider %q requires a model; pass --model or run 'ocr config set model <id>'", provider)
}

func (c *piClient) CompletionsWithCtx(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	model := req.Model
	if model == "" {
		model = c.model
	}
	if model == "" {
		return nil, piModelRequiredError(pibridge.ProviderPrefix + c.providerID)
	}
	messages, err := piRequestMessages(req.Messages)
	if err != nil {
		return nil, err
	}
	request := pibridge.Request{
		Op:          pibridge.OpComplete,
		Provider:    c.providerID,
		Model:       model,
		Messages:    messages,
		Tools:       piRequestTools(req.Tools),
		ToolChoice:  req.ToolChoice,
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
		SessionID:   piSessionID(ctx, req.SessionID),
	}
	if request.ToolChoice != "" && request.ToolChoice != "auto" && request.ToolChoice != "none" {
		return nil, fmt.Errorf("tool choice %q is not supported by the Pi backend", request.ToolChoice)
	}
	ctx, cancel := c.requestContext(ctx)
	defer cancel()

	response, err := pibridge.Call(ctx, request)
	if err != nil {
		return nil, c.describeError(err, model)
	}
	if response.Completion == nil {
		return nil, fmt.Errorf("Pi returned no completion for provider %q", c.providerID)
	}
	return piChatResponse(*response.Completion)
}

func (c *piClient) requestContext(ctx context.Context) (context.Context, context.CancelFunc) {
	limit := c.timeout
	if limit <= 0 {
		limit = piDefaultTimeout
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= limit {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, limit)
}

func (c *piClient) describeError(err error, model string) error {
	var be *pibridge.BridgeError
	if !errors.As(err, &be) {
		return err
	}
	switch be.Code {
	case pibridge.CodeUnknownProvider:
		return fmt.Errorf("Pi provider %q is not known; run 'ocr pi providers'", c.providerID)
	case pibridge.CodeUnknownModel:
		return fmt.Errorf("Pi model %q is not available for provider %q; run 'ocr pi models %s'", model, c.providerID, c.providerID)
	case pibridge.CodeAuthRequired:
		return fmt.Errorf("Pi provider %q has no usable credentials; run 'ocr pi login %s'", c.providerID, c.providerID)
	case pibridge.CodeInvalidRequest:
		if be.Message == "" {
			return fmt.Errorf("Pi rejected the request for provider %q", c.providerID)
		}
		return fmt.Errorf("Pi rejected the request for provider %q: %s", c.providerID, be.Message)
	default:
		if be.Message != "" {
			return fmt.Errorf("Pi request failed for provider %q model %q: %s", c.providerID, model, be.Message)
		}
		return fmt.Errorf("Pi request failed for provider %q model %q", c.providerID, model)
	}
}

func piSessionID(ctx context.Context, requestSessionID string) string {
	if requestSessionID != "" {
		return requestSessionID
	}
	return SessionKeyFromContext(ctx)
}

func piRequestTools(tools []ToolDef) []pibridge.Tool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]pibridge.Tool, 0, len(tools))
	for _, tool := range tools {
		out = append(out, pibridge.Tool{
			Name:        tool.Function.Name,
			Description: tool.Function.Description,
			Parameters:  tool.Function.Parameters,
		})
	}
	return out
}

func piRequestMessages(messages []Message) ([]pibridge.Message, error) {
	out := make([]pibridge.Message, 0, len(messages))
	for _, message := range messages {
		pm := pibridge.Message{Role: message.Role, Text: message.ExtractText()}
		switch message.Role {
		case "system", "user":
		case "assistant":
			for _, call := range message.ToolCalls {
				pm.ToolCalls = append(pm.ToolCalls, pibridge.ToolCall{
					ID:        call.ID,
					Name:      call.Function.Name,
					Arguments: call.Function.Arguments,
				})
			}
			// Only this adapter may reinterpret a Pi turn, and only while the
			// provider and model still match their origin.
			if turn, ok := message.Native.Payload.(piTurn); ok && len(turn.Message) > 0 {
				pm.Native = string(turn.Message)
			}
		case "tool":
			pm.ToolCallID = message.ToolCallID
		default:
			return nil, fmt.Errorf("message role %q cannot be sent to the Pi backend", message.Role)
		}
		out = append(out, pm)
	}
	return out, nil
}

func piChatResponse(completion pibridge.Completion) (*ChatResponse, error) {
	switch completion.StopReason {
	case "stop", "tool_calls", "length":
	default:
		if completion.StopReason == "" {
			return nil, errors.New("Pi returned no stop reason")
		}
		return nil, fmt.Errorf("Pi returned an unsuccessful stop reason %q", completion.StopReason)
	}
	content := completion.Text
	var contentPtr *string
	if content != "" || len(completion.ToolCalls) == 0 {
		contentPtr = &content
	}
	toolCalls := make([]ToolCall, 0, len(completion.ToolCalls))
	for _, call := range completion.ToolCalls {
		toolCalls = append(toolCalls, ToolCall{
			ID:   call.ID,
			Type: "function",
			Function: FunctionCall{
				Name:      call.Name,
				Arguments: call.Arguments,
			},
		})
	}
	native := NativeTurn{Family: "pi"}
	if len(strings.TrimSpace(string(completion.Native))) > 0 {
		native.Payload = piTurn{
			Message:     completion.Native,
			ExtraTokens: piNativeExtraTokens(string(completion.Native)),
		}
	}
	response := &ChatResponse{
		ID:    completion.ID,
		Model: completion.Model,
		Choices: []Choice{{
			FinishReason: completion.StopReason,
			Message: ResponseMessage{
				Role:             "assistant",
				Content:          contentPtr,
				ReasoningContent: completion.Reasoning,
				ToolCalls:        toolCalls,
				Native:           native,
			},
		}},
	}
	if completion.Usage != nil {
		total := completion.Usage.TotalTokens
		if total == 0 {
			total = completion.Usage.Input + completion.Usage.Output + completion.Usage.CacheRead + completion.Usage.CacheWrite
		}
		response.Usage = &UsageInfo{
			TotalTokens:      total,
			PromptTokens:     completion.Usage.Input,
			CompletionTokens: completion.Usage.Output,
			CacheReadTokens:  completion.Usage.CacheRead,
			CacheWriteTokens: completion.Usage.CacheWrite,
		}
	}
	return response, nil
}

// piNativeExtraTokens estimates the replay state that OCR's text and tool-call
// accounting does not cover: thinking blocks and their signatures.
func piNativeExtraTokens(native string) int {
	var message struct {
		Content []struct {
			Type              string `json:"type"`
			Thinking          string `json:"thinking"`
			ThinkingSignature string `json:"thinkingSignature"`
		} `json:"content"`
	}
	if err := json.Unmarshal([]byte(native), &message); err != nil {
		return 0
	}
	var total int
	for _, block := range message.Content {
		if block.Type != "thinking" {
			continue
		}
		total += len(block.Thinking) + len(block.ThinkingSignature)
	}
	return total / 4
}
