// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/alibaba/open-code-review/internal/llm"
)

// formatToolDefs renders tool definitions as human-readable text for embedding in prompts.
func formatToolDefs(toolDefs []llm.ToolDef) string {
	if len(toolDefs) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString("### Available Tools (reference only — do not call)\n")
	for _, td := range toolDefs {
		fn := &td.Function
		sb.WriteString(fmt.Sprintf("- **%s**: %s\n", fn.Name, fn.Description))
		if orderedParams, ok := orderedToolParameters(fn.RawDefinition); ok {
			sb.WriteString("  Parameters:\n")
			for _, p := range orderedParams {
				suffix := ""
				if p.Required {
					suffix = " (required)"
				}
				sb.WriteString(fmt.Sprintf("  - %s: %s%s\n", p.Name, p.Description, suffix))
			}
			continue
		}
		if params, ok := fn.Parameters["properties"].(map[string]any); ok && len(params) > 0 {
			sb.WriteString("  Parameters:\n")
			required := make(map[string]bool)
			if reqList, ok := fn.Parameters["required"].([]any); ok {
				for _, r := range reqList {
					if s, ok := r.(string); ok {
						required[s] = true
					}
				}
			}
			for _, name := range slices.Sorted(maps.Keys(params)) {
				p := params[name]
				suffix := ""
				if required[name] {
					suffix = " (required)"
				}
				if pm, ok := p.(map[string]any); ok {
					desc, _ := pm["description"].(string)
					sb.WriteString(fmt.Sprintf("  - %s: %s%s\n", name, desc, suffix))
				} else {
					sb.WriteString(fmt.Sprintf("  - %s%s\n", name, suffix))
				}
			}
		}
	}
	return sb.String()
}

type orderedToolParameter struct {
	Name        string
	Description string
	Required    bool
}

func orderedToolParameters(raw json.RawMessage) ([]orderedToolParameter, bool) {
	if len(raw) == 0 {
		return nil, false
	}

	var def struct {
		Parameters struct {
			Required   []string        `json:"required"`
			Properties json.RawMessage `json:"properties"`
		} `json:"parameters"`
	}
	if err := json.Unmarshal(raw, &def); err != nil || len(def.Parameters.Properties) == 0 {
		return nil, false
	}

	required := make(map[string]bool, len(def.Parameters.Required))
	for _, name := range def.Parameters.Required {
		required[name] = true
	}

	dec := json.NewDecoder(bytes.NewReader(def.Parameters.Properties))
	tok, err := dec.Token()
	if err != nil {
		return nil, false
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, false
	}

	var params []orderedToolParameter
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, false
		}
		name, ok := keyTok.(string)
		if !ok {
			return nil, false
		}
		var meta struct {
			Description string `json:"description"`
		}
		if err := dec.Decode(&meta); err != nil {
			return nil, false
		}
		params = append(params, orderedToolParameter{
			Name:        name,
			Description: meta.Description,
			Required:    required[name],
		})
	}
	if _, err := dec.Token(); err != nil {
		return nil, false
	}

	if len(params) == 0 {
		return nil, false
	}
	return params, true
}
