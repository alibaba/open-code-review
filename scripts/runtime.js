// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

"use strict";

const fs = require("fs");

// True when callerModule/filename is the process entry point.
// require.main === module is the normal check; comparing resolved paths also
// covers an entry loaded under a symlinked argv[1] (for example the global npm
// bin/ocr link). Callers pass their own module and __filename so the symlink
// check compares the entry point against the file that is actually running.
function isMainModule(callerModule, filename) {
  if (require.main === callerModule) return true;
  if (!process.argv[1] || !filename) return false;
  try {
    return fs.realpathSync(process.argv[1]) === fs.realpathSync(filename);
  } catch (_) {
    return false;
  }
}

module.exports = { isMainModule };
