// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

"use strict";

const assert = require("assert");

const {
  parseVersionOutput,
  semverGt,
  shouldShowUpdateHint,
} = require("./version");

assert.strictEqual(
  parseVersionOutput("open-code-review v1.8.6 (1b193db35) darwin/arm64"),
  "1.8.6"
);
assert.strictEqual(parseVersionOutput("version unavailable"), null);
assert.strictEqual(
  parseVersionOutput("open-code-review v1.8.6-beta.1+darwin.arm64"),
  "1.8.6-beta.1+darwin.arm64"
);

assert.strictEqual(semverGt("1.8.7", "1.8.6"), true);
assert.strictEqual(semverGt("1.8.6", "1.8.6"), false);
assert.strictEqual(semverGt("1.8.5", "1.8.6"), false);
assert.strictEqual(semverGt("1.8.6", "1.8.6-beta.1"), true);
assert.strictEqual(semverGt("1.8.6+build.2", "1.8.6+build.1"), false);
assert.strictEqual(semverGt("1.8.6", "1.8.6-beta.1+build.1"), true);
assert.strictEqual(semverGt("not-a-version", "1.8.6"), false);

assert.strictEqual(shouldShowUpdateHint("1.8.7", "1.8.6"), true);
assert.strictEqual(shouldShowUpdateHint("1.8.6", "1.8.6"), false);
assert.strictEqual(shouldShowUpdateHint("1.8.5", "1.8.6"), false);
assert.strictEqual(shouldShowUpdateHint("not-a-version", "1.8.6"), false);
assert.strictEqual(shouldShowUpdateHint("1.8.7", null), false);
assert.strictEqual(shouldShowUpdateHint("1.8.7", "not-a-version"), false);
assert.strictEqual(shouldShowUpdateHint("1.8.6+new", "1.8.6+old"), false);

const prereleases = [
  "alpha", "alpha.1", "alpha.beta", "beta", "beta.2", "beta.10", "rc.1",
];
for (let i = 1; i < prereleases.length; i++) {
  const older = "2.0.0-" + prereleases[i - 1];
  const newer = "2.0.0-" + prereleases[i];
  assert.strictEqual(shouldShowUpdateHint(newer, older), true, newer);
  assert.strictEqual(shouldShowUpdateHint(older, newer), false, older);
}
assert.strictEqual(semverGt("2.0.0-rc.1+new", "2.0.0-rc.1+old"), false);
assert.strictEqual(semverGt("2.0.0-beta-x.2", "2.0.0-beta-x.1"), true);
assert.strictEqual(semverGt("2.0.0-beta.9007199254740993", "2.0.0-beta.9007199254740992"), true);
assert.strictEqual(shouldShowUpdateHint("2.0.0-beta..2", "2.0.0-beta.1"), false);
assert.strictEqual(shouldShowUpdateHint("2.0.0-beta.02", "2.0.0-beta.1"), false);

console.log("version tests passed");
