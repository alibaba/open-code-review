// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/alibaba/open-code-review/internal/llm"
)

type unsetKey struct {
	section string
	suffix  string
}

type unsetResult struct {
	config  json.Marshaler // nil when there is nothing to write
	message string
	warning string
}

func parseUnsetKey(key string) (unsetKey, error) {
	section, suffix, dotted := strings.Cut(key, ".")
	switch section {
	case "provider", "max_tokens", "effort":
		if !dotted {
			return unsetKey{section: section}, nil
		}
	case "llm", "providers", "custom_providers", "mcp_servers":
		if suffix != "" {
			return unsetKey{section: section, suffix: suffix}, nil
		}
	}
	return unsetKey{}, fmt.Errorf("invalid unset key %q; see 'ocr config unset --help' for supported keys", key)
}

func runConfigUnset(key string) error {
	configPath, err := defaultConfigPath()
	if err != nil {
		return err
	}
	parsed, err := parseUnsetKey(key)
	if err != nil {
		return err
	}
	cfg, source, err := loadConfigForEdit(configPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	result, err := unsetConfigValue(cfg, source, parsed)
	if err != nil {
		return err
	}
	if result.config != nil {
		if err := saveConfig(configPath, result.config); err != nil {
			return err
		}
	}
	fmt.Println(result.message)
	if result.warning != "" {
		fmt.Fprintln(os.Stderr, result.warning)
	}
	return nil
}

func unsetConfigValue(cfg *Config, source []byte, key unsetKey) (unsetResult, error) {
	switch key.section {
	case "provider":
		cfg.Provider = ""
		cfg.Model = ""
		return unsetResult{config: cfg, message: "Cleared active provider and model."}, nil
	case "max_tokens":
		cfg.MaxTokens = 0
		return unsetResult{config: cfg, message: "Cleared max_tokens; using the embedded template default."}, nil
	case "effort":
		cfg.Effort = ""
		return unsetResult{config: cfg, message: "Cleared effort; using the default medium preset."}, nil
	case "llm", "providers":
		return unsetAuxiliaryField(cfg, source, key)
	case "custom_providers":
		name, err := llm.MatchProviderName(key.suffix, cfg.CustomProviders)
		if err != nil {
			return unsetResult{}, err
		}
		// Only an exact whole name takes precedence over a valid field path.
		if dot := strings.LastIndexByte(key.suffix, '.'); dot >= 0 {
			if _, found := cfg.CustomProviders[name]; !found {
				return unsetAuxiliaryField(cfg, source, key)
			}
			if name != key.suffix && isAuxiliaryProviderField(key.suffix[dot+1:]) {
				parent, err := cfg.providerKey(key.suffix[:dot])
				if err != nil {
					return unsetResult{}, err
				}
				_, builtin := llm.LookupProvider(parent)
				_, parentExists := cfg.CustomProviders[parent]
				if builtin {
					_, parentExists = cfg.Providers[parent]
				}
				if parentExists {
					return unsetResult{}, fmt.Errorf("ambiguous key %q: use custom_providers.%s to delete the provider or providers.%s%s to clear the field", key.suffix, name, parent, key.suffix[dot:])
				}
			}
		}
		wasActive, err := deleteCustomProvider(cfg, name)
		if err != nil {
			return unsetResult{}, err
		}
		result := unsetResult{config: cfg, message: fmt.Sprintf("Deleted custom provider %q.", name)}
		if wasActive {
			result.warning = "[ocr] WARNING: active provider was deleted; 'provider' and 'model' have been cleared.\n" +
				"[ocr] Run 'ocr config provider' to select a new provider."
		}
		return result, nil
	case "mcp_servers":
		if _, exists := cfg.MCPServers[key.suffix]; !exists {
			return unsetResult{}, fmt.Errorf("MCP server %q not found", key.suffix)
		}
		delete(cfg.MCPServers, key.suffix)
		if len(cfg.MCPServers) == 0 {
			cfg.MCPServers = nil
		}
		return unsetResult{config: cfg, message: fmt.Sprintf("Deleted MCP server %q.", key.suffix)}, nil
	default:
		return unsetResult{}, fmt.Errorf("unknown unset key: %s", key.section)
	}
}

func unsetAuxiliaryField(cfg *Config, source []byte, key unsetKey) (unsetResult, error) {
	section, name, field := key.section, "", key.suffix
	if section != "llm" {
		dot := strings.LastIndexByte(key.suffix, '.')
		if dot <= 0 || dot == len(key.suffix)-1 {
			return unsetResult{}, fmt.Errorf("invalid provider key %q: expected %s.<name>.<field>", section+"."+key.suffix, section)
		}
		name, field = key.suffix[:dot], key.suffix[dot+1:]
	}
	if section != "llm" {
		if err := validateProviderName(name); err != nil {
			return unsetResult{}, err
		}
		saved, err := cfg.providerKey(name)
		if err != nil {
			return unsetResult{}, err
		}
		entries := cfg.CustomProviders
		if _, ok := llm.LookupProvider(name); ok {
			if section == "custom_providers" && isAuxiliaryProviderField(field) {
				return unsetResult{}, fmt.Errorf("%q is a preset provider; use providers.%s.%s", name, saved, field)
			}
			entries = cfg.Providers
		} else {
			section = "custom_providers"
		}
		if _, exists := entries[saved]; !exists {
			if key.section == "custom_providers" {
				return unsetResult{}, fmt.Errorf("custom provider %q not found", key.suffix)
			}
			return unsetResult{}, fmt.Errorf("provider %q not found", name)
		}
		name = saved
	}
	if !isAuxiliaryProviderField(field) {
		return unsetResult{}, fmt.Errorf("cannot unset field %q: supported fields are %s", field, strings.Join(auxiliaryProviderFields, ", "))
	}

	result := unsetResult{message: fmt.Sprintf("Cleared %s.%s.", key.section, key.suffix)}
	updated, err := removeConfigOverride(source, section, name, field)
	if err != nil {
		return unsetResult{}, fmt.Errorf("parse config: %w", err)
	}
	if updated != nil {
		result.config = updated
	}
	return result, nil
}

// Config decoding merges repeated provider sections and resolves case variants
// in input order. A map would collapse duplicates and sort the remaining keys.
// Return nil if no member was removed, so the caller can skip the write.
func removeConfigOverride(source []byte, section, name, field string) (json.RawMessage, error) {
	if source == nil {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(source))
	opening, err := dec.Token()
	if err != nil || opening == nil {
		return nil, err
	}
	if opening != json.Delim('{') {
		return nil, fmt.Errorf("expected a configuration object")
	}

	var out bytes.Buffer
	out.WriteByte('{')
	changed := false
	for dec.More() {
		start := dec.InputOffset()
		token, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key := token.(string)
		rawKey := bytes.TrimLeft(source[start:dec.InputOffset()], ", \t\r\n")
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}

		// Struct tags match case-insensitively, but provider names are literal map keys.
		var updated json.RawMessage
		switch {
		case section != "":
			if strings.EqualFold(key, section) {
				updated, err = removeConfigOverride(value, "", name, field)
			}
		case name != "":
			if key == name {
				updated, err = removeConfigOverride(value, "", "", field)
			}
		case strings.EqualFold(key, field):
			changed = true
			continue
		}
		if err != nil {
			return nil, err
		}
		if updated != nil {
			value = updated
			changed = true
		}
		if out.Len() > 1 {
			out.WriteByte(',')
		}
		out.Write(rawKey)
		out.WriteByte(':')
		out.Write(value)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if !changed {
		return nil, nil
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}
