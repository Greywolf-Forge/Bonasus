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
	"runtime"
	"slices"
	"strings"
	"syscall"

	"bonasusx5/internal/playerupdate"
	"bonasusx5/internal/portable/layout"
)

func campaignDirectory(dir string) (string, error) { return filepath.EvalSymlinks(dir) }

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

func (w campaignWorkspace) namespace() ([]string, error) {
	args := []string{"--die-with-parent", "--ro-bind", "/", "/", "--bind", w.dir, w.dir, "--dev", "/dev", "--proc", "/proc"}
	args = append(args, campaignRuntimeMount(w.exe)...)
	if w.graphical {
		cache, err := campaignRenderCache(os.Getenv("X5_CAMPAIGN_RENDER_CACHE"), w.bts, w.mod, w.home)
		if err != nil {
			return nil, err
		}
		args = append(args, cache...)
		args = append(args, campaignCoreMount(os.Getenv("X5_GAMECORE_HOME"))...)
		args = append(args, campaignUpdateMount(w.exe)...)

		devices, err := filepath.Glob("/dev/nvidia[0-9]*")
		if err != nil {
			return nil, err
		}
		for _, path := range append(devices, "/dev/dri", "/dev/nvidiactl", "/dev/nvidia-uvm", "/dev/nvidia-modeset") {
			args = append(args, "--dev-bind-try", path, path)
		}
	}
	return append(args, w.data.linuxMounts(filepath.Join(w.bts, "Mods", w.mod))...), nil
}

var errNamespaceDenied = errors.New("user namespace denied")

func namespaceDenied(message string) bool {
	for _, step := range []string{"setting up uid map", "setting up gid map", "Creating new namespace failed"} {
		if message == "bwrap: "+step+": Permission denied" || message == "bwrap: "+step+": Operation not permitted" {
			return true
		}
	}
	return false
}

func checkNamespace(args, env []string) (string, error) {
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		return "", err
	}
	if bwrap, err = filepath.Abs(bwrap); err != nil {
		return "", err
	}
	args = append(slices.Clone(args), campaignRuntimeMount(bwrap)...)
	cmd := exec.Command(bwrap, append(args, "--", bwrap, "--version")...)
	cmd.Env = append(slices.Clone(env), "LC_ALL=C")
	if text, err := cmd.CombinedOutput(); err != nil {
		message := strings.TrimSpace(string(text))
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 && namespaceDenied(message) {
			return "", fmt.Errorf("%w: %s", errNamespaceDenied, message)
		}
		return "", fmt.Errorf("%w: %s", err, message)
	}
	return bwrap, nil
}

func (w campaignWorkspace) run(argv, env []string, snapshot []byte, out io.Writer) error {
	return w.runLinux(argv, env, snapshot, out, confirmUnisolatedMod)
}

func (w campaignWorkspace) runLinux(argv, env []string, snapshot []byte, out io.Writer, confirm func(string) (bool, error)) error {
	args, err := w.namespace()
	if err != nil {
		return err
	}
	bwrap, err := checkNamespace(args, env)
	if err != nil {
		if !errors.Is(err, errNamespaceDenied) || !w.graphical || confirm == nil {
			return fmt.Errorf("cannot isolate %q: %w", w.mod, err)
		}
		fmt.Fprintf(os.Stderr, "Cannot isolate %q (%v). Native mod code would have access to your files.\n", w.mod, err)
		accepted, err := confirm(w.mod)
		if err != nil {
			return fmt.Errorf("cannot confirm mod launch: %w", err)
		}
		if !accepted {
			return errCampaignCanceled
		}
		fmt.Fprintf(os.Stderr, "Player approved %q without a mount namespace for this launch. Settings and logs use private paths.\n", w.mod)
		return w.runView(argv, env, snapshot, out)
	}
	if w.input != "" {
		args = append(args, "--tmpfs", filepath.Dir(w.input), "--perms", "0400", "--ro-bind-data", "0", w.input)
	}
	args = append(args, "--chdir", w.bts, "--", w.exe)
	cmd := exec.Command(bwrap, append(args, argv...)...)
	if w.input != "" {
		cmd.Stdin = bytes.NewReader(snapshot)
	}
	cmd.Stdout, cmd.Stderr, cmd.Env = out, os.Stderr, env

	cmd.Env = append(cmd.Env, "X5_SPATIAL_CACHE="+w.spatialCache())
	return cmd.Run()
}

func (w campaignWorkspace) spatialCache() string {
	if !w.graphical || os.Getenv("X5_CAMPAIGN_RENDER_CACHE") == "" || os.Getenv("X5_SPATIAL_CACHE") == "" {
		return ""
	}
	return filepath.Join(w.home, ".local/share/godot/app_userdata/BonasusX5/shader_cache/silvestrisx2")
}

func (w campaignWorkspace) runView(argv, env []string, snapshot []byte, out io.Writer) error {
	view, err := w.data.view(w.bts, w.mod)
	if err != nil {
		return err
	}

	if err := view.alias(filepath.Join(w.root, "Beyond the Sword")); err != nil {
		return err
	}
	layout, err := json.Marshal(view)
	if err != nil {
		return err
	}
	if w.input != "" {
		if err := writeCampaignInput(w.input, snapshot); err != nil {
			return err
		}
		defer os.Remove(w.input)
	}
	cwd := filepath.Join(w.home, "Beyond the Sword")
	if err := os.Mkdir(cwd, 0700); err != nil {
		return err
	}
	if w.graphical {
		cache, err := campaignRenderCache(os.Getenv("X5_CAMPAIGN_RENDER_CACHE"), w.bts, w.mod, w.home)
		if err != nil {
			return err
		}
		for mount := range slices.Chunk(cache, 3) {
			source, target := mount[1], mount[2]
			if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
				return err
			}
			if err := os.Symlink(source, target); err != nil {
				return err
			}
		}
	}
	cmd := exec.Command(w.exe, argv...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = cwd, out, os.Stderr
	cmd.Env = append(env, profileEnv+"="+w.profile, viewEnv+"="+string(layout),
		"X5_SCRIPT_CACHE="+filepath.Join(w.home, ".cache/scripts"), "X5_SPATIAL_CACHE="+w.spatialCache())

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	return cmd.Run()
}

func writeCampaignInput(path string, snapshot []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0400)
	if err != nil {
		return err
	}
	_, err = f.Write(snapshot)
	return errors.Join(err, f.Close())
}

func checkCampaignMounts(root, mod, dir string) error {
	if os.Getenv(viewEnv) != "" {
		return checkCampaignView(root, mod, dir)
	}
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
