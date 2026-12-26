#!/usr/bin/env node

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

// Renders the captured terminal transcripts from run.mjs into terminal-style
// SVG images (and PNG copies when sharp is available). The images are built
// from the real command output recorded during the E2E run; they are not
// interactive screen captures, which hosted runners cannot take.

import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";

const MIN_WIDTH = 320;
const MAX_WIDTH = 10000;

function parseWidth(value) {
  const width = Number(value);
  if (!Number.isInteger(width) || width < MIN_WIDTH || width > MAX_WIDTH) {
    throw new Error(`--width must be an integer between ${MIN_WIDTH} and ${MAX_WIDTH} (got ${JSON.stringify(value)})`);
  }
  return width;
}

function parseArgs(argv) {
  const args = { dir: null, png: false, width: 1420 };
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === "--dir") {
      const value = argv[++i];
      if (value === undefined) throw new Error("missing value for --dir");
      args.dir = value;
    } else if (arg === "--png") {
      args.png = true;
    } else if (arg === "--width") {
      const value = argv[++i];
      if (value === undefined) throw new Error("missing value for --width");
      args.width = parseWidth(value);
    } else {
      throw new Error(`unknown argument: ${arg}`);
    }
  }
  return args;
}

function escapeXml(text) {
  return String(text)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function wrapLines(lines, columns) {
  const out = [];
  for (const line of lines) {
    const text = stripControlSequences(line).replace(/\t/g, "  ");
    if (text.length <= columns) {
      out.push(text);
      continue;
    }
    for (let i = 0; i < text.length; i += columns) out.push(text.slice(i, i + columns));
  }
  return out;
}

// Terminal output regular expressions, such as the update hint printed by
// bin/ocr.js, would otherwise end up as literal garbage in the SVG and make
// the XML invalid (ESC is not a legal XML 1.0 character). Strip ANSI escape
// sequences and other control characters before wrapping/escaping.
function stripControlSequences(line) {
  return String(line)
    .replace(/\x1b\[[0-9;?]*[ -/]*[@-~]/g, "")
    .replace(/\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)/g, "")
    .replace(/\x1b[@-_]/g, "")
    .replace(/[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]/g, "");
}

function colorFor(line) {
  const trimmed = line.trim();
  if (trimmed.startsWith("$ ")) return "#7ee787";
  if (trimmed.startsWith("exit=0")) return "#7ee787";
  if (trimmed.startsWith("exit=") || trimmed.startsWith("FAIL:")) return "#ff7b72";
  if (trimmed.startsWith("PASS:")) return "#7ee787";
  if (trimmed.startsWith("===")) return "#79c0ff";
  if (trimmed.startsWith("# ")) return "#8b949e";
  return "#d1d5db";
}

function renderSvg(title, transcript, width) {
  const fontSize = 15;
  const lineHeight = 22;
  const padding = 24;
  const titleHeight = 38;
  const columns = Math.max(60, Math.floor((width - padding * 2) / (fontSize * 0.6)));
  const lines = wrapLines(transcript.replace(/\r\n/g, "\n").replace(/\n+$/, "").split("\n"), columns);
  const height = titleHeight + padding * 2 + lines.length * lineHeight;
  const body = lines
    .map((line, index) => {
      const y = titleHeight + padding + (index + 1) * lineHeight - 6;
      return `<text x="${padding}" y="${y}" fill="${colorFor(line)}" xml:space="preserve">${escapeXml(line) || " "}</text>`;
    })
    .join("\n  ");
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}">
  <rect width="${width}" height="${height}" fill="#0b0f14"/>
  <rect width="${width}" height="${titleHeight}" fill="#161b22"/>
  <circle cx="22" cy="19" r="6" fill="#ff5f56"/>
  <circle cx="42" cy="19" r="6" fill="#ffbd2e"/>
  <circle cx="62" cy="19" r="6" fill="#27c93f"/>
  <text x="${padding}" y="24" fill="#8b949e" font-family="DejaVu Sans Mono, Menlo, Consolas, monospace" font-size="13">${escapeXml(title)}</text>
  <g font-family="DejaVu Sans Mono, Menlo, Consolas, monospace" font-size="${fontSize}">
  ${body}
  </g>
</svg>
`;
}

async function loadSharp() {
  const require = createRequire(import.meta.url);
  try {
    return require("sharp");
  } catch (_) {}
  if (process.env.E2E_SHARP_DIR) {
    try {
      const localRequire = createRequire(path.join(process.env.E2E_SHARP_DIR, "index.js"));
      return localRequire("sharp");
    } catch (_) {}
  }
  return null;
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  if (!args.dir) throw new Error("--dir <results dir> is required");
  const capturesDir = path.join(args.dir, "captures");
  const outDir = path.join(args.dir, "screenshots");
  fs.mkdirSync(outDir, { recursive: true });
  if (!fs.existsSync(capturesDir)) {
    process.stdout.write("No captures directory found; nothing to render.\n");
    return;
  }
  const files = fs.readdirSync(capturesDir).filter((name) => name.endsWith(".txt")).sort();
  let sharp = args.png ? await loadSharp() : null;
  if (args.png && !sharp) {
    process.stderr.write("warning: --png requested but sharp is not available; rendering SVG only.\n");
  }
  const rendered = [];
  for (const file of files) {
    const source = path.join(capturesDir, file);
    const transcript = fs.readFileSync(source, "utf8");
    const title = "ocr update E2E - " + file.replace(/\.txt$/, "").replace(/_/g, "/");
    const svg = renderSvg(title, transcript, args.width);
    const base = file.replace(/\.txt$/, "");
    fs.writeFileSync(path.join(outDir, base + ".svg"), svg);
    rendered.push(base + ".svg");
    if (sharp) {
      try {
        await sharp(Buffer.from(svg)).png().toFile(path.join(outDir, base + ".png"));
        rendered.push(base + ".png");
      } catch (error) {
        process.stderr.write(`warning: PNG conversion failed for ${base}: ${error.message}\n`);
      }
    }
  }
  const note = [
    "# Terminal captures",
    "",
    "Each image renders the real command transcript captured by the E2E run on a",
    "GitHub-hosted runner. These are terminal-style renderings of the recorded",
    "output, not interactive OS screen captures (hosted runners are headless).",
    "The raw transcript for each image is in ../captures/ and the full log is in",
    "../logs/.",
    "",
    ...rendered.map((name) => `- [${name}](${name})`),
    "",
  ].join("\n");
  fs.writeFileSync(path.join(outDir, "README.md"), note);
  process.stdout.write(`Rendered ${rendered.length} image(s) under ${outDir}\n`);
}

main().catch((error) => {
  process.stderr.write(`render failed: ${error && (error.stack || error.message)}\n`);
  process.exitCode = 1;
});
