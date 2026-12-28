// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import React, { useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import githubIcon from '../assets/icons/icon-github.svg';
import sortIcon from '../assets/icons/icon-sort.svg';
import gold from '../assets/icons/trophy-gold.svg';
import silver from '../assets/icons/trophy-silver.svg';
import bronze from '../assets/icons/trophy-bronze.svg';
import ocrIcon from '../assets/images/icon-ocr-source.svg';
import claudeIcon from '../assets/images/icon-claude-code.svg';
import codexIcon from '../assets/images/icon-codex.svg';
import Footer from '../components/Footer';
import { editions, latestEdition, rankedRows, type BenchmarkEdition, type BenchmarkRow, type Metric } from '../content/benchmarks';
import { formatDuration, formatTokens, score } from '../content/benchmarks/format';
import { useTranslation } from '../i18n';
import NotFoundPage from './NotFoundPage';
import '../styles/leaderboard.css';

const metrics: Metric[] = ['f1', 'precision', 'recall'];

const medals = ['🥇', '🥈', '🥉'];
const trophies = [gold, silver, bronze];
const sourceIcons = new Map([['Open Code Review', ocrIcon], ['OpenCodeReview', ocrIcon], ['Claude Code', claudeIcon], ['Codex', codexIcon]]);

function topScores(rows: BenchmarkRow[], field: Metric) {
  return [...new Set(rows.map(row => row[field]))].sort((left, right) => right - left).slice(0, trophies.length);
}

function groupSources(rows: BenchmarkRow[]) {
  const groups = new Map<string, Set<string>>();
  for (const row of rows) {
    if (!groups.has(row.source)) groups.set(row.source, new Set());
    groups.get(row.source)!.add(row.source_version);
  }
  return groups;
}

function ResultsTable({ edition, label }: { edition: BenchmarkEdition; label: string }) {
  const { t } = useTranslation();
  const rows = rankedRows(edition);
  const sources = groupSources(rows);
  const labels = { f1: 'F1', precision: t('benchmark.colPrecision'), recall: t('benchmark.colRecall') };
  const [selectedSource, setSelectedSource] = useState(() => {
    if (!edition.defaultSource) return '';
    const { source, source_version } = edition.defaultSource;
    const versions = sources.get(source);
    if (!versions?.has(source_version)) return '';
    return versions.size === 1 ? source : `${source} ${source_version}`;
  });
  const [sort, setSort] = useState<{ field: Metric; descending: boolean }>({ field: 'f1', descending: true });
  const filtered = rows.filter(row => !selectedSource || selectedSource === row.source || selectedSource === `${row.source} ${row.source_version}`);
  const sorted = filtered.map((row, index) => ({ row, rank: index + 1 }))
    .sort((left, right) => (left.row[sort.field] - right.row[sort.field]) * (sort.descending ? -1 : 1));
  const leaders = { precision: topScores(filtered, 'precision'), recall: topScores(filtered, 'recall') };

  return (
    <table aria-label={label} aria-describedby="leaderboard-judge">
      <colgroup>
        <col className="leaderboard-col-rank" /><col className="leaderboard-col-model" />
        <col className="leaderboard-col-source" /><col className="leaderboard-col-f1" />
        <col span={2} /><col className="leaderboard-col-time" /><col />
      </colgroup>
      <thead><tr>
        <th scope="col">{t('benchmark.colRank')}</th>
        <th scope="col">{t('benchmark.colModel')}</th>
        <th scope="col" aria-label={t('benchmark.colSource')}>
          <label className="leaderboard-source-filter">
            {t('benchmark.colSource')}
            <select aria-label={t('benchmark.colSource')} value={selectedSource} onChange={event => setSelectedSource(event.target.value)} title={selectedSource || t('benchmark.allSources')}>
              <option value="">{t('benchmark.allSources')}</option>
              {Array.from(sources, ([source, versions]) => versions.size === 1 ? (
                <option key={source} value={source}>{source}</option>
              ) : (
                <optgroup key={source} label={source}>
                  {sources.size > 1 && <option value={source}>{source}</option>}
                  {[...versions].sort().map(version => <option key={version} value={`${source} ${version}`}>{version}</option>)}
                </optgroup>
              ))}
            </select>
          </label>
        </th>
        {metrics.map(field => (
          <th key={field} scope="col" aria-sort={sort.field === field ? (sort.descending ? 'descending' : 'ascending') : undefined}>
            <button type="button" onClick={() => setSort({ field, descending: sort.field !== field || !sort.descending })}>
              {labels[field]} <img src={sortIcon} alt="" width="14" height="14" />
            </button>
          </th>
        ))}
        <th scope="col">{t('benchmark.colAvgTime')}</th><th scope="col">{t('benchmark.colAvgToken')}</th>
      </tr></thead>
      <tbody>{sorted.map(({ row, rank }) => (
        <tr key={JSON.stringify([row.model, row.provider, row.source, row.source_version])} data-rank={rank}>
          <td className="leaderboard-rank">
            <span className={rank <= medals.length ? 'sr-only' : undefined}>{rank}</span>
            {rank <= medals.length && <span aria-hidden="true">{medals[rank - 1]}</span>}
          </td>
          <th scope="row">{row.model} <small>{row.provider}</small></th>
          <td>
            <div className="leaderboard-tool">
              {sourceIcons.has(row.source) && <img src={sourceIcons.get(row.source)} alt="" width="20" height="20" />}
              <div>{row.source}<small>{row.source_version}</small></div>
            </div>
          </td>
          {metrics.map(field => {
            const trophy = field !== 'f1' && trophies[leaders[field].indexOf(row[field])];
            return (
              <td className={field === sort.field ? 'leaderboard-active-score' : undefined} key={field}>
                {score(row[field])}{trophy && <img className="leaderboard-trophy" src={trophy} alt="" width="16" height="16" />}
                {field !== 'f1' && row[`${field}Detail`] && <small>{row[`${field}Detail`]}</small>}
              </td>
            );
          })}
          <td>{formatDuration(row.usage.avgSeconds)}</td>
          <td>{formatTokens(row.usage.avgTokens)}{row.usage.tokenBreakdown && (
            <small>{formatTokens(row.usage.tokenBreakdown.input)} / {formatTokens(row.usage.tokenBreakdown.output)}</small>
          )}</td>
        </tr>
      ))}</tbody>
    </table>
  );
}

