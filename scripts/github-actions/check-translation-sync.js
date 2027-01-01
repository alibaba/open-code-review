// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

"use strict";

// Compare README heading levels rather than translated text. Missing locale
// updates for English docs warrant warnings, not a build failure.
//
// Invoked from .github/workflows/ci.yml:
//   node scripts/github-actions/check-translation-sync.js readmes   (blocking)
//   node scripts/github-actions/check-translation-sync.js docs      (non-blocking)

const fs = require("fs");
const path = require("path");
const { execFileSync } = require("child_process");

// The first file supplies the reference outline for all translations.
const README_FILES = [
  "README.md",
  "docs/i18n/README.zh-CN.md",
  "docs/i18n/README.ja-JP.md",
  "docs/i18n/README.ko-KR.md",
  "docs/i18n/README.ru-RU.md",
  "docs/i18n/README.tr-TR.md",
  "docs/i18n/README.fr-FR.md",
  "docs/i18n/README.vi-VN.md",
  "docs/i18n/README.id-ID.md",
  "docs/i18n/README.pt-BR.md",
];

// Docs live under pages/src/content/docs/<locale>/**. English is authored under
// en/; every locale in DOCS_LOCALES mirrors the exact same relative sub-paths.
const DOCS_EN_PREFIX = "pages/src/content/docs/en/";
// Include locales with complete translations in pages/src/content/docs/index.ts.
// Vietnamese ships UI copy only, so its articles fall back to English.
const DOCS_LOCALES = ["zh", "ja", "ru", "ko", "tr", "pt", "id"];

// ---------------------------------------------------------------------------
// Markdown heading parsing
// ---------------------------------------------------------------------------

