// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/config/template"
	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/groupsyntax"
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
)

type groupingFixture struct {
	CaseID   string             `json:"case_id"`
	Mode     string             `json:"mode"`
	Proposal []groupingResponse `json:"proposal"`
	Files    []struct {
		Patch       string `json:"diff"`
		Source      string `json:"new_file_content"`
		Fingerprint string `json:"fingerprint"`
	} `json:"files"`
}

func TestGroupingReplay(test *testing.T) {
	path := os.Getenv("OCR_GROUPING_REPLAY")
	if path == "" {
		test.Skip("set OCR_GROUPING_REPLAY to a local JSONL fixture")
	}
	input, err := os.Open(path)
	if err != nil {
		test.Fatal(err)
	}
	defer input.Close()
	tpl, err := template.LoadDefault()
	if err != nil {
		test.Fatal(err)
	}
	decoder := json.NewDecoder(input)
	seen := make(map[string]bool)
	for {
		var fixture groupingFixture
		if err := decoder.Decode(&fixture); err == io.EOF {
			break
		} else if err != nil {
			test.Fatal(err)
		}
		if fixture.CaseID == "" || seen[fixture.CaseID] || len(fixture.Files) == 0 {
			test.Fatalf("invalid or duplicate fixture %q", fixture.CaseID)
		}
		seen[fixture.CaseID] = true
		replayGrouping(test, fixture, *tpl)
	}
	if len(seen) == 0 {
		test.Fatal("empty replay input")
	}
}

func hasAllGroupingFiles(prompt string, files []model.Diff) bool {
	for index, file := range files {
		row := fmt.Sprintf("[%d] %s", index, formatDiffEntry(file))
		_, rest, ok := strings.Cut(prompt, row)
		if !ok {
			return false
		}
		prompt = rest
	}
	return true
}

func metadataOnlyMessages(diffs []model.Diff, tpl template.Template) []llm.Message {
	fileList := buildFileList(diffs, nil)
	var messages []llm.Message
	for _, message := range tpl.GroupingTask.Messages {
		content := strings.ReplaceAll(message.Content, "{{file_list}}", fileList)
		messages = append(messages, llm.NewTextMessage(message.Role, content))
	}
	return messages
}

