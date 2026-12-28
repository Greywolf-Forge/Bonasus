package platform

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

var lockFile = kernel.NewProc("LockFile")

func TryLockFile(file *os.File) error {
	ok, _, err := lockFile.Call(file.Fd(), 0, 0, 1, 0)
	runtime.KeepAlive(file)
	if ok == 0 {
		return err
	}
	return nil
}

var createMutex = kernel.NewProc("CreateMutexW")
var releaseMutex = kernel.NewProc("ReleaseMutex")

func LockDirectory(dir *os.File) (func(), error) {
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(dir.Fd()), &info); err != nil {
		return nil, err
	}
	name, err := syscall.UTF16PtrFromString(fmt.Sprintf("Local\\BonasusX5-dir-%08x-%08x%08x", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow))
	if err != nil {
		return nil, err
	}
	h, _, err := createMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return nil, err
	}
	runtime.LockOSThread()
	status, err := syscall.WaitForSingleObject(syscall.Handle(h), syscall.INFINITE)
	if err != nil || (status != 0 && status != 0x80) {
		syscall.CloseHandle(syscall.Handle(h))
		runtime.UnlockOSThread()
		if err == nil {
			err = fmt.Errorf("directory mutex wait status %#x", status)
		}
		return nil, err
	}
	return func() {
		releaseMutex.Call(h)
		syscall.CloseHandle(syscall.Handle(h))
		runtime.UnlockOSThread()
	}, nil
}

func FinishPublication(dir *os.File) error {
	_, err := dir.Stat()
	return err
}
func UnlinkFile(root *os.Root, dir *os.File, name string) error {
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return &os.PathError{Op: "unlink", Path: name, Err: os.ErrInvalid}
	}
	return root.Remove(name)
}

func CommitStaged(dir *os.File, name string, commit func(string) error) error {
	unlock, err := LockDirectory(dir)
	if err != nil {
		return err
	}
	defer unlock()
	return commit(name)
}
