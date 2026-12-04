#!/usr/bin/env node

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

"use strict";

// Unit tests for scripts/github-actions/check-plugin-contract.js.
//
// Run via: node scripts/github-actions/check-plugin-contract.test.js
// (also wired as `npm run test:github-actions`).
//
// Plain Node + assert, no external deps and no `node --test`, mirroring
// check-translation-sync.test.js so both run on node >= 14.

const assert = require("assert");
const fs = require("fs");
const os = require("os");
const path = require("path");
const {
  LINK_ALLOW_MARKER,
  MARKETPLACES,
  MIN_EXPECTED_LINKS,
  PLUGIN_DECLARATIONS,
  AGENT_PLUGIN_MANIFESTS,
  SKILL_ROOTS,
  COMMAND_DIRS,
  escapeAnnotationData,
  emitAnnotation,
  walkTextFiles,
  checkCorpusFloor,
  stripTrailingPunctuation,
  toRepoPath,
  extractRepoLinks,
  validateRepoLinks,
  parseFrontmatter,
  unquoteScalar,
  validateSkillFrontmatter,
  validateCommandFrontmatter,
  resolveDeclaredPath,
  checkPluginDeclarations,
  AGENT_PLUGIN_SCHEMA,
  AGENT_PLUGIN_NAME_MAX,
  agentPluginNameProblem,
  validateAgentPluginManifest,
  checkAgentPluginManifests,
  checkAntigravityManifest,
  pluginEntries,
  checkMarketplaceRootName,
  listEntries,
  readFileOrNull,
  runLinksCheck,
  runManifestsCheck,
  main,
} = require(path.join(__dirname, "check-plugin-contract.js"));

const RAW = "https://raw.githubusercontent.com/alibaba/open-code-review/main/";
const BLOB = "https://github.com/alibaba/open-code-review/blob/main/";
const TREE = "https://github.com/alibaba/open-code-review/tree/main/";

// --- link extraction -------------------------------------------------------

function testExtractsRawCurlUrl() {
  // The exact shape the install docs use: a `curl -o` with the URL on the
  // continuation line.
  const md = [
    "```bash",
    "mkdir -p .claude/commands",
    "curl -o .claude/commands/review.md \\",
    `  ${RAW}plugins/open-code-review/claude-code/commands/review.md`,
    "```",
  ].join("\n");
  const links = extractRepoLinks(md);
  assert.deepStrictEqual(links.length, 1);
  assert.strictEqual(
    links[0].repoPath,
    "plugins/open-code-review/claude-code/commands/review.md"
  );
  assert.strictEqual(links[0].kind, "file");
  assert.strictEqual(links[0].line, 4);
}

function testBlobIsFileAndTreeIsDir() {
  const md = [`[a](${BLOB}skills/x/SKILL.md)`, `[b](${TREE}plugins/open-code-review)`].join(
    "\n"
  );
  const links = extractRepoLinks(md);
  assert.deepStrictEqual(
    links.map((l) => `${l.kind}:${l.repoPath}`),
    ["file:skills/x/SKILL.md", "tree:plugins/open-code-review"]
  );
}

function testMarkdownLinkParenNotSwallowed() {
  // A markdown inline link must not absorb the closing paren into the path.
  const links = extractRepoLinks(`See [the manifest](${BLOB}skills/a/SKILL.md).`);
  assert.deepStrictEqual(links.map((l) => l.repoPath), ["skills/a/SKILL.md"]);
}

function testTrailingProsePunctuationTrimmed() {
  // Translated docs end sentences with fullwidth punctuation directly after a
  // bare URL; ASCII prose ends with a period or comma.
  const md = [
    `context: ${BLOB}plugins/open-code-review/claude-code/commands/review.md\uFF0C`,
    `see ${BLOB}skills/a/SKILL.md.`,
    `and ${BLOB}skills/b/SKILL.md,`,
  ].join("\n");
  assert.deepStrictEqual(
    extractRepoLinks(md).map((l) => l.repoPath),
    [
      "plugins/open-code-review/claude-code/commands/review.md",
      "skills/a/SKILL.md",
      "skills/b/SKILL.md",
    ]
  );
}

function testFragmentAndQueryStripped() {
  const md = `[x](${BLOB}AGENTS.md#code-style) and [y](${BLOB}README.md?plain=1)`;
  assert.deepStrictEqual(
    extractRepoLinks(md).map((l) => l.repoPath),
    ["AGENTS.md", "README.md"]
  );
}

function testTrailingSlashOnTreeUrl() {
  assert.deepStrictEqual(
    extractRepoLinks(`[d](${TREE}plugins/open-code-review/)`).map((l) => l.repoPath),
    ["plugins/open-code-review"]
  );
}

function testBackticksAndQuotesTerminatePath() {
  const md = [`\`${RAW}install.sh\``, `"${RAW}action.yml"`].join("\n");
  assert.deepStrictEqual(
    extractRepoLinks(md).map((l) => l.repoPath),
    ["install.sh", "action.yml"]
  );
}

function testSchemelessUrlStillMatches() {
  assert.deepStrictEqual(
    extractRepoLinks(`bare github.com/alibaba/open-code-review/blob/main/Makefile here`).map(
      (l) => l.repoPath
    ),
    ["Makefile"]
  );
}

function testOtherReposIgnored() {
  const md = [
    "https://raw.githubusercontent.com/other/project/main/nope.md",
    "https://github.com/anthropics/claude-code/blob/main/nope.md",
  ].join("\n");
  assert.deepStrictEqual(extractRepoLinks(md), []);
}

function testNonPathUrlsIgnored() {
  // Issue, PR, release and bare-repo URLs carry no in-repo path to verify.
  const md = [
    "https://github.com/alibaba/open-code-review/issues/1100",
    "https://github.com/alibaba/open-code-review/pull/424",
    "https://github.com/alibaba/open-code-review/releases/download/v1.0.0/x",
    "https://github.com/alibaba/open-code-review",
  ].join("\n");
  assert.deepStrictEqual(extractRepoLinks(md), []);
}

function testAllowMarkerSkipsLine() {
  const md = `${BLOB}gone/forever.md  <!-- ${LINK_ALLOW_MARKER}: fixture -->`;
  assert.deepStrictEqual(extractRepoLinks(md), []);
}

function testMultipleLinksOnOneLine() {
  const md = `[a](${BLOB}A.md) and [b](${BLOB}B.md)`;
  assert.deepStrictEqual(
    extractRepoLinks(md).map((l) => `${l.line}:${l.repoPath}`),
    ["1:A.md", "1:B.md"]
  );
}

function testStripTrailingPunctuationAndToRepoPath() {
  assert.strictEqual(stripTrailingPunctuation("a/b.md\uFF0C"), "a/b.md");
  assert.strictEqual(stripTrailingPunctuation("a/b.md"), "a/b.md");
  assert.strictEqual(toRepoPath("a/b.md#x?y=1"), "a/b.md");
  assert.strictEqual(toRepoPath("a/b%20c.md"), "a/b c.md");
  assert.strictEqual(toRepoPath("#anchor-only"), null);
  // A malformed percent escape must not throw; the raw form is kept so the
  // existence probe reports it.
  assert.strictEqual(toRepoPath("a/%zz.md"), "a/%zz.md");
}

// --- link validation -------------------------------------------------------

function fakeProbe(map) {
  return (p) => (Object.prototype.hasOwnProperty.call(map, p) ? map[p] : null);
}

