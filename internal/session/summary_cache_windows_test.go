// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"testing"
	"unsafe"
)

func TestFileBasicInfoLayout(t *testing.T) {
	var info fileBasicInfo
	if got := unsafe.Alignof(info); got != 8 {
		t.Errorf("FILE_BASIC_INFO alignment = %d, want 8", got)
	}
	if got := unsafe.Sizeof(info); got != 40 {
		t.Errorf("FILE_BASIC_INFO size = %d, want 40", got)
	}
	if got := unsafe.Offsetof(info.Change); got != 24 {
		t.Errorf("ChangeTime offset = %d, want 24", got)
	}
}