// Extract ATX headings (`#`..`######`), skipping any that live inside fenced
// code blocks (``` or ~~~). Fence-awareness matters: the READMEs contain bash
// snippets whose `# comment` lines would otherwise be misread as level-1
// headings. Returns [{ level, text, line }] in document order (1-based line).
function extractHeadings(markdown) {
  const lines = String(markdown).split(/\r?\n/);
  const headings = [];
  let fenceChar = null; // '`' or '~' while inside a fence, else null
  let fenceLen = 0; // length of the opening fence run (CommonMark: the close
  // must use the same char and be at least this long)
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const fence = /^\s{0,3}(`{3,}|~{3,})/.exec(line);
    if (fence) {
      const ch = fence[1][0];
      const len = fence[1].length;
      if (fenceChar === null) {
        fenceChar = ch; // opening fence
        fenceLen = len;
      } else if (fenceChar === ch && len >= fenceLen) {
        fenceChar = null; // matching closing fence (same char, long enough)
        fenceLen = 0;
      }
      // A shorter run of the same char inside the block (len < fenceLen) is
      // just code content, so fall through and skip it below.
      continue;
    }
    if (fenceChar !== null) continue; // inside a code fence
    const h = /^(#{1,6})\s+(.*?)\s*#*\s*$/.exec(line);
    if (h) headings.push({ level: h[1].length, text: h[2].trim(), line: i + 1 });
  }
  return headings;
}

// Ordered list of level-2 (`##`) heading texts.
function level2Headings(markdown) {
  return extractHeadings(markdown)
    .filter((h) => h.level === 2)
    .map((h) => h.text);
}

// Language-independent structure fingerprint: the ordered sequence of heading
// levels for every heading (outside code fences). Text is intentionally ignored
// because translations differ in wording; only the outline SHAPE is comparable.
function structuralSignature(markdown) {
  return extractHeadings(markdown).map((h) => h.level);
}

function sameSequence(a, b) {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) if (a[i] !== b[i]) return false;
  return true;
}

function firstDiffIndex(a, b) {
  const n = Math.min(a.length, b.length);
  for (let i = 0; i < n; i++) if (a[i] !== b[i]) return i;
  return n; // sequences agree up to the shorter one's length
}

function describeHeading(h) {
  if (!h) return "no heading (document ends)";
  return `a level-${h.level} heading ("${h.text}")`;
}

// ---------------------------------------------------------------------------
// Check 1: README structure (blocking)
// ---------------------------------------------------------------------------

// Compare the heading structure of translated READMEs against a reference.
// files: [{ name, content }] — the FIRST entry is the reference (English).
// Returns { ok, errors } where errors is [{ file, message }].
function compareReadmeStructures(files) {
  const errors = [];
  if (files.length < 2) return { ok: true, errors };

  const ref = files[0];
  const refHeadings = extractHeadings(ref.content);
  const refSig = refHeadings.map((h) => h.level);
  const refL2 = refSig.filter((l) => l === 2).length;

  for (let i = 1; i < files.length; i++) {
    const f = files[i];
    const fHeadings = extractHeadings(f.content);
    const fSig = fHeadings.map((h) => h.level);
    const fL2 = fSig.filter((l) => l === 2).length;

    if (sameSequence(refSig, fSig)) continue; // structurally identical

    if (fL2 !== refL2) {
      errors.push({
        file: f.name,
        message:
          `${f.name} has ${fL2} level-2 (##) heading(s), but the reference ` +
          `${ref.name} has ${refL2}. All README translations must share an ` +
          `identical ## section structure (see PR #424).`,
      });
    } else {
      const idx = firstDiffIndex(refSig, fSig);
      errors.push({
        file: f.name,
        message:
          `${f.name} heading outline diverges from ${ref.name} at heading ` +
          `#${idx + 1}: expected ${describeHeading(refHeadings[idx])}, found ` +
          `${describeHeading(fHeadings[idx])}. A heading was reordered or its ` +
          `level changed; README translations must share an identical ` +
          `structure (see PR #424).`,
      });
    }
  }
  return { ok: errors.length === 0, errors };
}

// ---------------------------------------------------------------------------
// Check 2: docs en -> DOCS_LOCALES counterpart sync (non-blocking)
// ---------------------------------------------------------------------------

// Given an English docs path, return its expected translation counterparts.
function counterpartPaths(enPath) {
  const rest = enPath.slice(DOCS_EN_PREFIX.length);
  return DOCS_LOCALES.map((locale) => ({
    locale,
    path: `pages/src/content/docs/${locale}/${rest}`,
  }));
}

// From a changed-files list, find English docs that changed without their
// translated counterparts also changing. Returns [{ enPath, locale, counterpart }].
function findMissingTranslations(changedFiles) {
  // Paths are compared literally: git always reports forward slashes, and a
  // backslash in a Unix filename is part of the name, not a separator.
  // Windows-style separators are normalized only for the explicit
  // OCR_CHANGED_FILES override in getChangedFiles.
  const set = new Set(changedFiles);
  const warnings = [];
  for (const file of changedFiles) {
    if (!file.startsWith(DOCS_EN_PREFIX)) continue;
    const lower = file.toLowerCase();
    if (!lower.endsWith(".md") && !lower.endsWith(".mdx")) continue;
    for (const cp of counterpartPaths(file)) {
      if (!set.has(cp.path)) {
        warnings.push({ enPath: file, locale: cp.locale, counterpart: cp.path });
      }
    }
  }
  return warnings;
}

// ---------------------------------------------------------------------------
// GitHub Actions annotation + IO helpers
// ---------------------------------------------------------------------------

// Workflow command escaping, mirroring @actions/core: the runner splits
// properties on commas before decoding, so an unescaped comma in a filename
// truncates the `file` property, and a raw CR/LF would split one annotation
// across lines. Escape only here, at emission; paths stay literal elsewhere.
function escapeCommandData(value) {
  return String(value)
    .replace(/%/g, "%25")
    .replace(/\r/g, "%0D")
    .replace(/\n/g, "%0A");
}

function escapeCommandProperty(value) {
  return escapeCommandData(value).replace(/:/g, "%3A").replace(/,/g, "%2C");
}

function emitError(file, message) {
  const loc = file ? ` file=${escapeCommandProperty(file)}` : "";
  console.log(`::error${loc}::${escapeCommandData(message)}`);
}

function emitWarning(file, message) {
  const loc = file ? ` file=${escapeCommandProperty(file)}` : "";
  console.log(`::warning${loc}::${escapeCommandData(message)}`);
}

function splitList(raw) {
  return String(raw)
    .split(/[\r\n,]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

// Resolve the PR's changed files. Precedence: an explicit OCR_CHANGED_FILES
// override (newline/comma separated), else a NUL-delimited (`-z`) three-dot
// git diff between the base and head SHAs (needs fetch-depth: 0), else an
// empty set. Git diff output must NOT go through splitList: comma-splitting
// breaks filenames containing commas, and without `-z` git C-quotes non-ASCII
// paths, hiding them from the en-prefix check in findMissingTranslations.
// Only the override gets Windows separator normalization: a human typing the
// override on Windows may paste backslash paths, while git output is already
// forward-slashed and a backslash there is a literal filename character.
function getChangedFiles(env, exec = execFileSync) {
  if (env.OCR_CHANGED_FILES) {
    return splitList(env.OCR_CHANGED_FILES).map((p) => p.replace(/\\/g, "/"));
  }
  const base = env.OCR_BASE_SHA;
  const head = env.OCR_HEAD_SHA;
  if (base && head) {
    try {
      const out = exec("git", ["diff", "--name-only", "-z", `${base}...${head}`], {
        encoding: "utf8",
      });
      return String(out)
        .split("\0")
        .filter((p) => p.length > 0);
    } catch (e) {
      emitWarning(
        null,
        `Could not compute changed files via git diff (${e.message}); ` +
          `skipping docs translation-sync check.`
      );
      return [];
    }
  }
  return [];
}

// Render a path as a Markdown code span for the step summary. CR/LF are shown
// visibly as \r / \n so a filename containing blank lines cannot break the
// list item into paragraphs, and the backtick fence is lengthened past any
// backtick run inside the path so embedded backticks cannot close the span.
// This is separate from workflow-command escaping above.
function markdownCodeSpan(text) {
  const visible = String(text).replace(/\r/g, "\\r").replace(/\n/g, "\\n");
  const longestRun = Math.max(
    0,
    ...(visible.match(/`+/g) || []).map((run) => run.length)
  );
  const fence = "`".repeat(longestRun + 1);
  // CommonMark strips one space from each end of a code span whose content
  // both starts and ends with a space (unless it is all spaces), so pad
  // space-edged content as well as backtick-edged content.
  const pad =
    visible.startsWith("`") ||
    visible.endsWith("`") ||
    ((visible.startsWith(" ") || visible.endsWith(" ")) &&
      visible.trim() !== "")
      ? " "
      : "";
  return `${fence}${pad}${visible}${pad}${fence}`;
}

function writeStepSummary(env, warnings) {
  const file = env.GITHUB_STEP_SUMMARY;
  if (!file || warnings.length === 0) return;
  const lines = [
    "### Translation sync (non-blocking)",
    "",
    "These English docs changed without their translation counterparts:",
    "",
  ];
  for (const w of warnings) {
    lines.push(
      `- ${markdownCodeSpan(w.enPath)} -> missing ${markdownCodeSpan(w.counterpart)} (${w.locale})`
    );
  }
  lines.push("");
  try {
    fs.appendFileSync(file, lines.join("\n") + "\n");
  } catch (e) {
    /* summary is best-effort */
  }
}

// ---------------------------------------------------------------------------
// CLI runners
// ---------------------------------------------------------------------------

// BLOCKING. Returns a process exit code (0 ok, 1 on divergence).
function runReadmeCheck({ repoRoot = process.cwd(), files = README_FILES } = {}) {
  const loaded = [];
  let missing = 0;
  for (const name of files) {
    try {
      loaded.push({ name, content: fs.readFileSync(path.join(repoRoot, name), "utf8") });
    } catch (e) {
      missing++;
      emitError(name, `Expected README translation file ${name} is missing.`);
    }
  }

  // Short-circuit when any expected file is absent: comparing only the files
  // that DID load can mask a real divergence (e.g. a missing reference would
  // silently promote the next file to reference). A missing translation is
  // itself a failure, so fail fast before the structure comparison.
  if (missing > 0) {
    emitError(
      null,
      "README translation structure check failed: one or more expected " +
        "README*.md files are missing (see the file annotations above)."
    );
    return 1;
  }

  const { ok, errors } = compareReadmeStructures(loaded);
  for (const err of errors) emitError(err.file, err.message);

  if (ok) {
    console.log(
      `README translation structure check passed: all ${loaded.length} ` +
        `README files share the same ## section structure.`
    );
    return 0;
  }
  emitError(
    null,
    "README translation structure check failed. All README*.md files must " +
      "share an identical ## section structure."
  );
  return 1;
}

// NON-BLOCKING. Always returns exit code 0; only emits `::warning` annotations.
function runDocsCheck({ env = process.env, exec } = {}) {
  const changed = getChangedFiles(env, exec);
  const warnings = findMissingTranslations(changed);
  if (warnings.length === 0) {
    console.log(
      "Docs translation-sync check: no en-only documentation changes detected."
    );
    return 0;
  }
  for (const w of warnings) {
    emitWarning(
      w.enPath,
      `Translation sync: ${w.enPath} changed but its ${w.locale} counterpart ` +
        `${w.counterpart} was not updated in this PR. Update the translation ` +
        `or note why it is intentionally out of sync.`
    );
  }
  console.log(
    `Docs translation-sync check: ${warnings.length} missing translation ` +
      `counterpart(s) (non-blocking).`
  );
  writeStepSummary(env, warnings);
  return 0;
}

function main(argv = process.argv.slice(2), env = process.env) {
  const mode = (argv[0] || "readmes").toLowerCase();
  const repoRoot = env.OCR_REPO_ROOT || process.cwd();
  if (mode === "docs") return runDocsCheck({ env });
  if (mode === "readmes" || mode === "readme") return runReadmeCheck({ repoRoot });
  emitError(null, `Unknown mode "${mode}". Use "readmes" or "docs".`);
  return 2;
}

if (require.main === module) {
  process.exit(main());
}

module.exports = {
  README_FILES,
  DOCS_EN_PREFIX,
  DOCS_LOCALES,
  extractHeadings,
  level2Headings,
  structuralSignature,
  sameSequence,
  firstDiffIndex,
  compareReadmeStructures,
  counterpartPaths,
  findMissingTranslations,
  escapeCommandData,
  escapeCommandProperty,
  emitError,
  emitWarning,
  markdownCodeSpan,
  writeStepSummary,
  getChangedFiles,
  splitList,
  runReadmeCheck,
  runDocsCheck,
  main,
};