function testMissingPathIsBlockingError() {
  const { errors, warnings } = validateRepoLinks(
    [{ file: "docs/a.md", repoPath: "gone.md", kind: "file", line: 3 }],
    fakeProbe({})
  );
  assert.strictEqual(warnings.length, 0);
  assert.strictEqual(errors.length, 1);
  assert.strictEqual(errors[0].file, "docs/a.md");
  assert.strictEqual(errors[0].line, 3);
  assert.ok(/does not exist/.test(errors[0].message));
}

function testExistingPathsPass() {
  const { errors, warnings } = validateRepoLinks(
    [
      { file: "d.md", repoPath: "a.md", kind: "file", line: 1 },
      { file: "d.md", repoPath: "dir", kind: "tree", line: 2 },
    ],
    fakeProbe({ "a.md": "file", dir: "dir" })
  );
  assert.deepStrictEqual(errors, []);
  assert.deepStrictEqual(warnings, []);
}

function testKindMismatchIsOnlyWarning() {
  // GitHub redirects blob<->tree, so a kind mismatch must not fail the build.
  const { errors, warnings } = validateRepoLinks(
    [
      { file: "d.md", repoPath: "internal/agent", kind: "file", line: 4 },
      { file: "d.md", repoPath: "Makefile", kind: "tree", line: 5 },
    ],
    fakeProbe({ "internal/agent": "dir", Makefile: "file" })
  );
  assert.deepStrictEqual(errors, []);
  assert.strictEqual(warnings.length, 2);
  assert.ok(/prefer a `tree\/main\/` URL/.test(warnings[0].message));
  assert.ok(/prefer a `blob\/main\/` URL/.test(warnings[1].message));
}

// --- frontmatter -----------------------------------------------------------

function testParseFrontmatterTopLevelKeysOnly() {
  const md = [
    "---",
    "name: open-code-review",
    "description: >",
    "  folded line one",
    "  folded line two",
    "metadata:",
    "  author: alibaba",
    "---",
    "",
    "# Body",
    "name: not-frontmatter",
  ].join("\n");
  const { ok, keys } = parseFrontmatter(md);
  assert.strictEqual(ok, true);
  assert.strictEqual(keys.name.value, "open-code-review");
  // A folded scalar's value is the block that follows, not the `>` indicator.
  assert.strictEqual(keys.description.value, "folded line one folded line two");
  assert.ok(keys.metadata);
  // Indented keys belong to the parent block, not the top level.
  assert.strictEqual(keys.author, undefined);
}

function testMultiLineScalarFormsAreNotSeenAsEmpty() {
  // A plain multi-line scalar is valid YAML and loaders read it fine; treating
  // it as empty would be a blocking false positive.
  const plain = [
    "---",
    "name: a",
    "description:",
    "  Performs AI-powered code review on Git changes.",
    "---",
  ].join("\n");
  assert.strictEqual(
    parseFrontmatter(plain).keys.description.value,
    "Performs AI-powered code review on Git changes."
  );
  assert.deepStrictEqual(validateSkillFrontmatter("skills/a/SKILL.md", "a", plain), []);

  // Literal and chomped block indicators are syntax too, not content.
  for (const indicator of ["|", ">-", "|+", ">2", ">-2", ">2-", "|2+"]) {
    const md = ["---", "name: a", `description: ${indicator}`, "  body text", "---"].join("\n");
    assert.strictEqual(parseFrontmatter(md).keys.description.value, "body text", indicator);
  }

  // The reverse miss: an indicator with nothing under it really is empty.
  const emptyBlock = ["---", "name: a", "description: >", "---"].join("\n");
  assert.strictEqual(parseFrontmatter(emptyBlock).keys.description.value, "");
  assert.strictEqual(
    validateSkillFrontmatter("skills/a/SKILL.md", "a", emptyBlock).length,
    1
  );

  // A block scalar spanning a blank line keeps both halves.
  const withBlank = [
    "---",
    "name: a",
    "description: >",
    "  first",
    "",
    "  second",
    "---",
  ].join("\n");
  assert.strictEqual(parseFrontmatter(withBlank).keys.description.value, "first second");

  // A column-0 sequence belongs to the key above it, not the top level.
  const seq = ["---", "name: a", "keywords:", "- one", "- two", "---"].join("\n");
  const seqKeys = parseFrontmatter(seq).keys;
  assert.strictEqual(seqKeys.keywords.value, "- one - two");
  assert.strictEqual(seqKeys.one, undefined);
}

function testParseFrontmatterRejectsMissingAndUnterminated() {
  assert.strictEqual(parseFrontmatter("# No frontmatter").ok, false);
  assert.strictEqual(parseFrontmatter("---\nname: x\nbody with no close").ok, false);
}

function testSkillFrontmatterNameMustMatchDirectory() {
  const content = "---\nname: wrong-name\ndescription: x\n---\n";
  const errors = validateSkillFrontmatter("skills/right/SKILL.md", "right", content);
  assert.strictEqual(errors.length, 1);
  assert.ok(/declares `name: wrong-name`/.test(errors[0].message));
  assert.ok(/lives in `right\/`/.test(errors[0].message));
}

function testQuotedScalarIsUnquoted() {
  // YAML permits `name: "x"`; comparing the quoted form against a directory
  // name would fail with a message nobody could act on.
  assert.strictEqual(unquoteScalar('"open-code-review"'), "open-code-review");
  assert.strictEqual(unquoteScalar("'open-code-review'"), "open-code-review");
  // Unbalanced or inner quotes are left alone.
  assert.strictEqual(unquoteScalar("\"mismatched'"), "\"mismatched'");
  assert.strictEqual(unquoteScalar('say "hi"'), 'say "hi"');
  assert.deepStrictEqual(
    validateSkillFrontmatter("skills/a/SKILL.md", "a", '---\nname: "a"\ndescription: x\n---\n'),
    []
  );
}

function testProtoKeyDoesNotHitThePrototype() {
  // Collected into a null-prototype map, so a key named __proto__ is an
  // ordinary entry rather than a prototype setter call.
  const { ok, keys } = parseFrontmatter("---\n__proto__: x\nname: a\n---\n");
  assert.strictEqual(ok, true);
  assert.strictEqual(keys.__proto__.value, "x");
  assert.strictEqual(keys.name.value, "a");
}

function testSkillDescriptionMustBeNonEmpty() {
  // Present-but-empty is as useless to an agent as absent, and the command
  // check already held this line.
  const errors = validateSkillFrontmatter(
    "skills/a/SKILL.md",
    "a",
    "---\nname: a\ndescription:\n---\n"
  );
  assert.strictEqual(errors.length, 1);
  assert.ok(/missing a non-empty `description`/.test(errors[0].message));
}

function testSkillFrontmatterHappyPath() {
  const content = "---\nname: right\ndescription: >\n  text\n---\n";
  assert.deepStrictEqual(
    validateSkillFrontmatter("skills/right/SKILL.md", "right", content),
    []
  );
}

function testSkillFrontmatterMissingKeys() {
  const errors = validateSkillFrontmatter("skills/a/SKILL.md", "a", "---\nlicense: x\n---\n");
  assert.strictEqual(errors.length, 2);
  assert.ok(errors.some((e) => /missing `name`/.test(e.message)));
  assert.ok(errors.some((e) => /missing a non-empty `description`/.test(e.message)));
}

function testSkillFrontmatterAbsentBlock() {
  const errors = validateSkillFrontmatter("skills/a/SKILL.md", "a", "# Just a heading\n");
  assert.strictEqual(errors.length, 1);
  assert.ok(/no terminated YAML frontmatter/.test(errors[0].message));
}

