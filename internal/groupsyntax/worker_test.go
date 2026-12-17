// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package groupsyntax

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
		if file.NewPath == "demo.go" && !slices.Contains(result[id].References, "CallMe") {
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
	if !slices.Equal(got[0].Definitions, []string{"LocalMode", "ReadMode", "WriteMode"}) {
		test.Fatalf("unexpected changed constant: %+v", got)
	}
}

func TestWorkerValidation(test *testing.T) {
	batch := []input{{ID: 0}, {ID: 2}}
	for _, reply := range []string{
		`{`, `[]`, `[{"ID":0},{"ID":0}]`, `[{"ID":2},{"ID":0}]`,
		`[{"ID":0},{"ID":2,"Definitions":[""]}]`, `[{"ID":0},{"ID":2,"References":["x"]}]`,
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

func TestNativeDeclarationRoles(t *testing.T) {
	if !enabled {
		t.Skip("native parser not built")
	}
	for _, tc := range []struct {
		name, lang, source, symbol string
		defined, referenced        bool
	}{
		{"Go short binding", ".go", "package demo\nfunc run() { handler := newHandler() }", "handler", false, false},
		{"Go multiple bindings", ".go", "package demo\nfunc run() { value, handler := newHandler() }", "handler", false, false},
		{"Go binding with same-name call", ".go", "package demo\nfunc run() { handler := handler() }", "handler", false, true},
		{"JS shorthand", ".js", "const opts = { buildClient };", "buildClient", false, true},
		{"TS shorthand", ".ts", "const opts = { buildClient };", "buildClient", false, true},
		{"TS explicit value", ".ts", "const opts = { client: buildClient };", "buildClient", false, true},
		{"JS destructuring", ".js", "const { buildClient } = opts;", "buildClient", false, false},
		{"JS generator", ".js", "export function* streamItems() { yield 1 }", "streamItems", true, false},
		{"TS generator", ".ts", "export function* streamItems() { yield 1 }", "streamItems", true, false},
		{"declaration only", ".go", "package example\nfunc BuildBuffer() {}", "BuildBuffer", true, false},
		{"recursive call", ".go", "package example\nfunc BuildBuffer() { BuildBuffer() }", "BuildBuffer", true, true},
		{"package type", ".go", "package example\ntype Payload struct{}", "Payload", true, false},
		{"local type", ".go", "package example\nfunc work() { type Payload struct{} }", "Payload", false, false},
		{"package constant", ".go", "package example\nconst InitialMode = 1", "InitialMode", true, false},
		{"C struct use", ".c", "struct Widget *ptr;", "Widget", false, true},
		{"C++ struct use", ".cpp", "struct Widget *ptr;", "Widget", false, true},
		{"C struct body", ".c", "struct Widget { int count; };", "Widget", true, false},
		{"C pointer return", ".c", "char *BuildBuffer(void) { return 0; }", "BuildBuffer", true, false},
		{"JS arrow binding", ".js", "export const loadConfig = () => 42;", "loadConfig", true, false},
		{"TS arrow recursive", ".ts", "export const loadConfig = () => loadConfig();", "loadConfig", true, true},
		{"TS arrow body", ".ts", "export const loadConfig = () =>\n  readConfig();", "loadConfig", true, false},
		{"JS local binding", ".js", "function run() { const loadConfig = () => 42; }", "loadConfig", false, false},
		{"JS ordinary variable", ".js", "const settings = readConfig();", "settings", false, false},
		{"Go alias", ".go", "package example\ntype ClientConfig = upstream.Config", "ClientConfig", true, false},
		{"Go local alias", ".go", "package example\nfunc work() { type ClientConfig = upstream.Config }", "ClientConfig", false, false},
		{"Go package variable", ".go", "package example\nvar ErrInvalidConfig = errors.New(\"bad\")", "ErrInvalidConfig", true, false},
		{"Go grouped variable", ".go", "package example\nvar (\n  ErrInvalidConfig = errors.New(\"bad\"); )", "ErrInvalidConfig", true, false},
		{"Go local variable", ".go", "package example\nfunc work() { var localValue = 1 }", "localValue", false, false},
		{"C++ qualified method", ".cpp", "void Widget::BuildBuffer() {}", "BuildBuffer", true, false},
		{"C++ qualified body", ".cpp", "void app::Widget::BuildBuffer() {\n  ClearData(); }", "BuildBuffer", true, false},
		{"C++ class", ".cpp", "class Widget { int count; };", "Widget", true, false},
		{"C++ forward declaration", ".cpp", "class Widget;", "Widget", false, true},
		{"C++ nested pointers", ".cpp", "char **BuildBuffer() { return nullptr; }", "BuildBuffer", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := parse(input{Source: []byte(tc.source + "\n"), Language: tc.lang, Rows: []int{strings.Count(tc.source, "\n")}})
			if !got.Clean || slices.Contains(got.Definitions, tc.symbol) != tc.defined || slices.Contains(got.References, tc.symbol) != tc.referenced {
				t.Fatalf("wrong role for %s: %+v", tc.symbol, got)
			}
		})
	}
}

func TestNativeNameLimit(t *testing.T) {
	if !enabled {
		t.Skip("native parser not built")
	}
	var calls, declarations strings.Builder
	for i := range maxNames {
		fmt.Fprintf(&calls, "Call%d();", i)
		fmt.Fprintf(&declarations, "func Name%d() {};", i)
	}
	for _, tc := range []struct {
		name, body string
		clean      bool
	}{
		{"full", "func Run() {" + calls.String() + "}", true},
		{"duplicate and short names", "func Run() {" + calls.String() + "Call0(); f() }", true},
		{"reference overflow", "func Run() {" + calls.String() + "BuildClient() }", false},
		{"definition overflow", declarations.String() + "func BuildClient() {}", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := parse(input{Language: ".go", Source: []byte("package demo\n" + tc.body + "\n"), Rows: []int{1}})
			if got.Clean != tc.clean || (tc.clean && len(got.References) != maxNames) {
				t.Fatalf("clean=%t definitions=%d references=%d", got.Clean, len(got.Definitions), len(got.References))
			}
		})
	}
}
