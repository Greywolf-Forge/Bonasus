//go:build bts319 && x5modules && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"bonasusx5/internal/playerupdate"
	"bonasusx5/internal/portable/layout"
)

func init() {
	checkCampaignHost = func() error {
		_, err := exec.LookPath("bwrap")
		return err
	}
}

func campaignDirectory(dir string) (string, error) { return filepath.EvalSymlinks(dir) }

func campaignDataRoot(dir string) string { return dir }

func (data *campaignData) linuxMounts(installed string) []string {
	var args []string
	if data.defaults != "" {
		args = append(args, "--overlay-src", installed, "--overlay-src", data.defaults, "--ro-overlay", installed)
	}
	for _, binding := range data.bindings {
		args = append(args, "--bind", binding.source, binding.target)
	}
	return args
}

func campaignRenderCache(base, bts, mod, home string) ([]string, error) {
	if base == "" {
		return nil, nil
	}
	if !filepath.IsAbs(base) {
		return nil, errors.New("X5_CAMPAIGN_RENDER_CACHE requires an absolute directory")
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(filepath.Join(bts, "Mods", mod))))
	root := filepath.Join(base, key)
	local := filepath.Join(home, ".local/share/godot/app_userdata/BonasusX5")
	var mounts []string
	for _, path := range []string{root, filepath.Join(root, "shader_cache"), filepath.Join(root, "vulkan")} {
		if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("invalid campaign render cache directory %q", path)
		}
		if path != root {
			mounts = append(mounts, "--bind", path, filepath.Join(local, filepath.Base(path)))
		}
	}
	return mounts, nil
}

func campaignRuntimeMount(exe string) []string {

	dir := filepath.Dir(exe)
	if !strings.HasPrefix(dir, "/dev/shm/") {
		return nil
	}
	return []string{"--ro-bind", dir, dir}
}

func campaignCoreMount(home string) []string {
	if !filepath.IsAbs(home) || filepath.Base(home) != "GameCores" {
		return nil
	}
	if err := os.MkdirAll(home, 0700); err != nil {
		return nil
	}
	info, err := os.Lstat(home)
	if err != nil || !info.IsDir() {
		return nil
	}
	path, err := filepath.EvalSymlinks(home)
	if err != nil || filepath.Base(path) != "GameCores" {
		return nil
	}
	return []string{"--bind", path, path}
}

func campaignUpdateMount(exe string) []string {
	base := filepath.Dir(exe)
	dir := playerupdate.Directory(base)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || !filepath.IsAbs(base) {
		return nil
	}
	if bound, err := layout.Open(base); err != nil || bound == nil {
		return nil
	}
	return []string{"--bind", dir, dir}
}

func (w campaignWorkspace) run(argv, env []string, snapshot []byte, out io.Writer) error {
	dir, home, bts, mod, exe, input, graphical := w.dir, w.home, w.bts, w.mod, w.exe, w.input, w.graphical
	args := []string{"--die-with-parent", "--ro-bind", "/", "/", "--bind", dir, dir, "--dev", "/dev", "--proc", "/proc"}
	args = append(args, campaignRuntimeMount(exe)...)
	if graphical {
		cache, err := campaignRenderCache(os.Getenv("X5_CAMPAIGN_RENDER_CACHE"), bts, mod, home)
		if err != nil {
			return err
		}
		args = append(args, cache...)
		args = append(args, campaignCoreMount(os.Getenv("X5_GAMECORE_HOME"))...)
		args = append(args, campaignUpdateMount(exe)...)

		devices, err := filepath.Glob("/dev/nvidia[0-9]*")
		if err != nil {
			return err
		}
		for _, path := range append(devices, "/dev/dri", "/dev/nvidiactl", "/dev/nvidia-uvm", "/dev/nvidia-modeset") {
			args = append(args, "--dev-bind-try", path, path)
		}
	}
	args = append(args, w.data.linuxMounts(filepath.Join(bts, "Mods", mod))...)
	if input != "" {
		args = append(args, "--tmpfs", filepath.Dir(input), "--perms", "0400", "--ro-bind-data", "0", input)
	}
	args = append(args, "--chdir", bts, "--", exe)
	cmd := exec.Command("bwrap", append(args, argv...)...)
	if input != "" {
		cmd.Stdin = bytes.NewReader(snapshot)
	}
	cmd.Stdout, cmd.Stderr, cmd.Env = out, os.Stderr, env

	spatial := ""
	if graphical && os.Getenv("X5_CAMPAIGN_RENDER_CACHE") != "" && os.Getenv("X5_SPATIAL_CACHE") != "" {
		spatial = filepath.Join(home, ".local/share/godot/app_userdata/BonasusX5/shader_cache/silvestrisx2")
	}
	cmd.Env = append(cmd.Env, "X5_SPATIAL_CACHE="+spatial)
	return cmd.Run()
}

func checkCampaignMounts(root, mod, dir string) error {
	if dir != os.Getenv("X5_CAMPAIGN_DIR") {
		return errors.New("invalid campaign process environment")
	}
	bts, err := os.Stat(filepath.Join(root, "Beyond the Sword"))
	if err != nil {
		return err
	}
	cwd, err := os.Stat(".")
	if err != nil || !os.SameFile(cwd, bts) {
		return errors.New("campaign working directory does not match BTS")
	}
	for _, name := range campaignWritable {
		private, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		mounted, err := os.Stat(filepath.Join("Mods", mod, name))
		if err != nil {
			return err
		}
		if !private.IsDir() || !os.SameFile(private, mounted) {
			return fmt.Errorf("missing private mount for %s", name)
		}
	}
	return nil
}
