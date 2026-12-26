// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/alibaba/open-code-review/internal/llm"
)

// Typed changes capture linked updates made by the commands and wizards. Only
// operations indistinguishable from a typed no-op need extra intent.
type configEdit struct {
	path   []string
	value  json.RawMessage // nil deletes; the JSON literal null is a value
	rename string
}

func removeConfigKey(keys ...string) configEdit { return configEdit{path: keys} }

func namedConfigEntries(key string) bool {
	return strings.EqualFold(key, "providers") || strings.EqualFold(key, "custom_providers") || strings.EqualFold(key, "mcp_servers")
}

func configObjectPath(path []string) bool {
	switch len(path) {
	case 0:
		return true
	case 1:
		return namedConfigEntries(path[0]) || strings.EqualFold(path[0], "llm") || strings.EqualFold(path[0], "telemetry")
	case 2:
		return namedConfigEntries(path[0])
	}
	return false
}

type configMember struct {
	name     string
	spelling json.RawMessage
	value    configValue
}

// Only editable schema objects are opened. Request bodies, future fields and
// arrays stay opaque, including the exact spelling of their numbers.
type configValue struct {
	raw     json.RawMessage
	members []configMember
}

func parseConfigValue(data json.RawMessage, path []string) (configValue, error) {
	v := configValue{raw: data}
	if !configObjectPath(path) || len(data) == 0 || data[0] != '{' {
		return v, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil {
		return v, err
	}
	v.members = []configMember{}
	for dec.More() {
		start := dec.InputOffset()
		key, err := dec.Token()
		if err != nil {
			return v, err
		}
		spelling := bytes.TrimLeft(data[start:dec.InputOffset()], ", \r\t\n")
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return v, err
		}
		name := key.(string)
		child, err := parseConfigValue(raw, append(path, name))
		if err != nil {
			return v, err
		}
		v.members = append(v.members, configMember{name, spelling, child})
	}
	_, err := dec.Token()
	return v, err
}

func (v *configValue) appendJSON(out []byte) []byte {
	if v.members == nil {
		return append(out, v.raw...)
	}
	out = append(out, '{')
	for i := range v.members {
		if i > 0 {
			out = append(out, ',')
		}
		m := &v.members[i]
		out = append(out, m.spelling...)
		out = append(out, ':')
		out = m.value.appendJSON(out)
	}
	return append(out, '}')
}

func (v *configValue) apply(edit configEdit) {
	parents := []*configValue{v}
	removeOrRename := edit.value == nil
	for depth, key := range edit.path {
		last := depth == len(edit.path)-1
		match := strings.EqualFold
		if depth == 1 && namedConfigEntries(edit.path[0]) {
			match = func(a, b string) bool { return a == b }
		}
		var matches []*configValue
		mapSection := depth == 0 && namedConfigEntries(key)
		for _, p := range parents {
			for i := 0; i < len(p.members); i++ {
				m := &p.members[i]
				if !match(m.name, key) {
					continue
				}
				if last && removeOrRename {
					if edit.rename != "" {
						m.name = edit.rename
						m.spelling, _ = json.Marshal(m.name)
					} else {
						p.members = slices.Delete(p.members, i, i+1)
						i--
					}
					continue
				}
				// Decoding merges repeated map sections, except that a null
				// resets the map. Struct and named-entry values replace.
				if mapSection && m.value.members == nil && bytes.Equal(m.value.raw, []byte("null")) {
					matches = nil
					continue
				}
				matches = append(matches, &m.value)
			}
		}
		if last && removeOrRename {
			return
		}
		if len(matches) == 0 {
			if removeOrRename {
				return
			}
			p := parents[len(parents)-1]
			spelling, _ := json.Marshal(key)
			p.members = append(p.members, configMember{name: key, spelling: spelling})
			matches = []*configValue{&p.members[len(p.members)-1].value}
		}
		effective := matches[len(matches)-1]
		if last {
			*effective = configValue{raw: edit.value}
			return
		}
		if mapSection || removeOrRename {
			parents = matches
		} else {
			parents = matches[len(matches)-1:]
		}
	}
}

