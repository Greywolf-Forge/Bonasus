//go:build libgodot && cgo

package window

/*
#include <fcntl.h>
*/
import "C"

import (
	"os"
	"syscall"
)

func prefetchCache(f *os.File, size int64) bool {
	return C.posix_fadvise(C.int(f.Fd()), 0, C.off_t(size), C.POSIX_FADV_WILLNEED) == 0
}
func openCacheDirectory(root *os.Root, name string) (*os.File, error) {
	return root.OpenFile(name, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
}
