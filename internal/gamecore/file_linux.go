package gamecore

import (
	"fmt"
	"os"
	"syscall"
)

func imagePath(f *os.File) (string, error) {
	return os.Readlink(fmt.Sprintf("/proc/self/fd/%d", f.Fd()))
}

func adapterFile(name string) string { return "libx5_" + name + ".so" }
func openAdapterFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