function testCommandFrontmatter() {
  assert.deepStrictEqual(
    validateCommandFrontmatter("c/review.md", "---\ndescription: Run OCR.\n---\n"),
    []
  );
  // Present but empty is as useless to the host as absent.
  assert.strictEqual(
    validateCommandFrontmatter("c/review.md", "---\ndescription:\n---\n").length,
    1
  );
  assert.strictEqual(validateCommandFrontmatter("c/review.md", "Run OCR.\n").length, 1);
}

// --- declared path resolution ---------------------------------------------

function testResolveDeclaredPath() {
  const codex = "plugins/open-code-review/.codex-plugin/plugin.json";
  // plugin-root = parent of the manifest directory.
  assert.strictEqual(
    resolveDeclaredPath(codex, "plugin-root", "./skills/"),
    "plugins/open-code-review/skills"
  );
  // manifest-dir = the directory holding the manifest.
  assert.strictEqual(
    resolveDeclaredPath(codex, "manifest-dir", "../skills/"),
    "plugins/open-code-review/skills"
  );
  assert.strictEqual(
    resolveDeclaredPath(codex, "manifest-dir", "./skills/"),
    "plugins/open-code-review/.codex-plugin/skills"
  );
  assert.strictEqual(
    resolveDeclaredPath(
      "plugins/open-code-review/claude-code/.claude-plugin/plugin.json",
      "plugin-root",
      "./commands"
    ),
    "plugins/open-code-review/claude-code/commands"
  );
}

const CODEX_SPEC = {
  file: "p/.codex-plugin/plugin.json",
  field: "skills",
  base: "plugin-root",
  target: "p/skills",
  kind: "skills",
  host: "Codex",
};

function testAbsoluteDeclaredPathIsRejected() {
  // path.join would treat "/skills/" as a relative fragment and collapse it
  // onto the expected target, certifying a manifest no host can load.
  const codex = "plugins/open-code-review/.codex-plugin/plugin.json";
  assert.strictEqual(resolveDeclaredPath(codex, "plugin-root", "/skills/"), "/skills");
  const { errors } = checkPluginDeclarations([CODEX_SPEC], () => ({ skills: "/skills/" }));
  assert.strictEqual(errors.length, 1);
  assert.ok(/resolves to `\/skills`/.test(errors[0].message));
}

function testCheckPluginDeclarationsHappyPath() {
  const { errors, warnings } = checkPluginDeclarations([CODEX_SPEC], () => ({
    skills: "./skills/",
  }));
  assert.deepStrictEqual(errors, []);
  assert.deepStrictEqual(warnings, []);
}

function testUnverifiedBaseAlwaysWarnsButNeverBlocks() {
  // An assumption the check cannot validate must be stated on every run rather
  // than passing silently, but it must not fail the build either.
  const spec = { ...CODEX_SPEC, unverifiedBase: "spec not checked." };
  const { errors, warnings } = checkPluginDeclarations([spec], () => ({
    skills: "./skills/",
  }));
  assert.deepStrictEqual(errors, []);
  assert.strictEqual(warnings.length, 1);
  assert.ok(/UNVERIFIED resolution base \(plugin-root\)/.test(warnings[0].message));
  assert.ok(/spec not checked\./.test(warnings[0].message));
}

function testRealCursorEntryCarriesTheUnverifiedFlag() {
  // Guards the reasoning recorded in PLUGIN_DECLARATIONS: the Cursor manifest
  // resolves `../skills/` from the manifest directory while its two siblings
  // resolve from the plugin root, and that asymmetry is unverified. If someone
  // confirms Cursor's spec and drops the flag, this test should be dropped with it.
  const cursor = PLUGIN_DECLARATIONS.find((d) => d.host === "Cursor");
  assert.ok(cursor, "expected a Cursor declaration");
  assert.strictEqual(cursor.base, "manifest-dir");
  assert.ok(
    cursor.unverifiedBase,
    "the Cursor base differs from its siblings and must stay flagged as unverified"
  );
}

function testRealKimiEntriesResolveFromTheRepoRoot() {
  // Guards the layout the Kimi plugin depends on: Kimi's GitHub install makes
  // the repository root the plugin root, so the manifest must live at the repo
  // root and its paths must resolve from there down into plugins/.
  const kimi = PLUGIN_DECLARATIONS.filter((d) => d.host === "Kimi Code");
  assert.strictEqual(kimi.length, 2);
  for (const d of kimi) {
    assert.strictEqual(d.file, ".kimi-plugin/plugin.json");
    assert.strictEqual(d.base, "plugin-root");
  }
  assert.strictEqual(
    resolveDeclaredPath(
      ".kimi-plugin/plugin.json",
      "plugin-root",
      "./plugins/open-code-review/skills/"
    ),
    "plugins/open-code-review/skills"
  );
  assert.strictEqual(
    resolveDeclaredPath(
      ".kimi-plugin/plugin.json",
      "plugin-root",
      "./plugins/open-code-review/kimi-code/commands/"
    ),
    "plugins/open-code-review/kimi-code/commands"
  );
}

function testCheckPluginDeclarationsCatchesDrift() {
  const specs = [CODEX_SPEC];
  // Someone renamed the tree in the manifest but not on disk (or vice versa).
  const drifted = checkPluginDeclarations(specs, () => ({ skills: "./agent-skills/" }));
  assert.strictEqual(drifted.errors.length, 1);
  assert.ok(/resolves to `p\/agent-skills`/.test(drifted.errors[0].message));

  // Field dropped entirely: installs clean, exposes nothing.
  const dropped = checkPluginDeclarations(specs, () => ({}));
  assert.strictEqual(dropped.errors.length, 1);
  assert.ok(/does not declare a `skills` path/.test(dropped.errors[0].message));

  // Non-string value.
  const wrongType = checkPluginDeclarations(specs, () => ({ skills: ["./skills/"] }));
  assert.strictEqual(wrongType.errors.length, 1);

  // Manifest missing or unparseable.
  const missing = checkPluginDeclarations(specs, () => null);
  assert.strictEqual(missing.errors.length, 1);
  assert.ok(/missing or is not valid JSON/.test(missing.errors[0].message));
}

// --- Agent Plugins 1.0 fixed layout ----------------------------------------

const AGENT_SPEC = {
  file: "p/plugin.json",
  host: "GitHub Copilot CLI",
  base: "manifest-dir",
  skillsDir: "skills",
  target: "p/skills",
};

const AGENT_SCHEMA = "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json";

// A manifest that satisfies the identity fields, so a test exercises the layout
// contract rather than failing on `name`/`$schema` first.
const AGENT_MANIFEST = { $schema: AGENT_SCHEMA, name: "open-code-review" };

function runAgentCheck({ json = {}, dirs = {}, files = {} } = {}) {
  return checkAgentPluginManifests(
    [AGENT_SPEC],
    (file) => (Object.prototype.hasOwnProperty.call(json, file) ? json[file] : null),
    (rel) => (Object.prototype.hasOwnProperty.call(dirs, rel) ? dirs[rel] : null),
    (rel) => (Object.prototype.hasOwnProperty.call(files, rel) ? files[rel] : null)
  );
}

function testAgentPluginManifestHappyPath() {
  const { errors } = runAgentCheck({
    json: { "p/plugin.json": AGENT_MANIFEST },
    dirs: { "p/skills": ["open-code-review", "open-code-review-delegate"] },
    files: {
      "p/skills/open-code-review/SKILL.md": "---\nname: open-code-review\n---\n",
      "p/skills/open-code-review-delegate/SKILL.md":
        "---\nname: open-code-review-delegate\n---\n",
    },
  });
  assert.deepStrictEqual(errors, []);
}

