// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

import { buildReviewArgs, extractCliError, parseCliResult, parseLogLine } from '../cliParse';
import { ReviewMode } from '@shared/types';

describe('buildReviewArgs', () => {
  it('adds --format json in workspace mode', () => {
    expect(buildReviewArgs({ mode: ReviewMode.Workspace }))
      .toEqual(['review', '--format', 'json']);
  });

  it('adds --from and --to in branch mode', () => {
    expect(buildReviewArgs({ mode: ReviewMode.Branch, from: 'main', to: 'dev' }))
      .toEqual(['review', '--from', 'main', '--to', 'dev', '--format', 'json']);
  });

  it('adds --commit in commit mode', () => {
    expect(buildReviewArgs({ mode: ReviewMode.Commit, commit: 'abc123' }))
      .toEqual(['review', '--commit', 'abc123', '--format', 'json']);
  });

  it('appends --background for customPrompt', () => {
    expect(buildReviewArgs({ mode: ReviewMode.Workspace, customPrompt: '关注安全' })) // allow-non-english: fixture verifies Unicode prompt forwarding
      .toEqual(['review', '--format', 'json', '--background', '关注安全']); // allow-non-english: fixture verifies Unicode prompt forwarding
  });

  it('appends --concurrency for concurrency', () => {
    expect(buildReviewArgs({ mode: ReviewMode.Workspace, concurrency: 4 }))
      .toEqual(['review', '--format', 'json', '--concurrency', '4']);
  });
});

