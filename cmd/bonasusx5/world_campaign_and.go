//go:build bts319 && x5modules && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/xmlhost"
)

func init() {
	if os.Getenv("X5_CAMPAIGN_DIR") == "" {
		return
	}
	newPlayProgress = func(target int) playProgress { return &campaignProgress{out: os.Stderr, target: target} }
	configurePlayPort = func(c *assets.Catalog, conf *session.Profile) error {
		dir := os.Getenv("X5_CAMPAIGN_DIR")
		if dir == "" {
			return errors.New("graphical campaign must start in a private directory")
		}
		if err := checkCampaignMounts(c.InstallationDirectory(), c.ModName(), dir); err != nil {
			return err
		}
		selected, err := gamecore.Resolve(c)
		if err != nil {
			return err
		}

		if selected.Authored() {
			conf.LocalCampaign = &selected
		} else if _, tagged := gamecore.TaggedSetupImage(selected.Rules); tagged {
			conf.CampaignCache = filepath.Join(dir, "Cache")
		}
		conf.CodePage = xmlhost.Windows1252
		return nil
	}
	preparePortLoad = func(c *assets.Catalog, e *save.Envelope) (worldLoad, error) {
		h, err := save.ReadTaggedInitHeader(e.InitCore)
		if err != nil {
			return worldLoad{}, err
		}
		setup, err := inspectTaggedSetup(c, e, h)
		if err != nil {
			return worldLoad{}, err
		}
		return worldLoad{script: setup.MapScript, flags: setup.GameOptions, restore: func(rt *script.Runtime, p gamecore.Provider, enter func(session.ResumedGame) error) error {
			fmt.Fprintf(os.Stderr, "Graphical campaign provider=%s revision=%d turn=%d\n", p.ImageSHA256, setup.Revision, setup.GameTurn)
			return resumeCampaign(rt, p, c, e, setup, "", os.Stderr, enter)
		}}, nil
	}
}
