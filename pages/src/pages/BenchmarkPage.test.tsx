// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { expect, it } from 'vitest';
import { fireEvent, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes, useNavigate } from 'react-router-dom';
import gold from '../assets/icons/trophy-gold.svg';
import { editions, latestEdition, rankedRows } from '../content/benchmarks';
import { LanguageProvider } from '../i18n';
import { en } from '../i18n/en';
import BenchmarkPage from './BenchmarkPage';

function Back() {
  const navigate = useNavigate();
  return <button onClick={() => navigate(-1)}>Back</button>;
}

function openEdition(path: string) {
  render(<MemoryRouter initialEntries={[path]}><LanguageProvider>
    <Routes><Route path="/benchmark/:editionId?" element={<BenchmarkPage />} /></Routes>
    <Back />
  </LanguageProvider></MemoryRouter>);
}

function editionLink(id: string) {
  return screen.getByRole('link', { name: id === latestEdition.id ? `${id} Latest` : id });
}

it.each(['v1', 'v2.1'])('uses the same eight columns for %s', edition => {
  openEdition(`/benchmark/${edition}`);
  const headers = screen.getAllByRole('columnheader');
  const columns = ['RANK (F1)', 'MODEL', 'SOURCE', 'F1', 'PRECISION', 'RECALL', 'AVG TIME', 'AVG TOKEN'];
  expect(headers).toHaveLength(columns.length);
  columns.forEach((name, index) => expect(headers[index]).toHaveAccessibleName(name));
  expect(screen.getByRole('button', { name: 'F1' }).closest('th')).toHaveAttribute('aria-sort', 'descending');
  for (const row of screen.getAllByRole('row').slice(1)) {
    expect(row.children).toHaveLength(columns.length);
    if (edition !== 'v1') {
      expect(row.children[2]).toHaveTextContent('OpenCodeReview');
      expect(row.children[2]).toHaveTextContent('v1.14.6');
    }
  }
});

it('shows the source version and usage for each model configuration in v2.1', async () => {
  openEdition('/benchmark/v2.1');
  await userEvent.setup().selectOptions(screen.getByRole('combobox', { name: 'SOURCE' }), 'All');
  for (const [model, version, time, tokens] of [
    ['Qwen3.8-Flash', 'v1.14.6 (effort low)', '5m54s', '1,258.2K'],
    ['Qwen3.8-Flash', 'v1.14.6', '11m57s', '2,514.6K'],
    ['Claude-5.5-Opus', 'v1.14.6 (effort low)', '23m8s', '2,069.6K'],
    ['Claude-5.5-Opus', 'v1.14.6', '33m49s', '3,746.9K'],
    ['DeepSeek-V4.1-Flash', 'v1.14.6 (effort low)', '9m9s', '2,330.8K'],
    ['DeepSeek-V4.1-Flash', 'v1.14.6', '16m43s', '3,762.9K'],
  ]) {
    const rows = screen.getAllByRole('row', { name: accessibleName => accessibleName.includes(model) });
    const row = rows.find(result => within(result).queryByText(version))!;
    const [timeCell, tokenCell] = within(row).getAllByRole('cell').slice(-2);
    expect(timeCell).toHaveAccessibleName(time);
    expect(tokenCell).toHaveTextContent(tokens);
  }
});

it('defaults to the v1.14.6 results in v2.1', () => {
  openEdition('/benchmark/v2.1');
  expect(editionLink('v2.1')).toHaveAttribute('aria-current', 'page');
  const table = screen.getByRole('table', { name: 'Leaderboard / v2.1' });
  expect(within(table).getByRole('combobox', { name: 'SOURCE' })).toHaveDisplayValue('v1.14.6');
  expect(within(table).getAllByRole('rowheader')).toHaveLength(11);
  const body = within(table).getAllByRole('rowgroup')[1];
  expect(within(body).queryByText('v1.14.6 (effort low)')).not.toBeInTheDocument();
  expect(within(body).getAllByText('v1.14.6')).toHaveLength(11);
  const leader = within(body).getAllByRole('row')[0];
  expect(leader.children[0]).toHaveAccessibleName('1');
  expect(within(leader).getByRole('rowheader', { name: 'Qwen3.8-Flash Alibaba' })).toBeVisible();
  for (const value of ['v1.14.6', '33.82%', '24.59%', '408/1659', '54.11%', '467/863']) {
    expect(within(leader).getByText(value)).toBeVisible();
  }
});

