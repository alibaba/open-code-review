// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package intent

import (
	"context"
	"strings"
	"testing"
)

func TestSlashQuotedValues(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		want  []string
	}{
		{"review background", `/review --background "Check transaction retries"`, []string{"review", "--background", "Check transaction retries"}},
		{"inline scan background", `/scan --background='Check transaction retries'`, []string{"scan", "--background=Check transaction retries"}},
		{"background file", `/review --background-file "docs/review context.md"`, []string{"review", "--background-file", "docs/review context.md"}},
		{"scan paths", `/scan --path "src/payment service,src/order service"`, []string{"scan", "--path", "src/payment service,src/order service"}},
		{"trim comma-separated paths", `/scan --path " a.go , b.go "`, []string{"scan", "--path", "a.go,b.go"}},
		{"empty background", `/review --background "" --no-filter`, []string{"review", "--background", "", "--no-filter"}},
		{"escaped quotes", `/review --background "Check the \"retry\" branch"`, []string{"review", "--background", `Check the "retry" branch`}},
		{"escaped backslash", `/review --background "Check \\n literals"`, []string{"review", "--background", `Check \n literals`}},
		{"literal expansion", `/scan --background 'Check $HOME and $(hostname)'`, []string{"scan", "--background", "Check $HOME and $(hostname)"}},
		{"quoted Windows path", `/scan --path "src\payment service\handler.go"`, []string{"scan", "--path", "src/payment service/handler.go"}},
		{"unquoted Windows path", `/scan --path src\service.go`, []string{"scan", "--path", "src/service.go"}},
		{"unquoted apostrophe", `/review --background don't`, []string{"review", "--background", "don't"}},
		{"quoted apostrophe", `/review --background "Don't change retry semantics"`, []string{"review", "--background", "Don't change retry semantics"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeLLM{}
			result, err := newTestParser(client, nil).Parse(context.Background(), tc.input, NewState())
			if err != nil {
				t.Fatal(err)
			}
			want := append(tc.want, "--format", "json", "--audience", "human", "--color", "never")
			if got := requireIntent(t, result); !equalArgs(got, want) {
				t.Fatalf("argv = %q, want %q", got, want)
			}
			if client.calls != 0 {
				t.Fatal("slash command called the parsing model")
			}
		})
	}
}

func TestSlashQuotingKeepsValidation(t *testing.T) {
	for _, input := range []string{
		`/scan --path ""`,
		`/scan --path=""`,
		`/scan --path " "`,
		`/scan --path " , "`,
		`/scan --path existing.go --path ","`,
		`/review --from "" --to main`,
		`/review --format "yaml"`,
		`/scan --path "../outside file.go"`,
		`/review --background "valid text" unexpected`,
	} {
		t.Run(input, func(t *testing.T) {
			result, err := newTestParser(nil, nil).Parse(context.Background(), input, NewState())
			if err != nil {
				t.Fatal(err)
			}
			requireReject(t, result)
		})
	}
}

func TestSlashUnterminatedQuoteClearsPending(t *testing.T) {
	for _, input := range []string{`/scan --background "unfinished`, `/review --background='unfinished`} {
		t.Run(input, func(t *testing.T) {
			parser := newTestParser(nil, nil)
			state := NewState()
			if _, err := parser.Parse(context.Background(), "/review --from main", state); err != nil {
				t.Fatal(err)
			}
			result, err := parser.Parse(context.Background(), input, state)
			if err != nil {
				t.Fatal(err)
			}
			if rejection := requireReject(t, result); !strings.Contains(rejection.Reason, "unterminated") || !strings.Contains(rejection.Hint, "quote") {
				t.Fatalf("unhelpful rejection: %+v", rejection)
			}
			if state.Pending() != nil {
				t.Fatal("malformed command retained the previous review target")
			}
		})
	}
}