describe('parseCliResult', () => {
  it('parses success, comments, and summary with camelCase fields', () => {
    const raw = JSON.stringify({
      status: 'success',
      comments: [{
        path: 'src/a.ts', content: 'bug', start_line: 10, end_line: 12,
        suggestion_code: 'fix', existing_code: 'old',
      }],
      summary: {
        files_reviewed: 2, comments: 1, total_tokens: 100,
        input_tokens: 80, output_tokens: 20, elapsed: '5s',
      },
    });
    const r = parseCliResult(raw);
    expect(r.status).toBe('success');
    expect(r.comments[0]).toEqual({
      path: 'src/a.ts', content: 'bug', startLine: 10, endLine: 12,
      suggestionCode: 'fix', existingCode: 'old', thinking: undefined,
    });
    expect(r.summary).toEqual({
      filesReviewed: 2, comments: 1, totalTokens: 100,
      inputTokens: 80, outputTokens: 20, elapsed: '5s',
    });
  });

  it.each([
    'success', 'complete', 'completed_with_warnings', 'completed_with_errors', 'partial', 'failed', 'skipped',
  ])('accepts the supported review status %s', (status) => {
    expect(parseCliResult(JSON.stringify({ status, comments: [] })).status).toBe(status);
  });

  it('keeps a partial file-level finding without a line anchor', () => {
    const raw = JSON.stringify({ status: 'partial', comments: [{ path: 'a.ts', content: 'Missing return' }] });
    expect(parseCliResult(raw).comments[0]).toMatchObject({ startLine: 0, endLine: 0 });
  });

  it('returns no comments for skipped status', () => {
    const raw = JSON.stringify({ status: 'skipped', message: 'No supported files changed.', comments: [] });
    const r = parseCliResult(raw);
    expect(r.status).toBe('skipped');
    expect(r.comments).toEqual([]);
  });

  it('ignores non-JSON noise before the JSON result', () => {
    const raw = '[ocr] some log\n{"status":"success","comments":[]}';
    const r = parseCliResult(raw);
    expect(r.status).toBe('success');
  });

  it('preserves review results that follow ANSI-colored stdout logs', () => {
    const stdout = '\x1b[32mreviewing\x1b[0m\n' + JSON.stringify({
      status: 'success', comments: [{ path: 'a.ts', content: 'A finding' }],
    }, null, 2);
    expect(parseCliResult(stdout).comments[0].content).toBe('A finding');
  });

  it('ignores multiple ANSI CSI and OSC sequences around the JSON result', () => {
    const stdout = [
      '\x1b[33m[ocr] A new version (v1.0.0) is available.\x1b[0m',
      'config: {\x1b[32mlegacy\x1b[0m: true}',
      '\x1b[?25l\x1b[1;36m\x1b]8;;https://example.com/a[1]{2}\x07docs\x1b]8;;\x07\x1b[0m\x1b[?25h',
      JSON.stringify({
        status: 'complete',
        comments: [{ path: 'a.ts', content: 'Keep \\x1b[32m literal and \x1b[32m escaped' }],
      }),
      '\x1b[32mdone\x1b[0m',
    ].join('\n');
    const result = parseCliResult(stdout);
    expect(result.status).toBe('complete');
    expect(result.comments[0].content).toBe('Keep \\x1b[32m literal and \x1b[32m escaped');
  });

  it('still rejects multiple or damaged review results when ANSI logs are present', () => {
    const valid = '{"status":"success","comments":[]}';
    expect(() => parseCliResult(`\x1b[32mstart\x1b[0m\n${valid}\n\x1b[33mnext\x1b[0m\n${valid}`))
      .toThrow('Multiple review results');
    expect(() => parseCliResult(`\x1b[32mstart\x1b[0m\n${valid}\n\x1b[31merr\x1b[0m\n{"status":"partial","summary":{"files_reviewed":1}`))
      .toThrow('Invalid review JSON');
    expect(() => parseCliResult('\x1b[32m{"status":"success","comments":"broken"}\x1b[0m'))
      .toThrow('Missing or invalid review comments');
  });

  it('finds the real JSON when preceding logs contain braces', () => {
    const raw = 'config: {legacy: true}\n{"status":"success","comments":[]}\n';
    expect(parseCliResult(raw).status).toBe('success');
  });

  it('preserves review results that follow an unclosed bracketed log prefix', () => {
    const stdout = '[progress\n{"status":"success","comments":[{"path":"a.ts","content":"A finding"}]}';
    expect(parseCliResult(stdout).comments[0].content).toBe('A finding');
  });

  it.each([
    '[progress: 1/3',
    '[1/3 reviewing',
    '[01/02 reviewing',
    '[-flag',
    '[1.a',
    '[1e+x',
    '[2026-12-09 14:00:00',
    '[true story',
    '[1',
    '["unclosed',
    '["bad\\u12zz"',
    '[progress "unclosed {quote',
    '[nested [unclosed',
    'config: {legacy: true',
    'if (ok) {',
    '{"event":"log","items":[1, 2',
    '[ocr] [progress',
    '\x1b[32m[progress\x1b[0m',
  ])('preserves findings after unclosed non-JSON log prefix: %s', (prefix) => {
    const result = '{"status":"success","comments":[{"path":"a.ts","content":"A finding"}]}';
    expect(parseCliResult(`${prefix}\n${result}`).comments[0].content).toBe('A finding');
  });

  it.each([
    '[progress',
    '{legacy: true',
    '[1/3 done',
    '[',
    '{',
  ])('preserves findings before unclosed trailing non-JSON noise: %s', (noise) => {
    const result = '{"status":"success","comments":[{"path":"a.ts","content":"A finding"}]}';
    expect(parseCliResult(`${result}\n${noise}`).comments[0].content).toBe('A finding');
  });

  it('handles nested structures, numbers, booleans, and JSON escapes inside valid results', () => {
    const stdout = [
      '[progress',
      JSON.stringify({
        status: 'complete',
        comments: [{
          path: 'a.ts',
          content: 'Handle [progress, {unclosed, "quotes", \\slash, /path, \t\n, \x1b[32m, and \u4e2d\u6587',
          start_line: 1,
          end_line: 2,
        }],
        meta: { ok: true, skipped: false, empty: null, ratio: -1.5e+2, nested: [{}, [0, 1.25]] },
      }),
    ].join('\n');
    const parsed = parseCliResult(stdout);
    expect(parsed.status).toBe('complete');
    expect(parsed.comments[0].content)
      .toBe('Handle [progress, {unclosed, "quotes", \\slash, /path, \t\n, \x1b[32m, and \u4e2d\u6587');
  });

  it('ignores log noise before and after the JSON result', () => {
    const raw = 'reviewing 3 files...\n{"status":"skipped","comments":[]}\ndone\n';
    expect(parseCliResult(raw).status).toBe('skipped');
  });

  it('keeps actual findings when trailing JSON follows the review result', () => {
    const raw = '{"status":"success","comments":[{"path":"a.ts","content":"A finding"}]}\n{"event":"finished"}';
    expect(parseCliResult(raw).comments[0].content).toBe('A finding');
  });

  it.each([
    'done: {status=finished, comments=0}',
    '[ocr] status=finished comments=0',
    '{legacy: true}',
    '[ocr] unfinished diagnostic',
    '{"event":"finished","details":{"status":"done","comments":0}}',
  ])('preserves findings with unrelated trailing noise: %s', (noise) => {
    const result = '{"status":"success","comments":[{"path":"a.ts","content":"A finding"}]}';
    expect(parseCliResult(`${result}\n${noise}`).comments[0].content).toBe('A finding');
  });

  it('does not split results on braces and escapes inside JSON strings', () => {
    const raw = [
      '{"event":"starting"}',
      '{"status":"complete","comments":[{"path":"a.ts","content":"Use {x} and \\"quoted\\" text"}]}',
      '{"event":"finished"}',
    ].join('\n');
    expect(parseCliResult(raw).comments[0].content).toBe('Use {x} and "quoted" text');
  });

  it('treats null comments from Go as an empty list', () => {
    expect(parseCliResult('{"status":"complete","comments":null}').comments).toEqual([]);
  });

  it('ignores unknown top-level CLI fields', () => {
    expect(parseCliResult('{"status":"success","future_field":1,"comments":[]}').status).toBe('success');
  });

  it.each([
    '{}',
    '{"event":"finished"}',
    '{"status":"success"}',
  ])('rejects unrelated or incomplete JSON object: %s', (output) => {
    expect(() => parseCliResult(output)).toThrow();
  });

  it('rejects a malformed review instead of falling back to a trailing log object', () => {
    expect(() => parseCliResult('{"status":"success","comments":"broken"}\n{}')).toThrow();
  });

  it('rejects multiple review results as ambiguous', () => {
    const result = '{"status":"success","comments":[]}';
    expect(() => parseCliResult(`${result}\n${result}`)).toThrow();
  });

  it('rejects a trailing incomplete review JSON after a valid result', () => {
    const raw = '{"status":"success","comments":[]}\n{"status":"partial","summary":{"files_reviewed":1}';
    expect(() => parseCliResult(raw)).toThrow();
  });

  it.each([
    '[\n  {"status":"success","comments":[{"path":"a.ts","content":"A finding"}]}\n]',
    '["meta", {"status":"success","comments":[{"path":"a.ts","content":"A finding"}]}]',
    '[{"status":"success","comments":[{"path":"a.ts","content":"A finding"}]}',
    '[{"status":"success","comments":[{"path":"a.ts","content":"A finding"}]}, ]',
    '[{"status":"success","comments":[{"path":"a.ts","content":"A finding"}]} trailing',
    '{"outer":{"status":"success","comments":[{"path":"a.ts","content":"A finding"}]}}',
    '{"outer":{"status":"success","comments":[{"path":"a.ts","content":"A finding"}]}, broken}',
  ])('still rejects wrapped or nested review JSON: %s', (wrapped) => {
    expect(() => parseCliResult(wrapped)).toThrow();
  });

  it.each([
    '{"status":"partial","summary":{"files_reviewed":1}\n[ocr] done',
    '{"status":"partial","summary":{"files_reviewed":1}\n{"status":"success","comments":[]}',
    '{"status":"success","comments":[{"path":"a.ts","content":"\\x1b[32m"}]}',
    '{"status":"success","comments":[{"path":"a.ts","content":"\\u12',
  ])('still rejects truncated or syntactically invalid review JSON: %s', (broken) => {
    expect(() => parseCliResult(broken)).toThrow('Invalid review JSON');
  });

  it('still rejects multiple review results even after an unclosed log prefix', () => {
    const result = '{"status":"success","comments":[]}';
    expect(() => parseCliResult(`[progress\n${result}\n${result}`)).toThrow('Multiple review results');
  });

  it.each([
    '{"status": ...}',
    '{"comments": ...',
    '{"status":"success","comments":[],}',
  ])('rejects damaged review-like JSON on either side of a valid result: %s', (damaged) => {
    const result = '{"status":"success","comments":[]}';
    expect(() => parseCliResult(`${result}\n${damaged}`)).toThrow('Invalid review JSON');
    expect(() => parseCliResult(`${damaged}\n${result}`)).toThrow('Invalid review JSON');
  });

  it.each([
    '{"status":"success","comments":"broken"}',
    '{"status":"success"}',
    '{"status":"future_status","comments":[]}',
  ])('does not hide an invalid review behind a valid result: %s', (invalid) => {
    const result = '{"status":"success","comments":[]}';
    expect(() => parseCliResult(`${result}\n${invalid}`)).toThrow();
    expect(() => parseCliResult(`${invalid}\n${result}`)).toThrow();
  });

  it('preserves warnings including Go zero-value strings', () => {
    const warnings = [
      { type: 'subtask_error', file: 'a.ts', message: 'Review failed' },
      { type: '', file: '', message: '' },
    ];
    expect(parseCliResult(JSON.stringify({ status: 'partial', comments: [], warnings })).warnings).toEqual(warnings);
  });

  it('defaults omitted warnings to an empty list', () => {
    expect(parseCliResult('{"status":"success","comments":[]}').warnings).toEqual([]);
  });

  it.each(['type', 'file', 'message'])('rejects missing or invalid warning %s fields', (field) => {
    for (const value of [undefined, null, 42, false, [], {}]) {
      const warning = { type: 'skip', file: 'a.bin', message: 'binary', [field]: value };
      const raw = JSON.stringify({ status: 'success', comments: [], warnings: [warning] });
      expect(() => parseCliResult(raw)).toThrow('Invalid review warnings');
    }
  });

  it.each([{}, null, 'warning', 42, []])('rejects invalid warning elements: %j', (warning) => {
    const raw = JSON.stringify({ status: 'success', comments: [], warnings: [warning] });
    expect(() => parseCliResult(raw)).toThrow('Invalid review warnings');
  });

  it('rejects a mixed warning list instead of dropping malformed entries', () => {
    const warnings = [{ type: 'skip', file: 'a.bin', message: 'binary' }, {}];
    expect(() => parseCliResult(JSON.stringify({ status: 'success', comments: [], warnings })))
      .toThrow('Invalid review warnings');
  });

  it('defaults omitted summary fields like the IDEA client', () => {
    expect(parseCliResult('{"status":"success","comments":[],"summary":{"files_reviewed":2}}').summary)
      .toEqual({ filesReviewed: 2, comments: 0, totalTokens: 0, inputTokens: 0, outputTokens: 0, elapsed: '' });
  });

  it.each(['files_reviewed', 'comments', 'total_tokens', 'input_tokens', 'output_tokens'])(
    'rejects invalid numeric summary field %s', (field) => {
      for (const value of ['1', null, 1.5, false]) {
        const raw = JSON.stringify({ status: 'success', comments: [], summary: { [field]: value } });
        expect(() => parseCliResult(raw)).toThrow('Invalid review summary');
      }
    },
  );

  it('rejects a non-string elapsed summary field', () => {
    expect(() => parseCliResult('{"status":"success","comments":[],"summary":{"elapsed":42}}'))
      .toThrow('Invalid review summary');
  });

  it.each([
    'nothing here',
    '{"status":"","comments":[]}',
    '{"status":"future_status","comments":[]}',
    '{"status":42,"comments":[]}',
    '{"status":"success","comments":[{}]}',
    '{"status":"success","comments":[{"path":"a.ts","content":""}]}',
    '{"status":"partial","message":123,"comments":[]}',
    '{"status":"partial","comments":[{"path":"a.ts","content":"bug","start_line":1.5}]}',
    '{"status":"partial","comments":[{"path":"a.ts","content":"bug","thinking":123}]}',
    '{"status":"success","comments":[],"warnings":"bad"}',
    '{"status":"success","comments":[],"summary":"bad"}',
    '[{"status":"success","comments":[]}]',
    '{"status":"success","summary":{"files_reviewed":1}',
  ])('rejects invalid or truncated CLI output: %s', (output) => {
    expect(() => parseCliResult(output)).toThrow();
  });
});

