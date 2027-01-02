// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"bonasusx5/internal/hostenv"
	"bonasusx5/internal/platform"
	"bonasusx5/internal/playerdata"
	"bonasusx5/internal/playerupdate"
	"bonasusx5/internal/portable"
)

var version string

func main() {
	if err := launch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		for _, arg := range os.Args[1:] {
			if arg == "--check" || arg == "--notices" || arg == "--version" || arg == "-v" || arg == "--diagnostics" {
				os.Exit(1)
			}
		}
		msg, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(err.Error(), "\x00", ""))
		title, _ := syscall.UTF16PtrFromString("Bonasus")
		syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x10)
		os.Exit(1)
	}
}

func hostEnv(env []string) []string {
	var clean []string
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		key = strings.ToUpper(key)
		if strings.HasPrefix(key, "X5_") || strings.HasPrefix(key, "BONASUS_") ||
			strings.HasPrefix(key, "BONASUSX5_") || strings.HasPrefix(key, "PYTHON") {
			continue
		}
		clean = append(clean, entry)
	}
	return clean
}

func launch(args []string) error {
	label := version
	if label == "" {
		label = "devel"
	}
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-v") {
		fmt.Fprintln(os.Stdout, "Bonasus", label)
		return nil
	}
	if slices.Contains(args, "--diagnostics") {
		return portable.Diagnostics(args, os.Stdout, label)
	}
	if len(image) > 0 && len(args) == 2 && args[0] == "--notices" {
		return portable.ExportNotices(image, args[1])
	}
	game, err := portable.DropArguments(args)
	if err != nil {
		return err
	}
	offline := game[0] == "--offline"
	if offline {
		game = game[1:]
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	bts := filepath.Join(dir, "Civ4BeyondSword.exe")
	if f, err := os.Stat(bts); err != nil || !f.Mode().IsRegular() {
		return fmt.Errorf("Extract the entire Bonasus ZIP next to Civ4BeyondSword.exe in Beyond the Sword.")
	}
	data, err := playerdata.Current()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(data.Logs(), 0700); err != nil {
		return err
	}
	log, err := os.CreateTemp(data.Logs(), "Bonasus-*.log")
	if err != nil {
		return err
	}
	defer log.Close()

	var out io.Writer = log
	if game[0] == "--check" {
		if _, e := os.Stdout.Stat(); e == nil {
			out = io.MultiWriter(log, os.Stdout)
		}
	}
	fmt.Fprintln(out, "Bonasus", version)
	start := func(runtimeDir string) error {
		hostArgs := append([]string{"play-installed"}, game...)
		env := append(hostEnv(os.Environ()), hostenv.PackageVersion+"="+version)
		if offline {
			env = append(env, hostenv.OfflineKey+"=1")
		}
		return platform.RunPlayer(filepath.Join(runtimeDir, "Bonasus.exe"), runtimeDir, hostArgs, env, out)
	}
	if len(image) == 0 {
		err = start(filepath.Join(dir, playerdata.RuntimeDirectory))
	} else {
		err = portable.WithRuntime(image, exe, data.Local, func(dir string) error {
			if game[0] == "--check" || offline {
				return start(dir)
			}
			return playerupdate.Run(context.Background(), dir, exe, version, func() error { return start(dir) })
		})
	}
	if err != nil {
		return fmt.Errorf("Bonasus could not finish normally (%w).\n\nLog file\n%s", err, log.Name())
	}
	return nil
}
