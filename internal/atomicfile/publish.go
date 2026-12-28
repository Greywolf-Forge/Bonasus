package atomicfile

import (
	"bonasusx5/internal/platform"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

var ErrPublishedSync = errors.New("save published, syncing its directory failed")

func Create(root *os.Root, base string, emit func(*os.File) error) error {
	if !filepath.IsLocal(base) || base == "." || filepath.Base(base) != base {
		return errors.New("invalid publication filename")
	}
	if _, err := root.Lstat(base); err == nil {
		return &os.PathError{Op: "create", Path: filepath.Join(root.Name(), base), Err: os.ErrExist}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return Stage(root, base, emit, func(staged string) error { return root.Link(staged, base) })
}

func Stage(root *os.Root, base string, emit func(*os.File) error, commit func(string) error) error {
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	var stage *os.File
	var name string
	for {
		name = ".x5-save-" + rand.Text()
		if name == base {
			continue
		}
		stage, err = root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if !errors.Is(err, fs.ErrExist) {
			break
		}
	}
	if err != nil {
		return err
	}
	defer root.Remove(name)
	err = emit(stage)
	if err == nil {
		err = stage.Sync()
	}
	if err = errors.Join(err, stage.Close()); err != nil {
		return err
	}
	if err = platform.CommitStaged(dir, name, commit); err != nil {
		return err
	}
	if err = platform.FinishPublication(dir); err != nil {
		return fmt.Errorf("%w: %w", ErrPublishedSync, err)
	}
	return nil
}
