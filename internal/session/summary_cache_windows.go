// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

package session

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

const canCacheSummaries = true

const basicInfoSize = 40

type basicInfo struct {
	Creation, Access, Write, Change windows.Filetime
	Attributes                      uint32
	_                               uint32
}

func journalIdentity(f *os.File, _ os.FileInfo) (identity, bool) {
	h := windows.Handle(f.Fd())
	var id windows.ByHandleFileInformation
	// FILE_BASIC_INFO needs 8-byte alignment, but Go only guarantees 4 bytes for
	// its 64-bit fields on windows/386, so align a heap buffer by hand.
	raw := make([]byte, 2*basicInfoSize)
	off := int((8 - uintptr(unsafe.Pointer(&raw[0]))%8) % 8)
	buf := raw[off : off+basicInfoSize]
	basic := (*basicInfo)(unsafe.Pointer(&buf[0]))
	if windows.GetFileInformationByHandle(h, &id) != nil ||
		windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, &buf[0], basicInfoSize) != nil {
		return identity{}, false
	}
	return identity{uint64(id.VolumeSerialNumber), uint64(id.FileIndexHigh)<<32 | uint64(id.FileIndexLow), basic.Change.Nanoseconds()}, basic.Change != (windows.Filetime{})
}