function testAgentPluginManifestRejectsEmptyObject() {
  // Parseable JSON is not a manifest: `{}` names no plugin and declares no
  // schema, so accepting it would certify an empty file.
  const { errors } = runAgentCheck({ json: { "p/plugin.json": {} } });
  assert.deepStrictEqual(
    errors.map((e) => e.file).sort(),
    ["p/plugin.json", "p/plugin.json"]
  );
  assert.ok(errors.some((e) => /non-empty string `name`/.test(e.message)));
  assert.ok(
    errors.some((e) => /does not declare a string `\$schema`/.test(e.message)),
    errors.map((e) => e.message).join("\n")
  );
}

function testAgentPluginManifestRequiresAName() {
  const { errors } = runAgentCheck({
    json: { "p/plugin.json": { $schema: AGENT_SCHEMA } },
  });
  assert.strictEqual(errors.length, 1);
  assert.strictEqual(errors[0].file, "p/plugin.json");
  assert.ok(/non-empty string `name`/.test(errors[0].message));

  // An empty string is as nameless as an absent field, and a non-string cannot
  // be a name at all.
  for (const name of ["", 7, null, ["open-code-review"]]) {
    const errors = validateAgentPluginManifest("p/plugin.json", {
      $schema: AGENT_SCHEMA,
      name,
    });
    assert.strictEqual(errors.length, 1, JSON.stringify(name));
    assert.ok(/non-empty string `name`/.test(errors[0].message), errors[0].message);
  }
}

function testAgentPluginManifestRejectsAnInvalidName() {
  // Maintainer regression: `Open-Code-Review` is a non-empty string, so the old
  // check accepted it. Spec §5.5 limits names to lowercase a-z, digits, `-` and
  // `.`, so uppercase is a violation and a host that lowercases names would
  // address the plugin differently from its manifest.
  const { errors } = runAgentCheck({
    json: { "p/plugin.json": { $schema: AGENT_SCHEMA, name: "Open-Code-Review" } },
  });
  assert.strictEqual(errors.length, 1);
  assert.strictEqual(errors[0].file, "p/plugin.json");
  assert.ok(/Open-Code-Review/.test(errors[0].message), errors[0].message);
  assert.ok(/lowercase a-z/.test(errors[0].message), errors[0].message);
}

function testAgentPluginManifestNameGrammar() {
  // Each entry is a name plus the rule it must be rejected by; one message per
  // manifest keeps the diagnosis focused on the first broken rule.
  const cases = [
    ["-leading", /start and end with a lowercase/],
    ["trailing-", /start and end with a lowercase/],
    [".leading", /start and end with a lowercase/],
    ["trailing.", /start and end with a lowercase/],
    ["foo--bar", /consecutive `--` or `\.\.`/],
    ["foo..bar", /consecutive `--` or `\.\.`/],
    ["foo_bar", /outside the Agent Plugins 1\.0 grammar/],
    ["foo bar", /outside the Agent Plugins 1\.0 grammar/],
    ["foo/bar", /outside the Agent Plugins 1\.0 grammar/],
    ["caf\u00e9", /outside the Agent Plugins 1\.0 grammar/],
    ["a".repeat(AGENT_PLUGIN_NAME_MAX + 1), /65-character `name`/],
  ];
  for (const [name, expected] of cases) {
    const { errors } = runAgentCheck({
      json: { "p/plugin.json": { $schema: AGENT_SCHEMA, name } },
    });
    assert.strictEqual(errors.length, 1, name);
    assert.ok(expected.test(errors[0].message), `${name}: ${errors[0].message}`);
  }
}

function testAgentPluginManifestNameBoundariesAreAccepted() {
  // The constraints are inclusive at both ends: one character is legal, 64 is
  // legal, and digits/hyphens/periods may appear anywhere between two
  // alphanumerics.
  for (const name of ["a", "0", "a.b-c9", "a".repeat(AGENT_PLUGIN_NAME_MAX)]) {
    assert.deepStrictEqual(
      validateAgentPluginManifest("p/plugin.json", { $schema: AGENT_SCHEMA, name }),
      [],
      name
    );
    assert.strictEqual(agentPluginNameProblem(name), null, name);
  }
}

function testAgentPluginManifestDoesNotRejectNonSemverVersionOrMetadata() {
  // Spec §5.4: clients MUST NOT reject a manifest over a non-SemVer `version`
  // nor over unrecognized URL/email/SPDX string contents in the informational
  // fields. Those strings are unconventional, not invalid, so rejecting them
  // here would fail manifests the specification declares valid.
  const manifest = {
    $schema: AGENT_SCHEMA,
    name: "open-code-review",
    version: "not-semver",
    description: "",
    homepage: "not a URL",
    repository: "also not a URL",
    author: { name: "someone", email: "not-an-email", url: "still not a URL" },
    license: "NOT-AN-SPDX-ID",
  };
  assert.deepStrictEqual(validateAgentPluginManifest("p/plugin.json", manifest), []);
}

function testAgentPluginManifestRequiresTheAgentPluginsSchema() {
  // Missing and foreign `$schema` both fail: otherwise any object with a name
  // could pose as an Agent Plugins 1.0 manifest.
  for (const manifest of [
    { name: "open-code-review" },
    { name: "open-code-review", $schema: "" },
    { name: "open-code-review", $schema: "https://example.com/plugin.schema.json" },
    { name: "open-code-review", $schema: 1 },
  ]) {
    const { errors } = runAgentCheck({ json: { "p/plugin.json": manifest } });
    assert.strictEqual(errors.length, 1, JSON.stringify(manifest));
    assert.strictEqual(errors[0].file, "p/plugin.json");
    assert.ok(
      errors[0].message.includes(`requires exactly \`${AGENT_PLUGIN_SCHEMA}\``) ||
        errors[0].message.includes(`fixes the identifier to exactly \`${AGENT_PLUGIN_SCHEMA}\``),
      errors[0].message
    );
  }
}

function testAgentPluginManifestRejectsAnUnsupportedSchemaVersion() {
  // Maintainer regression: a substring check (`includes("agent-plugins.org")`)
  // accepted any version of the schema. Spec §5.2 fixes one exact identifier.
  const unsupported = "https://agent-plugins.org/schemas/9.9.9/plugin.schema.json";
  const { errors } = runAgentCheck({
    json: { "p/plugin.json": { $schema: unsupported, name: "open-code-review" } },
  });
  assert.strictEqual(errors.length, 1);
  assert.strictEqual(errors[0].file, "p/plugin.json");
  assert.ok(errors[0].message.includes(unsupported), errors[0].message);
  assert.ok(errors[0].message.includes(AGENT_PLUGIN_SCHEMA), errors[0].message);
}

function testAgentPluginManifestSchemaMustMatchExactly() {
  // Anything that is not the canonical identifier declares some other format,
  // including near misses that a prefix or substring comparison would accept.
  const nearMisses = [
    `${AGENT_PLUGIN_SCHEMA}/`,
    `${AGENT_PLUGIN_SCHEMA}?v=1.0.0`,
    AGENT_PLUGIN_SCHEMA.replace("https://", "http://"),
    AGENT_PLUGIN_SCHEMA.replace("/1.0.0/", "/1.0.1/"),
    AGENT_PLUGIN_SCHEMA.replace("plugin.schema.json", "Plugin.schema.json"),
    ` ${AGENT_PLUGIN_SCHEMA}`,
  ];
  for (const $schema of nearMisses) {
    const { errors } = runAgentCheck({
      json: { "p/plugin.json": { $schema, name: "open-code-review" } },
    });
    assert.strictEqual(errors.length, 1, $schema);
    assert.ok(errors[0].message.includes($schema), `${$schema}: ${errors[0].message}`);
  }
}

