//go:build bts319 && x5modules && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/save"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/xmlhost"
)

const campaignStatisticsName = "verified.json"

func verifyPrivateStatistics(root, stock string, c *assets.Catalog, raw []byte, budget int64, opts resumeOptions) (*saveInitDisplay, error) {
	dir, err := os.MkdirTemp("", "bonasusx5-verify-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	args := []string{"sdk-campaign", "--civ4", root, "--gamecore", stock, "--work", dir,
		"--file", "snapshot", "--verify-world", fmt.Sprint(budget), "--bandwidth", c.Bandwidth()}
	if opts.profileFile != "" {
		profile, err := filepath.Abs(opts.profileFile)
		if err != nil {
			return nil, err
		}
		args = append(args, "--profile-file", profile)
	}
	if opts.language.explicit {
		args = append(args, "--language", opts.language.String())
	}
	result := new(saveInitDisplay)
	if err := runCampaign(args, os.Stderr, campaignEntry{snapshot: raw, statistics: result}); err != nil {
		return nil, err
	}
	return result, nil
}

func writeCampaignStatistics(dir, root, mod, provider string, data []byte, budget int64, opts resumeOptions) error {
	_, sdk, err := inspectSaveSDK(provider, data, budget, "", restoreStats, root, mod, opts)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, campaignStatisticsName), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	out := &saveReportWriter{writer: f, left: budget}
	return errors.Join(json.NewEncoder(out).Encode(saveReportMetadata{SDK: sdk}), f.Close())
}

func readCampaignStatistics(dir string, budget int64, result *saveInitDisplay) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	f, err := root.OpenFile(campaignStatisticsName, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	report, err := decodeSaveReport(f, budget)
	if err != nil {
		return err
	}
	*result = *report.SDK
	return nil
}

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
