// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

const canCacheSummaries = true

func journalIdentity(f *os.File, info os.FileInfo) (identity, bool) {
	h := windows.Handle(f.Fd())
	var id windows.ByHandleFileInformation
	// FILE_BASIC_INFO is padded to 8-byte alignment even on windows/386.
	var basic struct {
		Creation, Access, Write, Change windows.Filetime
		Attributes                      uint32
		_                               uint32
	}
	if windows.GetFileInformationByHandle(h, &id) != nil ||
		windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic))) != nil {
		return identity{}, false
	}
	return identity{uint64(id.VolumeSerialNumber), uint64(id.FileIndexHigh)<<32 | uint64(id.FileIndexLow), basic.Change.Nanoseconds()}, basic.Change != (windows.Filetime{})
}
