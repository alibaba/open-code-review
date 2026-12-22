// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package adapter

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/acp/internal/intent"
	acp "github.com/coder/acp-go-sdk"
)

// cannedLLM is a scripted parsing model: it always returns one canned tool call.
type cannedLLM struct{ call intent.ToolCall }

func (f *cannedLLM) CallTool(context.Context, intent.LLMRequest) (intent.ToolCall, error) {
	return f.call, nil
}

// commitCleanFile commits a file so the checkout is clean: a workspace review
// over such a tree selects zero files.
func commitCleanFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"add", name},
		{"-c", "user.email=test@example.com", "-c", "user.name=test", "commit", "-m", "add " + name},
	} {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
}

// TestNaturalFollowUpWithScanPathsScansNamedFiles is the adapter-level
// regression for a natural-language follow-up whose parsing reply carries
// review plus scan.paths: the executed OCR request must be a scan of the named
// paths, not a workspace review that ends in "no items were selected" on a
// clean checkout.
func TestNaturalFollowUpWithScanPathsScansNamedFiles(t *testing.T) {
	root := testGitDir(t)
	commitCleanFile(t, root, "desk_example.py", "print('desk')\n")
	commitCleanFile(t, root, "other.py", "print('other')\n")

	runner := &captureRunner{}
	llm := &cannedLLM{call: intent.ToolCall{
		Name:      "submit_intent",
		Arguments: []byte(`{"action":"review","review":{"type":"workspace"},"scan":{"paths":["desk_example.py"]}}`),
	}}
	agent := NewAgent("ocr", runner, intent.NewParser(llm, nil))
	recorder := &noticeRecorder{}
	agent.SetAgentConnection(recorder)
	session, err := agent.NewSession(context.Background(), acp.NewSessionRequest{Cwd: root})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := agent.Prompt(context.Background(), acp.PromptRequest{
		SessionId: session.SessionId,
		Prompt:    []acp.ContentBlock{acp.TextBlock("check desk_example.py")},
	})
	if err != nil || resp.StopReason != acp.StopReasonEndTurn {
		t.Fatalf("prompt response = %+v, %v", resp, err)
	}
	if len(runner.requests) != 1 {
		t.Fatalf("OCR runs = %d, want 1: %+v", len(runner.requests), runner.requests)
	}
	want := []string{"scan", "--path", "desk_example.py", "--format", "json", "--audience", "human", "--color", "never"}
	if got := runner.requests[0].Args; !reflect.DeepEqual(got, want) {
		t.Fatalf("OCR argv = %v, want %v", got, want)
	}
	if strings.Contains(recorder.text, "Review skipped: no items were selected") {
		t.Fatalf("final message reports skipped review: %s", recorder.text)
	}
	if s := agent.sessions[session.SessionId]; s == nil || s.state.Pending() != nil {
		t.Fatalf("pending state not cleared after the turn")
	}
}
