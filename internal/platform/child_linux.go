// SPDX-License-Identifier: MIT
package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func Self() string { return "/proc/self/exe" }

func Temporary(prefix string) (*os.File, error) {
	file, err := os.CreateTemp("", prefix+"-*")
	if err != nil {
		return nil, err
	}
	if err = os.Remove(file.Name()); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}

func ReadOnly(file *os.File) (*os.File, error) {
	return os.Open(fmt.Sprintf("/proc/self/fd/%d", file.Fd()))
}
func CheckWritable(file *os.File) error {
	flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), syscall.F_GETFL, 0)
	if errno != 0 {
		return errno
	}
	if flags&syscall.O_ACCMODE == syscall.O_RDONLY {
		return errors.New("not writable")
	}
	return nil
}
func ChangeStamp(file *os.File, info os.FileInfo) (int64, error) {
	return info.Sys().(*syscall.Stat_t).Ctim.Nano(), nil
}
func RunReport(cmd *exec.Cmd, report *os.File) error {
	cmd.ExtraFiles = append(cmd.ExtraFiles, report)
	cmd.Args = append(cmd.Args, "--report-fd", fmt.Sprint(2+len(cmd.ExtraFiles)))
	return cmd.Run()
}

const VerifierInput = "/proc/self/fd/3"

func Replace(args, env []string, inputs map[string]*os.File) error {
	for key, file := range inputs {
		fd := file.Fd()
		if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, fd, syscall.F_SETFD, 0); errno != 0 {
			return errno
		}
		defer syscall.CloseOnExec(int(fd))
		env = append(env, fmt.Sprintf("%s=%d", key, fd))
	}
	return syscall.Exec(Self(), args, env)
}

func PassImage(cmd *exec.Cmd, image *os.File) error {
	cmd.Args = append(cmd.Args, fmt.Sprintf("/proc/self/fd/%d", 3+len(cmd.ExtraFiles)))
	cmd.ExtraFiles = append(cmd.ExtraFiles, image)
	return nil
}
