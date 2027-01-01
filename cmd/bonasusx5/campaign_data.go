//go:build bts319 && x5modules && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/atomicfile"
	"bonasusx5/internal/configfile"
	"bonasusx5/internal/userprofile"
)

func campaignDataDirectory(base, mod, rules string) (string, error) {
	if base == "" {
		return "", nil
	}
	if !filepath.IsAbs(base) || !filepath.IsLocal(mod) || filepath.Base(mod) != mod ||
		mod == "." || strings.ContainsAny(mod, "\\\r\n") || len(rules) != 64 ||
		strings.Trim(rules, "0123456789abcdef") != "" {
		return "", errors.New("invalid private campaign profile")
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		return "", err
	}
	for _, name := range []string{mod, rules} {
		base = filepath.Join(base, name)
		if err := ensureCampaignDir(base); err != nil {
			return "", err
		}
	}
	return base, nil
}

func ensureCampaignDir(dir string) error {
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("private campaign path %q is not a directory", dir)
	}
	return nil
}

func seedCampaignSettings(source, dest string) error {
	if _, err := os.Lstat(dest); err == nil {
		return ensureCampaignDir(dest)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	st, err := os.Lstat(source)
	if errors.Is(err, os.ErrNotExist) {
		return ensureCampaignDir(dest)
	}
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("invalid settings directory %q", source)
	}
	in, err := os.OpenRoot(source)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".settings-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := fs.WalkDir(in.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && !entry.Type().IsRegular() {
			return fmt.Errorf("unsupported settings file %q", name)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := os.CopyFS(tmp, in.FS()); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

func seedCampaignINI(path string, initial []byte, defaults []campaignDefault) error {
	if err := seedCampaignFile(path, initial); err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()

	name := filepath.Base(path)
	if err := configfile.SeedProfileValues(root, name, "GAME", []string{"Era", "MainMenuMods"}, []string{assets.DefaultStartEra, ""}); err != nil {
		return err
	}
	if err := configfile.SeedProfileInts(root, name, "DEBUG", []string{"ScreenWidth", "ScreenHeight"}, []int32{0, 0}); err != nil || len(defaults) == 0 {
		return err
	}
	keys, values := make([]string, len(defaults)), make([]int32, len(defaults))
	for i, setting := range defaults {
		keys[i], values[i] = setting.key, setting.value
	}
	return configfile.SeedProfileInts(root, filepath.Base(path), "CONFIG", keys, values)
}

func seedCampaignFile(path string, initial []byte) error {
	if err := existingCampaignFile(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	name := filepath.Base(path)
	return atomicfile.Stage(root, name, func(f *os.File) error {
		_, err := f.Write(initial)
		return err
	}, func(tmp string) error { return root.Link(tmp, name) })
}

func importCampaignSave(path string, data []byte) error {
	if err := seedCampaignFile(path, data); err != nil {
		return err
	}
	current, _, err := snapshotSave(path, 256<<20)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, current) {
		return fmt.Errorf("a different save already exists at %q: %w", path, os.ErrExist)
	}
	return nil
}

func existingCampaignFile(path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("invalid campaign file %q", path)
	}
	return nil
}

func seedCampaignProfile(seed, path string) error {
	if err := existingCampaignFile(path); errors.Is(err, os.ErrNotExist) {
		return userprofile.SeedIsolated(seed, path)
	} else {
		return err
	}
}

type campaignBinding struct {
	source, target string
}

type campaignData struct {
	defaults string
	bindings []campaignBinding
}

func campaignModDefaults(installed, dir, mod string) (string, error) {
	def := filepath.Join(dir, "ModDefaults")
	if err := os.Mkdir(def, 0700); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(installed)
	if err != nil {
		return "", err
	}
	hasINI, overlay := false, false
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), mod+".ini") {
			hasINI = true
		}
	}
	if !hasINI {
		defaults := "[CONFIG]\r\nModularLoading = 0\r\nSkipMainMenu = 0\r\nNoCustomArt = 0\r\n" +
			"NoCustomAssets = 0\r\nNoCustomScenario = 0\r\nNoTeams = 0\r\nForceGameOptions = 0\r\n" +
			"ForceStandardEra = 0\r\nForceScenario = 0\r\nSinglePlayerOnly = 0\r\nAllowPublicMaps = 1\r\n" +
			"ImageFile = 0\r\nName = " + mod + "\r\nDescription = Generic Mod\r\n"
		if err := os.WriteFile(filepath.Join(def, mod+".ini"), []byte(defaults), 0600); err != nil {
			return "", err
		}
		overlay = true
	}
	for _, name := range campaignWritable {
		st, err := os.Lstat(filepath.Join(installed, name))
		if errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(filepath.Join(def, name), 0700); err != nil {
				return "", err
			}
			overlay = true
		} else if err != nil {
			return "", err
		} else if !st.IsDir() {
			return "", fmt.Errorf("invalid mod directory %q", name)
		}
	}
	if overlay {
		return def, nil
	}
	return "", nil
}

func campaignDataMounts(installed, mod, dir, profile string) (*campaignData, error) {
	defaults, err := campaignModDefaults(installed, dir, mod)
	if err != nil {
		return nil, err
	}
	data := &campaignData{defaults: defaults}
	if profile == "" {
		profile = dir
	}

	for _, name := range append([]string{"local", "Documents"}, campaignWritable[:]...) {
		source := filepath.Join(profile, name)
		if name == "UserSettings" && profile != dir {
			err = seedCampaignSettings(filepath.Join(installed, name), source)
		} else {
			err = ensureCampaignDir(source)
		}
		if err != nil {
			return nil, err
		}
		if profile != dir {
			data.bindings = append(data.bindings, campaignBinding{source, filepath.Join(dir, name)})
		}
		if slices.Contains(campaignWritable[:], name) {
			data.bindings = append(data.bindings, campaignBinding{source, filepath.Join(installed, name)})
		}
	}
	return data, nil
}
