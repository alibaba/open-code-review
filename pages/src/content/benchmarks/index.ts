// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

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
  judge_model: string;
  judge_prompt: 'default' | 'custom';
  judge_parameters: 'default' | 'custom';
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