it('ranks within the selected tool or version before applying the metric sort', async () => {
  openEdition('/benchmark/v1');
  const user = userEvent.setup();
  const source = screen.getByRole('combobox', { name: 'SOURCE' });
  expect(within(source).queryByRole('option', { name: 'Alibaba' })).not.toBeInTheDocument();
  await user.selectOptions(source, within(source).getByRole('option', { name: 'Claude Code' }));
  const filtered = screen.getAllByRole('row').slice(1);
  expect(filtered).toHaveLength(5);
  for (const row of filtered) expect(row.children[2]).toHaveTextContent('Claude Code');
  expect(filtered[0].children[0]).toHaveAccessibleName('1');
  expect(filtered[0].children[4].querySelector('img')).toHaveAttribute('src', gold);
  await user.click(screen.getByRole('button', { name: 'PRECISION' }));
  expect(screen.getAllByRole('row').slice(1).map(row => row.dataset.rank)).toEqual(['1', '3', '5', '2', '4']);
  await user.selectOptions(source, within(source).getByRole('option', { name: 'Open Code Review' }));
  expect(screen.getAllByRole('rowheader')).toHaveLength(8);
  await user.selectOptions(source, within(source).getByRole('option', { name: 'v1.8.7' }));
  expect(screen.getAllByRole('rowheader')).toHaveLength(1);
  expect(screen.getByRole('rowheader')).toHaveAccessibleName('Qwen3.8-Max Alibaba');
  expect(screen.getAllByRole('row')[1].children[0]).toHaveAccessibleName('1');
  await user.selectOptions(source, within(source).getByRole('option', { name: 'All' }));
  expect(screen.getAllByRole('rowheader')).toHaveLength(14);
  expect(screen.getByRole('columnheader', { name: 'PRECISION' })).toHaveAttribute('aria-sort', 'descending');
});

it('filters each OCR configuration and resets the source when switching editions', async () => {
  openEdition('/benchmark/v2.1');
  const user = userEvent.setup();
  const source = screen.getByRole('combobox', { name: 'SOURCE' });
  expect(within(source).getAllByRole('option').map(option => option.textContent)).toEqual([
    'All', 'v1.14.6', 'v1.14.6 (effort low)',
  ]);
  await user.selectOptions(source, 'All');
  expect(screen.getAllByRole('rowheader')).toHaveLength(22);
  expect(screen.getAllByRole('row')[22].children[0]).toHaveAccessibleName('22');
  const leader = screen.getAllByRole('row')[1];
  for (const value of ['v1.14.6 (effort low)', '36.23%', '31.68%', '320/1010', '42.29%', '365/863']) {
    expect(within(leader).getByText(value)).toBeVisible();
  }
  for (const version of ['v1.14.6', 'v1.14.6 (effort low)']) {
    await user.selectOptions(source, within(source).getByRole('option', { name: version }));
    const filtered = screen.getAllByRole('row').slice(1);
    expect(filtered).toHaveLength(11);
    filtered.forEach((row, index) => {
      expect(within(row).getByText(version)).toBeVisible();
      expect(row.children[0]).toHaveAccessibleName(String(index + 1));
    });
  }
  await user.click(screen.getByRole('link', { name: 'v1' }));
  const archiveSource = screen.getByRole('combobox', { name: 'SOURCE' });
  expect(archiveSource).toHaveValue('');
  expect(within(archiveSource).queryByRole('option', { name: 'v1.14.6 (effort low)' })).not.toBeInTheDocument();
  expect(screen.getAllByRole('rowheader')).toHaveLength(14);
  await user.click(editionLink('v2.1'));
  expect(screen.getByRole('combobox', { name: 'SOURCE' })).toHaveDisplayValue('v1.14.6');
  expect(screen.getAllByRole('rowheader')).toHaveLength(11);
});

