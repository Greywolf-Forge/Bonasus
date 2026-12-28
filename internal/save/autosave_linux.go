package save

import (
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"
)

func privateAutoDirectory(_ *os.File, st fs.FileInfo) bool {
	native, ok := st.Sys().(*syscall.Stat_t)
	return ok && native.Uid == uint32(os.Geteuid()) && st.Mode().Perm()&0022 == 0
}
func autoInfo(root *os.Root, name string) (fs.FileInfo, error) { return root.Lstat(name) }
func markAuto(_ *os.Root, file *os.File, name string) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	marker := autoFile{name: name, info: info}.marker()
	return syscall.Setxattr(fmt.Sprintf("/proc/self/fd/%d", file.Fd()), autoMarker, []byte(marker), 0)
}
func ownedAuto(_ *os.Root, f autoFile) bool {
	info := f.info
	if info == nil {
		return false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == uint32(os.Geteuid()) && info.Mode().IsRegular() && info.Mode().Perm()&0222 == 0200
}

const autoMarker = "user.bonasusx5.autosave"

func (f autoFile) marker() string {
	st := f.info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d:%d:%d:%s", st.Ino, f.info.Size(), f.info.ModTime().UnixNano(), strings.ToLower(f.name))
}

func (f autoFile) managed(_, root *os.Root) bool {
	if !ownedAuto(root, f) {
		return false
	}
	file, err := root.OpenFile(f.name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !f.same(autoFile{name: f.name, info: info}) {
		return false
	}
	want := f.marker()
	value := make([]byte, len(want))
	n, err := syscall.Getxattr(fmt.Sprintf("/proc/self/fd/%d", file.Fd()), autoMarker, value)
	return err == nil && n == len(value) && string(value) == want
}
