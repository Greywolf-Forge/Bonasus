//go:build !bts319 || !libgodot || !linux || !amd64 || !cgo

package main

import (
	"errors"
	"io"
)

func runWorldView(_ []string, _ io.Writer) error {
	return errors.New("world-view requires both bts319 and libgodot")
}

func runPlay(_ []string, _ io.Writer) error {
	return errors.New("play requires both bts319 and libgodot")
}

func checkInstallation(_ []string, _ io.Writer) error {
	return errors.New("check-installation requires both bts319 and libgodot")
}

func runScenarioPreview(_ []string, _ io.Writer) error {
	return errors.New("inspect-scenario requires the window-enabled game host")
}

func runCustomPreview(_ []string, _ io.Writer) error {
	return errors.New("inspect-setup requires the window-enabled game host")
}
