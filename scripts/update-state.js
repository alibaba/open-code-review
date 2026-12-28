#!/usr/bin/env node

// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

"use strict";

const os = require("os");
const path = require("path");

// State shared by the launcher's background update check and the explicit
// `ocr update` command. This lives in a dependency-free module so the
// launcher can read the cooldown timestamp and the cached hint without
// loading the update implementation on every command.
//
// The native side resolves an absolute OCR_HOME override as its state
// directory (see internal/ocrhome.Dir). Honor the same override here so the
// launcher's cooldown timestamp and cached hint share one directory with the
// Go-side update state instead of diverging when OCR_HOME is set. Only the
// directory is shared: the npm updater's `update.lock` is a pid file while
// the Homebrew updater uses `brew-update.lock` with OS-level file locking, so
// the two channels do not exclude each other.
function updateStatePaths(home = os.homedir(), env = process.env) {
  const override = env && env.OCR_HOME;
  const stateDir =
    typeof override === "string" && override !== "" && path.isAbsolute(override)
      ? path.resolve(override)
      : path.join(home, ".opencodereview");
  return {
    stateDir,
    tsFile: path.join(stateDir, "last-update-check"),
    lockFile: path.join(stateDir, "update.lock"),
    hintFile: path.join(stateDir, "update-available"),
  };
}

module.exports = { updateStatePaths };
