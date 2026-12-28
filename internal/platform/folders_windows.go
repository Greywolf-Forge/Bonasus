// SPDX-License-Identifier: MIT
package platform

import (
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	knownFolderPath = syscall.NewLazyDLL("shell32.dll").NewProc("SHGetKnownFolderPath")
	taskMemFree     = syscall.NewLazyDLL("ole32.dll").NewProc("CoTaskMemFree")
	strLenW         = kernel.NewProc("lstrlenW")
)

func UserFolders() (local, documents string, err error) {
	local, err = folder(syscall.GUID{Data1: 0xf1b32785, Data2: 0x6fba, Data3: 0x4fcf, Data4: [8]byte{0x9d, 0x55, 0x7b, 0x8e, 0x7f, 0x15, 0x70, 0x91}})
	if err == nil {
		documents, err = folder(syscall.GUID{Data1: 0xfdd39ad0, Data2: 0x238f, Data3: 0x46af, Data4: [8]byte{0xad, 0xb4, 0x6c, 0x85, 0x48, 0x03, 0x69, 0xc7}})
	}
	return
}

func folder(id syscall.GUID) (string, error) {
	var path *uint16
	const create = 0x8000
	hr, _, _ := knownFolderPath.Call(uintptr(unsafe.Pointer(&id)), create, 0, uintptr(unsafe.Pointer(&path)))
	if path != nil {
		defer taskMemFree.Call(uintptr(unsafe.Pointer(path)))
	}
	if int32(hr) < 0 || path == nil {
		return "", fmt.Errorf("SHGetKnownFolderPath(%x) HRESULT %#x", id.Data1, uint32(hr))
	}
	n, _, _ := strLenW.Call(uintptr(unsafe.Pointer(path)))
	value := syscall.UTF16ToString(unsafe.Slice(path, n))
	if !filepath.IsAbs(value) {
		return "", fmt.Errorf("relative Windows known folder %q", value)
	}
	return value, nil
}
