//go:build bts319 && (libgodot || x5modules) && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"flag"
	"strconv"
)

type frameControls struct {
	samples                            int
	palettes, readyUnitDraw, exitAfter bool
}

func bindFrameControls(f *flag.FlagSet, count int, help string) *frameControls {
	c := new(frameControls)
	f.IntVar(&c.samples, "frame-samples", count, help)
	f.BoolVar(&c.palettes, "frame-unit-palettes", false, "copy bounded successful RAW palette uploads into the frame profile")
	f.BoolVar(&c.readyUnitDraw, "frame-ready-unit-draw", false, "require three warm advancing complete RAW Unit draws before the frame-ready marker")
	f.BoolVar(&c.exitAfter, "exit-after-frame-profile", false, "close the world after the requested sample")
	return c
}

func (c *frameControls) campaign(fps bool) error {
	switch {
	case c.samples < 0:
		return errors.New("negative campaign frame sample count")
	case c.samples == 0 && fps:
		c.samples = 145
	case c.samples == 0 && (c.palettes || c.readyUnitDraw || c.exitAfter):
		return errors.New("campaign frame options require --fps or --frame-samples")
	}
	return nil
}

func (c frameControls) appendArgs(args []string) []string {
	args = append(args, "--frame-samples="+strconv.Itoa(c.samples))
	if c.palettes {
		args = append(args, "--frame-unit-palettes")
	}
	if c.readyUnitDraw {
		args = append(args, "--frame-ready-unit-draw")
	}
	if c.exitAfter {
		args = append(args, "--exit-after-frame-profile")
	}
	return args
}
