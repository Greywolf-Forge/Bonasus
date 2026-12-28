// SPDX-License-Identifier: MIT
package silvestris

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"bonasusx5/internal/atomicfile"
	"bonasusx5/internal/platform"
)

const (
	ProgramCount = 192
	ProgramBytes = 1 << 20
	programFile  = "spatial-v1"
	preparedFile = "spatial-prepared-v1"
)

type Programs struct {
	dir   *os.Root
	key   []byte
	prior []string
}

func (p *Programs) Close() error { return p.dir.Close() }

func OpenPrograms(path, renderer string) (*Programs, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("X5_SPATIAL_CACHE needs an absolute private directory")
	}
	key, err := hostKey()
	if err != nil {
		return nil, err
	}
	if err := makeProgramDirectory(path); err != nil {
		return nil, err
	}
	dir, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	handle, err := dir.Open(".")
	if err != nil {
		dir.Close()
		return nil, err
	}
	defer handle.Close()
	if info, e := handle.Stat(); e != nil || !private(handle, info) {
		dir.Close()
		return nil, errors.New("shader cache directory must be private")
	}
	return &Programs{dir: dir, key: append(key, renderer...)}, nil
}

func (p *Programs) digest(data []byte) []byte {
	h := sha256.New()
	h.Write(p.key)
	h.Write(data)
	return h.Sum(nil)
}

func (p *Programs) Load() ([]string, error) {
	entries, err := p.read(programFile)
	if err == nil && len(entries) == 0 {

		entries, err = p.read(preparedFile)
	}
	if err == nil {
		p.prior = entries
	}
	return entries, err
}

func (p *Programs) read(name string) ([]string, error) {
	entry, err := p.dir.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !entry.Mode().IsRegular() {
		return nil, errors.New("expected a private shader history file")
	}
	f, err := platform.OpenNoFollow(p.dir, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !private(f, info) || !os.SameFile(info, entry) {
		return nil, errors.New("shader history changed while opening")
	}
	data, err := io.ReadAll(io.LimitReader(f, ProgramBytes+sha256.Size+1))
	if err != nil {
		return nil, err
	}
	if len(data) <= sha256.Size || len(data) > ProgramBytes+sha256.Size ||
		!bytes.Equal(p.digest(data[sha256.Size:]), data[:sha256.Size]) {
		return nil, nil
	}
	code := string(data[sha256.Size:])
	if !strings.HasSuffix(code, "\x00") || strings.Count(code, "\x00") > ProgramCount {
		return nil, nil
	}
	entries := strings.Split(code[:len(code)-1], "\x00")
	for _, v := range entries {
		if !utf8.ValidString(v) || !strings.Contains(v, "shader_type spatial;") {
			return nil, nil
		}
	}
	return entries, nil
}

func (p *Programs) Store(observed string) error {
	if observed == "" {
		return nil
	}
	var out strings.Builder
	seen := make(map[string]bool)
	add := func(v string) {
		if v != "" && len(seen) < ProgramCount && len(v) < ProgramBytes-out.Len() && !seen[v] {
			out.WriteString(v)
			out.WriteByte(0)
			seen[v] = true
		}
	}
	for v := range strings.SplitSeq(observed, "\x00") {
		add(v)
	}
	for _, v := range p.prior {
		add(v)
	}
	if len(seen) == len(p.prior) {
		all := true
		for _, v := range p.prior {
			all = all && seen[v]
		}
		if all {
			return nil
		}
	}
	data := []byte(out.String())
	return atomicfile.Stage(p.dir, programFile, func(f *os.File) error {
		if err := restrictHistory(f); err != nil {
			return err
		}
		_, err := f.Write(append(p.digest(data), data...))
		return err
	}, func(name string) error { return p.dir.Rename(name, programFile) })
}