describe('extractCliError', () => {
  it('prefers an Error: line and removes its prefix', () => {
    const stderr = '[ocr] starting\nError: llm request failed: 401 unauthorized\n';
    expect(extractCliError(stderr)).toBe('llm request failed: 401 unauthorized');
  });
  it('uses the last Error line when there are multiple errors', () => {
    const stderr = 'Error: first\nError: last';
    expect(extractCliError(stderr)).toBe('last');
  });
  it('uses the last non-empty line when there is no Error line', () => {
    expect(extractCliError('foo\nbar\n\n')).toBe('bar');
  });
  it('returns an empty string for empty stderr', () => {
    expect(extractCliError('')).toBe('');
  });
});

describe('parseLogLine', () => {
  it('classifies a regular [ocr] line as info', () => {
    expect(parseLogLine('[ocr] Reviewing src/a.ts')).toEqual({ text: '[ocr] Reviewing src/a.ts', level: 'info' });
  });
  it('classifies a line containing Retrying as warn', () => {
    expect(parseLogLine('[llm] Retrying in 1.46s (attempt 1/3)')?.level).toBe('warn');
  });
  it('classifies a line containing WARNING as warn', () => {
    expect(parseLogLine('[ocr] WARNING [x] f: m')?.level).toBe('warn');
  });
  it('returns null for a blank line', () => {
    expect(parseLogLine('   ')).toBeNull();
  });
});
