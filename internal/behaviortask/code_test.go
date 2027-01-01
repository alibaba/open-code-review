// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package behaviortask

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/model"
)

func TestDiffObservationReportsOnlyActualExcerpts(test *testing.T) {
	input := fixture(test)
	for index := range input.Diffs {
		if input.Diffs[index].NewPath == "main.go" {
			input.Diffs[index].Diff = "@@ -1 +1 @@\n-old\n+" + strings.Repeat("x", 2049)
		}
	}
	runner := newTestRunner(test, input, func(context.Context, llm.ChatRequest) (*llm.ChatResponse, error) {
		return response("submit_analysis", marshal(test, validAnalysis(input))), nil
	}, nil)
	for _, sample := range []struct {
		args      string
		truncated bool
	}{
		{`{"path_array":["main.go","deleted.go"]}`, true},
		{`{"path_array":["deleted.go"]}`, false},
	} {
		outcome, err := runner.dispatch(context.Background(), "file_read_diff", sample.args)
		if err != nil {
			test.Fatal(err)
		}
		var observation Observation
		if err := json.Unmarshal([]byte(outcome.Content), &observation); err != nil {
			test.Fatal(err)
		}
		if observation.Truncated != sample.truncated || strings.Contains(outcome.Content, `"continuation":`) ||
			strings.Contains(observation.ReturnedContent, "\nNote:") ||
			strings.Contains(observation.ReturnedContent, "[line truncated,") != sample.truncated ||
			!strings.Contains(observation.ReturnedContent, "deleted workflow") {
			test.Fatalf("unexpected diff observation: %+v", observation)
		}
	}
	result, err := runner.Run(test.Context())
	if err != nil || len(result.Warnings) != 1 || result.Warnings[0].Type != "observation_truncated" ||
		result.Warnings[0].File != "obs-000001" || result.Warnings[0].Message != "file_read_diff output was truncated." {
		test.Fatalf("unexpected truncation warnings: %+v, %v", result.Warnings, err)
	}
}

func TestCodeScopeAndObservationLocations(test *testing.T) {
	input := fixture(test)
	input.Diffs = append(input.Diffs, model.Diff{OldPath: ".env", NewPath: ".env", Diff: "SECRET"}, model.Diff{OldPath: "excluded.go", NewPath: "excluded.go", Diff: "EXCLUDED"})
	runner := newTestRunner(test, input, nil, nil)
	for _, testCase := range []struct {
		name, args, want, absent string
		locations                int
	}{
		{"file_read", `{"file_path":"deleted.go","side":"old"}`, "deleted workflow", "", 2},
		{"file_read", `{"file_path":"deleted.go"}`, "unavailable", "deleted workflow", 0},
		{"file_read", `{"file_path":"consumer.go","side":"old"}`, "consumer", "", 3},
		{"file_read", `{"file_path":"consumer.go"}`, "unavailable", "consumer\n", 0},
		{"file_read", `{"file_path":"renamed.go"}`, "consumer", "", 3},
		{"file_read", `{"file_path":".env"}`, "unavailable", "SECRET", 0},
		{"file_read", `{"file_path":"excluded.go"}`, "unavailable", "EXCLUDED", 0},
		{"file_read", `{"file_path":"../main.go"}`, "unavailable", "old value", 0},
		{"code_search", `{"search_text":"old value","side":"old"}`, "old value", "SECRET", 2},
		{"code_search", `{"search_text":"old value","file_patterns":[":(exclude)main.go"]}`, "old value", "EXCLUDED", 1},
		{"code_search", `{"search_text":"SECRET","file_patterns":[".env"]}`, "No matches", "SECRET old", 0},
		{"code_search", `{"search_text":"not-matched-anywhere"}`, "No matches", "", 0},
		{"file_find", `{"query_name":"env"}`, "No authorized files", ".env", 0},
		{"file_find", `{"query_name":"consumer","side":"old"}`, "consumer.go", "", 0},
		{"file_read_diff", `{"path_array":["deleted.go"]}`, "deleted workflow", "SECRET", 1},
		{"file_read_diff", `{"path_array":["main.go"]}`, "new value", "SECRET", 4},
		{"file_read_diff", `{"path_array":[".env"]}`, "diff not found", "SECRET", 0},
	} {
		test.Run(testCase.name+testCase.args, func(test *testing.T) {
			outcome, err := runner.dispatch(context.Background(), testCase.name, testCase.args)
			if err != nil {
				test.Fatal(err)
			}
			var observation Observation
			if err := json.Unmarshal([]byte(outcome.Content), &observation); err != nil {
				test.Fatal(err)
			}
			lineCount := 0
			for _, location := range observation.Locations {
				lineCount += location.EndLine - location.StartLine + 1
			}
			if !strings.Contains(observation.ReturnedContent, testCase.want) || (testCase.absent != "" && strings.Contains(observation.ReturnedContent, testCase.absent)) || lineCount != testCase.locations {
				test.Fatalf("observation: %+v", observation)
			}
			if observation.ContentHash != contentHash(observation.ReturnedContent) || observation.ComparisonID != runner.code.comparison.ID {
				test.Fatal("invalid observation identity")
			}
		})
	}
	for _, args := range []string{`{"file_path":"main.go","side":"HEAD"}`, `{"file_path":"main.go","ref":"HEAD"}`, `{"file_path":"main.go","start_line":1.5}`} {
		if _, err := runner.dispatch(context.Background(), "file_read", args); err == nil {
			test.Fatalf("accepted %s", args)
		}
	}
	if _, err := runner.dispatch(context.Background(), "file_read_diff", `{"path_array":["main.go"],"side":"old"}`); err == nil {
		test.Fatal("diff accepted side")
	}
	if runner.code.scope[len(runner.code.scope)-1].ExcludedReason == "" {
		test.Fatal("exclusion missing from scope")
	}
	for _, filePath := range []string{".env", ".env.production", "nested/.ssh/config", "secret.pem", "key.key", ".netrc", "id_ed25519", ".dockercfg", "nested/_netrc", "id_ecdsa", ".git-credentials", "..", "../x", "a/../b", "/etc/passwd", "x\ny", "a:b", "a\\b", ".git/config"} {
		if safePath(filePath) {
			test.Errorf("unsafe path accepted: %q", filePath)
		}
	}
}

