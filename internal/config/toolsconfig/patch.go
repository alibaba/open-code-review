// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package toolsconfig

import (
	"encoding/json"

	"github.com/alibaba/open-code-review/internal/llm"
)

func WithPatchFindings(definitions []llm.ToolDef) ([]llm.ToolDef, error) {
	result := append([]llm.ToolDef(nil), definitions...)
	for i, def := range result {
		if def.Function.Name != "code_comment" {
			continue
		}
		var fields map[string]any
		if err := json.Unmarshal(def.Function.RawDefinition, &fields); err != nil {
			return nil, err
		}
		params, _ := fields["parameters"].(map[string]any)
		properties, _ := params["properties"].(map[string]any)
		comments, _ := properties["comments"].(map[string]any)
		items, _ := comments["items"].(map[string]any)
		commentProps, _ := items["properties"].(map[string]any)
		code, _ := commentProps["existing_code"].(map[string]any)
		if code != nil {
			code["description"] = "Quote consecutive added lines from the supplied patch. For a finding caused by a deletion-only hunk, instead quote consecutive removed lines and explain the effect of their removal in content. Omit diff prefixes in both cases."
		}
		raw, err := json.Marshal(fields)
		if err != nil {
			return nil, err
		}
		result[i].Function.Parameters = params
		result[i].Function.RawDefinition = raw
	}
	return result, nil
}
