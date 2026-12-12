// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { isPresetProvider, lookupPreset } from './providers';
import { OcrConfig } from './types';

export type ProviderTab = 'official' | 'custom';

export type ConfigPanelFocus = {
  step?: 1 | 2;
  tab?: ProviderTab;
  customView?: 'list' | 'form';
  customSelection?: string;
};

export interface ConfigEntry {
  key: string;
  value: string;
}

export function isValidProviderName(name: string): boolean {
  return name.split('.').every((segment) => segment.trim() !== '');
}

export function detectInitialTab(config: OcrConfig | null): ProviderTab {
  if (!config) return 'official';
  if (config.provider) {
    return isPresetProvider(config.provider) ? 'official' : 'custom';
  }
  return 'official';
}

export type ActiveProviderKind = 'official' | 'custom' | 'legacy' | 'pi';

/** Pi provider selections are namespaced so they never collide with built-in presets. */
const PI_PROVIDER_PREFIX = 'pi:';

/**
 * Returns the Pi provider id for a selection that Pi resolves, or null when the
 * selection is a native provider or an existing custom provider that happens to
 * share the name.
 */
export function piProviderId(config: OcrConfig | null, provider: string): string | null {
  if (!config || !provider.startsWith(PI_PROVIDER_PREFIX)) return null;
  const id = provider.slice(PI_PROVIDER_PREFIX.length);
  if (!id) return null;
  if (config.customProviders[provider]) return null;
  return id;
}

export interface ActiveProviderSummary {
  kind: ActiveProviderKind;
  name: string;
  displayName: string;
  model: string;
  detail?: string;
}

/** Describes the provider currently active in config.json (not the form draft). */
export function describeActiveProvider(config: OcrConfig | null): ActiveProviderSummary | null {
  if (!config) return null;

  if (config.provider) {
    const piId = piProviderId(config, config.provider);
    if (piId) {
      if (!config.model) return null;
      return {
        kind: 'pi',
        name: config.provider,
        displayName: 'Pi',
        model: config.model,
        detail: `ocr pi models ${piId}`,
      };
    }
    const preset = lookupPreset(config.provider);
    if (preset) {
      const entry = config.providers[config.provider];
      const model = entry?.model || config.model || '';
      if (!model) return null;
      return {
        kind: 'official',
        name: config.provider,
        displayName: preset.displayName,
        model,
      };
    }
    const entry = config.customProviders[config.provider];
    if (!entry?.model) return null;
    return {
      kind: 'custom',
      name: config.provider,
      displayName: config.provider,
      model: entry.model,
      detail: entry.url,
    };
  }

  if (config.llm.url && config.llm.model && config.llm.authToken) {
    return {
      kind: 'legacy',
      name: 'legacy',
      displayName: 'Legacy LLM endpoint',
      model: config.llm.model,
      detail: config.llm.url,
    };
  }

  return null;
}

/** Checks whether the config is sufficient to start a review (aligned with resolver requirements; an official provider may rely solely on the API key from the environment). */
export function isConfigReady(config: OcrConfig | null): boolean {
  if (!config) return false;

  if (config.provider) {
    // Pi owns the endpoint and credentials; only the model is stored here.
    // The CLI reports a missing credential when the review runs.
    if (piProviderId(config, config.provider)) return Boolean(config.model);
    const preset = lookupPreset(config.provider);
    const entry = preset
      ? config.providers[config.provider]
      : config.customProviders[config.provider];
    if (!entry?.model) return false;
    if (preset) return true;
    return Boolean(entry.url && entry.protocol && entry.apiKey);
  }

  return Boolean(config.llm.url && config.llm.model && config.llm.authToken);
}

export function buildOfficialSaveEntries(
  providerName: string,
  model: string,
  apiKey: string,
  apiKeyChanged: boolean,
): ConfigEntry[] {
  const entries: ConfigEntry[] = [
    { key: 'provider', value: providerName },
    { key: `providers.${providerName}.model`, value: model },
  ];
  if (apiKeyChanged && apiKey.trim()) {
    entries.push({ key: `providers.${providerName}.api_key`, value: apiKey.trim() });
  }
  return entries;
}

export function buildCustomCreateSaveEntries(params: {
  name: string;
  protocol: string;
  url: string;
  model: string;
  models: string;
  apiKey: string;
  authHeader: string;
}): ConfigEntry[] {
  const entries: ConfigEntry[] = [
    { key: 'provider', value: params.name.trim() },
    { key: `custom_providers.${params.name}.protocol`, value: params.protocol },
    { key: `custom_providers.${params.name}.url`, value: params.url.trim() },
    { key: `custom_providers.${params.name}.model`, value: params.model.trim() },
    { key: `custom_providers.${params.name}.api_key`, value: params.apiKey.trim() },
  ];
  const models = params.models.trim();
  if (models) {
    entries.splice(4, 0, { key: `custom_providers.${params.name}.models`, value: models });
  }
  if (params.authHeader.trim()) {
    entries.push({ key: `custom_providers.${params.name}.auth_header`, value: params.authHeader.trim() });
  }
  return entries;
}

export function buildCustomUpdateSaveEntries(params: {
  name: string;
  protocol: string;
  url: string;
  model: string;
  models: string;
  apiKey: string;
  apiKeyChanged: boolean;
  authHeader: string;
}): ConfigEntry[] {
  const entries: ConfigEntry[] = [
    { key: `custom_providers.${params.name}.protocol`, value: params.protocol },
    { key: `custom_providers.${params.name}.url`, value: params.url.trim() },
    { key: `custom_providers.${params.name}.model`, value: params.model.trim() },
    { key: 'provider', value: params.name },
  ];
  const models = params.models.trim();
  if (models) {
    entries.splice(3, 0, { key: `custom_providers.${params.name}.models`, value: models });
  }
  if (params.apiKeyChanged && params.apiKey.trim()) {
    entries.push({ key: `custom_providers.${params.name}.api_key`, value: params.apiKey.trim() });
  }
  if (params.authHeader.trim()) {
    entries.push({ key: `custom_providers.${params.name}.auth_header`, value: params.authHeader.trim() });
  }
  return entries;
}

export function listCustomProviderNames(config: OcrConfig | null): string[] {
  return Object.keys(config?.customProviders ?? {}).sort();
}
