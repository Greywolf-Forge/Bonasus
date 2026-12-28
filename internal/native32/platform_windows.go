// SPDX-License-Identifier: MIT
package native32

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	kernel  = syscall.NewLazyDLL("kernel32.dll")
	alloc   = kernel.NewProc("VirtualAlloc")
	free    = kernel.NewProc("VirtualFree")
	newGUID = syscall.NewLazyDLL("ole32.dll").NewProc("CoCreateGuid")
)

func mapMemory(size int) ([]byte, error) {
	const granularity = 1 << 16
	const reserveCommit = 0x3000
	const readWrite = 4
	for base := uint64(granularity); base+uint64(size) <= 1<<32; base += granularity {
		p, _, err := alloc.Call(uintptr(base), uintptr(size), reserveCommit, readWrite)
		if p != 0 {
			return unsafe.Slice((*byte)(unsafe.Pointer(p)), size), nil
		}
		if err != syscall.Errno(487) {
			return nil, err
		}
	}
	return nil, fmt.Errorf("no free 32-bit address span for %d bytes", size)
}
func unmapMemory(mapping []byte) error {
	ok, _, err := free.Call(uintptr(unsafe.Pointer(&mapping[0])), 0, 0x8000)
	if ok == 0 {
		return err
	}
	return nil
}
func mappingAddress(mapping []byte) uint64 {
	return uint64(uintptr(unsafe.Pointer(unsafe.SliceData(mapping))))
}
func fillGUID(mapping []byte) (int, error) {
	if len(mapping) != 16 {
		return 0, fmt.Errorf("GUID frame has %d bytes", len(mapping))
	}
	hr, _, _ := newGUID.Call(uintptr(unsafe.Pointer(&mapping[0])))
	if uint32(hr) != 0 {
		return 0, fmt.Errorf("CoCreateGuid HRESULT %#x", uint32(hr))
	}
	return 16, nil
}
