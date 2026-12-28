//go:build libgodot && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"os"
	"syscall"
	"unsafe"

	"bonasusx5/internal/platform"
)

var prefetchVirtualMemory = syscall.NewLazyDLL("kernel32.dll").NewProc("PrefetchVirtualMemory")

func prefetchCache(f *os.File, size int64) bool {
	if size <= 0 || prefetchVirtualMemory.Find() != nil {
		return false
	}
	h, err := syscall.CreateFileMapping(syscall.Handle(f.Fd()), nil, syscall.PAGE_READONLY, 0, 0, nil)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	view, err := syscall.MapViewOfFile(h, syscall.FILE_MAP_READ, 0, 0, uintptr(size))
	if err != nil {
		return false
	}
	defer syscall.UnmapViewOfFile(view)
	memory := [2]uintptr{view, uintptr(size)}
	ok, _, _ := prefetchVirtualMemory.Call(^uintptr(0), 1, uintptr(unsafe.Pointer(&memory)), 0)
	return ok != 0
}
func openCacheDirectory(root *os.Root, name string) (*os.File, error) {
	f, err := platform.OpenNoFollow(root, name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && info.IsDir() {
		return f, nil
	}
	f.Close()
	if err == nil {
		err = os.ErrInvalid
	}
	return nil, err
}
