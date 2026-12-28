//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/session"
	"bonasusx5/internal/userprofile"
)

type waterFlags struct {
	directory, quality, fallback string
	fromProfile                  bool
}

func colonizationRoot(civ, explicit string) (string, error) {
	var candidates []string
	if explicit != "" {
		candidates = []string{explicit}
	} else {
		base, err := filepath.Abs(civ)
		if err != nil {
			return "", err
		}
		const steam = "Civilization IV Colonization"
		const complete = "Civ4Colonization"
		parent := filepath.Dir(base)
		candidates = []string{filepath.Join(parent, complete), filepath.Join(parent, steam)}
		if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
			candidates = append(candidates,
				filepath.Join(home, "Games", "Heroic", "Civilization IV Complete", complete),
				filepath.Join(home, ".local", "share", "Steam", "steamapps", "common", steam),
				filepath.Join(home, ".steam", "steam", "steamapps", "common", steam))
		}
	}
	for _, root := range candidates {

		xml := filepath.Join(root, "Assets", "XML", "Misc", "CIV4WaterPlaneInfos.xml")
		info, err := os.Stat(xml)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("invalid Colonization water definition %q", xml)
		}
		return filepath.Abs(root)
	}
	return "", nil
}

func (opt *waterFlags) applyProfile(profile, civ, root string, log io.Writer) error {
	if opt.directory != "" {
		return nil
	}
	enabled, err := userprofile.ColonizationWater(profile)
	if err != nil {
		return fmt.Errorf("read Bonasus water preference: %w", err)
	}
	if !enabled {
		return nil
	}
	source, err := colonizationRoot(civ, root)
	if err != nil {
		return err
	}
	if source == "" {
		fmt.Fprintf(log, "Colonization water unavailable (BTS %q, X5_COLONIZATION_ROOT %q), using BTS water\n", civ, root)
		return nil
	}
	*opt = profileWaterFlags(source)
	return nil
}

func profileWaterFlags(source string) waterFlags {
	return waterFlags{directory: filepath.Join(source, "Assets"), quality: string(fxcontract.WaterHigh), fallback: fxcontract.FallbackBTS319, fromProfile: true}
}

func (opt waterFlags) mount() (session.WorldWaterOption, error) {
	catalog, err := assets.MountSourceAssets(opt.directory)
	if err != nil {
		return session.WorldWaterOption{}, fmt.Errorf("open --water-assets: %w", err)
	}
	return opt.option(catalog, fxcontract.WaterCapabilities{}), nil
}

func (opt waterFlags) option(catalog *assets.Catalog, device fxcontract.WaterCapabilities) session.WorldWaterOption {
	return session.WorldWaterOption{Assets: catalog, Quality: fxcontract.WaterQuality(opt.quality), Fallback: opt.fallback, OnlyIfRendered: opt.fromProfile, Device: device}
}