function testAgentPluginManifestRequiresASkillPerSubdirectory() {
  // Agent Plugins 1.0 exposes an immediate skills/ subdirectory as a skill only
  // when it holds SKILL.md, so one without it is dropped at install time.
  const { errors } = runAgentCheck({
    json: { "p/plugin.json": AGENT_MANIFEST },
    dirs: { "p/skills": ["a", "b"] },
    files: { "p/skills/a/SKILL.md": "---\nname: a\n---\n" },
  });
  assert.strictEqual(errors.length, 1);
  assert.strictEqual(errors[0].file, "p/skills/b/SKILL.md");
  assert.ok(/has no non-empty SKILL\.md/.test(errors[0].message));
}

function testAgentPluginManifestRejectsEmptySkillFile() {
  const { errors } = runAgentCheck({
    json: { "p/plugin.json": AGENT_MANIFEST },
    dirs: { "p/skills": ["a"] },
    files: { "p/skills/a/SKILL.md": "  \n" },
  });
  assert.strictEqual(errors.length, 1);
  assert.strictEqual(errors[0].file, "p/skills/a/SKILL.md");
  assert.ok(/has no non-empty SKILL\.md/.test(errors[0].message));
}

function testAgentPluginManifestRejectsMalformedManifest() {
  // Missing and unparseable both surface as null from the reader.
  const { errors } = runAgentCheck({ dirs: { "p/skills": ["a"] } });
  assert.strictEqual(errors.length, 1);
  assert.strictEqual(errors[0].file, "p/plugin.json");
  assert.ok(/missing or is not valid JSON/.test(errors[0].message));
}

function testAgentPluginManifestRejectsLayoutDrift() {
  // The schema fixes skills/ beside the manifest; a manifest that moved must
  // not certify a tree it no longer sits next to.
  const { errors } = checkAgentPluginManifests(
    [{ ...AGENT_SPEC, base: "plugin-root" }],
    () => ({ ...AGENT_MANIFEST }),
    () => [],
    () => null
  );
  assert.strictEqual(errors.length, 1);
  assert.ok(/resolves to `skills`/.test(errors[0].message));
}

function testRealAgentPluginManifestPinsTheFixedLayout() {
  const spec = AGENT_PLUGIN_MANIFESTS.find((m) => m.host === "GitHub Copilot CLI");
  assert.ok(spec, "expected a Copilot CLI manifest");
  assert.strictEqual(spec.base, "manifest-dir");
  assert.strictEqual(
    resolveDeclaredPath(spec.file, spec.base, spec.skillsDir),
    spec.target
  );
}

function testAntigravityManifestContract() {
  const file = ".antigravity-plugin/plugin.json";
  const root = path.resolve(__dirname, "../..");
  const manifest = JSON.parse(fs.readFileSync(path.join(root, file), "utf8"));
  const assets = new Set([
    "imgs/logo.svg",
    "skills/open-code-review/SKILL.md",
    "skills/open-code-review-delegate/SKILL.md",
  ]);
  const isFile = (asset) => assets.has(asset);
  assert.deepStrictEqual(checkAntigravityManifest(manifest, isFile), []);

  const { name, $schema, logo } = manifest;
  const checkMetadata = (metadata) =>
    checkAntigravityManifest({ name, $schema, logo, ...metadata }, isFile);
  for (const metadata of [
    {},
    { author: "Alibaba" },
    { author: { name: "Alibaba", url: "https://github.com/alibaba" } },
    { keywords: [], suggestedPrompts: [] },
  ]) {
    assert.deepStrictEqual(checkMetadata(metadata), []);
  }
  for (const [metadata, field] of [
    [{ displayName: false }, "displayName"],
    [{ version: 1 }, "version"],
    [{ description: {} }, "description"],
    [{ homepage: null }, "homepage"],
    [{ repository: [] }, "repository"],
    [{ license: 2 }, "license"],
    [{ keywords: "git" }, "keywords"],
    [{ keywords: ["git", 42] }, "keywords"],
    [{ suggestedPrompts: null }, "suggestedPrompts"],
    [{ suggestedPrompts: [false] }, "suggestedPrompts"],
    [{ author: [] }, "author"],
    [{ author: null }, "author"],
    [{ author: { name: 42 } }, "author.name"],
    [{ author: { email: false } }, "author.email"],
    [{ author: { url: [] } }, "author.url"],
  ]) {
    const errors = checkMetadata(metadata);
    assert.deepStrictEqual(errors.map((error) => error.file), [file], field);
    assert.ok(errors[0].message.includes(`\`${field}\``), errors[0].message);
  }
  for (const invalidRoot of [[], true]) {
    const errors = checkAntigravityManifest(invalidRoot, isFile);
    assert.deepStrictEqual(errors.map((error) => error.file), [file]);
    assert.match(errors[0].message, /JSON object/);
  }

  for (const change of [
    { name: "other" },
    { $schema: "other" },
    { logo: "/imgs/logo.svg" },
    { logo: "imgs/logo.svg/" },
  ]) {
    const errors = checkAntigravityManifest({ ...manifest, ...change }, isFile);
    assert.deepStrictEqual(errors.map((error) => error.file), [file]);
  }
  for (const missing of assets) {
    const errors = checkAntigravityManifest(manifest, (asset) => asset !== missing && isFile(asset));
    assert.strictEqual(errors.length, 1, missing);
    assert.ok(errors[0].message.includes(missing));
  }
}

function testRealAgentPluginManifestDeclaresNameAndSchema() {
  // The registry test above only covers the layout assumption; this reads the
  // shipped manifest so a name that drifts outside the §5.5 grammar, or a
  // `$schema` bump, still fails when the stricter validation lands.
  const spec = AGENT_PLUGIN_MANIFESTS.find((m) => m.host === "GitHub Copilot CLI");
  const raw = fs.readFileSync(path.join(__dirname, "..", "..", spec.file), "utf8");
  const manifest = JSON.parse(raw);
  assert.strictEqual(manifest.$schema, AGENT_PLUGIN_SCHEMA);
  assert.deepStrictEqual(validateAgentPluginManifest(spec.file, manifest), []);
}

// --- malformed marketplace manifests ---------------------------------------

function testPluginEntriesToleratesMalformedShapes() {
  // A malformed manifest must degrade to "lists no installable plugin source",
  // reported as an annotation, rather than throwing a TypeError and exiting on
  // a stack trace.
  assert.deepStrictEqual(pluginEntries(null), []);
  assert.deepStrictEqual(pluginEntries({}), []);
  assert.deepStrictEqual(pluginEntries({ plugins: {} }), []);
  assert.deepStrictEqual(pluginEntries({ plugins: "nope" }), []);
  assert.deepStrictEqual(pluginEntries({ plugins: [null, "x", 7] }), []);
  assert.deepStrictEqual(pluginEntries({ plugins: [{ name: "a" }] }), [{ name: "a" }]);
}

function testMarketplaceReadersDoNotThrowOnMalformedInput() {
  for (const mp of MARKETPLACES) {
    for (const bad of [null, {}, { plugins: {} }, { plugins: [null] }, { plugins: [{}] }]) {
      assert.doesNotThrow(() => mp.readSources(bad), `${mp.file} on ${JSON.stringify(bad)}`);
    }
  }
}

// --- marketplace root manifest name ----------------------------------------

