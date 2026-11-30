// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

"use strict";

const numeric = "(?:0|[1-9][0-9]*)";
const prereleaseId = "(?:" + numeric + "|[0-9]*[A-Za-z-][0-9A-Za-z-]*)";
const SEMVER_RE = new RegExp(
  "^(" + numeric + ")\\.(" + numeric + ")\\.(" + numeric + ")" +
  "(?:-(" + prereleaseId + "(?:\\." + prereleaseId + ")*))?" +
  "(?:\\+[0-9A-Za-z-]+(?:\\.[0-9A-Za-z-]+)*)?$"
);

function parseVersionOutput(output) {
  const match = String(output || "").match(
    /v(\d+\.\d+(?:\.\d+)?(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?)/
  );
  return match ? match[1] : null;
}

function semverGt(a, b) {
  const left = SEMVER_RE.exec(a);
  const right = SEMVER_RE.exec(b);
  if (!left || !right) return false;

  for (let i = 1; i <= 3; i++) {
    if (left[i] !== right[i]) return BigInt(left[i]) > BigInt(right[i]);
  }

  if (left[4] === right[4]) return false;
  if (!left[4] || !right[4]) return !left[4];

  const lhs = left[4].split(".");
  const rhs = right[4].split(".");
  for (let i = 0; i < Math.min(lhs.length, rhs.length); i++) {
    if (lhs[i] === rhs[i]) continue;
    const leftNumeric = /^[0-9]+$/.test(lhs[i]);
    const rightNumeric = /^[0-9]+$/.test(rhs[i]);
    if (leftNumeric !== rightNumeric) return rightNumeric;
    if (leftNumeric) return BigInt(lhs[i]) > BigInt(rhs[i]);
    return lhs[i] > rhs[i];
  }
  return lhs.length > rhs.length;
}

function shouldShowUpdateHint(hintVersion, installedVersion) {
  return semverGt(hintVersion, installedVersion);
}

module.exports = {
  SEMVER_RE,
  parseVersionOutput,
  semverGt,
  shouldShowUpdateHint,
};
