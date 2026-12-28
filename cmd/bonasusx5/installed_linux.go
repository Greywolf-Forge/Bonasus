//go:build bts319 && libgodot && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"bonasusx5/internal/portable"
	"errors"
	"io"
	"os"
)

func init() { installedRun = playInstalled }

func playInstalled(args []string, out io.Writer) error {
	if len(args) == 0 || (args[0] != "play" && args[0] != "check-installation") {
		return errors.New("invalid player command")
	}
	check := args[0] == "check-installation"
	path, err := playerCore(os.Getenv("X5_CIV4_ROOT"), os.Getenv("X5_GAMECORE"), check)
	if path == "" || err != nil {
		return err
	}
	if err = os.Setenv("X5_GAMECORE", path); err != nil {
		return err
	}
	if check {
		return checkInstallation(args[1:], out)
	}
	return firstPlay(os.Getenv("X5_CIV4_ROOT"), path, portable.PreparePlayer, args[1:], out)
}
