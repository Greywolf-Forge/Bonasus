package gamecore

import (
	"fmt"
	"os"
	"sync"
	"syscall"
)

func imagePath(f *os.File) (string, error) {
	return os.Readlink(fmt.Sprintf("/proc/self/fd/%d", f.Fd()))
}

type imageKey struct{ device, inode uint64 }

var residentImages struct {
	sync.Mutex
	descriptors map[imageKey]uintptr
}

func residentImage(f *os.File) (uintptr, error) {
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	stat := info.Sys().(*syscall.Stat_t)
	key := imageKey{uint64(stat.Dev), stat.Ino}
	residentImages.Lock()
	defer residentImages.Unlock()
	if fd, ok := residentImages.descriptors[key]; ok {
		return fd, nil
	}
	fd, _, errno := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), syscall.F_DUPFD_CLOEXEC, 0)
	if errno != 0 {
		return 0, errno
	}
	if residentImages.descriptors == nil {
		residentImages.descriptors = make(map[imageKey]uintptr)
	}
	residentImages.descriptors[key] = fd
	return fd, nil
}

func adapterFile(name string) string { return "libx5_" + name + ".so" }
func openAdapterFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
