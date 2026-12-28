//go:build linux && amd64

// SPDX-License-Identifier: MIT
package native32

import (
	"fmt"
	"syscall"
	"unsafe"
)

const linuxAMD64Getrandom = uintptr(318)

func mapMemory(size int) ([]byte, error) {
	return syscall.Mmap(-1, 0, size, syscall.PROT_READ|syscall.PROT_WRITE,
		syscall.MAP_PRIVATE|syscall.MAP_ANON|syscall.MAP_32BIT)
}

func unmapMemory(mapping []byte) error { return syscall.Munmap(mapping) }

func mappingAddress(mapping []byte) uint64 {
	if len(mapping) == 0 {
		return 0
	}
	return uint64(uintptr(unsafe.Pointer(&mapping[0])))
}

func fillGUID(mapping []byte) (int, error) {
	n, _, errno := syscall.Syscall(linuxAMD64Getrandom,
		uintptr(unsafe.Pointer(&mapping[0])), uintptr(len(mapping)), 0)
	if errno != 0 {
		return 0, errno
	}
	if n > uintptr(len(mapping)) {
		return 0, fmt.Errorf("getrandom returned impossible byte count %d for %d bytes", n, len(mapping))
	}
	return int(n), nil
}
