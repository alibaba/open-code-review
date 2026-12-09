// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

const tokenThousands = new Intl.NumberFormat('en-US', { maximumFractionDigits: 1 });

export type Metric = 'f1' | 'precision' | 'recall';

export interface BenchmarkRow {
  model: string;
  provider: string;
  source: string;
  source_version: string;
  sourceRank: number | null;
  f1: number;
  precision: number;
  recall: number;
  precisionDetail: string | null;
  recallDetail: string | null;
  usage: {
    avgSeconds: number | null;
    avgTokens: number | null;
    tokenBreakdown: { input: number; output: number } | null;
    cases: number | null;
  };
}

export interface BenchmarkEdition {
  id: string;
  references: number | null;
  defaultSource: Pick<BenchmarkRow, 'source' | 'source_version'> | null;
  rows: BenchmarkRow[];
}

const files = import.meta.glob<{ default: BenchmarkEdition }>('./*.json', { eager: true });
export const editions = Object.values(files).map(file => file.default)
  .sort((left, right) => right.id.localeCompare(left.id, 'en', { numeric: true }));
export const latestEdition = editions[0];

export function rankedRows(edition: BenchmarkEdition) {
  return [...edition.rows].sort((left, right) => right.f1 - left.f1);
}

export function formatDuration(avgSeconds: number | null) {
  if (avgSeconds === null) return '—';
  const seconds = Math.round(avgSeconds);
  return `${Math.floor(seconds / 60)}m${seconds % 60}s`;
}

export function formatTokens(tokens: number | null) {
  return tokens === null ? '—' : `${tokenThousands.format(tokens / 1000)}K`;
}

export function score(value: number) {
  return `${value.toFixed(2)}%`;
}
