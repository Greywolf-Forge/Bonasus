//go:build bts319 && (libgodot || x5modules) && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"flag"
	"path/filepath"
	"strconv"

	"bonasusx5/internal/presentationdiag"
)

func bindPlayerAudio(f *flag.FlagSet) (server *string, observeUnitSound *bool) {
	server = f.String("audio-server", "", "audio output address (Windows: default)")
	observeUnitSound = f.Bool("observe-unit-sound", false, "write bounded Unit SOUND evidence to stderr after audio shutdown")
	return
}

func bindPlayerFailurePolicy(f *flag.FlagSet) *string {
	return f.String("failure-policy", presentationdiag.Strict.String(), "presentation admission: strict parity or qualified degrade")
}

func appendPlayerOverrides(args []string, f *flag.FlagSet) []string {
	f.Visit(func(option *flag.Flag) {
		switch option.Name {
		case "audio-server", "observe-unit-sound", "renderer", "language", "failure-policy":
			args = append(args, "--"+option.Name+"="+option.Value.String())
		}
	})
	return args
}

func checkCampaignFailurePolicy(f *flag.FlagSet, graphical bool) error {
	if !flagSetExplicitly(f, "failure-policy") {
		return nil
	}
	if !graphical {
		return errors.New("--failure-policy requires --window")
	}
	_, err := presentationdiag.ParsePolicy(f.Lookup("failure-policy").Value.String())
	return err
}

func selectCampaignRenderer(f *flag.FlagSet, window bool) error {
	if !window {
		if flagSetExplicitly(f, "renderer") {
			return errors.New("--renderer requires --window")
		}
		return nil
	}
	if !flagSetExplicitly(f, "renderer") {
		return f.Set("renderer", "vulkan")
	}
	switch f.Lookup("renderer").Value.String() {
	case "opengl", "vulkan":
		return nil
	}
	return errors.New("invalid --renderer: expected opengl or vulkan")
}

type campaignStart struct {
	mod, scenario, script, setup string
	slot                         int
}

func (s *campaignStart) bind(f *flag.FlagSet) {
	f.StringVar(&s.mod, "start-mod", "", "start a new game with this installed mod")
	f.StringVar(&s.scenario, "scenario", "", "WorldBuilder scenario")
	f.IntVar(&s.slot, "scenario-slot", -1, "playable scenario slot")
	f.StringVar(&s.script, "map", "", "installed map script")
	f.StringVar(&s.setup, "setup", "", "game setup file")
}

func (s campaignStart) validate(window, menu bool, menuMod, file string) error {
	if s.mod == "" {
		if s.scenario != "" || s.script != "" || s.setup != "" || s.slot != -1 {
			return errors.New("new game settings require --start-mod")
		}
		return nil
	}
	if !window || menu || menuMod != "" || file != "" {
		return errors.New("--start-mod requires an interactive new game")
	}
	if s.scenario != "" {
		if s.script != "" || s.slot < -1 {
			return errors.New("invalid WorldBuilder map or player selection")
		}
	} else if s.slot != -1 || s.script == "" || s.setup == "" {
		return errors.New("new game requires --scenario or both --map and --setup")
	}
	return nil
}

func (s *campaignStart) resolve() error {
	for _, file := range []*string{&s.scenario, &s.setup} {
		if *file != "" {
			path, err := filepath.Abs(*file)
			if err != nil {
				return err
			}
			*file = path
		}
	}
	return nil
}

func (s campaignStart) playArgs() []string {
	var args []string
	if s.scenario != "" {
		args = []string{"--scenario", s.scenario, "--scenario-slot", strconv.Itoa(s.slot)}
	} else {
		args = []string{"--map", s.script}
	}
	if s.setup != "" {
		args = append(args, "--setup", s.setup)
	}
	return args
}
