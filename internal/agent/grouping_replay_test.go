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
	"github.com/alibaba/open-code-review/internal/llm"
	"github.com/alibaba/open-code-review/internal/llmloop"
	"github.com/alibaba/open-code-review/internal/model"
	"github.com/alibaba/open-code-review/internal/reviewplan"
)

type groupingFixture struct {
	CaseID      string             `json:"case_id"`
	Mode        string             `json:"mode"`
	Proposal    []groupingResponse `json:"proposal"`
	Alternative []groupingResponse `json:"alternative"`
	Files       []struct {
		Patch       string `json:"diff"`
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
		first := replayGrouping(test, fixture, *tpl)
		if fixture.Alternative != nil {
			if fixture.Proposal == nil {
				test.Fatal("a paired replay requires two recorded proposals")
			}
			key := fixture.CaseID
			fixture.CaseID += "/alternative"
			fixture.Proposal = fixture.Alternative
			second := replayGrouping(test, fixture, *tpl)
			n := len(fixture.Files)
			test.Logf("stability %s differingPairs=%d totalPairs=%d groups=%d/%d", key, partitionDistance(first, second), n*(n-1)/2, len(first), len(second))
		}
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
	fileList := buildFileList(diffs)
	var messages []llm.Message
	for _, message := range tpl.GroupingTask.Messages {
		content := strings.ReplaceAll(message.Content, "{{file_list}}", fileList)
		messages = append(messages, llm.NewTextMessage(message.Role, content))
	}
	return messages
}

func replayGrouping(test *testing.T, fixture groupingFixture, tpl template.Template) [][]int {
	test.Helper()
	var diffs []model.Diff
	var indices []*int
	for index, file := range fixture.Files {
		parsed := diff.ParsePatch(file.Patch)
		if len(parsed) != 1 || parsed[0].IsDeleted || parsed[0].IsBinary || reviewItemFingerprint(fixture.Mode, parsed[0]) != file.Fingerprint {
			test.Fatalf("%s: invalid selected patch %d", fixture.CaseID, index)
		}
		diffs = append(diffs, parsed[0])
		indices = append(indices, &index)
	}
	proposal := fixture.Proposal
	if proposal == nil {
		for ids := range slices.Chunk(indices, maxFilesPerGroup) {
			proposal = append(proposal, groupingResponse{Label: "fixture", Files: ids})
		}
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
	logGroupingMetrics(test, fixture.CaseID, diffs, result.groups, partition, limit)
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
	return partition
}

// Count file pairs whose co-membership changes, ignoring group labels and order.
func partitionDistance(first, second [][]int) int {
	delta := make(map[filePair]bool)
	for _, groups := range [][][]int{first, second} {
		for _, ids := range groups {
			for i, id := range ids {
				for _, other := range ids[i+1:] {
					key := pair(id, other)
					if delta[key] {
						delete(delta, key)
					} else {
						delta[key] = true
					}
				}
			}
		}
	}
	return len(delta)
}

func TestPartitionDistance(t *testing.T) {
	first := [][]int{{0, 1, 2}, {3, 4}}
	if partitionDistance(first, [][]int{{4, 3}, {1, 0, 2}}) != 0 || partitionDistance(first, [][]int{{0, 1}, {2, 3, 4}}) != 4 {
		t.Fatal("distance should count only changed file pairs")
	}
}

func logGroupingMetrics(test *testing.T, caseID string, diffs []model.Diff, groups []FileGroup, partition [][]int, limit int) {
	plan := analyzeGrouping(test.Context(), diffs, limit, nil)
	metrics := struct {
		Case                                   string
		Strong, Retained, CutLinks, Singletons int
		ContextGroups, ContextTokens           int
	}{Case: caseID}
	owners := make([]int, len(diffs))
	for index, members := range partition {
		if text := groups[index].related; text != "" {
			tokens := llm.CountTokens(text)
			if tokens > min(maxRelatedTokens, limit/10) {
				test.Fatalf("%s: context over budget", caseID)
			}
			metrics.ContextGroups++
			metrics.ContextTokens += tokens
		}
		if len(members) == 1 {
			metrics.Singletons++
		}
		var tokens int
		for _, id := range members {
			owners[id] = index
			tokens += llm.CountTokens(diffs[id].Diff)
		}
		if len(members) > 1 && limit > 0 && tokens+reviewplan.PromptOverheadTokens > limit {
			test.Fatalf("%s: merged over token limit", caseID)
		}
	}
	for _, edge := range plan.edges {
		cut := owners[edge.left] != owners[edge.right]
		if cut {
			metrics.CutLinks++
		}
		if edge.kind >= referenceAffinity {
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
