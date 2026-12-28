// SPDX-License-Identifier: MIT
package platform

import (
	"syscall"
	"unsafe"
)

func ThreadCPU() (int64, error) {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_THREAD, &u); err != nil {
		return 0, err
	}
	return u.Utime.Nano() + u.Stime.Nano(), nil
}

func MonotonicNS() (int64, error) { return clockNS(1) }

func IterationCPU() (int64, error) { return clockNS(3) }

func clockNS(which uintptr) (int64, error) {
	var stamp syscall.Timespec
	_, _, err := syscall.RawSyscall(syscall.SYS_CLOCK_GETTIME, which, uintptr(unsafe.Pointer(&stamp)), 0)
	if err != 0 {
		return 0, err
	}
	return stamp.Nano(), nil
}
