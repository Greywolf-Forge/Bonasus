// SPDX-License-Identifier: MIT

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

func init() {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Bonasus: process name:", err)
		return
	}
	var name [16]byte
	copy(name[:len(name)-1], filepath.Base(exe))
	if _, _, errno := syscall.Syscall6(syscall.SYS_PRCTL, syscall.PR_SET_NAME, uintptr(unsafe.Pointer(&name[0])), 0, 0, 0, 0); errno != 0 {
		fmt.Fprintln(os.Stderr, "Bonasus: process name:", errno)
	}
}