func TestFileReadLineArgsDispatch(test *testing.T) {
	input := fixture(test)
	if err := os.WriteFile(filepath.Join(input.RepoDir, "range.txt"), []byte("a\nb\nc\nd\ne\nf\ng\nh\ni"), 0600); err != nil {
		test.Fatal(err)
	}
	git(test, input.RepoDir, "add", "range.txt")
	git(test, input.RepoDir, "commit", "-qm", "Add line range fixture")
	input.Resolution.ResolvedHead = git(test, input.RepoDir, "rev-parse", "HEAD")
	runner := newTestRunner(test, input, nil, nil)
	for _, field := range []string{"start_line", "end_line"} {
		property := runner.schemas["file_read"].Schema().Properties[field]
		if property == nil || property.Type != "integer" {
			test.Fatalf("file_read must advertise %s as an integer", field)
		}
	}
	for _, raw := range []string{
		`{"file_path":"range.txt","start_line":"5","end_line":"8"}`,
		`{"file_path":"range.txt","start_line":5,"end_line":8}`,
	} {
		outcome, err := runner.dispatch(test.Context(), "file_read", raw)
		if err != nil {
			test.Fatal(err)
		}
		var observation Observation
		if err := json.Unmarshal([]byte(outcome.Content), &observation); err != nil {
			test.Fatal(err)
		}
		if !strings.Contains(observation.ReturnedContent, "LINE_RANGE: 5-8\n5|e\n6|f\n7|g\n8|h\n") ||
			len(observation.Locations) != 1 || observation.Locations[0].StartLine != 5 || observation.Locations[0].EndLine != 8 {
			test.Fatalf("unexpected range for %s: %+v", raw, observation)
		}
	}
	for _, value := range []any{" ", "0.5", "9223372036854775808", 1e100, true} {
		raw := marshal(test, map[string]any{"file_path": "range.txt", "end_line": value})
		if _, err := runner.dispatch(test.Context(), "file_read", raw); err == nil {
			test.Errorf("dispatch accepted %s", raw)
		}
	}
}

func TestTruncationAndObservationRanges(test *testing.T) {
	input := fixture(test)
	if err := os.WriteFile(filepath.Join(input.RepoDir, "large.go"), []byte(strings.Repeat("needle\n", 600)), 0600); err != nil {
		test.Fatal(err)
	}
	for index := range 101 {
		if err := os.WriteFile(filepath.Join(input.RepoDir, fmt.Sprintf("listed-%03d.go", index)), []byte("text"), 0600); err != nil {
			test.Fatal(err)
		}
	}
	git(test, input.RepoDir, "add", ".")
	git(test, input.RepoDir, "commit", "-qm", "Large fixture")
	input.Resolution.ResolvedHead = git(test, input.RepoDir, "rev-parse", "HEAD")
	runner := newTestRunner(test, input, nil, nil)
	for _, call := range []struct{ name, args string }{
		{"file_read", `{"file_path":"large.go"}`},
		{"code_search", `{"search_text":"needle","file_patterns":["large.go"]}`},
		{"file_find", `{"query_name":"listed-"}`},
	} {
		outcome, err := runner.dispatch(context.Background(), call.name, call.args)
		if err != nil {
			test.Fatal(err)
		}
		var observation Observation
		if err := json.Unmarshal([]byte(outcome.Content), &observation); err != nil {
			test.Fatal(err)
		}
		if !observation.Truncated || observation.Continuation == "" {
			test.Fatalf("missing truncation: %+v", observation)
		}
		if call.name == "file_read" {
			if len(observation.Locations) != 1 || observation.Locations[0].EndLine != 500 {
				test.Fatal("wrong returned range")
			}

		}
	}

}