function testMarketplaceRootNameMustMatchEntry() {
  // Codex reads the root Agent Plugins 1.0 manifest of a plugin directory
  // first and rejects the install when its `name` differs from the
  // marketplace entry name, even though the host manifest is present.
  const read = (name) => (file) => (file === "p/plugin.json" ? { name } : null);

  // Agreement: no error.
  assert.deepStrictEqual(
    checkMarketplaceRootName(
      "open-code-review-codex",
      "p",
      "plugin.json",
      read("open-code-review-codex")
    ),
    { errors: [] }
  );

  // The exact shape of the reported failure: the Copilot CLI manifest names
  // the plugin `open-code-review` while the Codex marketplace entry is
  // `open-code-review-codex`.
  const mismatch = checkMarketplaceRootName(
    "open-code-review-codex",
    "p",
    "plugin.json",
    read("open-code-review")
  );
  assert.strictEqual(mismatch.errors.length, 1);
  assert.strictEqual(mismatch.errors[0].file, "p/plugin.json");
  assert.ok(/does not match marketplace plugin name/.test(mismatch.errors[0].message));

  // No root manifest in the directory: Codex falls back to the host manifest
  // alone, so there is nothing to disagree with.
  assert.deepStrictEqual(
    checkMarketplaceRootName("open-code-review-codex", "p", "plugin.json", () => null),
    { errors: [] }
  );

  // A root manifest with no usable `name` is the identity check's problem,
  // not this one's.
  assert.deepStrictEqual(
    checkMarketplaceRootName("open-code-review-codex", "p", "plugin.json", () => ({})),
    { errors: [] }
  );
}

function testRealCodexMarketplaceDeclaresARootManifest() {
  // Guards the wiring the runner test below depends on: the Codex entry must
  // name the root manifest whose `name` Codex compares against the entry.
  const codex = MARKETPLACES.find((m) => m.host === "Codex");
  assert.ok(codex, "expected a Codex marketplace");
  assert.strictEqual(codex.rootManifest, "plugin.json");
}

// --- configuration sanity --------------------------------------------------

function testDeclarationTargetsAreCoveredByTheTreesWeValidate() {
  // Every skills/commands target a manifest points at must also be a tree this
  // script validates the contents of; otherwise a manifest could point at a
  // directory nobody checks for well-formed skills.
  const validated = new Set([...SKILL_ROOTS, ...COMMAND_DIRS]);
  for (const spec of [...PLUGIN_DECLARATIONS, ...AGENT_PLUGIN_MANIFESTS]) {
    assert.ok(
      validated.has(spec.target),
      `${spec.file} targets ${spec.target}, which is not in SKILL_ROOTS or COMMAND_DIRS`
    );
  }
}

// --- end-to-end over temp fixtures ----------------------------------------
//
// These runners are deliberately NOT pointed at the real repository. The two
// workflow steps already run them against the work tree, and doing it here too
// would mean a stale doc link anywhere fails this unit test with a stack trace
// instead of the `::error file=...,line=...` annotations the checks exist to
// produce — and would fail the unrelated Action Contract workflow, which also
// runs `npm run test:github-actions`.

