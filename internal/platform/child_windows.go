// SPDX-License-Identifier: MIT
package platform

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"unsafe"
)

func Self() string {
	path, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return path
}

func Temporary(prefix string) (*os.File, error) {
	for {
		path := filepath.Join(os.TempDir(), prefix+"-"+rand.Text())
		p, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			return nil, err
		}

		const deleteOnClose = 0x04000000
		h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.CREATE_NEW, deleteOnClose|0x100, 0)
		if errors.Is(err, syscall.ERROR_FILE_EXISTS) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return os.NewFile(uintptr(h), path), nil
	}
}

func duplicate(file *os.File, access, options uint32, inherit bool) (*os.File, error) {
	process, err := syscall.GetCurrentProcess()
	if err != nil {
		return nil, err
	}
	var h syscall.Handle
	if err = syscall.DuplicateHandle(process, syscall.Handle(file.Fd()), process, &h, access, inherit, options); err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), file.Name()), nil
}

func ReadOnly(file *os.File) (*os.File, error) {
	const fileGenericRead = 0x120089
	ro, err := duplicate(file, fileGenericRead, 0, false)
	if err != nil {
		return nil, err
	}
	if _, err = ro.Seek(0, 0); err != nil {
		return nil, errors.Join(err, ro.Close())
	}
	return ro, nil
}

var queryFile = kernel.NewProc("GetFileInformationByHandleEx")

func ChangeStamp(file *os.File, info os.FileInfo) (int64, error) {
	var basic struct {
		Creation, Access, Write, Change int64
		Attr, Padding                   uint32
	}
	ok, _, err := queryFile.Call(file.Fd(), 0, uintptr(unsafe.Pointer(&basic)), unsafe.Sizeof(basic))
	if ok == 0 {
		return 0, err
	}
	return basic.Change, nil
}
func CheckWritable(file *os.File) error {
	var written uint32
	return syscall.WriteFile(syscall.Handle(file.Fd()), nil, &written, nil)
}

func inherit(cmd *exec.Cmd, file *os.File) (*os.File, error) {
	dup, err := duplicate(file, 0, syscall.DUPLICATE_SAME_ACCESS, true)
	if err != nil {
		return nil, err
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.AdditionalInheritedHandles = append(cmd.SysProcAttr.AdditionalInheritedHandles, syscall.Handle(dup.Fd()))
	return dup, nil
}

const VerifierInput = "@x5-inherited-snapshot"

func RunReport(cmd *exec.Cmd, report *os.File) error {
	if len(cmd.ExtraFiles) > 1 {
		return errors.New("expected at most one report input")
	}
	if len(cmd.ExtraFiles) == 1 {
		ro, err := inherit(cmd, cmd.ExtraFiles[0])
		if err != nil {
			return err
		}
		defer ro.Close()
		cmd.ExtraFiles = nil
		cmd.Args = append(cmd.Args, "--snapshot-fd", strconv.FormatUint(uint64(ro.Fd()), 10))
	}
	out, err := inherit(cmd, report)
	if err != nil {
		return err
	}
	defer out.Close()
	cmd.Args = append(cmd.Args, "--report-fd", strconv.FormatUint(uint64(out.Fd()), 10))
	return cmd.Run()
}

func Replace(args, env []string, inputs map[string]*os.File) error {
	if playerPipes != "" {
		return requestPlayer(args[1:], env, inputs)
	}
	cmd := exec.Command(Self(), args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = env
	if err := startImage(cmd, inputs); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func startImage(cmd *exec.Cmd, inputs map[string]*os.File) error {
	for key, file := range inputs {
		f, err := inherit(cmd, file)
		if err != nil {
			return err
		}
		defer f.Close()
		cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%d", key, f.Fd()))
	}
	return cmd.Start()
}

func PassImage(cmd *exec.Cmd, image *os.File) error {
	path, err := filepath.Abs(image.Name())
	if err != nil {
		return err
	}
	cmd.Args = append(cmd.Args, path)
	return nil
}
