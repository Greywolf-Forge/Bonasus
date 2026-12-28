// SPDX-License-Identifier: MIT
package platform

import (
	"errors"
	"unsafe"
)

var (
	getThreadTimes = kernel.NewProc("GetThreadTimes")
	queryCounter   = kernel.NewProc("QueryPerformanceCounter")
	queryFrequency = kernel.NewProc("QueryPerformanceFrequency")
)

func ThreadCPU() (int64, error) {
	var created, exited, kernelTime, userTime int64
	const thread = ^uintptr(1)
	ok, _, err := getThreadTimes.Call(thread, uintptr(unsafe.Pointer(&created)), uintptr(unsafe.Pointer(&exited)),
		uintptr(unsafe.Pointer(&kernelTime)), uintptr(unsafe.Pointer(&userTime)))
	if ok == 0 {
		return 0, err
	}
	return (userTime + kernelTime) * 100, nil
}

func MonotonicNS() (int64, error) {
	var ticks, hz int64
	if ok, _, err := queryFrequency.Call(uintptr(unsafe.Pointer(&hz))); ok == 0 {
		return 0, err
	}
	if ok, _, err := queryCounter.Call(uintptr(unsafe.Pointer(&ticks))); ok == 0 {
		return 0, err
	}
	if hz <= 0 || hz > 9223372036 {
		return 0, errors.New("invalid performance counter frequency")
	}
	return ticks/hz*1e9 + (ticks%hz)*1e9/hz, nil
}

func IterationCPU() (int64, error) { return ThreadCPU() }
