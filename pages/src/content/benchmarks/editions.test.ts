// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { expect, it } from 'vitest';
import { editions, latestEdition, rankedRows } from './index';
import { formatDuration, formatTokens } from './format';
import v1 from './v1.json';
import v21 from './v2.1.json';

it('lists every edition file by its version, newest first', () => {
  const files = import.meta.glob<{ id: string }>('./*.json', { eager: true, import: 'default' });
  const ids = Object.entries(files).map(([file, { id }]) => {
    expect(id).toMatch(/^v\d+(?:\.\d+)*$/);
    expect(file).toBe(`./${id}.json`);
    return id;
  });
  expect(editions.map(edition => edition.id)).toEqual(ids.sort((left, right) => right.localeCompare(left, 'en', { numeric: true })));
  for (const edition of editions) expect(edition.rows.length).toBeGreaterThan(0);
});

it('exposes only the latest edition and its highest F1 to the homepage', () => {
  expect(__BENCHMARK_SUMMARY__).toEqual({ id: latestEdition.id, bestF1: rankedRows(latestEdition)[0].f1 });
});

it.each(editions)('uses the same edition, result and usage fields in $id', edition => {
  const keys = (value: object) => Object.keys(value).sort();
  expect(keys(edition)).toEqual(keys(v1));
  expect(edition.judge_model).toMatch(/\S/);
  expect(['default', 'custom']).toContain(edition.judge_prompt);
  expect(['default', 'custom']).toContain(edition.judge_parameters);
  for (const row of edition.rows) {
    expect(keys(row)).toEqual(keys(v1.rows[0]));
    expect(keys(row.usage)).toEqual(keys(v1.rows[0].usage));
  }
});

it.each(editions)('stores one row per model and source configuration in $id', edition => {
  const identities = edition.rows.map(({ model, provider, source, source_version }) => {
    const identity = [model, provider, source, source_version];
    for (const field of identity) expect(field).toMatch(/\S/);
    return JSON.stringify(identity);
  });
  expect(new Set(identities).size).toBe(edition.rows.length);
});

it.each(['v1.14.6', 'v1.14.6 (effort low)'])('preserves the v2.1 ranks and reference counts for %s', version => {
  const byScore = v21.rows.filter(row => row.source === 'OpenCodeReview' && row.source_version === version)
    .sort((left, right) => right.f1 - left.f1);
  expect(byScore.map(row => row.sourceRank)).toEqual(Array.from({ length: 11 }, (_, index) => index + 1));
  for (const row of byScore) {
    for (const field of ['precision', 'recall'] as const) {
      const [numerator, denominator] = row[`${field}Detail`].split('/').map(Number);
      expect(row[field]).toBeCloseTo(100 * numerator / denominator, 2);
      if (field === 'recall') expect(denominator).toBe(v21.references);
    }
  }
});

it.each(editions)('ranks all results in $id by F1 regardless of file order', edition => {
  const rows = [...edition.rows].reverse();
  const scores = rankedRows({ ...edition, rows }).map(row => row.f1);
  expect(scores).toEqual(edition.rows.map(row => row.f1).sort((left, right) => right - left));
});

it('formats reported averages without treating missing values as zero', () => {
  expect(formatDuration(1387.8)).toBe('23m8s');
  expect(formatDuration(0)).toBe('0m0s');
  expect(formatDuration(null)).toBe('—');
  expect(formatTokens(1258200)).toBe('1,258.2K');
  expect(formatTokens(0)).toBe('0K');
  expect(formatTokens(null)).toBe('—');
});
