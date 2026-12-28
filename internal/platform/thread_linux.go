package platform

import (
	"os"
	"syscall"
)

func ThreadID() int { return syscall.Gettid() }

func IsInitialThread() bool { return ThreadID() == os.Getpid() }
