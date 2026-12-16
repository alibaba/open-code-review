// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package groupsyntax

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/alibaba/open-code-review/internal/model"
)

func TestMain(suite *testing.M) {
	InitWorker()
	os.Exit(suite.Run())
}

func TestNativeWorker(test *testing.T) {
	if !enabled {
		test.Skip("native parser not built")
	}
	var files []model.Diff
	for extension, source := range map[string]string{
		"go":   "package demo\nfunc ProbeName() { if ready { CallMe() } }",
		"java": "class ProbeName {}",
		"ts":   "export function ProbeName(): void {}",
		"tsx":  "function ProbeName() {return <div/>}",
		"jsx":  "function ProbeName() {return <div/>}",
		"py":   "def ProbeName(): pass",
		"c":    "int ProbeName(void) {return 1;}",
		"cc":   "int ProbeName() {return 1;}",
		"cs":   "class ProbeName {}",
		"rs":   "fn ProbeName() {}",
		"kt":   "fun ProbeName() {}\n",
		"rb":   "def ProbeName\nend",
		"php":  "<?php function ProbeName() {}",
	} {
		patch := "@@ -0,0 +1,3 @@\n+" + strings.ReplaceAll(strings.TrimSuffix(source, "\n"), "\n", "\n+")
		files = append(files, model.Diff{NewPath: "demo." + extension, Diff: patch, NewFileContent: source})
	}
	result := Extract(test.Context(), files)
	for id, file := range files {
		if !slices.Contains(result[id].Definitions, "ProbeName") {
			test.Errorf("%s: missing declaration: %+v", file.NewPath, result[id])
		}
		if file.NewPath == "demo.go" && (result[id].Branches != 1 || result[id].Functions != 1 || !slices.Contains(result[id].References, "CallMe")) {
			test.Errorf("missing changed scope: %+v", result[id])
		}
	}
}

func TestChangedLinesOnly(test *testing.T) {
	file := model.Diff{NewPath: "demo.go", Diff: "@@ -2,2 +2,2 @@\n func Unchanged() {}\n-old\n+func ChangedName() {}", NewFileContent: "package demo\nfunc Unchanged() {}\nfunc ChangedName() {}"}
	bad := file
	bad.NewFileContent = "package demo\nfunc Unchanged() {}\nfunc ChangedName() {}\nfunc ("
	stale := file
	stale.NewFileContent = "package demo"
	unsupported := file
	unsupported.NewPath = "demo.unknown"
	deleted := file
	deleted.Diff = "@@ -2 +1,0 @@\n-func Unchanged() {}"
	files := []model.Diff{file, bad, stale, unsupported, deleted}
	got := Extract(test.Context(), files)
	if enabled && (len(got) != 1 || !slices.Equal(got[0].Definitions, []string{"ChangedName"})) {
		test.Fatalf("wrong scopes: %v", got)
	}
	ctx, cancel := context.WithCancel(test.Context())
	cancel()
	if Extract(ctx, files) != nil || Extract(test.Context(), files[2:]) != nil || Extract(test.Context(), files[:1]) != nil {
		test.Fatal("unavailable input produced facts")
	}
}

func TestChangedConstant(test *testing.T) {
	if !enabled {
		test.Skip("native parser not built")
	}
	file := model.Diff{
		NewPath:        "mode.go",
		Diff:           "@@ -3,2 +3,5 @@\n ExistingMode = iota\n+LocalMode\n )\n+const ReadMode, WriteMode = 4, 5\n+func run() { const PrivateMode = 0 }",
		NewFileContent: "package demo\nconst (\nExistingMode = iota\nLocalMode\n)\nconst ReadMode, WriteMode = 4, 5\nfunc run() { const PrivateMode = 0 }\n",
	}
	got := Extract(test.Context(), []model.Diff{file, {NewPath: "other.go"}})
	if !slices.Equal(got[0].Definitions, []string{"LocalMode", "ReadMode", "WriteMode"}) || got[0].Contracts != 0 {
		test.Fatalf("unexpected changed constant: %+v", got)
	}
}

func TestWorkerValidation(test *testing.T) {
	batch := []input{{ID: 0}, {ID: 2}}
	for _, reply := range []string{
		`{`, `[]`, `[{"ID":0},{"ID":0}]`, `[{"ID":2},{"ID":0}]`,
		`[{"ID":0},{"ID":2,"Branches":-1}]`, `[{"ID":0},{"ID":2,"References":["x"]}]`,
	} {
		if validate(batch, []byte(reply)) != nil {
			test.Errorf("accepted %s", reply)
		}
	}
	for _, request := range []string{`{`, `[]`, `[{"ID":-1}]`, `[{"ID":0,"Rows":[2,1]}]`, strings.Repeat(" ", maxFrame+1)} {
		if serve(strings.NewReader(request), io.Discard) {
			test.Error("accepted malformed request")
		}
	}
	if !enabled {
		return
	}
	data, err := json.Marshal([]input{{ID: 1, Language: ".go", Rows: []int{0}, Source: []byte("package demo")}})
	var output bytes.Buffer
	if err != nil || !serve(bytes.NewReader(data), &output) || len(validate([]input{{ID: 1}}, output.Bytes())) != 1 {
		test.Fatalf("worker round trip: %v %s", err, output.String())
	}
}
