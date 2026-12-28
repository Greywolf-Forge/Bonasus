// SPDX-License-Identifier: MIT
package playerdata

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"bonasusx5/internal/atomicfile"
	"bonasusx5/internal/platform"
)

const initialINI = "[CONFIG]\r\n" +
	"Bandwidth = broadband\r\nFullScreen = 1\r\nSetMaxFrameRate = 0\r\n" +
	"NoIntroMovie = 0\r\nHidePythonExceptions = 1\r\n" +
	"MaxAutoSaves = 5\r\nAutoSaveInterval = 4\r\nAudioEnable = 1\r\n" +
	"Language = 0\r\nUserProfile = Default Profile\r\nMod = 0\r\n" +
	"\r\n[GAME]\r\nModularLoading = 0\r\n" +
	"\r\n[DEBUG]\r\nScreenHeight = 0\r\nScreenWidth = 0\r\n"

func (l Layout) Prepare(profile func() ([]byte, error)) error {
	for _, path := range []string{l.Profiles(), l.Saves(), l.Replays(), l.Logs()} {
		if err := os.MkdirAll(path, 0700); err != nil {
			return err
		}
	}
	dir, err := os.Open(l.Personal)
	if err != nil {
		return err
	}
	defer dir.Close()
	unlock, err := platform.LockDirectory(dir)
	if err != nil {
		return err
	}
	defer unlock()
	if ok, err := present(l.Ini()); ok || err != nil {
		return err
	}
	pfl := filepath.Join(l.Profiles(), "Default Profile.pfl")
	if ok, err := present(pfl); err != nil {
		return err
	} else if !ok {
		data, err := profile()
		if err != nil {
			return err
		}
		if err = publish(pfl, data); err != nil {
			return err
		}
	}
	return publish(l.Ini(), []byte(initialINI))
}

func present(path string) (bool, error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !fi.Mode().IsRegular() || fi.Size() == 0 {
		return false, fmt.Errorf("expected a nonempty regular file at %q", path)
	}
	return true, nil
}

func publish(path string, data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("empty initial settings for %q", path)
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	name := filepath.Base(path)
	return atomicfile.Stage(root, name, func(f *os.File) error {
		_, err := f.Write(data)
		return err
	}, func(tmp string) error { return root.Link(tmp, name) })
}
