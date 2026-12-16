// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package groupsyntax

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/alibaba/open-code-review/internal/diff"
	"github.com/alibaba/open-code-review/internal/model"
)

const (
	workerArg = "--internal-grouping-syntax-v1"
	maxSource = 256 << 10
	maxBatch  = 4 << 20
	maxFrame  = 8 << 20
	maxReply  = 1 << 20
	maxNames  = 128
)

type input struct {
	ID       int
	Language string
	Source   []byte
	Rows     []int
}

type Facts struct {
	ID          int
	Clean       bool
	Definitions []string
	References  []string
	Functions   int
	Branches    int
	Contracts   int
}

var parse func(input) Facts
var enabled bool

func InitWorker() {
	if len(os.Args) == 2 && os.Args[1] == workerArg {
		if !serve(os.Stdin, os.Stdout) {
			os.Exit(1)
		}
		os.Exit(0)
	}
	enabled = parse != nil
}

func language(name string) string {
	switch ext := strings.ToLower(filepath.Ext(name)); ext {
	case ".go", ".java", ".ts", ".tsx", ".js", ".py", ".c", ".cpp", ".rs", ".cs", ".kt", ".rb", ".php":
		return ext
	case ".jsx", ".mjs", ".cjs":
		return ".js"
	case ".mts", ".cts":
		return ".ts"
	case ".cc", ".cxx", ".hpp", ".hh":
		return ".cpp"
	}
	return ""
}

func changedRows(file model.Diff) []int {
	lines := strings.Split(file.NewFileContent, "\n")
	var rows []int
	for _, hunk := range diff.ParseHunks(file.Diff) {
		row := hunk.NewStart - 1
		for _, line := range hunk.Lines {
			if line.Type == diff.HunkDeleted {
				continue
			}
			if line.Type == diff.HunkAdded {
				if row < 0 || row >= len(lines) || strings.TrimSuffix(lines[row], "\r") != strings.TrimSuffix(line.Content, "\r") {
					return nil
				}
				rows = append(rows, row)
			}
			row++
		}
	}
	return rows
}

func Extract(ctx context.Context, files []model.Diff) map[int]Facts {
	if !enabled || len(files) < 2 || len(files) > 256 {
		return nil
	}
	var batch []input
	remaining := maxBatch
	for index, file := range files {
		if ctx.Err() != nil {
			return nil
		}
		lang := language(file.NewPath)
		size := len(file.NewFileContent)
		if lang == "" || size == 0 || size > maxSource || size > remaining || len(file.Diff) > maxSource || file.IsDeleted || file.IsBinary {
			continue
		}
		if rows := changedRows(file); len(rows) != 0 {
			batch = append(batch, input{index, lang, []byte(file.NewFileContent), rows})
			remaining -= size
		}
	}
	if len(batch) == 0 {
		return nil
	}
	executable, err := os.Executable()
	if err != nil {
		return nil
	}
	request, err := json.Marshal(batch)
	if err != nil || len(request) > maxFrame {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, workerArg)
	cmd.Dir = filepath.VolumeName(executable) + string(filepath.Separator)
	cmd.Env = []string{"GORACE=atexit_sleep_ms=0", "GOMEMLIMIT=96MiB"}
	cmd.Stdin = bytes.NewReader(request)
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(pipe, maxReply+1))
	pipe.Close()
	if cmd.Wait() != nil || err != nil || len(data) > maxReply || ctx.Err() != nil {
		return nil
	}
	return validate(batch, data)
}

func validate(batch []input, data []byte) map[int]Facts {
	var reply []Facts
	if json.Unmarshal(data, &reply) != nil || len(reply) != len(batch) {
		return nil
	}
	result := make(map[int]Facts)
	for index, facts := range reply {
		if facts.ID != batch[index].ID || len(facts.Definitions) > maxNames || len(facts.References) > maxNames ||
			min(facts.Functions, facts.Branches, facts.Contracts) < 0 || max(facts.Functions, facts.Branches, facts.Contracts) > maxSource {
			return nil
		}
		for _, names := range [][]string{facts.Definitions, facts.References} {
			for _, name := range names {
				if len(name) < 4 || len(name) > 64 {
					return nil
				}
			}
		}
		if facts.Clean {
			result[facts.ID] = facts
		}
	}
	return result
}

func serve(reader io.Reader, writer io.Writer) bool {
	data, err := io.ReadAll(io.LimitReader(reader, maxFrame+1))
	var batch []input
	if parse == nil || err != nil || len(data) > maxFrame || json.Unmarshal(data, &batch) != nil || len(batch) == 0 || len(batch) > 256 {
		return false
	}
	remaining, last := maxBatch, -1
	var results []Facts
	for _, item := range batch {
		remaining -= len(item.Source)
		if remaining < 0 || item.ID <= last || item.ID >= 256 || len(item.Source) > maxSource || len(item.Rows) == 0 || !slices.IsSorted(item.Rows) || item.Rows[0] < 0 || item.Rows[len(item.Rows)-1] > len(item.Source) {
			return false
		}
		last = item.ID
		results = append(results, parse(item))
	}
	reply, err := json.Marshal(results)
	if err != nil || len(reply) > maxReply {
		return false
	}
	_, err = writer.Write(reply)
	return err == nil
}
