// SPDX-License-Identifier: MIT
package platform

import (
	"errors"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

func OpenNoFollow(root *os.Root, name string) (*os.File, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok || data.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return nil, &os.PathError{Op: "open without reparse", Path: name, Err: os.ErrInvalid}
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	actual, err := f.Stat()
	if err == nil && !os.SameFile(info, actual) {
		err = os.ErrInvalid
	}
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

func DuplicateFile(file *os.File) (uintptr, error) {
	process, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0, err
	}
	var h syscall.Handle
	err = syscall.DuplicateHandle(process, syscall.Handle(file.Fd()), process, &h, 0, false, syscall.DUPLICATE_SAME_ACCESS)
	return uintptr(h), err
}
func CloseDuplicate(h uintptr) { syscall.CloseHandle(syscall.Handle(h)) }

func OpenImage(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open image", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

var finalName = kernel.NewProc("GetFinalPathNameByHandleW")

func FinalPath(f *os.File) (string, error) {
	defer runtime.KeepAlive(f)
	path := make([]uint16, 256)
	for {
		n, _, err := finalName.Call(f.Fd(), uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)), 0)
		if n == 0 {
			return "", err
		}
		if n < uintptr(len(path)) {
			return syscall.UTF16ToString(path[:n]), nil
		}
		path = make([]uint16, n+1)
	}
}
