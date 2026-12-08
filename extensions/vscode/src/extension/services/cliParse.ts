// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { CliResult, CliRunOptions, LogLine, ReviewComment, ReviewMode } from '@shared/types';

export function buildReviewArgs(opts: CliRunOptions): string[] {
  const args: string[] = ['review'];
  if (opts.mode === ReviewMode.Branch) {
    if (opts.from) args.push('--from', opts.from);
    if (opts.to) args.push('--to', opts.to);
  } else if (opts.mode === ReviewMode.Commit) {
    if (opts.commit) args.push('--commit', opts.commit);
  }
  args.push('--format', 'json');
  // Send JSON results to stdout and progress logs to stderr for live display in the extension.
  // TODO: Enable when a CLI release supports --progress-stderr (the installed version does not recognize it).
  // args.push('--progress-stderr');
  if (opts.customPrompt && opts.customPrompt.trim()) {
    args.push('--background', opts.customPrompt.trim());
  }
  if (typeof opts.concurrency === 'number') {
    args.push('--concurrency', String(opts.concurrency));
  }
  return args;
}

function toComment(raw: any): ReviewComment {
  return {
    path: raw.path,
    content: raw.content,
    suggestionCode: raw.suggestion_code || undefined,
    existingCode: raw.existing_code || undefined,
    startLine: raw.start_line ?? 0,
    endLine: raw.end_line ?? 0,
    thinking: raw.thinking || undefined,
  };
}

type CliStatus = CliResult['status'];

export const SUPPORTED_REVIEW_STATUSES: ReadonlySet<string> = new Set<CliStatus>([
  'success', 'complete', 'completed_with_warnings', 'completed_with_errors', 'partial', 'failed', 'skipped',
]);

const RESULT_FIELD = /"(?:status|comments)"\s*:/;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function hasOwn(obj: Record<string, unknown>, key: string): boolean {
  return Object.prototype.hasOwnProperty.call(obj, key);
}

function* jsonCandidates(stdout: string): Generator<string> {
  let start = -1;
  let depth = 0;
  let quoted = false;
  let escaped = false;
  for (let i = 0; i < stdout.length; i++) {
    const ch = stdout[i];
    if (start < 0) {
      if (ch !== '{' && ch !== '[') continue;
      start = i;
      depth = 1;
      continue;
    }
    if (quoted) {
      if (escaped) {
        escaped = false;
      } else if (ch === '\\') {
        escaped = true;
      } else if (ch === '"') {
        quoted = false;
      }
    } else {
      if (ch === '"') {
        quoted = true;
      } else if (ch === '{' || ch === '[') {
        depth++;
      } else if (ch === '}' || ch === ']') {
        depth--;
      }
      if (depth === 0) {
        yield stdout.slice(start, i + 1);
        start = -1;
      }
    }
  }
  // An incomplete result must not be hidden by an earlier successful-looking value.
  if (start >= 0) yield stdout.slice(start);
}

function isValidComment(comment: unknown): comment is Record<string, unknown> {
  if (!isRecord(comment)) return false;
  return typeof comment.path === 'string' && comment.path.trim().length > 0 &&
    typeof comment.content === 'string' && comment.content.trim().length > 0 &&
    [comment.start_line, comment.end_line].every((line) => line === undefined || Number.isInteger(line)) &&
    [comment.suggestion_code, comment.existing_code, comment.thinking].every((s) => s == null || typeof s === 'string');
}

function isValidWarning(warning: unknown): boolean {
  if (!isRecord(warning)) return false;
  return [warning.type, warning.file, warning.message].every((s) => s === undefined || typeof s === 'string');
}

function isValidSummary(summary: unknown): summary is Record<string, unknown> {
  if (!isRecord(summary)) return false;
  return [
    summary.files_reviewed,
    summary.comments,
    summary.total_tokens,
    summary.input_tokens,
    summary.output_tokens,
  ].every((n) => n === undefined || Number.isInteger(n)) &&
    (summary.elapsed === undefined || typeof summary.elapsed === 'string');
}

function findCliResult(stdout: string): Record<string, unknown> {
  let result: Record<string, unknown> | null = null;
  for (const candidate of jsonCandidates(stdout)) {
    let parsed: unknown;
    try {
      parsed = JSON.parse(candidate);
    } catch {
      if (RESULT_FIELD.test(candidate)) throw new Error('Invalid review JSON in CLI output');
      continue;
    }
    if (!isRecord(parsed)) continue;
    if (!hasOwn(parsed, 'status') && !hasOwn(parsed, 'comments')) continue;
    if (typeof parsed.status !== 'string' || !SUPPORTED_REVIEW_STATUSES.has(parsed.status)) {
      throw new Error('Missing or unsupported review status in CLI output');
    }
    if (!hasOwn(parsed, 'comments') || (parsed.comments !== null && !Array.isArray(parsed.comments))) {
      throw new Error('Missing or invalid review comments in CLI output');
    }
    if (parsed.message != null && typeof parsed.message !== 'string') {
      throw new Error('Invalid review message in CLI output');
    }
    if (parsed.comments !== null && !parsed.comments.every(isValidComment)) {
      throw new Error('Invalid review comment in CLI output');
    }
    if (parsed.warnings != null && (!Array.isArray(parsed.warnings) || !parsed.warnings.every(isValidWarning))) {
      throw new Error('Invalid review warnings in CLI output');
    }
    if (parsed.summary != null && !isValidSummary(parsed.summary)) {
      throw new Error('Invalid review summary in CLI output');
    }
    if (result !== null) throw new Error('Multiple review results in CLI output');
    result = parsed;
  }
  if (!result) throw new Error('No valid review result in CLI output');
  return result;
}

export function parseCliResult(stdout: string): CliResult {
  const json = findCliResult(stdout);
  const s = json.summary as Record<string, any> | null | undefined;
  return {
    status: json.status as CliStatus,
    message: typeof json.message === 'string' ? json.message : undefined,
    comments: Array.isArray(json.comments) ? json.comments.map(toComment) : [],
    warnings: Array.isArray(json.warnings) ? json.warnings : [],
    summary: s ? {
      filesReviewed: s.files_reviewed,
      comments: s.comments,
      totalTokens: s.total_tokens,
      inputTokens: s.input_tokens,
      outputTokens: s.output_tokens,
      elapsed: s.elapsed,
    } : undefined,
  };
}

/** Extract the most useful CLI error from stderr: prefer an `Error:` line, otherwise the last non-empty line. */
export function extractCliError(stderr: string): string {
  const lines = stderr.split('\n').map((l) => l.trim()).filter(Boolean);
  const errLine = [...lines].reverse().find((l) => /^error:/i.test(l));
  if (errLine) return errLine.replace(/^error:\s*/i, '');
  return lines.length ? lines[lines.length - 1] : '';
}

export function parseLogLine(raw: string): LogLine | null {
  const text = raw.replace(/\s+$/, '');
  if (!text.trim()) return null;
  const level: LogLine['level'] = /retrying|warning|warn/i.test(text) ? 'warn' : 'info';
  return { text, level };
}
