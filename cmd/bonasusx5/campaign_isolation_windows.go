//go:build bts319 && x5modules && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"bonasusx5/internal/platform"
)

type campaignView struct {
	BTS   string
	Mod   string
	Paths map[string]string
}

const profileEnv = "X5_CAMPAIGN_PROFILE"
const viewEnv = "X5_CAMPAIGN_VIEW"

func campaignDirectory(dir string) (string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("campaign path is not a directory: %q", dir)
	}
	return filepath.Abs(dir)
}

func campaignDataRoot(dir string) string {
	if profile := os.Getenv(profileEnv); profile != "" && dir == os.Getenv("X5_CAMPAIGN_DIR") {
		return profile
	}
	return dir
}

func (data *campaignData) windowsView(bts, mod string) (*campaignView, error) {
	view := &campaignView{BTS: bts, Mod: mod, Paths: make(map[string]string)}
	for _, path := range data.bindings {
		view.Paths[path.target] = path.source
	}
	if data.defaults != "" {
		name := mod + ".ini"
		path := filepath.Join(data.defaults, name)
		if err := existingCampaignFile(path); err == nil {
			view.Paths[filepath.Join(bts, "Mods", mod, name)] = path
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	return view, nil
}

func pinCampaignInput(path string, snapshot []byte) (*os.File, error) {
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	_, err = out.Write(snapshot)
	if err = errors.Join(err, out.Close()); err != nil {
		return nil, err
	}
	f, err := platform.OpenImage(path)
	if err != nil {
		return nil, err
	}
	hash := sha256.New()
	want := sha256.Sum256(snapshot)
	n, err := io.Copy(hash, io.LimitReader(f, int64(len(snapshot))+1))
	if err != nil || n != int64(len(snapshot)) || !bytes.Equal(hash.Sum(nil), want[:]) {
		return nil, errors.Join(errors.New("campaign input changed while staging"), err, f.Close())
	}
	return f, nil
}

func (w campaignWorkspace) renderCache() (app, spatial string, err error) {
	base := os.Getenv("X5_CAMPAIGN_RENDER_CACHE")
	if !w.graphical || base == "" {
		return filepath.Join(w.home, "AppData", "Roaming"), "", nil
	}
	if !filepath.IsAbs(base) {
		return "", "", errors.New("X5_CAMPAIGN_RENDER_CACHE requires an absolute directory")
	}
	key := sha256.Sum256([]byte(filepath.Join(w.bts, "Mods", w.mod)))
	root := filepath.Join(base, fmt.Sprintf("%x", key))
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", "", err
	}
	if info, err := os.Lstat(root); err != nil || !info.IsDir() {
		return "", "", errors.Join(errors.New("invalid campaign render cache directory"), err)
	}
	app = filepath.Join(root, "Roaming")
	if err := platform.MakePrivateDirectory(app); err != nil {
		return "", "", err
	}
	if info, err := os.Lstat(app); err != nil || !info.IsDir() {
		return "", "", errors.Join(errors.New("invalid campaign renderer application directory"), err)
	}
	f, err := os.Open(app)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	if !platform.PrivateFile(f) {
		return "", "", errors.New("campaign renderer application directory must be private")
	}
	if os.Getenv("X5_SPATIAL_CACHE") != "" {
		spatial = filepath.Join(root, "Spatial")
	}
	return app, spatial, nil
}

func (w campaignWorkspace) run(argv, env []string, snapshot []byte, out io.Writer) error {
	view, err := w.data.windowsView(w.bts, w.mod)
	if err != nil {
		return err
	}
	layout, err := json.Marshal(view)
	if err != nil {
		return err
	}
	if w.input != "" {
		f, err := pinCampaignInput(w.input, snapshot)
		if err != nil {
			return err
		}
		defer os.Remove(w.input)
		defer f.Close()
	}
	cwd := filepath.Join(w.home, "Beyond the Sword")
	if err := os.Mkdir(cwd, 0700); err != nil {
		return err
	}
	app, spatial, err := w.renderCache()
	if err != nil {
		return err
	}
	local := filepath.Join(w.home, "AppData", "Local")
	for _, path := range []string{app, local} {
		if err := os.MkdirAll(path, 0700); err != nil {
			return err
		}
	}
	env = append(env, profileEnv+"="+w.profile, viewEnv+"="+string(layout),
		"USERPROFILE="+w.home, "APPDATA="+app, "LOCALAPPDATA="+local, "TMP="+w.dir, "TEMP="+w.dir,
		"X5_SCRIPT_CACHE="+filepath.Join(local, "Python"), "X5_SPATIAL_CACHE="+spatial)
	if w.graphical {

		return platform.RunPlayer(w.exe, cwd, argv, env, out)
	}
	cmd := exec.Command(w.exe, argv...)
	cmd.Dir, cmd.Stdout, cmd.Stderr, cmd.Env = cwd, out, os.Stderr, env
	return cmd.Run()
}

func checkCampaignMounts(root, mod, dir string) error {
	if dir != os.Getenv("X5_CAMPAIGN_DIR") || !filepath.IsAbs(dir) {
		return errors.New("invalid campaign process environment")
	}
	var view campaignView
	if err := json.Unmarshal([]byte(os.Getenv(viewEnv)), &view); err != nil {
		return err
	}
	bts, err := os.Stat(filepath.Join(root, "Beyond the Sword"))
	if err != nil {
		return err
	}
	mapped, err := os.Stat(view.BTS)
	if err != nil || !bts.IsDir() || !os.SameFile(bts, mapped) || !strings.EqualFold(mod, view.Mod) {
		return errors.New("campaign directory bindings belong to a different mod")
	}
	cwd, err := os.Stat(".")
	if err != nil {
		return err
	}
	home, err := os.Stat(filepath.Join(dir, "home", "Beyond the Sword"))
	if err != nil || !os.SameFile(cwd, home) {
		return errors.New("missing private campaign working directory")
	}
	profile := campaignDataRoot(dir)
	for _, name := range append([]string{"local", "Documents"}, campaignWritable[:]...) {
		target := filepath.Join(profile, name)
		if profile != dir && view.Paths[filepath.Join(dir, name)] != target {
			return fmt.Errorf("missing campaign data binding for %s", name)
		}
		st, err := os.Lstat(target)
		if err != nil || !st.IsDir() {
			return fmt.Errorf("invalid campaign data directory %s", target)
		}
	}
	for _, name := range campaignWritable {
		installed := filepath.Join(view.BTS, "Mods", view.Mod, name)
		target := filepath.Join(profile, name)
		if view.Paths[installed] != target {
			return fmt.Errorf("missing private binding for %s", name)
		}
		if src, err := os.Stat(installed); err == nil {
			dst, err := os.Stat(target)
			if err != nil || os.SameFile(src, dst) {
				return fmt.Errorf("mod data shares the installation directory %s", name)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
