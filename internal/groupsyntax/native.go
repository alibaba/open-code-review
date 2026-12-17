//go:build cgo

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package groupsyntax

import (
	"slices"
	"unsafe"

	kotlin "github.com/tree-sitter-grammars/tree-sitter-kotlin/bindings/go"
	sitter "github.com/tree-sitter/go-tree-sitter"
	csharp "github.com/tree-sitter/tree-sitter-c-sharp/bindings/go"
	clang "github.com/tree-sitter/tree-sitter-c/bindings/go"
	cpp "github.com/tree-sitter/tree-sitter-cpp/bindings/go"
	golang "github.com/tree-sitter/tree-sitter-go/bindings/go"
	java "github.com/tree-sitter/tree-sitter-java/bindings/go"
	javascript "github.com/tree-sitter/tree-sitter-javascript/bindings/go"
	php "github.com/tree-sitter/tree-sitter-php/bindings/go"
	python "github.com/tree-sitter/tree-sitter-python/bindings/go"
	ruby "github.com/tree-sitter/tree-sitter-ruby/bindings/go"
	rust "github.com/tree-sitter/tree-sitter-rust/bindings/go"
	typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

var grammars = map[string]func() unsafe.Pointer{
	".go": golang.Language, ".java": java.Language, ".js": javascript.Language,
	".ts": typescript.LanguageTypescript, ".tsx": typescript.LanguageTSX,
	".py": python.Language, ".c": clang.Language, ".cpp": cpp.Language,
	".cs": csharp.Language, ".kt": kotlin.Language, ".rs": rust.Language,
	".php": php.LanguagePHP, ".rb": ruby.Language,
}

func init() {
	parse = parseNative
}

func packageSpec(node *sitter.Node) bool {
	decl := node.Parent()
	if decl.Kind() == "var_spec_list" {
		decl = decl.Parent()
	}
	return decl.Parent().Kind() == "source_file"
}

func parseNative(item input) Facts {
	facts := Facts{ID: item.ID}
	grammar := grammars[item.Language]
	if grammar == nil {
		return facts
	}
	parser := sitter.NewParser()
	defer parser.Close()
	if parser.SetLanguage(sitter.NewLanguage(grammar())) != nil {
		return facts
	}
	tree := parser.Parse(item.Source, nil)
	if tree == nil {
		return facts
	}
	defer tree.Close()
	root := tree.RootNode()
	if root.HasError() {
		return facts
	}
	facts.Clean = true
	addName := func(names *[]string, node *sitter.Node) {
		if node.NamedChildCount() != 0 {
			return
		}
		if size := node.EndByte() - node.StartByte(); size < 4 || size > 64 {
			return
		}
		name := node.Utf8Text(item.Source)
		if slices.Contains(*names, name) {
			return
		}
		// A partial list cannot be used to rule out lexical evidence.
		if len(*names) == maxNames {
			facts.Clean = false
			return
		}
		*names = append(*names, name)
	}
	// A declaration name is not a use. Other occurrences of the same name
	// (for example a recursive call) must remain visible.
	declarations := make(map[uintptr]bool)
	declare := func(name *sitter.Node, visible bool) {
		if name == nil {
			return
		}
		declarations[name.Id()] = true
		if visible {
			addName(&facts.Definitions, name)
		}
	}
	var walk func(*sitter.Node, int)
	walk = func(node *sitter.Node, depth int) {
		if depth > 256 {
			facts.Clean = false
			return
		}
		first, starts := slices.BinarySearch(item.Rows, int(node.StartPosition().Row))
		end := node.EndPosition()
		if first == len(item.Rows) || item.Rows[first] > int(end.Row) || (item.Rows[first] == int(end.Row) && end.Column == 0) {
			return
		}
		switch node.Kind() {
		case "variable_declarator":
			if item.Language == ".js" || item.Language == ".ts" || item.Language == ".tsx" {
				// The binding precedes its initializer in the traversal.
				name, value := node.ChildByFieldName("name"), node.ChildByFieldName("value")
				if name != nil && name.Kind() == "identifier" {
					scope := node.Parent().Parent().Kind()
					declare(name, value != nil && value.Kind() == "arrow_function" && (scope == "program" || scope == "export_statement"))
				}
			}
		case "function_declaration", "generator_function_declaration", "method_declaration", "function_definition", "function_item", "method_definition", "method", "constructor_declaration":
			name := node.ChildByFieldName("name")
			if name == nil && (item.Language == ".c" || item.Language == ".cpp") {
				name = node.ChildByFieldName("declarator")
				for name != nil && name.NamedChildCount() != 0 {
					if name.Kind() == "qualified_identifier" {
						name = name.ChildByFieldName("name")
					} else {
						name = name.ChildByFieldName("declarator")
					}
				}
			}
			if name == nil && item.Language == ".kt" {
				name = node.NamedChild(0)
			}
			declare(name, true)
		case "short_var_declaration":
			if left := node.ChildByFieldName("left"); item.Language == ".go" && left != nil {
				for i, count := uint(0), left.NamedChildCount(); i < count; i++ {
					if name := left.NamedChild(i); name.Kind() == "identifier" {
						declare(name, false)
					}
				}
			}
		case "const_spec", "var_spec":
			if item.Language == ".go" {
				visible := starts && packageSpec(node)
				for index, count := uint(0), node.NamedChildCount(); facts.Clean && index < count; index++ {
					if node.FieldNameForNamedChild(uint32(index)) == "name" {
						declare(node.NamedChild(index), visible)
					}
				}
			}
		case "type_spec", "type_alias", "class_declaration", "class_definition", "interface_declaration", "type_alias_declaration", "struct_item", "trait_item", "class", "struct_specifier", "class_specifier":
			if (node.Kind() == "struct_specifier" || node.Kind() == "class_specifier") && node.ChildByFieldName("body") == nil {
				break
			}
			local := item.Language == ".go" && (node.Kind() == "type_spec" || node.Kind() == "type_alias") && !packageSpec(node)
			declare(node.ChildByFieldName("name"), starts && !local)
		case "identifier", "type_identifier", "field_identifier", "property_identifier", "shorthand_property_identifier", "constant", "name":
			if !declarations[node.Id()] {
				addName(&facts.References, node)
			}
		}
		for index, count := uint(0), node.NamedChildCount(); facts.Clean && index < count; index++ {
			walk(node.NamedChild(index), depth+1)
		}
	}
	walk(root, 0)
	if !facts.Clean {
		return Facts{ID: item.ID}
	}
	return facts
}
