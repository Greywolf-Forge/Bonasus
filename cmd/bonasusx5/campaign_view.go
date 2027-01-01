//go:build bts319 && x5modules && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

type campaignView struct {
	BTS   string
	Mod   string
	Paths map[string]string
}

const profileEnv = "X5_CAMPAIGN_PROFILE"
const viewEnv = "X5_CAMPAIGN_VIEW"

func campaignDataRoot(dir string) string {
	if profile := os.Getenv(profileEnv); profile != "" && dir == os.Getenv("X5_CAMPAIGN_DIR") {
		return profile
	}
	return dir
}

func (data *campaignData) view(bts, mod string) (*campaignView, error) {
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

func (view *campaignView) alias(bts string) error {
	bts, err := filepath.Abs(bts)
	if err != nil || bts == view.BTS {
		return err
	}
	paths := maps.Clone(view.Paths)
	for path, target := range paths {
		if name, ok := strings.CutPrefix(path, view.BTS+string(filepath.Separator)); ok {
			view.Paths[filepath.Join(bts, name)] = target
		}
	}
	return nil
}

func checkCampaignView(root, mod, dir string) error {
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
