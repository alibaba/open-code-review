const { readdirSync, readFileSync } = require('node:fs');
const path = require('node:path');

const benchmarkRoot = path.join(__dirname, 'src/content/benchmarks');

function benchmarkEditionIds() {
  return readdirSync(benchmarkRoot).filter(file => file.endsWith('.json'))
    .map(file => path.basename(file, '.json'))
    .sort((left, right) => right.localeCompare(left, 'en', { numeric: true }));
}

function readBenchmarkSummary() {
  const [id] = benchmarkEditionIds();
  if (!id) throw new Error('No benchmark editions found');
  const { rows } = JSON.parse(readFileSync(path.join(benchmarkRoot, `${id}.json`), 'utf8'));
  const bestF1 = rows.reduce((best, row) => Math.max(best, row.f1), -Infinity);
  if (!Number.isFinite(bestF1)) throw new Error(`No valid best F1 for benchmark ${id}`);
  return { id, bestF1 };
}

module.exports = { benchmarkRoot, benchmarkEditionIds, readBenchmarkSummary };
