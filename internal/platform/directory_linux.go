package platform

import (
	"os"
	"syscall"
)

func flock(dir *os.File, mode int) error {
	for {
		err := syscall.Flock(int(dir.Fd()), mode)
		if err != syscall.EINTR {
			return err
		}
	}
}

func TryLockFile(file *os.File) error {
	return flock(file, syscall.LOCK_EX|syscall.LOCK_NB)
}

func LockDirectory(dir *os.File) (func(), error) {
	if err := flock(dir, syscall.LOCK_EX); err != nil {
		return nil, err
	}
	return func() { _ = flock(dir, syscall.LOCK_UN) }, nil
}
func FinishPublication(dir *os.File) error { return dir.Sync() }
func UnlinkFile(root *os.Root, dir *os.File, name string) error {
	return syscall.Unlinkat(int(dir.Fd()), name)
}

func CommitStaged(_ *os.File, name string, commit func(string) error) error {
	return commit(name)
}
