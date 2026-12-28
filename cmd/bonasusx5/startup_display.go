//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"errors"
	"flag"
	"os"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
)

func playWindowConfig(f *flag.FlagSet, c *assets.Catalog, profile string, cfg window.Config) (window.Config, error) {
	if err := bindProfileAdapter(c, os.Stderr); err != nil {
		return cfg, err
	}
	fullscreen, err := c.InitialFullscreen()
	if err != nil {
		return cfg, err
	}
	cfg.Fullscreen = fullscreen
	cfg.Resizable = true
	var explicitWidth, explicitHeight bool
	f.Visit(func(v *flag.Flag) {
		switch v.Name {
		case "width":
			explicitWidth = true
		case "height":
			explicitHeight = true
		}
	})
	if explicitWidth && explicitHeight {
		cfg.ViewportWidth, cfg.ViewportHeight = cfg.Width, cfg.Height
		return cfg, nil
	}
	output, e := window.PrimaryOutput()
	if e != nil {
		return cfg, e
	}
	var saved window.Mode
	dw, dh := c.DebugResolution()
	debug := window.Mode{Width: int(dw), Height: int(dh)}
	if profile != "" {
		file, e := os.Open(profile)
		if e != nil {
			return cfg, e
		}
		w, h, e := session.ProfileDisplaySize(file)
		if e = errors.Join(e, file.Close()); e != nil {
			return cfg, e
		}
		saved = window.Mode{Width: int(w), Height: int(h)}
	}
	chosen, e := output.InitialMode(saved, debug)
	if e != nil {
		return cfg, e
	}
	vpWidth, vpHeight := chosen.Width, chosen.Height
	if explicitWidth {
		vpWidth = cfg.Width
	}
	if explicitHeight {
		vpHeight = cfg.Height
	}
	cfg.ViewportWidth, cfg.ViewportHeight = vpWidth, vpHeight
	fit := window.FitWindowedSize(window.Mode{Width: vpWidth, Height: vpHeight}, output.UsableBounds(), [4]int{})
	cfg.Width, cfg.Height = fit.Width, fit.Height
	return cfg, nil
}
