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
)

func libraryVersions(path string) (map[string]bool, error) {
	image, err := elf.Open(path)
	if err != nil {
		return nil, err
	}
	defer image.Close()
	if image.Type != elf.ET_DYN || image.Machine != elf.EM_X86_64 || image.Class != elf.ELFCLASS64 {
		return nil, errors.New("expected an x86-64 shared library")
	}
	names, err := image.DynString(elf.DT_SONAME)
	if err != nil || len(names) != 1 || names[0] != filepath.Base(path) {
		return nil, errors.New("unexpected library identity")
	}
	if image.SectionByType(elf.SHT_GNU_VERDEF) == nil {
		return nil, nil
	}
	versions, err := image.DynamicVersions()
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool)
	for _, v := range versions {
		out[v.Name] = true
	}
	return out, nil
}

func providesABI(bundled, system string, names ...string) bool {
	for _, name := range names {
		want, err := libraryVersions(filepath.Join(bundled, name))
		if err != nil || len(want) == 0 {
			return false
		}
		have, err := libraryVersions(filepath.Join(system, name))
		if err != nil {
			return false
		}
		for v := range want {
			if !have[v] {
				return false
			}
		}
	}
	return true
}

func bindSystemABI(dir, interpreter string) error {
	path, err := filepath.EvalSymlinks(interpreter)
	if err != nil {
		return nil
	}
	lib, system := filepath.Join(dir, "lib"), filepath.Dir(path)
	ld := filepath.Base(loader)
	if filepath.Base(path) != ld || !providesABI(lib, system, ld, "libc.so.6", "libm.so.6", "libmvec.so.1",
		"libpthread.so.0", "libdl.so.2", "libresolv.so.2", "librt.so.1") {
		return nil
	}
	useSystemCXX := providesABI(lib, system, "libstdc++.so.6", "libgcc_s.so.1")
	entries, err := os.ReadDir(lib)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.Contains(name, ".so.") {
			continue
		}
		file := filepath.Join(lib, name)

		versions, err := libraryVersions(file)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		replace := useSystemCXX && (name == "libstdc++.so.6" || name == "libgcc_s.so.1")
		for version := range versions {
			if strings.HasPrefix(version, "GLIBC_") {
				replace = true
				break
			}
		}
		if !replace {
			continue
		}
		if err := os.Remove(file); err != nil {
			return err
		}

		target := filepath.Join(system, name)
		if _, err := os.Stat(target); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		if err := os.Symlink(target, file); err != nil {
			return err
		}
	}
	return nil
}
