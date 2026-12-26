// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// sessionLockPath is the sidecar the JSONL writer holds open for the life of
// the run. The kernel releases the lock when that process exits, including a
// crash, so a leftover file does not mean the run is still alive. File
// modification time is not used: a long model request writes nothing.
func sessionLockPath(jsonlPath string) string {
	if strings.HasSuffix(jsonlPath, ".jsonl") {
		return strings.TrimSuffix(jsonlPath, ".jsonl") + ".lock"
	}
	return jsonlPath + ".lock"
}

func sessionLockHeld(jsonlPath string) (bool, error) {
	f, err := os.Open(sessionLockPath(jsonlPath))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()

	acquired, err := tryLock(f)
	if err != nil {
		return false, fmt.Errorf("probe session lock %q: %w", f.Name(), err)
	}
	if acquired {
		unlock(f)
	}
	return !acquired, nil
}

// ReadWithLiveness samples the writer before parsing: it may finalize and
// unlock after the reader reaches EOF. An observed session_end always wins.
func ReadWithLiveness(path string, read func(io.Reader) (ended bool, err error)) (running, aborted bool, err error) {
	file, err := os.Open(path)
	if err != nil {
		return false, false, fmt.Errorf("open session %q: %w", path, err)
	}
	defer file.Close()
	return readWithLiveness(file, read)
}

func readWithLiveness(file *os.File, read func(io.Reader) (bool, error)) (running, aborted bool, err error) {
	held, probeErr := sessionLockHeld(file.Name())
	ended, err := read(file)
	if err != nil || ended {
		return false, false, err
	}
	if probeErr != nil {
		return false, false, probeErr
	}
	return held, !held, nil
}
