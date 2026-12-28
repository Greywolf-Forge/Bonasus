//go:build linux || windows

package configfile

import (
	"bonasusx5/internal/platform"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"bonasusx5/internal/atomicfile"
)

type Selected struct {
	path     string
	parser   *iniParser
	backedUp bool
	mu       sync.Mutex
}

func NewSelected(path string) (*Selected, error) {
	if path == "" || strings.IndexByte(path, 0) >= 0 {
		return nil, errors.New("application has no selected INI filename")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	return &Selected{path: abs}, nil
}

func (s *Selected) Reload() error {
	if s == nil {
		return errors.New("application has no selected INI owner")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.parser = &iniParser{}
	root, err := os.OpenRoot(filepath.Dir(s.path))
	if err != nil {
		return err
	}
	defer root.Close()
	return loadSelected(s.parser, root, filepath.Base(s.path))
}

func (s *Selected) QueryInt(group, key string, out *int32, description, fallback string) (bool, error) {
	if s == nil {
		return false, errors.New("application has no selected INI owner")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.parser == nil {
		return false, nil
	}
	if out == nil {
		return false, errors.New("INI integer query has no output")
	}
	if err := iniName(group); err != nil {
		return false, err
	}
	if err := iniName(key); err != nil {
		return false, err
	}
	value, found, err := s.parser.queryInt(group, key)
	if err != nil {
		return found, err
	}
	if found {
		*out = value
		return true, nil
	}
	if _, err := s.writeLocked(func(input []byte) ([]byte, bool, error) {
		output, err := insert(input, group, key, description, fallback)
		return output, false, err
	}); err != nil {
		return false, err
	}
	value, err = atoi32(fallback)
	if err != nil {
		return true, err
	}
	*out = value
	return true, nil
}

func (s *Selected) Set(group, key, value string) (matched bool, err error) {
	if s == nil {
		return false, errors.New("application has no selected INI owner")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeLocked(func(input []byte) ([]byte, bool, error) {
		return rewrite(input, group, key, value)
	})
}

func (s *Selected) SetPreference(group, key, value, description string) error {
	return s.SetPreferences(group, Preference{key, value, description})
}

type Preference struct {
	Key, Value, Description string
}

func (s *Selected) SetPreferences(group string, values ...Preference) error {
	if s == nil {
		return errors.New("application has no selected INI owner")
	}
	if len(values) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.writeLocked(func(input []byte) ([]byte, bool, error) {
		for _, v := range values {
			out, matched, err := rewrite(input, group, v.Key, v.Value)
			if err == nil && !matched {
				out, err = insert(input, group, v.Key, v.Description, v.Value)
			}
			if err != nil {
				return nil, false, err
			}
			input = out
		}
		if len(input) > maxSelectedBytes {
			return nil, false, errors.New("preferences exceed the selected INI size limit")
		}
		return input, true, nil
	})
	return err
}

func (s *Selected) writeLocked(change func([]byte) ([]byte, bool, error)) (matched bool, err error) {
	root, err := os.OpenRoot(filepath.Dir(s.path))
	if err != nil {
		return false, err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return false, err
	}
	defer dir.Close()
	unlock, err := platform.LockDirectory(dir)
	if err != nil {
		return false, err
	}
	defer unlock()
	base := filepath.Base(s.path)
	input, info, err := readSelected(root, base)
	if err != nil {
		return false, err
	}
	output, matched, err := change(input)
	if err != nil {
		return matched, err
	}

	tmp := base + ".tmp"
	err = atomicfile.Stage(root, tmp, func(file *os.File) error {
		if err := file.Chmod(info.Mode().Perm()); err != nil {
			return err
		}
		_, err := file.Write(output)
		return err
	}, func(stage string) error {
		current, entry, err := readSelected(root, base)
		if err != nil {
			return err
		}
		if !os.SameFile(entry, info) || !bytes.Equal(current, input) {
			return errors.New("selected INI changed during its rewrite")
		}
		return root.Rename(stage, tmp)
	})
	if err != nil {
		return matched, err
	}
	if err = s.installINI(root, dir, base, tmp); err != nil {
		return matched, err
	}

	s.parser = &iniParser{}
	if err = loadSelected(s.parser, root, base); err != nil {
		return matched, err
	}
	if err = platform.FinishPublication(dir); err != nil {
		return matched, fmt.Errorf("%w: %w", atomicfile.ErrPublishedSync, err)
	}
	return matched, nil
}

func loadSelected(parser *iniParser, root *os.Root, base string) error {
	input, _, err := readSelected(root, base)
	if err != nil {
		return err
	}
	return parser.load(input)
}

const maxSelectedBytes = 1 << 20

func readSelected(root *os.Root, base string) ([]byte, os.FileInfo, error) {
	file, err := platform.OpenNoFollow(root, base)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSelectedBytes {
		return nil, nil, errors.New("selected INI is not a regular file within the 1 MiB host budget")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxSelectedBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if len(data) > maxSelectedBytes || int64(len(data)) != info.Size() {
		return nil, nil, errors.New("selected INI size changed while reading")
	}
	return data, info, nil
}

func (s *Selected) installINI(root *os.Root, dir *os.File, base, tmp string) error {
	if !s.backedUp {
		s.backedUp = true
		backup := base + ".bak"
		if err := platform.UnlinkFile(root, dir, backup); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := root.Link(base, backup); err != nil {
			return err
		}
	}
	return root.Rename(tmp, base)
}
