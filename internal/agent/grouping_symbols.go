// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/alibaba/open-code-review/internal/model"
)

var (
	groupHunk  = regexp.MustCompile(`^@@ -[0-9]+(,[0-9]+)? \+[0-9]+(,[0-9]+)? @@`)
	goMethod   = regexp.MustCompile(`^func\s+(?:\([^)]*\)\s*)?(\w+)\s*(?:\[|\()`)
	pyMethod   = regexp.MustCompile(`^(?:async\s+)?def\s+(\w+)\s*\(`)
	ktMethod   = regexp.MustCompile(`^(?:(?:public|private|internal|protected|open|override|suspend|inline)\s+)*fun\s+(\w+)\s*\(`)
	javaMethod = regexp.MustCompile(`^(?:(?:public|private|protected|static|abstract|final|synchronized|native|default)\s+)*[\w.$]+(?:<[^;{}()]+>)?(?:\[\])*\s+([\w$]+)\s*\(`)
	jsMethod   = regexp.MustCompile(`^(?:(?:export|default|async|static|public|private|protected)\s+)*(?:function\s+([\w$]+)\s*\(|([\w$]+)\s*\([^;{}]*\)\s*(?::[^;{}]+)?\s*\{)`)
)

// Git's hunk context is free-form text. Only pass recognizable declaration
// names to the grouping model, never arbitrary source lines.
func modifiedMethods(d model.Diff) []string {
	var decl *regexp.Regexp
	switch strings.ToLower(path.Ext(effectivePath(d))) {
	case ".go":
		decl = goMethod
	case ".java", ".cs", ".c", ".cpp", ".h", ".hpp":
		decl = javaMethod
	case ".kt", ".kts":
		decl = ktMethod
	case ".py":
		decl = pyMethod
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs":
		decl = jsMethod
	default:
		return nil
	}
	var names []string
	inHunk := false
	for line := range strings.SplitSeq(d.Diff, "\n") {
		if strings.HasPrefix(line, "@@") {
			header := groupHunk.FindString(line)
			inHunk = header != ""
			if !inHunk {
				continue
			}
			line = line[len(header):]
		} else if inHunk && len(line) > 0 && (line[0] == '+' || line[0] == '-') {
			line = line[1:]
		} else {
			continue
		}
		line = strings.TrimSpace(line)
		if len(line) > 1024 || strings.HasPrefix(line, "return ") || strings.HasPrefix(line, "new ") || strings.HasPrefix(line, "throw ") {
			continue
		}
		match := decl.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		name := match[1]
		if name == "" {
			name = match[2]
		}
		switch name {
		case "if", "for", "while", "switch", "catch", "with":
			continue
		}
		if len(name) <= 64 && !slices.Contains(names, name+"()") {
			names = append(names, name+"()")
			if len(names) == 5 {
				break
			}
		}
	}
	return names
}
