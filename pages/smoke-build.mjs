// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { JSDOM, requestInterceptor } from 'jsdom';

const origin = 'https://localhost';
const localScripts = requestInterceptor((request, { element }) => {
  if (element?.localName !== 'script') return new Response(null, { status: 204 });
  const url = new URL(request.url);
  if (url.origin !== origin || !/^\/[\w.-]+\.js$/.test(url.pathname)) {
    return new Response(null, { status: 403 });
  }
  return new Response(readFileSync(join('dist', url.pathname)), {
    headers: { 'Content-Type': 'application/javascript' },
  });
});

const { window } = new JSDOM(readFileSync('dist/index.html', 'utf8'), {
  url: origin,
  runScripts: 'dangerously',
  resources: { interceptors: [localScripts] },
  pretendToBeVisual: true,
  beforeParse(window) {
    window.scrollTo = () => {};
    window.IntersectionObserver = class {
      observe() {}
      unobserve() {}
      disconnect() {}
    };
  },
});

try {
  const hero = () => window.document.querySelector('#root #hero-connect-agent')?.textContent.trim();
  const deadline = Date.now() + 5000;
  while (!hero() && Date.now() < deadline) await delay(50);
  assert.ok(hero(), 'Production bundles did not render the homepage hero');
} finally {
  window.close();
}