export default function BenchmarkPage() {
  const { t } = useTranslation();
  const { editionId = latestEdition.id } = useParams();
  const edition = editions.find(item => item.id === editionId);
  if (!edition) return <NotFoundPage />;

  const label = `${t('benchmark.leaderboard')} / ${edition.id}`;
  return (
    <>
      <main className="leaderboard">
        <header className="leaderboard-heading">
          <div className="leaderboard-eyebrow">
            {t('benchmark.sectionLabel')} <span aria-hidden="true">·</span>
            <a href="https://github.com/alibaba/aacr-bench" target="_blank" rel="noopener noreferrer">
              AACR-Bench <img src={githubIcon} alt="" width="16" height="16" />
            </a>
          </div>
          <h1>{t('benchmark.title')}</h1>
          <p>{t('benchmark.subtitle')}</p>
        </header>
        <div className="leaderboard-meta">
          <nav className="leaderboard-editions" aria-label={t('benchmark.edition')}>
            {editions.map(item => (
              <Link key={item.id} to={`/benchmark/${item.id}`} aria-current={item.id === edition.id ? 'page' : undefined}>
                {item.id} {item === latestEdition && <small>{t('benchmark.latest')}</small>}
              </Link>
            ))}
          </nav>
          <p id="leaderboard-judge">
            {t('benchmark.judgeModel')} <strong>{edition.judge_model}</strong>{' '}
            {edition.judge_prompt === 'default' && edition.judge_parameters === 'default' && (
              <small>{t('benchmark.judgeDefaults')}</small>
            )}
          </p>
        </div>
        <div className="leaderboard-scroll" role="region" aria-label={label} tabIndex={0}>
          <ResultsTable key={edition.id} edition={edition} label={label} />
        </div>
      </main>
      <Footer />
    </>
  );
}
