// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package adapter

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	acp "github.com/coder/acp-go-sdk"
)

func TestPromptForwardsQuotedValues(t *testing.T) {
	dir := testGitDir(t)
	for path, content := range map[string]string{
		"docs/review context.md":         "Check transaction retries.\n",
		"src/payment service/handler.go": "package payment\n",
	} {
		path = filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		input string
		want  []string
	}{
		{`/review --background "Check transaction retries"`, []string{"review", "--background", "Check transaction retries"}},
		{`/review --background-file "docs/review context.md"`, []string{"review", "--background-file", "docs/review context.md"}},
		{`/scan --path "src/payment service/handler.go" --background='Check retry safety'`, []string{"scan", "--path", "src/payment service/handler.go", "--background=Check retry safety"}},
	} {
		t.Run(tc.input, func(t *testing.T) {
			runner := &captureRunner{}
			agent := NewAgent("ocr", runner)
			session, err := agent.NewSession(context.Background(), acp.NewSessionRequest{Cwd: dir})
			if err != nil {
				t.Fatal(err)
			}
			response, err := agent.Prompt(context.Background(), acp.PromptRequest{
				SessionId: session.SessionId,
				Prompt:    []acp.ContentBlock{acp.TextBlock(tc.input)},
			})
			if err != nil || response.StopReason != acp.StopReasonEndTurn || len(runner.requests) != 1 {
				t.Fatalf("response=%+v error=%v OCR runs=%d", response, err, len(runner.requests))
			}
			request := runner.requests[0]
			want := append(tc.want, "--format", "json", "--audience", "human", "--color", "never")
			if request.CWD != dir || !slices.Equal(request.Args, want) {
				t.Fatalf("request = %+v, want cwd=%q argv=%q", request, dir, want)
			}
		})
	}
}

func TestPromptRejectsInvalidQuotedValuesWithoutRunningOCR(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{`/scan --background "unfinished`, "Close the quoted value"},
		{`/scan --path " "`, "non-empty path"},
		{`/scan --path " , "`, "non-empty path"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			runner := &captureRunner{}
			agent := NewAgent("ocr", runner)
			notices := &noticeRecorder{}
			agent.SetAgentConnection(notices)
			session, err := agent.NewSession(context.Background(), acp.NewSessionRequest{Cwd: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			response, err := agent.Prompt(context.Background(), acp.PromptRequest{
				SessionId: session.SessionId,
				Prompt:    []acp.ContentBlock{acp.TextBlock(tc.input)},
			})
			metadata, _ := response.Meta["ocr"].(map[string]any)
			if err != nil || response.StopReason != acp.StopReasonEndTurn || metadata["kind"] != "rejected" || len(runner.requests) != 0 {
				t.Fatalf("response=%+v error=%v OCR runs=%d", response, err, len(runner.requests))
			}
			if !strings.Contains(notices.text, tc.want) {
				t.Fatalf("missing guidance: %q", notices.text)
			}
		})
	}
}
