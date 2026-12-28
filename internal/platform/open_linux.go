// SPDX-License-Identifier: MIT
package platform

import (
	"os"
	"syscall"
)

func OpenNoFollow(root *os.Root, name string) (*os.File, error) {
	return root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}

func DuplicateFile(file *os.File) (uintptr, error) {
	fd, err := syscall.Dup(int(file.Fd()))
	if err == nil {
		syscall.CloseOnExec(fd)
	}
	return uintptr(fd), err
}
func CloseDuplicate(h uintptr) { syscall.Close(int(h)) }

func OpenImage(path string) (*os.File, error) { return os.Open(path) }
