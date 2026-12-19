// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func journalIdentity(f *os.File, info os.FileInfo) (identity, bool) {
	h := windows.Handle(f.Fd())
	var id windows.ByHandleFileInformation
	// FILE_BASIC_INFO holds four timestamps followed by attributes and padding.
	var basic [5]int64
	if windows.GetFileInformationByHandle(h, &id) != nil ||
		windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic[0])), uint32(unsafe.Sizeof(basic))) != nil {
		return identity{}, false
	}
	return identity{uint64(id.VolumeSerialNumber), uint64(id.FileIndexHigh)<<32 | uint64(id.FileIndexLow), basic[3]}, basic[3] != 0
}
