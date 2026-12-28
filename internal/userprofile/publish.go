package userprofile

import (
	"bonasusx5/internal/platform"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"bonasusx5/internal/atomicfile"
)

func (p *Profile) SaveSelected(name string) error {
	if p == nil || p.wire == nil || p.Selection == nil {
		return errors.New("no selected PFL to save")
	}
	s := p.Selection
	base := filepath.Base(s.path)
	if name == "" || strings.IndexByte(name, 0) >= 0 || name != p.Name {
		return fmt.Errorf("requested profile %q differs from selected file %q", name, base)
	}
	encoded, err := p.Encode()
	if err != nil {
		return err
	}
	return p.withSelectedFile(func(root *os.Root, current func() error) error {
		digest := sha256.Sum256(encoded)
		var next os.FileInfo
		return atomicfile.Stage(root, base, func(file *os.File) error {
			if err := file.Chmod(s.file.Mode().Perm()); err != nil {
				return err
			}
			if _, err := file.Write(encoded); err != nil {
				return err
			}
			next, err = file.Stat()
			return err
		}, func(stage string) error {
			if err := current(); err != nil {
				return err
			}
			if err := root.Rename(stage, base); err != nil {
				return err
			}
			s.file = next
			p.wire.digest = digest
			return nil
		})
	})
}

func (p *Profile) withSelectedFile(publish func(*os.Root, func() error) error) error {
	if p == nil || p.wire == nil || p.Selection == nil {
		return errors.New("no selected PFL")
	}
	s := p.Selection
	base := filepath.Base(s.path)
	root, err := os.OpenRoot(filepath.Dir(s.path))
	if err != nil {
		return err
	}
	defer root.Close()
	directory, err := root.Open(".")
	if err != nil {
		return err
	}
	defer directory.Close()
	info, err := directory.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(info, s.parent) {
		return errors.New("selected profile directory changed")
	}

	unlock, err := platform.LockDirectory(directory)
	if err != nil {
		return err
	}
	defer unlock()

	current := func() error {
		info, err := root.Lstat(base)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || !os.SameFile(info, s.file) {
			return errors.New("selected PFL was replaced")
		}
		file, err := root.Open(base)
		if err != nil {
			return err
		}
		defer file.Close()
		hash := sha256.New()
		if _, err = io.Copy(hash, file); err != nil {
			return err
		}
		if !bytes.Equal(hash.Sum(nil), p.wire.digest[:]) {
			return errors.New("selected PFL was edited since loading")
		}
		return nil
	}
	if err = current(); err != nil {
		return err
	}
	return publish(root, current)
}

func (p *Profile) SetDisplayFlag(flag *bool, value bool) error {
	return p.setDisplayFlag(flag, value, p.SaveSelected)
}

func (p *Profile) setDisplayFlag(flag *bool, value bool, save func(string) error) error {
	old := *flag
	*flag = value
	if p.Selection != nil {
		if err := save(p.Name); err != nil {
			if !errors.Is(err, atomicfile.ErrPublishedSync) {
				*flag = old
			}
			return err
		}
	}
	return nil
}

func (p *Profile) RecordBuildQueue(slot int, query func() ([]string, error)) error {
	if p == nil || slot < 0 || slot >= len(p.queues) {
		return errors.New("build queue requires an active profile and valid slot")
	}
	p.queues[slot] = nil
	names, err := query()
	if err != nil {
		return err
	}
	p.queues[slot] = append([]string(nil), names...)
	if p.Selection != nil {
		return p.SaveSelected(p.Name)
	}
	return nil
}

func (p *Profile) SaveBuildQueue(slot int, names []string) error {
	return p.RecordBuildQueue(slot, func() ([]string, error) { return names, nil })
}
