// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"os"
	"path/filepath"
	"testing"
	"unsafe"
)

func TestJournalIdentityReadsChangeTime(t *testing.T) {
	if unsafe.Sizeof(basicInfo{}) != basicInfoSize {
		t.Fatalf("basicInfo size = %d, want %d", unsafe.Sizeof(basicInfo{}), basicInfoSize)
	}
	path := filepath.Join(t.TempDir(), "j.jsonl")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	id, ok := journalIdentity(f, nil)
	if !ok {
		t.Fatal("journalIdentity failed")
	}
	if id == (identity{}) {
		t.Fatal("empty identity")
	}
}
