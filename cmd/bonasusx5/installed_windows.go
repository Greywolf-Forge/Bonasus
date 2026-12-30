//go:build bts319 && libgodot && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/hostenv"
	"bonasusx5/internal/playerdata"
	"bonasusx5/internal/portable"
	"bonasusx5/internal/portable/layout"
)

func init() { installedRun = playInstalled }

func playInstalled(args []string, out io.Writer) error {
	game, err := portable.InstalledArguments(args)
	if err != nil {
		return err
	}
	if game[0] == "--offline" {
		game = game[1:]
		if err := os.Setenv(hostenv.OfflineKey, "1"); err != nil {
			return err
		}
	}
	host, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(host)
	bound, err := layout.Open(dir)
	if err != nil {
		return err
	}
	launcher := filepath.Join(filepath.Dir(dir), "Bonasus.exe")
	core := filepath.Join(dir, assets.PackagedGameCoreName)
	if bound != nil {
		launcher, core = bound.Launcher, bound.Stock()
	} else if !strings.EqualFold(filepath.Base(dir), playerdata.RuntimeDirectory) {
		return errors.New("missing portable runtime binding")
	}
	civ, err := assets.InstallationForHost(launcher)
	if err != nil {
		return err
	}
	if civ == "" {
		return errors.New("missing adjacent Beyond the Sword installation")
	}
	data, err := playerdata.Current()
	if err != nil {
		return err
	}
	for key, value := range map[string]string{
		"X5_GAMECORE_HOME":         filepath.Join(data.Local, "GameCores"),
		"X5_LIBGODOT":              filepath.Join(dir, "X5Godot.dll"),
		"X5_SPATIAL_CACHE":         filepath.Join(data.Local, "Cache", "Spatial"),
		"X5_SCRIPT_CACHE":          filepath.Join(data.Local, "Cache", "Python"),
		"X5_CAMPAIGN_RENDER_CACHE": filepath.Join(data.Local, "Cache", "Renderer"),
		"X5_CAMPAIGN_DATA_ROOT":    filepath.Join(data.Local, "Mods"),
	} {
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	if bound != nil {
		core, err = playerCore(civ, core, game[0] == "--check")
		if core == "" || err != nil {
			return err
		}
	}
	if err = os.Setenv("X5_GAMECORE", core); err != nil {
		return err
	}
	if game[0] == "--check" {
		check := []string{"--civ4", civ, "--gamecore", core}
		if _, err = os.Stat(data.Personal); err == nil {
			check = append(check, "--personal-dir", data.Personal, "--documents-dir", data.Documents)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return checkInstallation(append(check, game[1:]...), out)
	}
	play := []string{
		"--civ4", civ, "--gamecore", core,
		"--local-data-dir", data.Local, "--personal-dir", data.Personal, "--documents-dir", data.Documents,
		"--saves-dir", data.Saves(), "--replays-dir", data.Replays(), "--ini", data.Ini(),
		"--presentation-diagnostics-dir", data.Logs(), "--audio-server", "default",
	}
	play = append(play, game...)
	return firstPlay(civ, core, data.Prepare, play, out)
}
