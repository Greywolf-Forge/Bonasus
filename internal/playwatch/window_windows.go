// SPDX-License-Identifier: MIT

package playwatch

import (
	"syscall"
	"unsafe"
)

type windowProbe struct {
	pid, thread uint32
	status      windowStatus
}

var (
	user32        = syscall.NewLazyDLL("user32.dll")
	threadWindows = user32.NewProc("EnumThreadWindows")
	visibleWindow = user32.NewProc("IsWindowVisible")
	hungWindow    = user32.NewProc("IsHungAppWindow")
	windowPID     = user32.NewProc("GetWindowThreadProcessId")
	inspectWindow = syscall.NewCallback(func(hwnd uintptr, probe *windowProbe) uintptr {
		var pid uint32
		tid, _, _ := windowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if uint32(tid) != probe.thread || pid != probe.pid {
			return 1
		}
		if visible, _, _ := visibleWindow.Call(hwnd); visible != 0 {
			probe.status.Visible++
			if hung, _, _ := hungWindow.Call(hwnd); hung != 0 {
				probe.status.Hung++
			}
		}
		return 1
	})
)

func windowHealth(pid int, thread uint32) *windowStatus {
	if thread == 0 || hungWindow.Find() != nil {
		return nil
	}
	probe := windowProbe{pid: uint32(pid), thread: thread}
	if ok, _, _ := threadWindows.Call(uintptr(thread), inspectWindow, uintptr(unsafe.Pointer(&probe))); ok == 0 {
		return nil
	}
	return &probe.status
}