func replayGrouping(test *testing.T, fixture groupingFixture, tpl template.Template) {
	test.Helper()
	var diffs []model.Diff
	var indices []*int
	for index, file := range fixture.Files {
		parsed := diff.ParsePatch(file.Patch)
		if len(parsed) != 1 || parsed[0].IsDeleted || parsed[0].IsBinary || reviewItemFingerprint(fixture.Mode, parsed[0]) != file.Fingerprint {
			test.Fatalf("%s: invalid selected patch %d", fixture.CaseID, index)
		}
		parsed[0].NewFileContent = file.Source
		diffs = append(diffs, parsed[0])
		indices = append(indices, &index)
	}
	proposal := fixture.Proposal
	if proposal == nil {
		proposal = []groupingResponse{{Label: "fixture", Files: indices}}
	}
	response, err := json.Marshal(map[string][]groupingResponse{"groups": proposal})
	if err != nil {
		test.Fatal(err)
	}
	limit := llmloop.PromptTokenLimit(tpl.MaxTokens)
	candidate := &fakeGroupingClient{toolCalls: groupingCalls(string(response))}
	result := groupDiffs(test.Context(), diffs, candidate, "fake", tpl, limit, nil)
	totalChanged, _ := diffsChurn(diffs)
	eligible := len(diffs) > 1 && tpl.GroupingPlan(len(diffs), totalChanged) == template.GroupingViaLLM
	if candidate.called && !eligible {
		test.Fatalf("%s: unexpected grouping call", fixture.CaseID)
	}
	if fixture.Proposal != nil && !candidate.called {
		test.Fatalf("%s: cannot replay a proposal on the local path", fixture.CaseID)
	}
	if candidate.called && !hasAllGroupingFiles(candidate.gotReq.Messages[1].ExtractText(), diffs) {
		test.Fatalf("%s: grouping request omitted or reordered files", fixture.CaseID)
	}
	var partition [][]int
	var covered []int
	previous := -1
	for _, group := range result.groups {
		if len(group.Diffs) == 0 || len(group.Diffs) > maxFilesPerGroup {
			test.Fatalf("%s: invalid group size", fixture.CaseID)
		}
		var members []int
		for _, file := range group.Diffs {
			members = append(members, slices.Index(diffs, file))
		}
		if !slices.IsSorted(members) || members[0] <= previous {
			test.Fatalf("%s: unstable dispatch order", fixture.CaseID)
		}
		previous = members[0]
		partition = append(partition, members)
		covered = append(covered, members...)
	}
	slices.Sort(covered)
	if len(covered) != len(diffs) {
		test.Fatalf("%s: file coverage changed", fixture.CaseID)
	}
	for index, id := range covered {
		if index != id {
			test.Fatalf("%s: duplicate or extra file", fixture.CaseID)
		}
	}
	logGroupingMetrics(test, fixture.CaseID, diffs, partition, limit)
	var hintRows int
	var metadataTokens, candidateTokens int
	if candidate.called {
		metadataTokens = groupingPromptTokens(metadataOnlyMessages(diffs, tpl))
		candidateTokens = groupingPromptTokens(candidate.gotReq.Messages)
		if len(candidate.gotReq.Tools) != 1 || candidate.gotReq.Tools[0].Function.Name != groupingToolName || candidateTokens > limit {
			test.Fatalf("%s: missing tool or rejected submission", fixture.CaseID)
		}
		if candidateTokens > metadataTokens+maxHintTokens {
			test.Fatalf("%s: grouping hints over budget", fixture.CaseID)
		}
		if result.usage == nil {
			test.Fatalf("%s: missing response or unstable prompt", fixture.CaseID)
		}
		if _, suffix, ok := strings.Cut(candidate.gotReq.Messages[1].ExtractText(), evidenceHeader); ok {
			hints, _, _ := strings.Cut(suffix, "\n\n")
			hintRows = strings.Count("\n"+hints, "\n- ")
			if hintRows > maxEvidenceRows {
				test.Fatalf("%s: too many evidence rows", fixture.CaseID)
			}
		}
	}
	second := &fakeGroupingClient{toolCalls: groupingCalls(string(response))}
	repeated := groupDiffs(test.Context(), diffs, second, "fake", tpl, limit, nil)
	if !reflect.DeepEqual(result.groups, repeated.groups) || !reflect.DeepEqual(candidate.gotReq, second.gotReq) {
		test.Fatalf("%s: unstable partition or request", fixture.CaseID)
	}
	test.Logf("replay %s files=%d called=%t metadata=%d candidate=%d groups=%v hintRows=%d", fixture.CaseID, len(diffs), candidate.called,
		metadataTokens, candidateTokens, partition, hintRows)
}

func logGroupingMetrics(test *testing.T, caseID string, diffs []model.Diff, partition [][]int, limit int) {
	facts := groupsyntax.Extract(test.Context(), diffs)
	plan := analyzeGrouping(test.Context(), diffs, limit, facts)
	metrics := struct {
		Case                                  string
		Work, DiffWork, GroupWork, Native     []int
		Strong, Retained, CutCost, Singletons int
	}{Case: caseID}
	for id, file := range diffs {
		metrics.Work = append(metrics.Work, plan.profiles[id].work)
		metrics.DiffWork = append(metrics.DiffWork, profile(file, groupsyntax.Facts{}).work)
		if facts[id].Clean {
			metrics.Native = append(metrics.Native, id)
		}
	}
	owners := make([]int, len(diffs))
	for index, members := range partition {
		if len(members) == 1 {
			metrics.Singletons++
		}
		var work, tokens int
		for _, id := range members {
			owners[id] = index
			work += metrics.Work[id]
			tokens += llm.CountTokens(diffs[id].Diff)
		}
		if len(members) > 1 && limit > 0 && tokens+promptOverheadTokens > limit {
			test.Fatalf("%s: merged over token limit", caseID)
		}
		metrics.GroupWork = append(metrics.GroupWork, work)
	}
	for _, edge := range plan.edges {
		cut := owners[edge.left] != owners[edge.right]
		if cut {
			metrics.CutCost += edge.score
		}
		if edge.score >= strongAffinity {
			metrics.Strong++
			if !cut {
				metrics.Retained++
			}
		}
	}
	data, err := json.Marshal(metrics)
	if err != nil {
		test.Fatal(err)
	}
	test.Logf("metrics %s", data)
}
