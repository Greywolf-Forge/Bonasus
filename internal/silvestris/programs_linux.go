// SPDX-License-Identifier: MIT
package silvestris

import (
	"debug/elf"
	"errors"
	"os"
	"syscall"
)

func makeProgramDirectory(path string) error { return os.MkdirAll(path, 0700) }

func hostKey() ([]byte, error) {

	exe, err := elf.Open("/proc/self/exe")
	if err != nil {
		return nil, err
	}
	defer exe.Close()
	note := exe.Section(".note.go.buildid")
	if note == nil || note.Size == 0 {
		return nil, errors.New("no Go build ID for shader cache")
	}
	key, err := note.Data()
	if err != nil {
		return nil, err
	}
	return key, nil
}

func private(_ *os.File, info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == uint32(os.Geteuid()) && info.Mode().Perm()&0077 == 0
}

func restrictHistory(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !private(file, info) {
		return errors.New("shared shader stage")
	}
	return nil
}
