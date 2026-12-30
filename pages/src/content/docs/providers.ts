// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { providerLabels } from '../../i18n/providerLabels';
import type { Language } from '../../i18n/types';
import providers from './generated/providers.json';
import type { LocalizedDocs } from './types';

export function expandProviderRows(docs: LocalizedDocs, language: Language): LocalizedDocs {
  if (!docs.configuration) return docs;
  const labels = providerLabels[language === 'vi' ? 'en' : language];
  const rows = providers.map(({ name, protocol, baseUrl, envVar, auth }) => {
    let url = `\`${baseUrl}\``;
    let key = `\`${envVar}\``;
    if (auth === 'ambient') {
      url = labels.region;
      key = labels.credentials;
    } else if (auth === 'external') {
      key = labels.signIn;
    }
    return `| \`${name}\` | ${protocol} | ${url} | ${key} |`;
  }).join('\n');
  return { ...docs, configuration: docs.configuration.replace('<!-- docs:provider-rows -->', () => rows) };
}
