#!/usr/bin/env node

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

"use strict";

// Unit tests for scripts/github-actions/check-translation-sync.js.
//
// Run via: node scripts/github-actions/check-translation-sync.test.js
// (also wired as `npm run test:github-actions`).
//
// Plain Node + assert, no external deps and no `node --test`, mirroring
// post-review-comments.test.js so both run on node >= 14.

const assert = require("assert");
const path = require("path");
const {
  extractHeadings,
  level2Headings,
  structuralSignature,
  compareReadmeStructures,
  counterpartPaths,
  findMissingTranslations,
  emitWarning,
  markdownCodeSpan,
  writeStepSummary,
  getChangedFiles,
  splitList,
  runDocsCheck,
} = require(path.join(__dirname, "check-translation-sync.js"));

// Run fn with console.log captured; returns the logged lines.
function captureLog(fn) {
  const lines = [];
  const orig = console.log;
  console.log = (...args) => lines.push(args.join(" "));
  try {
    fn();
  } finally {
    console.log = orig;
  }
  return lines;
}

// A minimal but realistic README skeleton: an intro H1, three `##` sections,
// one of them with a `###` subheading, plus a fenced bash block whose `#`
// comment lines must NOT be parsed as headings.
function readme(headings) {
  // headings: array of "## Text" / "### Text" / "# Text" lines already formed.
  return [
    "# Project",
    "",
    "Intro paragraph.",
    "",
    "```bash",
    "# this is a shell comment, not a heading",
    "## also not a heading",
    "echo hi",
    "```",
    "",
    ...headings.flatMap((h) => [h, "", "body text", ""]),
  ].join("\n");
}

function testExtractHeadingsSkipsCodeFences() {
  const md = readme(["## Alpha", "### Alpha One", "## Beta"]);
  const headings = extractHeadings(md);
  // Only the real headings: H1 + 2x H2 + 1x H3. The fenced `#`/`##` lines are ignored.
  assert.deepStrictEqual(
    headings.map((h) => `${h.level}:${h.text}`),
    ["1:Project", "2:Alpha", "3:Alpha One", "2:Beta"]
  );
  assert.deepStrictEqual(level2Headings(md), ["Alpha", "Beta"]);
  assert.deepStrictEqual(structuralSignature(md), [1, 2, 3, 2]);
}

function testExtractHeadingsTildeFenceAndTrailingHashes() {
  const md = ["# T", "~~~", "## fenced", "~~~", "## Real ##"].join("\n");
  assert.deepStrictEqual(
    extractHeadings(md).map((h) => `${h.level}:${h.text}`),
    ["1:T", "2:Real"] // closing `## Real ##` trailing hashes stripped
  );
}

function testExtractHeadingsInnerShorterFenceDoesNotClose() {
  // CommonMark: a closing fence must be at least as long as the opening one.
  // A block opened with ```` (4 backticks) must NOT be closed by an inner ```
  // (3 backticks); everything up to the matching 4-backtick line stays code.
  const md = [
    "# Title",
    "````", // open, length 4
    "## not a heading (inside code)",
    "```", // shorter than opening -> does NOT close
    "## also inside code",
    "````", // length >= 4 -> real close
    "## Real Heading",
  ].join("\n");
  assert.deepStrictEqual(
    extractHeadings(md).map((h) => `${h.level}:${h.text}`),
    ["1:Title", "2:Real Heading"]
  );
}

// --- README structure comparison -------------------------------------------

function testIdenticalStructurePasses() {
  // Same outline, DIFFERENT heading text (simulating translations). Must pass:
  // the check compares structure, not text.
  const en = readme(["## What is it?", "### Details", "## Usage"]);
  const zh = readme(["## 这是什么？", "### 细节", "## 使用方法"]); // allow-non-english: fixture mimics translated README headings
  const ja = readme(["## これは何ですか？", "### 詳細", "## 使い方"]); // allow-non-english: fixture mimics translated README headings
  const { ok, errors } = compareReadmeStructures([
    { name: "README.md", content: en },
    { name: "README.zh-CN.md", content: zh },
    { name: "README.ja-JP.md", content: ja },
  ]);
  assert.strictEqual(ok, true, JSON.stringify(errors));
  assert.strictEqual(errors.length, 0);
}

