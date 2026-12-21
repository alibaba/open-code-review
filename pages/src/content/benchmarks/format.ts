// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

const tokenThousands = new Intl.NumberFormat('en-US', { maximumFractionDigits: 1 });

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
