//go:build bts319 && x5modules && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"os"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/save"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/xmlhost"
)

func inspectCampaignStatistics(root, path string, c *assets.Catalog, env *save.Envelope) (*saveInitDisplay, error) {
	dir := os.Getenv("X5_CAMPAIGN_DIR")
	if err := checkCampaignMounts(root, c.ModName(), dir); err != nil {
		return nil, err
	}
	_, _, provider, err := gamecore.MountedFiles(c)
	if err != nil {
		return nil, err
	}
	if provider == "" || path != provider {
		return nil, errors.New("campaign verification requires the selected GameCore")
	}
	h, err := save.ReadTaggedInitHeader(env.InitCore)
	if err != nil {
		return nil, err
	}
	setup, err := inspectTaggedSetup(c, env, h)
	if err != nil {
		return nil, err
	}
	cache, err := os.MkdirTemp(dir, "verify-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(cache)
	profile := session.Profile{CodePage: xmlhost.Windows1252, CampaignCache: cache, PostMenu: true}
	_, err = script.WithApplication(provider, c, profile, func(rt *script.Runtime) error {
		return rt.BindSimulationTabs(&gfc.Owner{}, profile.StartupProfile)
	}, func(rt *script.Runtime, p gamecore.Provider, _ *gametext.Catalog) error {
		return rt.WithSavedMap(c, setup.MapScript, func() error {
			return readCampaignWorld(p, env, setup, os.Stderr)
		})
	})
	if err != nil {
		return nil, err
	}
	return &saveInitDisplay{MapScript: setup.MapScript, Turn: setup.GameTurn, Players: len(setup.Slots),
		Victories: setup.Victories, CustomMapOptions: setup.CustomMapOptions}, nil
}