function testAddedHeadingFails() {
  const en = readme(["## Alpha", "## Beta"]);
  const zh = readme(["## Alpha", "## Beta", "## Gamma"]); // extra ##
  const { ok, errors } = compareReadmeStructures([
    { name: "README.md", content: en },
    { name: "README.zh-CN.md", content: zh },
  ]);
  assert.strictEqual(ok, false);
  assert.strictEqual(errors.length, 1);
  assert.strictEqual(errors[0].file, "README.zh-CN.md");
  assert.match(errors[0].message, /level-2 \(##\) heading/);
  assert.match(errors[0].message, /has 3 level-2 .* has 2/);
}

function testDroppedHeadingFails() {
  const en = readme(["## Alpha", "## Beta", "## Gamma"]);
  const ja = readme(["## Alpha", "## Gamma"]); // dropped Beta
  const { ok, errors } = compareReadmeStructures([
    { name: "README.md", content: en },
    { name: "README.ja-JP.md", content: ja },
  ]);
  assert.strictEqual(ok, false);
  assert.strictEqual(errors[0].file, "README.ja-JP.md");
  assert.match(errors[0].message, /has 2 level-2 .* has 3/);
}

function testReorderedHeadingFails() {
  // Two `##` sections with different sub-structure; swapping them keeps the
  // level-2 COUNT identical but changes the outline order -> must fail.
  // The sub-structure must differ so the reorder is detectable structurally:
  // same level-2 count, different heading-level outline.
  const en2 = readme(["## Alpha", "### A1", "## Beta"]); // [1,2,3,2]
  const zh2 = readme(["## Beta", "## Alpha", "### A1"]); // [1,2,2,3]
  const { ok, errors } = compareReadmeStructures([
    { name: "README.md", content: en2 },
    { name: "README.zh-CN.md", content: zh2 },
  ]);
  assert.strictEqual(ok, false);
  assert.strictEqual(errors[0].file, "README.zh-CN.md");
  assert.match(errors[0].message, /reordered or its level changed/);
  assert.match(errors[0].message, /heading #3/); // first divergence position
}

function testMissingReferenceOnlyIsFine() {
  // A single file (only the reference) cannot diverge.
  const { ok } = compareReadmeStructures([
    { name: "README.md", content: readme(["## A"]) },
  ]);
  assert.strictEqual(ok, true);
}

// --- docs en -> localized counterpart sync -----------------------------------

function testCounterpartPaths() {
  assert.deepStrictEqual(
    counterpartPaths("pages/src/content/docs/en/integrations/ci.md"),
    [
      { locale: "zh", path: "pages/src/content/docs/zh/integrations/ci.md" },
      { locale: "ja", path: "pages/src/content/docs/ja/integrations/ci.md" },
      { locale: "ru", path: "pages/src/content/docs/ru/integrations/ci.md" },
      { locale: "ko", path: "pages/src/content/docs/ko/integrations/ci.md" },
      { locale: "tr", path: "pages/src/content/docs/tr/integrations/ci.md" },
      { locale: "pt", path: "pages/src/content/docs/pt/integrations/ci.md" },
      { locale: "id", path: "pages/src/content/docs/id/integrations/ci.md" },
    ]
  );
}

function testEnOnlyChangeWarns() {
  const changed = [
    "pages/src/content/docs/en/faq.md",
    "internal/agent/agent.go",
  ];
  const warnings = findMissingTranslations(changed);
  assert.strictEqual(warnings.length, 7);
  assert.deepStrictEqual(
    warnings.map((w) => w.counterpart).sort(),
    [
      "pages/src/content/docs/id/faq.md",
      "pages/src/content/docs/ja/faq.md",
      "pages/src/content/docs/ko/faq.md",
      "pages/src/content/docs/pt/faq.md",
      "pages/src/content/docs/ru/faq.md",
      "pages/src/content/docs/tr/faq.md",
      "pages/src/content/docs/zh/faq.md",
    ]
  );
}

function testEnWithBothCounterpartsNoWarn() {
  const changed = [
    "pages/src/content/docs/en/faq.md",
    "pages/src/content/docs/zh/faq.md",
    "pages/src/content/docs/ja/faq.md",
    "pages/src/content/docs/ru/faq.md",
    "pages/src/content/docs/ko/faq.md",
    "pages/src/content/docs/tr/faq.md",
    "pages/src/content/docs/pt/faq.md",
    "pages/src/content/docs/id/faq.md",
  ];
  assert.deepStrictEqual(findMissingTranslations(changed), []);
}

function testEnWithOnlyOneCounterpartWarnsForTheOther() {
  const changed = [
    "pages/src/content/docs/en/mcp.md",
    "pages/src/content/docs/zh/mcp.md",
  ];
  const warnings = findMissingTranslations(changed);
  assert.strictEqual(warnings.length, 6);
  assert.deepStrictEqual(
    warnings.map((w) => w.locale).sort(),
    ["id", "ja", "ko", "pt", "ru", "tr"]
  );
  assert.deepStrictEqual(
    warnings.map((w) => w.counterpart).sort(),
    [
      "pages/src/content/docs/id/mcp.md",
      "pages/src/content/docs/ja/mcp.md",
      "pages/src/content/docs/ko/mcp.md",
      "pages/src/content/docs/pt/mcp.md",
      "pages/src/content/docs/ru/mcp.md",
      "pages/src/content/docs/tr/mcp.md",
    ]
  );
}

function testNonDocsAndNonEnChangesIgnored() {
  const changed = [
    "pages/src/content/docs/zh/faq.md", // zh-only change: not our trigger
    "README.md",
    "pages/src/content/docs/en/logo.png", // en but not markdown
  ];
  assert.deepStrictEqual(findMissingTranslations(changed), []);
}

// --- changed-files resolution ----------------------------------------------

function testGetChangedFilesFromExplicitEnv() {
  const env = { OCR_CHANGED_FILES: "a.md\npages/src/content/docs/en/x.md\n" };
  assert.deepStrictEqual(getChangedFiles(env), [
    "a.md",
    "pages/src/content/docs/en/x.md",
  ]);
}

function testGetChangedFilesFromGitDiff() {
  const calls = [];
  const fakeExec = (cmd, args) => {
    calls.push({ cmd, args });
    return "pages/src/content/docs/en/faq.md\0internal/x.go\0";
  };
  const env = { OCR_BASE_SHA: "base", OCR_HEAD_SHA: "head" };
  const out = getChangedFiles(env, fakeExec);
  assert.deepStrictEqual(out, [
    "pages/src/content/docs/en/faq.md",
    "internal/x.go",
  ]);
  assert.strictEqual(calls[0].cmd, "git");
  assert.deepStrictEqual(calls[0].args, ["diff", "--name-only", "-z", "base...head"]);
}

function testGetChangedFilesPreservesCommasAndNonAsciiPaths() {
  // `git diff --name-only -z` emits raw NUL-terminated paths: commas are part
  // of the filename and non-ASCII paths are not C-quoted.
  const enFiles = [
    "pages/src/content/docs/en/guide,intro.md",
    "pages/src/content/docs/en/with space.md",
    "pages/src/content/docs/en/\u914d\u7f6e.md",
  ];
  const fakeExec = () => enFiles.join("\0") + "\0";
  const env = { OCR_BASE_SHA: "base", OCR_HEAD_SHA: "head" };
  const changed = getChangedFiles(env, fakeExec);
  assert.deepStrictEqual(changed, enFiles);

  const warnedEn = Array.from(
    new Set(findMissingTranslations(changed).map((w) => w.enPath))
  ).sort();
  assert.deepStrictEqual(warnedEn, enFiles.slice().sort());
}

function testGetChangedFilesRealGitEndToEnd() {
  const { execFileSync } = require("child_process");
  const fs = require("fs");
  const os = require("os");
  const repoDir = fs.mkdtempSync(path.join(os.tmpdir(), "ocr-trans-sync-"));
  const git = (...args) =>
    execFileSync(
      "git",
      [
        "-c", "user.name=ocr-test",
        "-c", "user.email=ocr-test@example.com",
        "-c", "commit.gpgsign=false",
        "-c", "core.autocrlf=false",
        ...args,
      ],
      { cwd: repoDir, stdio: ["ignore", "pipe", "ignore"] }
    );
  try {
    git("init", "-q");
    const enDir = path.join(repoDir, "pages", "src", "content", "docs", "en");
    fs.mkdirSync(enDir, { recursive: true });
    fs.writeFileSync(path.join(enDir, "normal.md"), "v1\n");
    git("add", ".");
    git("commit", "-qm", "base");
    const base = git("rev-parse", "HEAD").toString("utf8").trim();

    fs.writeFileSync(path.join(enDir, "normal.md"), "v2\n");
    fs.writeFileSync(path.join(enDir, "guide,intro.md"), "comma\n");
    fs.writeFileSync(path.join(enDir, "\u914d\u7f6e.md"), "non-ascii\n");
    git("add", ".");
    git("commit", "-qm", "head");
    const head = git("rev-parse", "HEAD").toString("utf8").trim();

    // Keep process.cwd() untouched by running the real git command inside the
    // throwaway repo via getChangedFiles's injectable exec.
    const repoExec = (cmd, args, opts) =>
      execFileSync(cmd, args, Object.assign({}, opts, { cwd: repoDir }));

    const changed = getChangedFiles(
      { OCR_BASE_SHA: base, OCR_HEAD_SHA: head },
      repoExec
    );
    const expectedEn = [
      "pages/src/content/docs/en/guide,intro.md",
      "pages/src/content/docs/en/normal.md",
      "pages/src/content/docs/en/\u914d\u7f6e.md",
    ];
    assert.deepStrictEqual(changed.slice().sort(), expectedEn.slice().sort());

    const warnedEn = Array.from(
      new Set(findMissingTranslations(changed).map((w) => w.enPath))
    ).sort();
    assert.deepStrictEqual(warnedEn, expectedEn.slice().sort());
  } finally {
    fs.rmSync(repoDir, { recursive: true, force: true });
  }
}

function testGetChangedFilesGitFailureIsNonFatal() {
  const env = { OCR_BASE_SHA: "base", OCR_HEAD_SHA: "head" };
  const boom = () => {
    throw new Error("no merge base");
  };
  // Silence the expected ::warning annotation this path emits.
  const orig = console.log;
  console.log = () => {};
  try {
    assert.deepStrictEqual(getChangedFiles(env, boom), []);
  } finally {
    console.log = orig;
  }
}

function testGetChangedFilesEmptyWhenNoInputs() {
  assert.deepStrictEqual(getChangedFiles({}), []);
}

function testSplitList() {
  assert.deepStrictEqual(splitList("a\nb,c\n\n  d  "), ["a", "b", "c", "d"]);
}

// --- annotation escaping + literal paths ------------------------------------

function testEmitWarningEscapesPropertyAndData() {
  const lines = captureLog(() =>
    emitWarning(
      "pages/src/content/docs/en/guide,intro.md",
      "100% sure: a,b\r\nnext line"
    )
  );
  assert.strictEqual(lines.length, 1);
  // Comma and colon in the file property are escaped so the runner does not
  // truncate `file` at the comma; the message keeps its commas/colons but
  // escapes %, CR, and LF.
  assert.strictEqual(
    lines[0],
    "::warning file=pages/src/content/docs/en/guide%2Cintro.md::" +
      "100%25 sure: a,b%0D%0Anext line"
  );
}

function testDocsCheckEmittedOutputEscapesCommaAndNewlineFilenames() {
  // Through the full docs check: git paths with a comma and with an embedded
  // newline must each produce one single-line warning per locale, with the
  // comma escaped in `file` and the newline escaped everywhere it appears.
  const enFiles = [
    "pages/src/content/docs/en/guide,intro.md",
    "pages/src/content/docs/en/line\nbreak.md",
  ];
  const fakeExec = () => enFiles.join("\0") + "\0";
  const lines = captureLog(() =>
    runDocsCheck({
      env: { OCR_BASE_SHA: "base", OCR_HEAD_SHA: "head" },
      exec: fakeExec,
    })
  );
  const warnings = lines.filter((l) => l.startsWith("::warning "));
  assert.strictEqual(warnings.length, 14); // 2 docs x 7 locales
  for (const line of warnings) {
    assert.ok(!line.includes("\n") && !line.includes("\r"), line);
  }
  const commaWarnings = warnings.filter((l) => l.includes("guide%2Cintro.md"));
  assert.strictEqual(commaWarnings.length, 7);
  assert.ok(
    commaWarnings.every((l) =>
      l.startsWith(
        "::warning file=pages/src/content/docs/en/guide%2Cintro.md::"
      )
    )
  );
  const newlineWarnings = warnings.filter((l) => l.includes("line%0Abreak.md"));
  assert.strictEqual(newlineWarnings.length, 7);
  assert.ok(
    newlineWarnings.every((l) =>
      l.startsWith(
        "::warning file=pages/src/content/docs/en/line%0Abreak.md::"
      )
    )
  );
}

function testFindMissingTranslationsKeepsBackslashesLiteral() {
  // On Unix `zh/c\d.md` is a file named `c\d.md` inside zh/, not the
  // counterpart of `en/c/d.md`; it must not suppress the zh warning.
  const warnings = findMissingTranslations([
    "pages/src/content/docs/en/c/d.md",
    "pages/src/content/docs/zh/c\\d.md",
  ]);
  assert.strictEqual(warnings.length, 7);
  assert.ok(warnings.some((w) => w.locale === "zh"));
}

function testExplicitOverrideNormalizesWindowsSeparators() {
  const env = {
    OCR_CHANGED_FILES: "pages\\src\\content\\docs\\en\\x.md",
  };
  assert.deepStrictEqual(getChangedFiles(env), [
    "pages/src/content/docs/en/x.md",
  ]);
}

function testWriteStepSummaryRendersCrLfAndBackticks() {
  const fs = require("fs");
  const os = require("os");
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "ocr-summary-"));
  const summaryFile = path.join(dir, "summary.md");
  try {
    writeStepSummary({ GITHUB_STEP_SUMMARY: summaryFile }, [
      {
        enPath: "pages/src/content/docs/en/a\n\nb.md",
        locale: "zh",
        counterpart: "pages/src/content/docs/zh/a\n\nb.md",
      },
      {
        enPath: "pages/src/content/docs/en/`tick`.md",
        locale: "zh",
        counterpart: "pages/src/content/docs/zh/`tick`.md",
      },
      {
        enPath: "pages/src/content/docs/en/c\r.md",
        locale: "ja",
        counterpart: "pages/src/content/docs/ja/c\r.md",
      },
    ]);
    const content = fs.readFileSync(summaryFile, "utf8");
    const items = content.split("\n").filter((l) => l.startsWith("- "));
    assert.strictEqual(items.length, 3);
    // CR/LF shown visibly, so each warning stays a single list item.
    assert.ok(items[0].includes("`pages/src/content/docs/en/a\\n\\nb.md`"));
    assert.ok(items[2].includes("`pages/src/content/docs/en/c\\r.md`"));
    // Embedded backticks get a longer fence instead of closing the code
    // span early; padding is added only when the path itself starts or
    // ends with a backtick.
    assert.ok(items[1].includes("``pages/src/content/docs/en/`tick`.md``"));
    assert.strictEqual(markdownCodeSpan("a``b"), "```a``b```");
    assert.strictEqual(markdownCodeSpan("`a`"), "`` `a` ``");
    // CommonMark strips one space from each end when the content both
    // starts and ends with a space, so space-edged paths are padded too;
    // an all-space path is left alone (no stripping happens for it).
    assert.strictEqual(markdownCodeSpan(" foo "), "`  foo  `");
    assert.strictEqual(markdownCodeSpan(" foo"), "`  foo `");
    assert.strictEqual(markdownCodeSpan("foo "), "` foo  `");
    assert.strictEqual(markdownCodeSpan(" "), "` `");
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

function main() {
  testExtractHeadingsSkipsCodeFences();
  testExtractHeadingsTildeFenceAndTrailingHashes();
  testExtractHeadingsInnerShorterFenceDoesNotClose();
  testIdenticalStructurePasses();
  testAddedHeadingFails();
  testDroppedHeadingFails();
  testReorderedHeadingFails();
  testMissingReferenceOnlyIsFine();
  testCounterpartPaths();
  testEnOnlyChangeWarns();
  testEnWithBothCounterpartsNoWarn();
  testEnWithOnlyOneCounterpartWarnsForTheOther();
  testNonDocsAndNonEnChangesIgnored();
  testGetChangedFilesFromExplicitEnv();
  testGetChangedFilesRealGitEndToEnd();
  testGetChangedFilesPreservesCommasAndNonAsciiPaths();
  testGetChangedFilesFromGitDiff();
  testGetChangedFilesGitFailureIsNonFatal();
  testGetChangedFilesEmptyWhenNoInputs();
  testSplitList();
  testEmitWarningEscapesPropertyAndData();
  testDocsCheckEmittedOutputEscapesCommaAndNewlineFilenames();
  testFindMissingTranslationsKeepsBackslashesLiteral();
  testExplicitOverrideNormalizesWindowsSeparators();
  testWriteStepSummaryRendersCrLfAndBackticks();
  console.log("All check-translation-sync tests passed.");
}

try {
  main();
} catch (err) {
  console.error(err);
  process.exit(1);
}