it('opens the newest leaderboard by default and links every discovered edition', () => {
  openEdition('/benchmark');
  expect(editionLink(latestEdition.id)).toHaveAttribute('aria-current', 'page');
  expect(screen.getByText(latestEdition.judge_model)).toBeVisible();
  expect(screen.getByRole('table', { name: `Leaderboard / ${latestEdition.id}` })).toBeVisible();
  const switcher = screen.getByRole('navigation', { name: 'Edition' });
  expect(within(switcher).getAllByRole('link').map(link => link.getAttribute('href')))
    .toEqual(editions.map(edition => `/benchmark/${edition.id}`));
});

it('updates the judge model but keeps the benchmark introduction when switching editions', () => {
  openEdition('/benchmark/v2.1');
  const scrollRegion = screen.getByRole('region', { name: 'Leaderboard / v2.1' });
  for (const version of ['v2.1', 'v1', 'v2.1']) {
    fireEvent.click(editionLink(version));
    const judge = version === 'v2.1' ? 'Claude Sonnet 5.5' : 'Qwen3.8-27B (Dense)';
    expect(screen.getByText(judge)).toBeVisible();
    expect(screen.getByText(en['benchmark.judgeDefaults'])).toBeVisible();
    expect(screen.getByRole('heading', { level: 1, name: en['benchmark.title'] })).toBeVisible();
    expect(screen.getByText(en['benchmark.subtitle'])).toBeVisible();
    const table = screen.getByRole('table', { name: `Leaderboard / ${version}` });
    expect(table).toBeVisible();
    expect(table).toHaveAccessibleDescription(`Judge model: ${judge} ${en['benchmark.judgeDefaults']}`);
    expect(screen.getByRole('region', { name: `Leaderboard / ${version}` })).toBe(scrollRegion);
    expect(screen.queryByText(/OpenCodeReview v1\.14\.6.*863/)).not.toBeInTheDocument();
  }
});

it('opens the full published archive directly and keeps its source link', () => {
  openEdition('/benchmark/v1');
  expect(screen.getByRole('heading', { level: 1, name: en['benchmark.title'] })).toBeVisible();
  expect(screen.getByRole('link', { name: 'v1' })).toHaveAttribute('aria-current', 'page');
  expect(screen.queryByText('Sample data')).not.toBeInTheDocument();
  const table = screen.getByRole('table', { name: 'Leaderboard / v1' });
  expect(within(table).getAllByRole('rowheader')).toHaveLength(14);
  expect(within(table).getByText('25.10%')).toBeVisible();
  const leader = within(table).getAllByRole('row')[1];
  for (const value of ['Open Code Review', 'v1.3.1', '1m23s', '385K', '375K / 10K']) {
    expect(within(leader).getByText(value)).toBeVisible();
  }
  expect(table).not.toHaveTextContent(/\d+ cases/);
  expect(screen.getByRole('link', { name: 'AACR-Bench' })).toHaveAttribute('href', 'https://github.com/alibaba/aacr-bench');
});

it('sorts within an edition without changing its ranks and supports browser history', () => {
  openEdition('/benchmark/v2.1');
  const precision = screen.getByRole('button', { name: 'PRECISION' });
  fireEvent.click(precision);
  expect(precision.closest('th')).toHaveAttribute('aria-sort', 'descending');
  fireEvent.click(precision);
  const first = screen.getAllByRole('row')[1];
  const ranked = rankedRows(editions.find(edition => edition.id === 'v2.1')!).filter(row => row.source_version === 'v1.14.6');
  const lowestPrecision = ranked.reduce((best, row) => row.precision < best.precision ? row : best);
  expect(within(first).getByRole('rowheader')).toHaveTextContent(lowestPrecision.model);
  expect(within(first).getAllByRole('cell')[0]).toHaveAccessibleName(String(ranked.indexOf(lowestPrecision) + 1));
  fireEvent.click(screen.getByRole('link', { name: 'v1' }));
  expect(screen.getByRole('button', { name: 'F1' }).closest('th')).toHaveAttribute('aria-sort', 'descending');
  fireEvent.click(screen.getByRole('button', { name: 'Back' }));
  expect(screen.getByRole('table', { name: 'Leaderboard / v2.1' })).toBeVisible();
});

it('does not substitute the latest scores for an unknown edition', () => {
  openEdition('/benchmark/unknown');
  expect(screen.getByRole('heading', { name: 'Page not found' })).toBeVisible();
  expect(screen.queryByRole('table')).not.toBeInTheDocument();
});
