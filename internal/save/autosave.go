//go:build linux || windows

package save

import (
	"bonasusx5/internal/atomicfile"
	"crypto/rand"
	"errors"
	"fmt"

	"bonasusx5/internal/platform"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type AutoStore struct {
	Directory         string
	Interval, Maximum int32
}

const autoExtension = ".CivBeyondSwordSave"

func autoName(initial bool, turn int32, date func(int32) (string, error)) (string, error) {
	text, err := date(turn)
	if err != nil {
		return "", err
	}
	if text == "" || text == "." || text == ".." || strings.ContainsAny(text, "/\\\x00\n\r") {
		return "", fmt.Errorf("SDK date %q is not a filename component", text)
	}
	prefix := "AutoSave_"
	if initial {
		prefix += "Initial_"
	}
	return prefix + text + autoExtension, nil
}

type autoFile struct {
	name   string
	info   fs.FileInfo
	retire func() error
}

func autoTarget(root *os.Root, name string) (autoFile, error) {
	info, err := autoInfo(root, name)
	if errors.Is(err, fs.ErrNotExist) {
		return autoFile{name: name}, nil
	}
	return autoFile{name: name, info: info}, err
}

func (f autoFile) same(other autoFile) bool {
	if f.info == nil || other.info == nil {
		return f.info == other.info
	}
	return os.SameFile(f.info, other.info) && f.info.Size() == other.info.Size() && f.info.ModTime().Equal(other.info.ModTime()) && f.info.Mode() == other.info.Mode()
}

func actualAutoName(items []fs.DirEntry, requested string) (string, error) {
	name := ""
	for _, item := range items {
		if strings.EqualFold(item.Name(), requested) {
			if name != "" {
				return "", fmt.Errorf("ambiguous AutoSave name %q", requested)
			}
			name = item.Name()
		}
	}
	if name == "" {
		name = requested
	}
	return name, nil
}

func (s AutoStore) expired(items []fs.DirEntry, parent, root *os.Root, target string, initial bool, turn int32, date func(int32) (string, error)) ([]autoFile, error) {
	var names []string
	if initial {
		for _, item := range items {
			name := strings.ToLower(item.Name())
			if strings.HasPrefix(name, "autosave_") && strings.HasSuffix(name, strings.ToLower(autoExtension)) {
				names = append(names, item.Name())
			}
		}
	} else {

		prior := turn - s.Interval*s.Maximum
		if prior >= 0 {
			name, err := autoName(false, prior, date)
			if err != nil {
				return nil, err
			}
			name, err = actualAutoName(items, name)
			if err != nil {
				return nil, err
			}
			names = append(names, name)
		}
	}
	slices.Sort(names)
	var result []autoFile
	for _, name := range names {
		if name == target {
			continue
		}
		f, err := autoTarget(root, name)
		if err != nil {
			return nil, err
		}
		if f.managed(parent, root) {
			result = append(result, f)
		}
	}
	return result, nil
}

var ErrRotationUnavailable = errors.New("AutoSave published without rotation marker")

func (s AutoStore) Write(initial bool, turn int32, hasUnits, disabled bool, date func(int32) (string, error), capture func() (*Envelope, []byte, error)) (string, error) {
	return s.write(initial, turn, hasUnits, disabled, date, capture, markAuto)
}

func (s AutoStore) write(initial bool, turn int32, hasUnits, disabled bool, date func(int32) (string, error), capture func() (*Envelope, []byte, error), mark func(*os.Root, *os.File, string) error) (string, error) {
	if turn < 0 {
		return "", errors.New("negative SDK turn for AutoSave")
	}
	if !initial && (disabled || s.Interval == 0 || !hasUnits || turn%s.Interval != 0) {
		return "", nil
	}
	if s.Directory == "" || date == nil || capture == nil {
		return "", errors.New("AutoSave requires a save directory, SDK date and save producer")
	}
	base, err := filepath.Abs(s.Directory)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(base, 0700); err != nil {
		return "", err
	}
	parent, err := os.OpenRoot(base)
	if err != nil {
		return "", err
	}
	defer parent.Close()
	if err = parent.Mkdir("auto", 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	if err == nil {
		d, err := parent.Open(".")
		if err != nil {
			return "", err
		}
		if err = errors.Join(platform.FinishPublication(d), d.Close()); err != nil {
			return "", err
		}
	}
	root, err := parent.OpenRoot("auto")
	if err != nil {
		return "", err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return "", err
	}
	defer dir.Close()
	st, err := dir.Stat()
	if err != nil {
		return "", err
	}
	if !privateAutoDirectory(dir, st) {
		return "", errors.New("AutoSave directory is not private to its owner")
	}
	location := filepath.Join(base, "auto")
	current := func() error {
		named, err := os.Lstat(location)
		if err != nil {
			return err
		}
		if !named.IsDir() || !os.SameFile(named, st) {
			return errors.New("AutoSave directory changed")
		}
		return nil
	}
	if err = current(); err != nil {
		return "", err
	}
	unlock, err := platform.LockDirectory(dir)
	if err != nil {
		return "", err
	}
	defer unlock()
	if err = current(); err != nil {
		return "", err
	}
	name, err := autoName(initial, turn, date)
	if err != nil {
		return "", err
	}
	items, err := dir.ReadDir(-1)
	if err != nil {
		return "", err
	}
	name, err = actualAutoName(items, name)
	if err != nil {
		return "", err
	}
	target, err := autoTarget(root, name)
	if err != nil {
		return "", err
	}
	if target.info != nil && !ownedAuto(root, target) {
		return "", fmt.Errorf("AutoSave target %q is not an owned writable regular file", name)
	}
	expired, err := s.expired(items, parent, root, name, initial, turn, date)
	if err != nil {
		return "", err
	}
	recheck := func() error {
		if err := current(); err != nil {
			return err
		}
		f, err := autoTarget(root, name)
		if err != nil {
			return err
		}
		if !target.same(f) {
			return errors.New("AutoSave target changed before publication")
		}
		return nil
	}
	path := filepath.Join(location, name)
	var markerErr error
	emit := func(f *os.File) error { return captureWriter(capture)(f) }
	protect := func(stage string) error {

		file, err := platform.OpenNoFollow(root, stage)
		if err != nil {
			return err
		}
		markerErr = mark(parent, file, name)
		if err := file.Close(); err != nil {
			return err
		}
		if err := recheck(); err != nil {
			return err
		}
		if target.info == nil || target.managed(parent, root) {
			return root.Rename(stage, name)
		}

		backup := "Backup_" + rand.Text() + autoExtension
		if err := root.Link(name, backup); err != nil {
			return err
		}
		if err := platform.FinishPublication(dir); err != nil {
			return err
		}
		if err := recheck(); err != nil {
			return err
		}
		return root.Rename(stage, name)
	}
	if err = atomicfile.Stage(root, name, emit, protect); err != nil {
		if errors.Is(err, errPublishedSync) {
			return path, err
		}
		return "", err
	}
	if target.retire != nil {
		if err := target.retire(); err != nil {
			return path, err
		}
	}
	for _, f := range expired {
		if err = current(); err != nil {
			return path, err
		}
		now, err := autoTarget(root, f.name)
		if err != nil {
			return path, err
		}
		if !f.same(now) || !now.managed(parent, root) {
			continue
		}
		if err = root.Remove(f.name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return path, err
		}
		if now.retire != nil {
			if err := now.retire(); err != nil {
				return path, err
			}
		}
	}
	if len(expired) != 0 {
		if err = platform.FinishPublication(dir); err != nil {
			return path, err
		}
	}
	if err := current(); err != nil {
		return path, err
	}
	if markerErr != nil {
		return path, fmt.Errorf("%w: %w", ErrRotationUnavailable, markerErr)
	}
	return path, nil
}