function withTempDir(fn) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "ocr-plugin-contract-"));
  try {
    return fn(dir);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

function testListEntriesResolvesSymlinks() {
  withTempDir((tmp) => {
    // A skills tree whose entries are symlinks - the layout someone would reach
    // for to stop maintaining two copies of the same skills. A Dirent reports a
    // symlink as neither a file nor a directory, so filtering on isDirectory()
    // alone would report this tree as empty and block the build.
    fs.mkdirSync(path.join(tmp, "real", "skill-a"), { recursive: true });
    fs.writeFileSync(
      path.join(tmp, "real", "skill-a", "SKILL.md"),
      "---\nname: skill-a\n---\n"
    );
    fs.writeFileSync(path.join(tmp, "real", "prompt.md"), "---\ndescription: x\n---\n");
    fs.mkdirSync(path.join(tmp, "tree"));
    fs.symlinkSync(path.join(tmp, "real", "skill-a"), path.join(tmp, "tree", "linked-skill"));
    fs.symlinkSync(path.join(tmp, "real", "prompt.md"), path.join(tmp, "tree", "linked.md"));
    fs.symlinkSync(path.join(tmp, "real", "gone"), path.join(tmp, "tree", "dangling"));
    fs.mkdirSync(path.join(tmp, "tree", "plain-dir"));
    fs.writeFileSync(path.join(tmp, "tree", "plain.md"), "x");

    assert.deepStrictEqual(listEntries(tmp, "tree", "dir"), ["linked-skill", "plain-dir"]);
    assert.deepStrictEqual(listEntries(tmp, "tree", "file", ".md"), ["linked.md", "plain.md"]);
    // A dangling link belongs to neither list rather than crashing the walk.
    assert.ok(!listEntries(tmp, "tree", "dir").includes("dangling"));
    assert.ok(!listEntries(tmp, "tree", "file").includes("dangling"));
    // An unreadable directory is null, distinct from an empty one.
    assert.strictEqual(listEntries(tmp, "no-such-dir", "dir"), null);
    assert.deepStrictEqual(listEntries(tmp, "tree/plain-dir", "dir"), []);
  });
}

function testWalkFollowsSymlinksWithoutLooping() {
  withTempDir((tmp) => {
    // Symlinked docs must be scanned, matching listEntries; a link pointing at
    // an ancestor must not loop, and a linked subtree must not be walked twice.
    fs.mkdirSync(path.join(tmp, "real"));
    fs.writeFileSync(path.join(tmp, "real", "doc.md"), "x");
    fs.writeFileSync(path.join(tmp, "plain.md"), "x");
    fs.symlinkSync(path.join(tmp, "real", "doc.md"), path.join(tmp, "linked.md"));
    fs.symlinkSync(path.join(tmp, "real"), path.join(tmp, "linked-dir"));
    fs.symlinkSync(tmp, path.join(tmp, "loop"));
    fs.symlinkSync(path.join(tmp, "nowhere"), path.join(tmp, "dangling.md"));

    const files = walkTextFiles(tmp);
    assert.ok(files.includes("linked.md"), "a symlinked doc must be scanned");
    assert.ok(files.includes("plain.md"));
    // The directory alias and the real directory hold the same file. Whichever
    // name the sorted walk reaches first wins and the other is skipped as
    // already-seen, so `doc.md` is yielded exactly once under exactly one of
    // the two paths — never twice, and never not at all.
    const docPaths = files.filter((f) => f.endsWith("doc.md") && f !== "linked.md");
    assert.deepStrictEqual(docPaths, ["linked-dir/doc.md"], JSON.stringify(files));
    assert.ok(!files.includes("dangling.md"), "a dangling link is not a file");
    // The self-loop terminated: the walk returned at all, and no path repeats.
    assert.strictEqual(new Set(files).size, files.length);
    // Nothing was reached through the self-loop alias.
    assert.ok(!files.some((f) => f.startsWith("loop/")), JSON.stringify(files));
  });
}

function testUnscannedDocsAreReportedNotSkippedSilently() {
  withTempDir((tmp) => {
    // A doc too large for the scan is a hole in the corpus; passing over it in
    // silence would contradict the fail-closed floor.
    fs.writeFileSync(path.join(tmp, "a.md"), "x");
    fs.writeFileSync(path.join(tmp, "doc.md"), `link: ${BLOB}a.md`);
    fs.writeFileSync(path.join(tmp, "huge.md"), "y".repeat(1024));
    fs.writeFileSync(path.join(tmp, "blob.bin"), Buffer.from([0x00, 0x01]));

    const { code, lines } = withCapturedStdout(() =>
      runLinksCheck({ repoRoot: tmp, minLinks: 1, minFiles: 1, maxScanBytes: 512 })
    );
    assert.strictEqual(code, 0);
    const warnings = lines.filter((l) => l.startsWith("::warning"));
    assert.strictEqual(warnings.length, 1, warnings.join("\n"));
    assert.ok(/huge\.md/.test(warnings[0]));
    assert.ok(/links were NOT verified/.test(warnings[0]));
    // A binary file is not documentation, so it is not reported.
    assert.ok(!warnings.some((l) => /blob\.bin/.test(l)));
    assert.ok(lines.some((l) => /1 unscanned doc\(s\)/.test(l)));
  });
}

function testReadFileOrNullSizeCapIsOptional() {
  withTempDir((tmp) => {
    // The size cap exists for the link scan; contract files are read whatever
    // their size, so an oversized-but-valid SKILL.md is never mistaken for a
    // missing one.
    const file = path.join(tmp, "big.md");
    const body = "x".repeat(4096);
    fs.writeFileSync(file, body);
    assert.strictEqual(readFileOrNull(file, { maxBytes: 128 }), null);
    assert.strictEqual(readFileOrNull(file, { maxBytes: Infinity }), body);
    assert.strictEqual(readFileOrNull(path.join(tmp, "absent.md")), null);
    // A binary file is not text, whatever the cap.
    const bin = path.join(tmp, "bin.dat");
    fs.writeFileSync(bin, Buffer.from([0x61, 0x00, 0x62]));
    assert.strictEqual(readFileOrNull(bin, { maxBytes: Infinity }), null);
    // A directory is not a file.
    assert.strictEqual(readFileOrNull(tmp, { maxBytes: Infinity }), null);
  });
}

function withCapturedStdout(fn) {
  const orig = console.log;
  const lines = [];
  console.log = (...args) => lines.push(args.join(" "));
  try {
    const code = fn();
    return { code, lines };
  } finally {
    console.log = orig;
  }
}

function testCorpusFloorFailsClosed() {
  // A scan that finds nothing must fail rather than report success.
  assert.strictEqual(checkCorpusFloor(146, 53, 50, 10), null);
  assert.strictEqual(checkCorpusFloor(50, 10, 50, 10), null);
  assert.ok(/below the floor of 50\/10/.test(checkCorpusFloor(0, 0, 50, 10)));
  assert.ok(/Only 49 link\(s\)/.test(checkCorpusFloor(49, 20, 50, 10)));
  // Enough links but concentrated in too few files: also a broken walk.
  assert.ok(checkCorpusFloor(200, 9, 50, 10));
  // The shipped floor must stay meaningful.
  assert.ok(MIN_EXPECTED_LINKS >= 10);
}

function testLinksRunnerOnFixture() {
  withTempDir((tmp) => {
    fs.writeFileSync(path.join(tmp, "present.md"), "hello");
    fs.mkdirSync(path.join(tmp, "adir"));
    fs.writeFileSync(
      path.join(tmp, "doc.md"),
      [
        `ok file: ${BLOB}present.md`,
        `ok dir: ${TREE}adir`,
        `kind warning: ${BLOB}adir`,
        `broken: ${RAW}gone/missing.md`,
      ].join("\n")
    );
    // Floors lowered: the fixture corpus is intentionally tiny.
    const { code, lines } = withCapturedStdout(() =>
      runLinksCheck({ repoRoot: tmp, minLinks: 1, minFiles: 1 })
    );
    assert.strictEqual(code, 1);
    const errors = lines.filter((l) => l.startsWith("::error"));
    const warnings = lines.filter((l) => l.startsWith("::warning"));
    // Exactly one blocking error (the missing path), and the kind mismatch
    // stays advisory.
    assert.strictEqual(errors.filter((l) => /does not exist/.test(l)).length, 1);
    assert.ok(errors.some((l) => /gone\/missing\.md/.test(l)));
    assert.strictEqual(warnings.length, 1);
    assert.ok(/prefer a `tree\/main\/` URL/.test(warnings[0]));
  });
}

function testLinksRunnerPassesAndReportsCounts() {
  withTempDir((tmp) => {
    fs.writeFileSync(path.join(tmp, "a.md"), "x");
    fs.writeFileSync(path.join(tmp, "doc.md"), `link: ${BLOB}a.md`);
    const { code, lines } = withCapturedStdout(() =>
      runLinksCheck({ repoRoot: tmp, minLinks: 1, minFiles: 1 })
    );
    assert.strictEqual(code, 0);
    assert.ok(lines.some((l) => /In-repo link check passed: 1 link\(s\) across 1 file/.test(l)));
  });
}

function testLinksRunnerTripsTheFloorOnAnEmptyTree() {
  withTempDir((tmp) => {
    const { code, lines } = withCapturedStdout(() => runLinksCheck({ repoRoot: tmp }));
    assert.strictEqual(code, 1);
    assert.ok(lines.some((l) => /below the floor/.test(l)));
  });
}

function testManifestsRunnerReportsMissingManifests() {
  withTempDir((tmp) => {
    // An empty tree: every declared manifest and tree is absent, and each is
    // reported as an annotation rather than throwing.
    const { code, lines } = withCapturedStdout(() => runManifestsCheck({ repoRoot: tmp }));
    assert.strictEqual(code, 1);
    assert.ok(lines.some((l) => /marketplace manifest .* is missing/.test(l)));
    assert.ok(lines.some((l) => /Skill tree `skills` is missing/.test(l)));
    assert.ok(lines.some((l) => /Command directory .* is missing/.test(l)));
  });
}

function writeMarketplaceFixture(tmp, rootName) {
  // A tree that satisfies every other manifests-check rule, so only the
  // root-manifest name can fail it.
  const write = (rel, content) => {
    const file = path.join(tmp, rel);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, content);
  };
  const skill = (name) =>
    `---\nname: ${name}\ndescription: Fixture skill.\n---\n`;
  const command = `---\ndescription: Fixture command.\n---\n`;
  write(
    ".claude-plugin/marketplace.json",
    JSON.stringify({
      name: "open-code-review",
      plugins: [{ name: "open-code-review", source: "./plugins/open-code-review/claude-code" }],
    })
  );
  write(
    "plugins/open-code-review/claude-code/.claude-plugin/plugin.json",
    JSON.stringify({
      name: "open-code-review",
      commands: "./commands",
      description: "Fixture.",
      version: "1.0.0",
    })
  );
  write("plugins/open-code-review/claude-code/commands/review.md", command);
  write(
    ".agents/plugins/marketplace.json",
    JSON.stringify({
      name: "open-code-review",
      plugins: [
        {
          name: "open-code-review-codex",
          source: { source: "local", path: "./plugins/open-code-review" },
        },
      ],
    })
  );
  write(
    "plugins/open-code-review/.codex-plugin/plugin.json",
    JSON.stringify({ name: "open-code-review-codex", skills: "./skills/" })
  );
  write(
    "plugins/open-code-review/plugin.json",
    JSON.stringify({ $schema: AGENT_PLUGIN_SCHEMA, name: rootName, version: "1.0.0" })
  );
  write(
    "plugins/open-code-review/.cursor-plugin/plugin.json",
    JSON.stringify({ name: "open-code-review", skills: "../skills/" })
  );
  write(
    ".kimi-plugin/plugin.json",
    JSON.stringify({
      name: "open-code-review",
      skills: "./plugins/open-code-review/skills/",
      commands: "./plugins/open-code-review/kimi-code/commands/",
    })
  );
  write("plugins/open-code-review/kimi-code/commands/review.md", command);
  write(
    ".antigravity-plugin/plugin.json",
    JSON.stringify({
      name: "open-code-review",
      $schema: "https://antigravity.google/schemas/v1/plugin.json",
      logo: "imgs/logo.svg",
    })
  );
  write("imgs/logo.svg", "<svg />");
  for (const name of ["open-code-review", "open-code-review-delegate"]) {
    write(`plugins/open-code-review/skills/${name}/SKILL.md`, skill(name));
    write(`skills/${name}/SKILL.md`, skill(name));
  }
}

