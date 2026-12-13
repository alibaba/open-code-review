// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/gitcmd"
	"github.com/alibaba/open-code-review/internal/knowledge"
)

func TestMemorySyncCarriesHistoricalFeedbackIntoLaterReview(t *testing.T) {
	const (
		checkout      = "billing/checkout.go"
		amount        = "billing/amount.go"
		amountTest    = "billing/amount_test.go"
		importer      = "billing/import.go"
		otherImport   = "shipping/import.go"
		feedbackID    = "checkout-pr-32-feedback"
		feedbackDate  = "2025-01-02T12:00:00Z"
		trainingDate  = "2025-01-04T12:00:00Z"
		oldCheckout   = "func checkoutAmount(raw float64) float64 { return float64(int(raw)) }"
		fixedCheckout = "func checkoutAmount(raw float64) float64 { return normalizeAmount(raw) }"
		lossless      = "func normalizeAmount(raw float64) float64 { return raw }"
		assertion     = "\tif got := normalizeAmount(12.75); got != 12.75 {"
		proposed      = "func importAmount(raw float64) float64 { return normalizeAmount(float64(int(raw))) }"
		feedback      = "Preserve fractional billing units through normalizeAmount. Casting to an integer first loses the fractional part."
		claim         = "Billing callers must preserve fractional units when passing an amount to normalizeAmount."
	)
	startFakeLLM(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Messages) != 1 || len(request.Messages[0].Content) != 1 {
			t.Errorf("invalid extraction request: %v", err)
			http.Error(w, "invalid extraction request", http.StatusBadRequest)
			return
		}
		var sources []struct {
			ID, Kind, Path, Reference, Text string
		}
		if err := json.Unmarshal([]byte(request.Messages[0].Content[0].Text), &sources); err != nil {
			t.Errorf("decode extraction corpus: %v", err)
			http.Error(w, "invalid extraction corpus", http.StatusBadRequest)
			return
		}
		sourceID := func(kind, path, reference, quote string) string {
			for _, source := range sources {
				if source.Kind == kind && source.Path == path && source.Reference == reference && strings.Contains(source.Text, quote) {
					return source.ID
				}
			}
			return ""
		}
		note := sourceID("discussion", checkout, feedbackID, feedback)
		code := sourceID("code", amount, "", lossless)
		test := sourceID("test", amountTest, "", assertion)
		records := []map[string]any{}
		if note != "" && code != "" && test != "" {
			records = append(records, map[string]any{
				"category": knowledge.CategoryBusinessRule, "claim": claim, "scope": "billing",
				"identifiers": []string{"normalizeAmount"},
				"citations": []map[string]string{
					{"source": note, "quote": feedback},
					{"source": code, "quote": lossless},
					{"source": test, "quote": assertion},
				},
			})
		}
		reply, err := json.Marshal(map[string]any{"records": records})
		if err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"id": "extract-feedback", "type": "message", "role": "assistant", "model": "claude-test", "stop_reason": "end_turn",
			"content": []map[string]string{{"type": "text", "text": string(reply)}},
			"usage":   map[string]int{"input_tokens": 10, "output_tokens": 5},
		}); err != nil {
			t.Error(err)
		}
	}))

	ctx := t.Context()
	t.Setenv("GIT_AUTHOR_DATE", "2025-01-01T12:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2025-01-01T12:00:00Z")
	repo := initTestGitRepo(t)
	for _, dir := range []string{"billing", "shipping"} {
		if err := os.Mkdir(filepath.Join(repo, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	billingFile := func(body string) string { return "package billing\n\n" + body + "\n" }
	testFile := "package billing\n\nimport \"testing\"\n\nfunc TestNormalizeAmount(t *testing.T) {\n" +
		assertion + "\n\t\tt.Fatalf(\"expected fractional units, got %v\", got)\n\t}\n}\n"
	commitFile(t, repo, checkout, billingFile(oldCheckout), "Introduce checkout amount rounding")
	original := revParse(t, repo, "HEAD")
	t.Setenv("GIT_AUTHOR_DATE", "2025-01-03T12:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2025-01-03T12:00:00Z")
	commitFile(t, repo, amount, billingFile(lossless), "Normalize billing amounts without rounding")
	commitFile(t, repo, amountTest, testFile, "Cover fractional billing amounts")
	commitFile(t, repo, checkout, billingFile(fixedCheckout), "Preserve the fraction at checkout")
	training := revParse(t, repo, "HEAD")

	note := knowledge.Discussion{
		ID: feedbackID, Path: checkout, Body: feedback, ReviewID: "PR-32",
		UpdatedAt: feedbackDate, OriginalRevision: original, StartLine: 3, EndLine: 3, SourceQuote: oldCheckout,
	}
	dir := t.TempDir()
	archive, database := filepath.Join(dir, "discussions.json"), filepath.Join(dir, "memory.db")
	raw, err := json.Marshal([]knowledge.Discussion{note})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive, raw, 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cmd := newMemoryCommand()
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--repo", repo, "--memory-db", database, "sync", "--ref", training,
		"--as-of", trainingDate, "--scope", "billing", "--discussions", archive})
	if err := cmd.ExecuteContext(ctx); err != nil {
		t.Fatal(err)
	}
	var report memorySyncReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.Facts != 1 || report.DiscussionSources != 1 {
		t.Fatalf("sync must retain the historical comment and derive one supported rule: %s (%v)", out.String(), err)
	}

	t.Setenv("GIT_AUTHOR_DATE", "2025-01-05T12:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2025-01-05T12:00:00Z")
	reviewTime := time.Date(2025, 1, 6, 12, 0, 0, 0, time.UTC)
	cc := &commonContext{RepoDir: repo, GitRunner: gitcmd.New(1)}
	history := func(t *testing.T, db, head, changedPath string) (knowledge.Snapshot, string) {
		t.Helper()
		opts := reviewOptions{commit: head, memoryDB: db, reviewID: "PR-48", memoryTime: reviewTime}
		code, err := prepareReviewCodeTools(ctx, repo, opts, cc.GitRunner, nil)
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := reviewMemory(ctx, cc, opts, code)
		if err != nil {
			t.Fatal(err)
		}
		changes, err := diff.NewCommitProvider(repo, head, cc.GitRunner).GetDiff(ctx)
		if err != nil || len(changes) != 1 || changes[0].NewPath != changedPath {
			t.Fatalf("expected a review of %s only: %v (%v)", changedPath, changes, err)
		}
		return snapshot.ReviewHistory(changes, 32<<10)
	}

	commitFile(t, repo, importer, billingFile(proposed), "Import billing amounts with premature rounding")
	later := revParse(t, repo, "HEAD")
	selected, packet := history(t, database, later, importer)
	i := slices.IndexFunc(selected, func(f knowledge.Fact) bool { return f.Claim == claim })
	if i < 0 {
		t.Fatalf("later billing change did not receive the learned contract: %s", packet)
	}
	rule := selected[i]
	if rule.ID == "" || rule.Category != knowledge.CategoryBusinessRule || rule.Authority != knowledge.AuthorityInferred ||
		rule.Scope != "billing" || rule.Revision != training || !slices.Equal(rule.Identifiers, []string{"normalizeAmount"}) {
		t.Fatalf("unexpected learned rule: %+v", rule)
	}
	for _, expected := range []struct{ kind, path, currentPath, quote, reference, observedAt string }{
		{"discussion", checkout, "", feedback, feedbackID, feedbackDate},
		{"code", amount, amount, lossless, "", ""},
		{"test", amountTest, amountTest, assertion, "", ""},
	} {
		if !slices.ContainsFunc(rule.Citations, func(c knowledge.Citation) bool {
			return c.Kind == expected.kind && c.Path == expected.path && c.CurrentPath == expected.currentPath &&
				c.Quote == expected.quote && c.Reference == expected.reference && c.ObservedAt == expected.observedAt
		}) {
			t.Fatalf("missing citation %+v in %+v", expected, rule.Citations)
		}
	}
	type promptRecord struct {
		ID      string `json:"id"`
		Context string `json:"review_context"`
	}
	var records []promptRecord
	_, payload, _ := strings.Cut(packet, "\n")
	if err := json.Unmarshal([]byte(payload), &records); err != nil || !slices.ContainsFunc(records, func(record promptRecord) bool {
		return record.ID == rule.ID && record.Context == knowledge.StatusCandidate
	}) {
		t.Fatalf("review must receive the inferred rule as a candidate: %s (%v)", packet, err)
	}

	assertAbsent := func(t *testing.T, db, head, changedPath string) {
		t.Helper()
		selected, packet := history(t, db, head, changedPath)
		if slices.ContainsFunc(selected, func(f knowledge.Fact) bool { return f.ID == rule.ID }) || strings.Contains(packet, rule.ID) {
			t.Fatalf("unavailable or inapplicable rule reached the review: %s", packet)
		}
	}
	t.Run("without training", func(t *testing.T) {
		empty := filepath.Join(dir, "untrained.db")
		store, err := openMemory(ctx, empty, repo, cc.GitRunner, true)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
		assertAbsent(t, empty, later, importer)
	})
	t.Run("same identifier outside billing", func(t *testing.T) {
		commitFile(t, repo, otherImport, "package shipping\n\n"+lossless+"\n"+proposed+"\n", "Normalize a shipping amount")
		assertAbsent(t, database, revParse(t, repo, "HEAD"), otherImport)
	})
	t.Run("current contract changed", func(t *testing.T) {
		commitFile(t, repo, amount, billingFile(strings.Replace(lossless, "return raw", "return float64(int(raw))", 1)), "Adopt whole billing units")
		commitFile(t, repo, amountTest, strings.Replace(testFile, "got != 12.75", "got != 12", 1), "Cover the new whole unit contract")
		commitFile(t, repo, importer, billingFile("func importAmount(raw float64) float64 { return normalizeAmount(raw) }"), "Use current billing normalization")
		assertAbsent(t, database, revParse(t, repo, "HEAD"), importer)
	})
}