func TestFrozenRevisionDoesNotReadWorkspace(test *testing.T) {
	input := fixture(test)
	if err := os.WriteFile(filepath.Join(input.RepoDir, "main.go"), []byte("WORKSPACE SECRET"), 0600); err != nil {
		test.Fatal(err)
	}
	runner := newTestRunner(test, input, nil, nil)
	outcome, err := runner.dispatch(context.Background(), "file_read", `{"file_path":"main.go"}`)
	if err != nil || strings.Contains(outcome.Content, "WORKSPACE") || !strings.Contains(outcome.Content, "new value") {
		test.Fatalf("workspace fallback: %s, %v", outcome.Content, err)
	}
	input.Resolution.ResolvedBase = strings.Repeat("f", 40)
	if _, err := prepareCodeTools(context.Background(), input); err == nil {
		test.Fatal("missing old revision accepted")
	}
	input.Resolution = diff.InputResolution{ResolvedHead: "HEAD"}
	if _, err := prepareCodeTools(context.Background(), input); err == nil {
		test.Fatal("moving ref accepted")
	}
}

func TestDispatchStringTypedBooleanOptions(test *testing.T) {
	runner := newTestRunner(test, fixture(test), nil, nil)
	observe := func(name, args string) Observation {
		test.Helper()
		outcome, err := runner.dispatch(context.Background(), name, args)
		if err != nil {
			test.Fatalf("%s %s: %v", name, args, err)
		}
		var observation Observation
		if err := json.Unmarshal([]byte(outcome.Content), &observation); err != nil {
			test.Fatal(err)
		}
		return observation
	}
	for _, pair := range [][2]string{
		{`{"search_text":"OLD VALUE","side":"old","case_sensitive":true}`, `{"search_text":"OLD VALUE","side":"old","case_sensitive":"true"}`},
		{`{"search_text":"old value","side":"old","case_sensitive":false}`, `{"search_text":"old value","side":"old","case_sensitive":"false"}`},
		{`{"search_text":"old val+ue","side":"old","use_perl_regexp":true}`, `{"search_text":"old val+ue","side":"old","use_perl_regexp":"true"}`},
	} {
		native, stringy := observe("code_search", pair[0]), observe("code_search", pair[1])
		if native.ReturnedContent != stringy.ReturnedContent {
			test.Errorf("%s returned %q, %s returned %q", pair[1], stringy.ReturnedContent, pair[0], native.ReturnedContent)
		}
	}
	if got := observe("file_find", `{"query_name":"CONSUMER","side":"old","case_sensitive":"true"}`); strings.Contains(got.ReturnedContent, "consumer.go") {
		test.Errorf(`case_sensitive "true" matched across case: %q`, got.ReturnedContent)
	}
	if got := observe("file_find", `{"query_name":"CONSUMER","side":"old","case_sensitive":"false"}`); !strings.Contains(got.ReturnedContent, "consumer.go") {
		test.Errorf(`case_sensitive "false" missed consumer.go: %q`, got.ReturnedContent)
	}
	for _, call := range []struct{ name, args, field string }{
		{"code_search", `{"search_text":"not-matched-anywhere","case_sensitive":"junk"}`, "case_sensitive"},
		{"code_search", `{"search_text":"not-matched-anywhere","use_perl_regexp":"1"}`, "use_perl_regexp"},
		{"file_find", `{"query_name":"not-matched-anywhere","case_sensitive":"junk"}`, "case_sensitive"},
		{"file_find", `{"query_name":"x","case_sensitive":null}`, "case_sensitive"},
	} {
		if _, err := runner.dispatch(context.Background(), call.name, call.args); err == nil || !strings.Contains(err.Error(), call.field) {
			test.Errorf("%s %s: err = %v, want an error naming %s", call.name, call.args, err, call.field)
		}
	}
	if got := observe("code_search", `{"search_text":"true","side":"old"}`); got.Arguments["search_text"] != "true" {
		test.Errorf("text argument changed: %#v", got.Arguments["search_text"])
	}
}
