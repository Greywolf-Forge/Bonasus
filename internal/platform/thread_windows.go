package platform

import "syscall"

var kernel = syscall.NewLazyDLL("kernel32.dll")
var currentThread = kernel.NewProc("GetCurrentThreadId")

func ThreadID() int {
	id, _, _ := currentThread.Call()
	return int(id)
}

var initialThread = ThreadID()

func IsInitialThread() bool { return ThreadID() == initialThread }
