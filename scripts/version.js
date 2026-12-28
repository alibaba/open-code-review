// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

"use strict";

const SEMVER_RE =
  /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/;

function parseVersionOutput(output) {
  const match = String(output || "").match(
    /v(\d+\.\d+(?:\.\d+)?(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?)/
  );
  return match ? match[1] : null;
}

function comparePrerelease(aPre, bPre) {
  const aParts = aPre.split(".");
  const bParts = bPre.split(".");
  const len = Math.max(aParts.length, bParts.length);

  for (let i = 0; i < len; i++) {
    if (i >= aParts.length) return -1;
    if (i >= bParts.length) return 1;

    const aId = aParts[i];
    const bId = bParts[i];
    if (aId === bId) continue;

    const aNum = /^\d+$/.test(aId);
    const bNum = /^\d+$/.test(bId);
    if (aNum && bNum) {
      const aValue = BigInt(aId);
      const bValue = BigInt(bId);
      if (aValue === bValue) continue;
      return aValue > bValue ? 1 : -1;
    }
    // SemVer 2.0.0 section 11.4.3: numeric identifiers always have lower precedence than non-numeric.
    if (aNum !== bNum) {
      return aNum ? -1 : 1;
    }
    return aId > bId ? 1 : -1;
  }
  return 0;
}

function semverGt(a, b) {
  if (!SEMVER_RE.test(a) || !SEMVER_RE.test(b)) return false;

  const aWithoutBuild = a.replace(/\+.*$/, "");
  const bWithoutBuild = b.replace(/\+.*$/, "");
  const pa = aWithoutBuild.replace(/-.*$/, "").split(".").map(Number);
  const pb = bWithoutBuild.replace(/-.*$/, "").split(".").map(Number);
  for (let i = 0; i < 3; i++) {
    if (pa[i] > pb[i]) return true;
    if (pa[i] < pb[i]) return false;
  }
  // SEMVER_RE is anchored with $, so the core/pre-release boundary is always the first '-'.
  const aDash = aWithoutBuild.indexOf("-");
  const bDash = bWithoutBuild.indexOf("-");
  // SemVer 2.0.0 section 11.3: a normal version has higher precedence than a pre-release version.
  if (aDash === -1 && bDash === -1) return false;
  if (bDash !== -1 && aDash === -1) return true;
  if (aDash !== -1 && bDash === -1) return false;
  return (
    comparePrerelease(
      aWithoutBuild.slice(aDash + 1),
      bWithoutBuild.slice(bDash + 1)
    ) > 0
  );
}

function shouldShowUpdateHint(hintVersion, installedVersion) {
  if (!SEMVER_RE.test(hintVersion) || !SEMVER_RE.test(installedVersion)) {
    return false;
  }
  return semverGt(hintVersion, installedVersion);
}

module.exports = {
  SEMVER_RE,
  parseVersionOutput,
  semverGt,
  shouldShowUpdateHint,
};
