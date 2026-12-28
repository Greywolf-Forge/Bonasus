// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"syscall"
	"time"
	"unsafe"
)

var getTimeFormat = syscall.NewLazyDLL("kernel32.dll").NewProc("GetTimeFormatEx")

func ClockText(now time.Time, force24, alarm bool) (string, error) {
	return localClockText("", now, force24, alarm)
}

func localClockText(name string, now time.Time, force24, alarm bool) (string, error) {
	var locale *uint16
	if name != "" {
		var err error
		locale, err = syscall.UTF16PtrFromString(name)
		if err != nil {
			return "", err
		}
	}
	const noSeconds, force24Hours = 2, 8
	flags := uintptr(noSeconds)
	if force24 {
		flags |= force24Hours
	}
	wall := syscall.Systemtime{Hour: uint16(now.Hour()), Minute: uint16(now.Minute())}
	format := func(buf []uint16) (int, error) {
		n, _, err := getTimeFormat.Call(uintptr(unsafe.Pointer(locale)), flags, uintptr(unsafe.Pointer(&wall)), 0, uintptr(unsafe.Pointer(unsafe.SliceData(buf))), uintptr(len(buf)))
		if n == 0 {
			return 0, err
		}
		return int(n), nil
	}
	n, err := format(nil)
	if err != nil {
		return "", err
	}
	if n <= 1 {
		return "", errors.New("empty regional clock format")
	}
	buf := make([]uint16, n)
	n, err = format(buf)
	if err != nil {
		return "", err
	}
	return finishClock(syscall.UTF16ToString(buf[:n]), force24, alarm), nil
}
