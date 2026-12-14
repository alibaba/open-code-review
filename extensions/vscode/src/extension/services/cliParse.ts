// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { AgentWarning, CliResult, CliRunOptions, LogLine, ReviewComment, ReviewMode } from '@shared/types';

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

interface RawComment {
  path: string;
  content: string;
  start_line?: number;
  end_line?: number;
  suggestion_code?: string | null;
  existing_code?: string | null;
  thinking?: string | null;
}

interface RawSummary {
  files_reviewed?: number;
  comments?: number;
  total_tokens?: number;
  input_tokens?: number;
  output_tokens?: number;
  elapsed?: string;
}

interface RawCliResult {
  status: CliStatus;
  comments: RawComment[] | null;
  warnings: AgentWarning[];
  summary?: RawSummary | null;
  message?: string;
}

function toComment(raw: RawComment): ReviewComment {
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

export const SUPPORTED_REVIEW_STATUSES: ReadonlySet<CliStatus> = new Set<CliStatus>([
  'success', 'complete', 'completed_with_warnings', 'completed_with_errors', 'partial', 'failed', 'skipped',
]);

function isCliStatus(value: unknown): value is CliStatus {
  return typeof value === 'string' && [...SUPPORTED_REVIEW_STATUSES].some((status) => status === value);
}

const RESULT_FIELD = /"(?:status|comments)"\s*:/;

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function hasOwn(obj: Record<string, unknown>, key: string): boolean {
  return Object.prototype.hasOwnProperty.call(obj, key);
}

function ansiEscapeEnd(stdout: string, index: number): number {
  if (stdout.charCodeAt(index) !== 0x1b || index + 1 >= stdout.length) return -1;
  const next = stdout[index + 1];
  // CSI: ESC [ <parameter bytes 0x30-0x3f>* <intermediate bytes 0x20-0x2f>* <final byte 0x40-0x7e>
  if (next === '[') {
    let i = index + 2;
    while (i < stdout.length) {
      const code = stdout.charCodeAt(i);
      if (code < 0x30 || code > 0x3f) break;
      i++;
    }
    while (i < stdout.length) {
      const code = stdout.charCodeAt(i);
      if (code < 0x20 || code > 0x2f) break;
      i++;
    }
    if (i < stdout.length) {
      const code = stdout.charCodeAt(i);
      if (code >= 0x40 && code <= 0x7e) return i;
    }
    return i - 1;
  }
  // OSC: ESC ] ... (BEL | ESC \)
  if (next === ']') {
    for (let i = index + 2; i < stdout.length; i++) {
      const code = stdout.charCodeAt(i);
      if (code === 0x07) return i;
      if (code === 0x1b && stdout[i + 1] === '\\') return i + 1;
      if (code === 0x0a || code === 0x0d) break;
    }
    return index + 1;
  }
  return -1;
}

type JsonScanResult = {
  kind: 'complete' | 'truncated' | 'invalid';
  end: number;
};

type ContainerFrame =
  | { kind: 'object'; expect: 'key_or_end' | 'key' | 'colon' | 'value' | 'comma_or_end' }
  | { kind: 'array'; expect: 'value_or_end' | 'value' | 'comma_or_end' };

function isJsonWhitespace(code: number): boolean {
  return code === 0x20 || code === 0x09 || code === 0x0a || code === 0x0d;
}

function skipJsonWhitespace(text: string, index: number): number {
  let i = index;
  while (i < text.length && isJsonWhitespace(text.charCodeAt(i))) i++;
  return i;
}

function isDigit(code: number): boolean {
  return code >= 0x30 && code <= 0x39;
}

function isHexDigit(code: number): boolean {
  return isDigit(code) || (code >= 0x41 && code <= 0x46) || (code >= 0x61 && code <= 0x66);
}

function scanJsonString(text: string, start: number): JsonScanResult {
  let i = start + 1;
  while (i < text.length) {
    const code = text.charCodeAt(i);
    if (code === 0x22) return { kind: 'complete', end: i + 1 };
    if (code < 0x20) return { kind: 'invalid', end: i };
    if (code === 0x5c) {
      i++;
      if (i >= text.length) return { kind: 'truncated', end: text.length };
      const esc = text[i];
      if (esc === 'u') {
        for (let k = 1; k <= 4; k++) {
          if (i + k >= text.length) return { kind: 'truncated', end: text.length };
          if (!isHexDigit(text.charCodeAt(i + k))) return { kind: 'invalid', end: i + k };
        }
        i += 5;
        continue;
      }
      if (!'"\\/bfnrt'.includes(esc)) return { kind: 'invalid', end: i };
    }
    i++;
  }
  return { kind: 'truncated', end: text.length };
}

function scanJsonNumber(text: string, start: number): JsonScanResult {
  let i = start;
  if (text[i] === '-') {
    i++;
    if (i >= text.length) return { kind: 'truncated', end: text.length };
    if (!isDigit(text.charCodeAt(i))) return { kind: 'invalid', end: i };
  }
  if (text[i] === '0') {
    i++;
    if (i < text.length && isDigit(text.charCodeAt(i))) return { kind: 'invalid', end: i };
  } else {
    while (i < text.length && isDigit(text.charCodeAt(i))) i++;
  }
  if (i < text.length && text[i] === '.') {
    i++;
    if (i >= text.length) return { kind: 'truncated', end: text.length };
    if (!isDigit(text.charCodeAt(i))) return { kind: 'invalid', end: i };
    while (i < text.length && isDigit(text.charCodeAt(i))) i++;
  }
  if (i < text.length && (text[i] === 'e' || text[i] === 'E')) {
    i++;
    if (i < text.length && (text[i] === '+' || text[i] === '-')) i++;
    if (i >= text.length) return { kind: 'truncated', end: text.length };
    if (!isDigit(text.charCodeAt(i))) return { kind: 'invalid', end: i };
    while (i < text.length && isDigit(text.charCodeAt(i))) i++;
  }
  return { kind: 'complete', end: i };
}

function scanJsonLiteral(text: string, start: number, literal: string): JsonScanResult {
  for (let k = 0; k < literal.length; k++) {
    if (start + k >= text.length) return { kind: 'truncated', end: text.length };
    if (text[start + k] !== literal[k]) return { kind: 'invalid', end: start + k };
  }
  return { kind: 'complete', end: start + literal.length };
}

function scanJsonPrimitive(text: string, start: number): JsonScanResult {
  const ch = text[start];
  if (ch === '"') return scanJsonString(text, start);
  if (ch === '-' || isDigit(text.charCodeAt(start))) return scanJsonNumber(text, start);
  if (ch === 't') return scanJsonLiteral(text, start, 'true');
  if (ch === 'f') return scanJsonLiteral(text, start, 'false');
  if (ch === 'n') return scanJsonLiteral(text, start, 'null');
  return { kind: 'invalid', end: start };
}

function scanJsonContainer(text: string, start: number): JsonScanResult {
  const stack: ContainerFrame[] = [
    text[start] === '{'
      ? { kind: 'object', expect: 'key_or_end' }
      : { kind: 'array', expect: 'value_or_end' },
  ];
  let i = start + 1;
  while (stack.length > 0) {
    i = skipJsonWhitespace(text, i);
    if (i >= text.length) return { kind: 'truncated', end: text.length };
    const frame = stack[stack.length - 1];
    const ch = text[i];
    if (frame.kind === 'object') {
      if (frame.expect === 'key_or_end' && ch === '}') {
        stack.pop();
        i++;
        continue;
      }
      if (frame.expect === 'key_or_end' || frame.expect === 'key') {
        if (ch !== '"') return { kind: 'invalid', end: i };
        const str = scanJsonString(text, i);
        if (str.kind !== 'complete') return str;
        i = str.end;
        frame.expect = 'colon';
        continue;
      }
      if (frame.expect === 'colon') {
        if (ch !== ':') return { kind: 'invalid', end: i };
        i++;
        frame.expect = 'value';
        continue;
      }
      if (frame.expect === 'comma_or_end') {
        if (ch === ',') {
          i++;
          frame.expect = 'key';
          continue;
        }
        if (ch === '}') {
          stack.pop();
          i++;
          continue;
        }
        return { kind: 'invalid', end: i };
      }
      // frame.expect === 'value'
      frame.expect = 'comma_or_end';
    } else {
      if (frame.expect === 'value_or_end' && ch === ']') {
        stack.pop();
        i++;
        continue;
      }
      if (frame.expect === 'comma_or_end') {
        if (ch === ',') {
          i++;
          frame.expect = 'value';
          continue;
        }
        if (ch === ']') {
          stack.pop();
          i++;
          continue;
        }
        return { kind: 'invalid', end: i };
      }
      // frame.expect === 'value_or_end' || frame.expect === 'value'
      frame.expect = 'comma_or_end';
    }
    if (ch === '{') {
      stack.push({ kind: 'object', expect: 'key_or_end' });
      i++;
    } else if (ch === '[') {
      stack.push({ kind: 'array', expect: 'value_or_end' });
      i++;
    } else {
      const prim = scanJsonPrimitive(text, i);
      if (prim.kind !== 'complete') return prim;
      i = prim.end;
    }
  }
  return { kind: 'complete', end: i };
}

function* jsonCandidates(stdout: string): Generator<string> {
  let i = 0;
  while (i < stdout.length) {
    // Skip ANSI escape sequences outside JSON strings so their '[' / ']' cannot skew candidate scanning.
    const escapeEnd = ansiEscapeEnd(stdout, i);
    if (escapeEnd >= 0) {
      i = escapeEnd + 1;
      continue;
    }
    const ch = stdout[i];
    if (ch !== '{' && ch !== '[') {
      i++;
      continue;
    }
    const scanned = scanJsonContainer(stdout, i);
    if (scanned.kind === 'complete') {
      yield stdout.slice(i, scanned.end);
      i = scanned.end;
      continue;
    }
    if (scanned.kind === 'truncated') {
      // An incomplete result must not be hidden by an earlier successful-looking value.
      yield stdout.slice(i);
      return;
    }
    // Only surface a syntactically broken fragment as a damaged review candidate when its
    // valid JSON prefix already contains review fields; otherwise skip the non-JSON prefix.
    const prefix = stdout.slice(i, scanned.end);
    if (RESULT_FIELD.test(prefix)) {
      yield prefix;
    }
    i = Math.max(i + 1, scanned.end);
  }
}

function isValidComment(comment: unknown): comment is RawComment {
  if (!isRecord(comment)) return false;
  return typeof comment.path === 'string' && comment.path.trim().length > 0 &&
    typeof comment.content === 'string' && comment.content.trim().length > 0 &&
    [comment.start_line, comment.end_line].every((line) => line === undefined || Number.isInteger(line)) &&
    [comment.suggestion_code, comment.existing_code, comment.thinking].every((s) => s == null || typeof s === 'string');
}

function isValidWarning(warning: unknown): warning is AgentWarning {
  if (!isRecord(warning)) return false;
  return typeof warning.type === 'string' && typeof warning.file === 'string' && typeof warning.message === 'string';
}

function isValidSummary(summary: unknown): summary is RawSummary {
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

function findCliResult(stdout: string): RawCliResult {
  let result: RawCliResult | null = null;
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
    if (!isCliStatus(parsed.status)) {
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
    result = {
      status: parsed.status,
      comments: parsed.comments,
      warnings: parsed.warnings ?? [],
      summary: parsed.summary,
      message: parsed.message ?? undefined,
    };
  }
  if (!result) throw new Error('No valid review result in CLI output');
  return result;
}

export function parseCliResult(stdout: string): CliResult {
  const json = findCliResult(stdout);
  const s = json.summary;
  return {
    status: json.status,
    message: json.message,
    comments: (json.comments ?? []).map(toComment),
    warnings: json.warnings,
    summary: s ? {
      filesReviewed: s.files_reviewed ?? 0,
      comments: s.comments ?? 0,
      totalTokens: s.total_tokens ?? 0,
      inputTokens: s.input_tokens ?? 0,
      outputTokens: s.output_tokens ?? 0,
      elapsed: s.elapsed ?? '',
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
