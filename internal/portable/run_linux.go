//go:build linux && amd64

// SPDX-License-Identifier: MIT

package portable

import (
	"archive/zip"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/hostenv"
	"bonasusx5/internal/playerupdate"
	"bonasusx5/internal/portable/layout"
)

func (o *options) resolve(host string) (err error) {
	if o.root == "" {
		o.root, err = assets.InstallationForHost(host)
		if err != nil {
			return err
		}
	}
	if o.root == "" {
		return errors.New("place the Bonasus executable next to Civ4BeyondSword.exe in the Beyond the Sword folder, or pass --civ4")
	}
	if o.root, err = filepath.Abs(o.root); err != nil {
		return err
	}
	if o.load != "" {
		o.load, err = filepath.Abs(o.load)
	}
	return err
}

func (p player) environment(dir, core, root, version string) []string {
	var env []string
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "X5_") && !strings.HasPrefix(v, "LD_LIBRARY_PATH=") &&
			!strings.HasPrefix(v, "PATH=") {
			env = append(env, v)
		}
	}
	env = append(env, hostenv.PackageVersion+"="+version,
		"X5_CIV4_ROOT="+root, "X5_GAMECORE="+core, "X5_LIBGODOT="+filepath.Join(dir, "libgodot.so"),
		"X5_GAMECORE_HOME="+filepath.Join(p.data, "GameCores"),
		"X5_CAMPAIGN_DATA_ROOT="+filepath.Join(p.data, "mods"),
		"X5_CAMPAIGN_RENDER_CACHE="+filepath.Join(p.cache, "renderer"),
		"X5_SPATIAL_CACHE="+filepath.Join(p.cache, "silvestrisx2"),
		"X5_SCRIPT_CACHE="+filepath.Join(p.cache, "scripts"),
		"LD_LIBRARY_PATH="+filepath.Join(dir, "lib")+":/run/opengl-driver/lib:/usr/lib/x86_64-linux-gnu:/lib/x86_64-linux-gnu:/usr/lib64:/lib64:/usr/lib:/lib",
		"PATH="+filepath.Join(dir, "bin")+":/usr/bin:/bin")
	if col := os.Getenv("X5_COLONIZATION_ROOT"); filepath.IsAbs(col) {
		env = append(env, "X5_COLONIZATION_ROOT="+col)
	}
	if os.Getenv("GOMAXPROCS") == "" {
		env = append(env, "GOMAXPROCS=4")
	}
	if os.Getenv("MIMALLOC_ALLOW_THP") == "" {
		env = append(env, "MIMALLOC_ALLOW_THP=0")
	}
	if os.Getenv("FONTCONFIG_FILE") == "" {
		env = append(env, "FONTCONFIG_FILE=/etc/fonts/fonts.conf")
	}
	if os.Getenv("XLOCALEDIR") == "" {
		env = append(env, "XLOCALEDIR="+filepath.Join(dir, "share/X11/locale"))
	}
	locales := filepath.Join(dir, "lib/locale")
	if path := os.Getenv("LOCPATH"); path != "" {
		locales = path + ":" + locales
	}
	env = append(env, "LOCPATH="+locales)
	return env
}

func (p player) start(ctx context.Context, runtimeDir, core, version string, o options) error {
	var err error
	dir := runtimeDir
	if !o.check {
		if dir, err = p.session(); err != nil {
			return err
		}
	}
	cmd := exec.CommandContext(ctx, filepath.Join(runtimeDir, "bonasus"), append([]string{"play-installed"}, p.arguments(o, dir)...)...)
	cmd.Dir, cmd.Env = dir, p.environment(runtimeDir, core, o.root, version)
	if o.offline {
		cmd.Env = append(cmd.Env, hostenv.OfflineKey+"=1")
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if !o.check {
		log, err := os.OpenFile(filepath.Join(dir, "game.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer log.Close()
		cmd.Stdout, cmd.Stderr = log, io.MultiWriter(os.Stderr, log)
		fmt.Fprintln(os.Stderr, "Game log:", log.Name())
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	return cmd.Run()
}

func Run(image, version string, args []string) (err error) {
	o, err := parse(args, os.Stdout)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	if o.diagnostics {
		return o.report(os.Stdout, version)
	}
	if o.version || o.check {
		fmt.Fprintln(os.Stdout, "Bonasus", version)
	}
	if o.version {
		return nil
	}
	if o.notices != "" {
		return ExportNotices(image, o.notices)
	}
	archive, err := zip.NewReader(strings.NewReader(image), int64(len(image)))
	if err != nil {
		return err
	}
	host, err := os.Executable()
	if err != nil {
		return err
	}
	if err = o.resolve(host); err != nil {
		return err
	}
	p, err := playerPaths()
	if err != nil {
		return err
	}
	var need uint64
	for _, f := range archive.File {
		need += f.UncompressedSize64 + 4096
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	dir, err := scratch(need)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	if err = unfold(archive, dir, false); err != nil {
		return err
	}
	if err = bindSystemABI(dir, "/lib64/ld-linux-x86-64.so.2"); err != nil {
		return err
	}
	bound, err := layout.Bind(dir, host)
	if err != nil {
		return err
	}
	start := func() error { return p.start(ctx, dir, bound.Stock(), version, o) }
	if o.check || o.offline {
		return start()
	}
	return playerupdate.Run(ctx, dir, host, version, start)
}