function testManifestsRunnerCatchesRootManifestNameMismatch() {
  // The reported failure: the root manifest names the plugin
  // `open-code-review` while the Codex marketplace entry is
  // `open-code-review-codex`. The manifests check must fail on that tree
  // even though every declared path resolves.
  withTempDir((tmp) => {
    writeMarketplaceFixture(tmp, "open-code-review");
    const { code, lines } = withCapturedStdout(() => runManifestsCheck({ repoRoot: tmp }));
    assert.strictEqual(code, 1);
    assert.ok(
      lines.some((l) => /does not match marketplace plugin name/.test(l)),
      lines.join("\n")
    );
  });

  // The same tree with the names in agreement passes.
  withTempDir((tmp) => {
    writeMarketplaceFixture(tmp, "open-code-review-codex");
    const { code } = withCapturedStdout(() => runManifestsCheck({ repoRoot: tmp }));
    assert.strictEqual(code, 0);
  });
}

function testManifestsCommandRejectsInvalidAntigravityJson() {
  withTempDir((tmp) => {
    const file = ".antigravity-plugin/plugin.json";
    fs.mkdirSync(path.join(tmp, ".antigravity-plugin"));
    fs.writeFileSync(path.join(tmp, file), "{");
    const { code, lines } = withCapturedStdout(() => main(["manifests"], { OCR_REPO_ROOT: tmp }));
    assert.strictEqual(code, 1);
    assert.ok(lines.some((line) => line.startsWith(`::error file=${file}::`) && line.includes("valid JSON")));
  });
}

function testAnnotationDataIsEscaped() {
  // GitHub truncates an annotation at an unescaped newline, losing exactly the
  // part worth reading. Manifest values and frontmatter scalars are
  // interpolated into these messages, so any of them can carry one.
  assert.strictEqual(escapeAnnotationData("a\nb"), "a%0Ab");
  assert.strictEqual(escapeAnnotationData("a\r\nb"), "a%0D%0Ab");
  assert.strictEqual(escapeAnnotationData("100%"), "100%25");
  assert.strictEqual(escapeAnnotationData("plain"), "plain");

  // Escaping belongs to the emitter, so no call site can forget it.
  const { lines } = withCapturedStdout(() => {
    emitAnnotation("warning", "a.json", "one\ntwo", 7);
    return 0;
  });
  assert.strictEqual(lines[0], "::warning file=a.json,line=7::one%0Atwo");
}

function testUnknownModeIsAnError() {
  const { code, lines } = withCapturedStdout(() => main(["nope"], {}));
  assert.strictEqual(code, 2);
  assert.ok(lines.some((l) => /Unknown mode/.test(l)));
}

function testMainDispatchesEachMode() {
  withTempDir((tmp) => {
    // Both modes reach their runner and fail closed on an empty fixture tree.
    const links = withCapturedStdout(() => main(["links"], { OCR_REPO_ROOT: tmp }));
    assert.strictEqual(links.code, 1);
    assert.ok(links.lines.some((l) => /below the floor/.test(l)));

    const manifests = withCapturedStdout(() => main(["manifests"], { OCR_REPO_ROOT: tmp }));
    assert.strictEqual(manifests.code, 1);
    assert.ok(manifests.lines.some((l) => /marketplace manifest/.test(l)));

    // `all` fails if either does.
    const all = withCapturedStdout(() => main([], { OCR_REPO_ROOT: tmp }));
    assert.strictEqual(all.code, 1);
  });
}

function main_() {
  testExtractsRawCurlUrl();
  testBlobIsFileAndTreeIsDir();
  testMarkdownLinkParenNotSwallowed();
  testTrailingProsePunctuationTrimmed();
  testFragmentAndQueryStripped();
  testTrailingSlashOnTreeUrl();
  testBackticksAndQuotesTerminatePath();
  testSchemelessUrlStillMatches();
  testOtherReposIgnored();
  testNonPathUrlsIgnored();
  testAllowMarkerSkipsLine();
  testMultipleLinksOnOneLine();
  testStripTrailingPunctuationAndToRepoPath();
  testMissingPathIsBlockingError();
  testExistingPathsPass();
  testKindMismatchIsOnlyWarning();
  testParseFrontmatterTopLevelKeysOnly();
  testParseFrontmatterRejectsMissingAndUnterminated();
  testMultiLineScalarFormsAreNotSeenAsEmpty();
  testSkillFrontmatterNameMustMatchDirectory();
  testQuotedScalarIsUnquoted();
  testProtoKeyDoesNotHitThePrototype();
  testSkillDescriptionMustBeNonEmpty();
  testSkillFrontmatterHappyPath();
  testSkillFrontmatterMissingKeys();
  testSkillFrontmatterAbsentBlock();
  testCommandFrontmatter();
  testResolveDeclaredPath();
  testAbsoluteDeclaredPathIsRejected();
  testCheckPluginDeclarationsHappyPath();
  testUnverifiedBaseAlwaysWarnsButNeverBlocks();
  testRealCursorEntryCarriesTheUnverifiedFlag();
  testRealKimiEntriesResolveFromTheRepoRoot();
  testCheckPluginDeclarationsCatchesDrift();
  testAgentPluginManifestHappyPath();
  testAgentPluginManifestRejectsEmptyObject();
  testAgentPluginManifestRequiresAName();
  testAgentPluginManifestRejectsAnInvalidName();
  testAgentPluginManifestNameGrammar();
  testAgentPluginManifestNameBoundariesAreAccepted();
  testAgentPluginManifestRequiresTheAgentPluginsSchema();
  testAgentPluginManifestRejectsAnUnsupportedSchemaVersion();
  testAgentPluginManifestSchemaMustMatchExactly();
  testAgentPluginManifestDoesNotRejectNonSemverVersionOrMetadata();
  testAgentPluginManifestRequiresASkillPerSubdirectory();
  testAgentPluginManifestRejectsEmptySkillFile();
  testAgentPluginManifestRejectsMalformedManifest();
  testAgentPluginManifestRejectsLayoutDrift();
  testRealAgentPluginManifestPinsTheFixedLayout();
  testRealAgentPluginManifestDeclaresNameAndSchema();
  testAntigravityManifestContract();
  testPluginEntriesToleratesMalformedShapes();
  testMarketplaceReadersDoNotThrowOnMalformedInput();
  testMarketplaceRootNameMustMatchEntry();
  testRealCodexMarketplaceDeclaresARootManifest();
  testListEntriesResolvesSymlinks();
  testWalkFollowsSymlinksWithoutLooping();
  testUnscannedDocsAreReportedNotSkippedSilently();
  testReadFileOrNullSizeCapIsOptional();
  testDeclarationTargetsAreCoveredByTheTreesWeValidate();
  testCorpusFloorFailsClosed();
  testLinksRunnerOnFixture();
  testLinksRunnerPassesAndReportsCounts();
  testLinksRunnerTripsTheFloorOnAnEmptyTree();
  testManifestsRunnerReportsMissingManifests();
  testManifestsRunnerCatchesRootManifestNameMismatch();
  testManifestsCommandRejectsInvalidAntigravityJson();
  testAnnotationDataIsEscaped();
  testUnknownModeIsAnError();
  testMainDispatchesEachMode();
  console.log("All check-plugin-contract tests passed.");
}

try {
  main_();
} catch (err) {
  console.error(err);
  process.exit(1);
}
