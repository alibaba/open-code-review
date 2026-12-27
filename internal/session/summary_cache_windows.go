// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"os"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

const canCacheSummaries = true

type fileBasicInfo struct {
	// Filetime only requires 4-byte alignment. Force 8 for FILE_BASIC_INFO, even on 386.
	_                               [0]atomic.Uint64
	Creation, Access, Write, Change windows.Filetime
	Attributes                      uint32
}

func journalIdentity(f *os.File, _ os.FileInfo) (identity, bool) {
	h := windows.Handle(f.Fd())
	var id windows.ByHandleFileInformation
	var basic fileBasicInfo
	if windows.GetFileInformationByHandle(h, &id) != nil ||
		windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic))) != nil {
		return identity{}, false
	}
	return identity{uint64(id.VolumeSerialNumber), uint64(id.FileIndexHigh)<<32 | uint64(id.FileIndexLow), basic.Change.Nanoseconds()}, basic.Change != (windows.Filetime{})
}
