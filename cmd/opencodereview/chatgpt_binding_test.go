// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/chatgptauth"
	"github.com/alibaba/open-code-review/internal/session"
	"github.com/spf13/cobra"
)

func TestChatGPTBindingCLI(t *testing.T) {
	home := freshOCRHome(t)
	t.Setenv("OCR_HOME", home)
	repo, err := resolveRepoDir(initResumeRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	store, err := chatgptauth.DefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(store.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	a := chatgptauth.Auth{Issuer: chatgptauth.Issuer, ClientID: "private-client", Subject: "private-user",
		Email: "private@example.invalid", AccessToken: "private-token", Scopes: strings.Fields(chatgptauth.Scope), ExpiresAt: time.Now().Add(time.Hour)}
	b := a
	b.ClientID = "other-client"
	b.ExpiresAt = time.Now().Add(-time.Hour)
	b.RefreshToken = "other-refresh"
	data, err := json.Marshal(chatgptauth.Database{Accounts: []chatgptauth.Auth{a, b}, Active: a.ClientID})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Dir, "accounts.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	registration := func() string {
		t.Helper()
		var out bytes.Buffer
		cmd := &cobra.Command{}
		cmd.SetContext(t.Context())
		cmd.SetOut(&out)
		cmd.Flags().Bool("registration-id", true, "")
		if err := authStatusCmd.RunE(cmd, nil); err != nil || out.Len() != 65 {
			t.Fatal("expected only an opaque ID", err)
		}
		return strings.TrimSpace(out.String())
	}
	writeConfig := func(cfg map[string]any) {
		t.Helper()
		data, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, "config.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	configure := func(id any, model string) {
		t.Helper()
		cfg := map[string]any{"provider": "chatgpt", "providers": map[string]any{"chatgpt": map[string]string{"model": model}}}
		if id != "" {
			cfg["expected_chatgpt_registration"] = id
		}
		writeConfig(cfg)
	}
	var calls bindingTransport
	expected := registration()
	old := http.DefaultTransport
	http.DefaultTransport = &calls
	defer func() { http.DefaultTransport = old }()
	run := func(args ...string) jsonOutput {
		t.Helper()
		out, stderr, err := runReviewCapturingBoth(t, repo, "json", args...)
		for _, private := range []string{expected, a.ClientID, a.Subject, a.AccessToken, a.Email} {
			if strings.Contains(out+stderr, private) {
				t.Fatal("private value in review output")
			}
		}
		var result jsonOutput
		if err != nil || json.Unmarshal([]byte(out), &result) != nil || result.Manifest == nil {
			t.Fatal("expected a review manifest", err, stderr)
		}
		return result
	}
	configure("", "fixture")
	plain := run()
	if plain.Manifest.Execution.ChatGPTBinding != (session.ChatGPTBinding{}) {
		t.Fatal("unexpected binding by default")
	}
	configure(strings.Repeat("0", 64), "")
	beforePreview := calls.Load()
	if _, _, err := runReviewCapturingBoth(t, repo, "json", "--preview"); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != beforePreview {
		t.Fatal("preview contacted the provider")
	}
	configure(expected, "fixture")
	result := run()
	m := result.Manifest
	digest := sha256.Sum256([]byte("ocr.chatgpt-binding/v1\x00" + expected + "\x00" + result.SessionID))
	proof := m.Execution.ChatGPTBinding
	if len(m.Coverage.Completed) != 1 || proof.RunID != m.RunID || proof.RunID != result.SessionID || proof.SHA256 != hex.EncodeToString(digest[:]) ||
		m.Execution.RuleConfigSHA256 != plain.Manifest.Execution.RuleConfigSHA256 {
		t.Fatal("incorrect binding, coverage or rule identity")
	}
	path, err := session.SessionFilePath(repo, result.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	trace, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{expected, a.ClientID, a.Subject, a.AccessToken, a.Email} {
		if bytes.Contains(trace, []byte(private)) {
			t.Fatal("private value in session")
		}
	}

	// Restore the checkpoint under a new session ID and keep the original binding.
	item := m.Coverage.Completed[0]
	parent := session.New(repo, "", m.Execution.Model, session.SessionOptions{ReviewMode: session.ReviewModeRange})
	parent.RecordReviewItemDone(item.Path, "", "", item.Fingerprint, nil)
	m.RunID = parent.SessionID
	parent.SetFinalManifest(m)
	if err := parent.Finalize(); err != nil {
		t.Fatal(err)
	}
	calls.Store(0)
	reject := func(id, reason string, args ...string) {
		t.Helper()
		out, _, err := runReviewCapturingBoth(t, repo, "json", append([]string{"--resume", id}, args...)...)
		if out != "" || err == nil || !strings.Contains(err.Error(), reason) || calls.Load() != 0 {
			t.Fatalf("expected rejection before provider access, got %d requests: %v", calls.Load(), err)
		}
		if reason == "resume rejected:" && !strings.HasPrefix(err.Error(), "resume rejected: ") {
			t.Fatal("lost resume diagnostic", err)
		}
	}
	reject(plain.SessionID, "resume rejected:")
	for _, invalid := range []any{"invalid", strings.Repeat("x", 64), strings.Repeat("A", 64), nil, 1} {
		configure(invalid, "fixture")
		reject(parent.SessionID, "invalid expected_chatgpt_registration")
	}
	configure(expected, "fixture")
	reject(parent.SessionID, "requires the chatgpt provider", "--provider", "openai")
	configure("", "")
	reject(parent.SessionID, "resume rejected:")
	// Without the last record, OCR can't verify the original registration.
	if err := os.Truncate(path, int64(len(trace)-1)); err != nil {
		t.Fatal(err)
	}
	reject(result.SessionID, "interrupted before it closed")
	if err := os.Remove(filepath.Join(home, "config.json")); err != nil {
		t.Fatal(err)
	}
	reject(parent.SessionID, "resume rejected:")
	configure(expected, "")
	if err := store.Select(t.Context(), b.ClientID); err != nil {
		t.Fatal(err)
	}
	reject(parent.SessionID, "binding mismatch")
	// B needs both a refresh and model discovery. Neither should start.
	configure(registration(), "")
	reject(parent.SessionID, "resume rejected:")
	reject(parent.SessionID, "resume rejected:", "--provider", "openai")
	configure("", "")
	reject(parent.SessionID, "resume rejected:")
	if err := store.Select(t.Context(), a.ClientID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ key, override string }{{"chatgpt", ""}, {"chatgpt", "chatgpt"}, {" ChatGPT ", "chatgpt"}} {
		entries := map[string]any{tc.key: map[string]string{}}
		if tc.key == " ChatGPT " {
			entries["chatgpt"] = map[string]string{"model": "other-model"}
		}
		writeConfig(map[string]any{
			"provider": " ChatGPT ", "model": "fixture",
			"providers":                     entries,
			"expected_chatgpt_registration": registration(),
		})
		args := []string{"--resume", parent.SessionID}
		if tc.override != "" {
			args = append(args, "--provider", tc.override)
		}
		child := run(args...)
		if len(child.Manifest.Coverage.Reused) != 1 || calls.Load() != 0 || child.Manifest.ParentRunID != parent.SessionID ||
			child.Manifest.Execution.ChatGPTBinding != session.NewChatGPTBinding(expected, child.SessionID) {
			t.Fatal("expected reuse under the original registration with a new run binding")
		}
	}
}

type bindingTransport struct{ atomic.Int32 }

func (c *bindingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	c.Add(1)
	if req.URL.Path != "/v1/responses" {
		return nil, fmt.Errorf("unexpected provider request to %s", req.URL.Path)
	}
	const event = `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"function_call","namespace":"ocr","name":"task_done","call_id":"call","id":"fc","arguments":"{}","status":"completed"}],"usage":{"input_tokens":5,"output_tokens":1,"total_tokens":6}}}`
	return &http.Response{StatusCode: 200, Request: req, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(event + "\n\n"))}, nil
}