// A nil typed map after deleting its last entry removes that section, but
// earlier sections hidden by a null reset no longer belong to the active map.
func (v *configValue) clearEntryMap(section string) {
	active := 0
	for i, m := range v.members {
		if strings.EqualFold(m.name, section) && m.value.members == nil && bytes.Equal(m.value.raw, []byte("null")) {
			active = i + 1
		}
	}
	v.members = append(v.members[:active], slices.DeleteFunc(v.members[active:], func(m configMember) bool {
		return strings.EqualFold(m.name, section) && len(m.value.members) > 0
	})...)
}

func (v *configValue) overlay(path []string, before, after json.RawMessage) error {
	if bytes.Equal(before, after) {
		return nil
	}
	if len(path) == 1 && namedConfigEntries(path[0]) && after == nil {
		v.clearEntryMap(path[0])
		return nil
	}
	if !configObjectPath(path) || after == nil {
		v.apply(configEdit{path: path, value: after})
		return nil
	}
	var old, next map[string]json.RawMessage
	if before != nil {
		if err := json.Unmarshal(before, &old); err != nil {
			return err
		}
	}
	if after != nil {
		if err := json.Unmarshal(after, &next); err != nil {
			return err
		}
	}
	if before == nil && len(next) == 0 {
		v.apply(configEdit{path: path, value: after})
		return nil
	}
	for key := range old {
		if _, ok := next[key]; !ok {
			if err := v.overlay(append(path, key), old[key], nil); err != nil {
				return err
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(next)) {
		if err := v.overlay(append(path, key), old[key], next[key]); err != nil {
			return err
		}
	}
	return nil
}

func (cfg *Config) editedJSON(edits []configEdit) (json.RawMessage, error) {
	source := bytes.TrimSpace(cfg.editSource)
	if len(source) == 0 {
		source = []byte("{}")
	}
	doc, err := parseConfigValue(source, nil)
	if err != nil {
		return nil, err
	}
	var base Config
	if err := json.Unmarshal(source, &base); err != nil {
		return nil, err
	}
	for _, edit := range edits {
		if edit.rename != "" {
			doc.apply(edit)
			old := edit.path[1]
			if entry, ok := base.CustomProviders[old]; ok {
				delete(base.CustomProviders, old)
				base.CustomProviders[edit.rename] = entry
			}
		}
	}
	before, err := json.Marshal(&base)
	if err != nil {
		return nil, err
	}
	after, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	if err := doc.overlay(nil, before, after); err != nil {
		return nil, err
	}
	if cfg.Provider != base.Provider && cfg.Model == "" {
		doc.apply(removeConfigKey("model"))
	}
	for _, edit := range edits {
		if edit.rename == "" {
			doc.apply(edit)
		}
	}
	return doc.appendJSON(nil), nil
}

// setConfigValue has already validated the field and normalized its value.
// Opaque request JSON is the one case where the caller's input is more exact.
func (cfg *Config) assignment(key, input string) (configEdit, error) {
	path := strings.Split(key, ".")
	section := "custom_providers"
	if key == "model" && cfg.Provider != "" {
		if _, ok := llm.LookupProvider(cfg.Provider); ok {
			section = "providers"
		}
		path = []string{section, cfg.Provider, "model"}
	} else if namedConfigEntries(path[0]) {
		name := strings.Join(path[1:len(path)-1], ".")
		if path[0] == "providers" {
			if _, ok := llm.LookupProvider(name); !ok {
				path[0] = section
			}
		}
		path = []string{path[0], name, path[len(path)-1]}
	}
	v := reflect.ValueOf(cfg).Elem()
fields:
	for i, key := range path {
		v = reflect.Indirect(v)
		if v.Kind() == reflect.Map {
			v = v.MapIndex(reflect.ValueOf(key))
			continue
		}
		for j := range v.NumField() {
			f := v.Type().Field(j)
			tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if tag != "" && (tag == key || f.Name == key) {
				path[i], v = tag, v.Field(j)
				continue fields
			}
		}
		return configEdit{}, fmt.Errorf("unknown config field %q", key)
	}
	edit := configEdit{path: path}
	switch {
	case path[len(path)-1] == "extra_body":
		edit.value = json.RawMessage(input)
	case v.Kind() == reflect.String && v.Len() == 0:
	case (v.Kind() == reflect.Map || v.Kind() == reflect.Slice) && v.IsNil():
	default:
		var err error
		edit.value, err = json.Marshal(v.Interface())
		return edit, err
	}
	return edit, nil
}
