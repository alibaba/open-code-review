// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

"use strict";

const fs = require("fs");

function realPath(value) {
  try {
    return fs.realpathSync(value);
  } catch (_) {
    return null;
  }
}

// True when callerModule/filename is the process entry point.
// require.main === module is the normal check; comparing resolved paths also
// covers an entry loaded under a symlinked argv[1] (for example the global npm
// bin/ocr link). Callers pass their own module and __filename so the symlink
// check compares the entry point against the file that is actually running.
// The path fallback is only used when no other module is the real entry point,
// so a loader that merely mentions this file as argv[1] cannot trigger the
// launcher body on require().
function isMainModule(callerModule, filename) {
  if (require.main === callerModule) return true;
  if (!process.argv[1] || !filename) return false;
  const entry = realPath(process.argv[1]);
  const self = realPath(filename);
  if (!entry || !self || entry !== self) return false;
  if (require.main && require.main.filename && realPath(require.main.filename) !== self) return false;
  return true;
}

module.exports = { isMainModule };
