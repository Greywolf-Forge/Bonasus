//go:build !libgodot || !linux || !amd64 || !cgo

package main

import (
	"bonasusx5/internal/assets"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/window"
	"errors"
	"io"
	"time"
)

func runWindow(_ []string, _ io.Writer) error {
	return errors.New("window-probe requires tools/x5-window and the libgodot build tag")
}

func runOnDisplay(enabled bool, _ *assets.Catalog, _ string, _ time.Duration, _ func() *gfc.Frame, _ *gfc.Interaction, run func(*window.Display) error) (*window.SceneReport, error) {
	if enabled {
		return nil, errors.New("the requested presentation backend requires the libgodot build tag")
	}
	return nil, run(nil)
}
