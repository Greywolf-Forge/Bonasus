//go:build linux && amd64

// SPDX-License-Identifier: MIT

package portable

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const initialINI = "[CONFIG]\r\nBandwidth = broadband\r\nFullScreen = 0\r\nMouseScrolling = 1\r\n"

type player struct {
	data, cache, state string
}

func playerPaths() (player, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return player{}, err
	}
	target := func(env, fallback string) string {
		base := os.Getenv(env)
		if !filepath.IsAbs(base) {
			base = filepath.Join(home, fallback)
		}
		return filepath.Join(base, "BonasusX5")
	}
	if !filepath.IsAbs(home) {
		return player{}, errors.New("HOME musi być ścieżką bezwzględną")
	}
	return player{target("XDG_DATA_HOME", ".local/share"), target("XDG_CACHE_HOME", ".cache"),
		target("XDG_STATE_HOME", ".local/state")}, nil
}

func seed(name string, initial func() ([]byte, error)) error {
	if st, err := os.Lstat(name); err == nil {
		if !st.Mode().IsRegular() {
			return &os.PathError{Op: "profile", Path: name, Err: fs.ErrInvalid}
		}
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	data, err := initial()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(name), ".initial-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = os.Link(f.Name(), name); errors.Is(err, fs.ErrExist) {
		st, statErr := os.Lstat(name)
		if statErr == nil && st.Mode().IsRegular() {
			return nil
		}
	}
	return err
}

func (p player) personal() string {
	return filepath.Join(p.data, "Documents", "My Games", "Beyond the Sword")
}

func (p player) session() (string, error) {
	if err := os.MkdirAll(p.state, 0700); err != nil {
		return "", err
	}
	return os.MkdirTemp(p.state, "session-")
}

func PreparePlayer(profile func() ([]byte, error)) error {
	p, err := playerPaths()
	if err != nil {
		return err
	}
	personal := p.personal()
	profiles := filepath.Join(p.data, "local", "Profiles")
	for _, dir := range []string{profiles, filepath.Join(personal, "Saves", "single"), filepath.Join(personal, "Replays"), p.cache} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	if err = seed(filepath.Join(profiles, "Default Profile.pfl"), profile); err != nil {
		return err
	}
	return seed(filepath.Join(personal, "CivilizationIV.ini"), func() ([]byte, error) { return []byte(initialINI), nil })
}

func (p player) arguments(o options, dir string) []string {
	personal := p.personal()
	args := []string{"play", "--civ4", o.root}

	if _, err := os.Stat(personal); !o.check || !errors.Is(err, fs.ErrNotExist) {
		args = append(args, "--documents-dir", filepath.Join(p.data, "Documents"), "--personal-dir", personal)
	}
	if o.mod != "" {
		args = append(args, "--mod", o.mod)
	}
	if o.check {
		args[0] = "check-installation"
		return args
	}
	args = append(args, "--sdk-graphics", "--renderer", o.renderer, "--failure-policy", "degrade",
		"--presentation-diagnostics-dir", dir, "--ini", filepath.Join(personal, "CivilizationIV.ini"),
		"--local-data-dir", filepath.Join(p.data, "local"), "--saves-dir", filepath.Join(personal, "Saves", "single"),
		"--replays-dir", filepath.Join(personal, "Replays"))
	if o.load != "" {
		args = append(args, "--load", o.load)
	}
	server := os.Getenv("PULSE_SERVER")
	if server == "" {
		if runtime := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(runtime) {
			socket := filepath.Join(runtime, "pulse", "native")
			if info, err := os.Stat(socket); err == nil && info.Mode()&fs.ModeSocket != 0 {
				server = "unix:" + socket
			}
		}
	}
	if server != "" {
		args = append(args, "--audio-server", server)
	}
	return args
}
