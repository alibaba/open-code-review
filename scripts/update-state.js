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
function updateStatePaths(home = os.homedir()) {
  const stateDir = path.join(home, ".opencodereview");
  return {
    stateDir,
    tsFile: path.join(stateDir, "last-update-check"),
    lockFile: path.join(stateDir, "update.lock"),
    hintFile: path.join(stateDir, "update-available"),
  };
}

module.exports = { updateStatePaths };
