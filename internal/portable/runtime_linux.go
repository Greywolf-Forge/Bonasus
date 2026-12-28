//go:build linux && amd64

// SPDX-License-Identifier: MIT

package portable

import (
	"debug/elf"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const loader = "lib/ld-linux-x86-64.so.2"

func scratch(need uint64) (string, error) {
	var failures []error
	cache, _ := os.UserCacheDir()
	roots := []string{os.Getenv("XDG_RUNTIME_DIR"), "/dev/shm", os.TempDir(), "/tmp", cache}
	for _, inMemory := range []bool{true, false} {
		for _, base := range roots {
			if !filepath.IsAbs(base) || strings.ContainsAny(base, ":$") {
				continue
			}
			var st syscall.Statfs_t
			if syscall.Statfs(base, &st) != nil || st.Flags&syscall.MS_NOEXEC != 0 ||
				(st.Type == 0x01021994) != inMemory || st.Bavail*uint64(st.Bsize) < need {
				continue
			}
			dir, err := os.MkdirTemp(base, "bx5-")
			if err != nil {
				failures = append(failures, err)
				continue
			}

			if len(filepath.Join(dir, loader))+1 <= minInterpSize {
				return dir, nil
			}
			if err = os.Remove(dir); err != nil {
				return "", err
			}
		}
	}
	return "", errors.Join(append(failures, fmt.Errorf("brak katalogu tymczasowego z prawem wykonania i %d MiB wolnego miejsca", (need+(1<<20)-1)>>20))...)
}

const minInterpSize = 80

func setInterpreter(f *os.File, name string) error {
	b, err := elf.NewFile(f)
	if err != nil {
		return err
	}
	defer b.Close()
	for _, p := range b.Progs {
		if p.Type != elf.PT_INTERP {
			continue
		}
		if p.Filesz < minInterpSize || p.Filesz > 4096 || len(name)+1 > minInterpSize {
			return errors.New("invalid ELF interpreter slot")
		}
		buf := make([]byte, p.Filesz)
		if _, err = f.ReadAt(buf, int64(p.Off)); err != nil {
			return err
		}
		if !strings.HasSuffix(string(buf), "/ld-linux-x86-64.so.2\x00") {
			return errors.New("unexpected ELF interpreter")
		}
		clear(buf)
		copy(buf, name)
		_, err = f.WriteAt(buf, int64(p.Off))
		return err
	}
	return errors.New("missing ELF interpreter")
}

func entryMode(name string) (os.FileMode, func(*os.File, string) error) {
	switch name {
	case "bonasusx5", "bin/bwrap", "bin/fc-match", "bin/fc-scan", "bin/ffmpeg":
		return 0500, prepareImage
	case loader:
		return 0500, nil
	default:
		return 0400, nil
	}
}

func prepareImage(file *os.File, runtime string) error {
	return setInterpreter(file, filepath.Join(runtime, loader))
}
