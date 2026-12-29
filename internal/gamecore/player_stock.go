// SPDX-License-Identifier: MIT
package gamecore

import (
	"context"
	"errors"
	"io/fs"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/corepackage"
)

func PlayerStock(adjacent, home string) (string, error) {
	if adjacent == "" {
		return "", errors.New("missing GameCore installation path")
	}
	if path, err := libraryFile(adjacent); !errors.Is(err, fs.ErrNotExist) {
		return path, err
	}
	path, err := distribution(StockRetailSHA).Library(home)
	if err != nil {
		return "", err
	}
	file, err := libraryFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return file, err
}

func StockDownload(c *assets.Catalog) (corepackage.Build, error) {
	src, rules, _, err := MountedFiles(c)
	if err != nil {
		return corepackage.Build{}, err
	}
	if c.ApplicationExecutable() == "" || !src.Base || rules == "" || identifyRules(rules).image != StockSHA {
		return corepackage.Build{}, errors.New("missing Beyond the Sword 3.19 installation or unsupported base rules")
	}
	return distribution(rules), nil
}

type ScenarioCore struct {
	Name string
	corepackage.Build
}

func ScenarioDownloads(ctx context.Context, civ, player, home string) ([]ScenarioCore, error) {
	return scenarioDownloads(player, home, func() ([]assets.ModRules, error) {
		return assets.ListModRules(ctx, civ, "")
	})
}

func scenarioDownloads(player, home string, scan func() ([]assets.ModRules, error)) ([]ScenarioCore, error) {
	var missing []ScenarioCore
	var warning error
	for _, p := range ports {
		if p.btsScenario == "" || p.operations&campaignOperation == 0 {
			continue
		}
		b := distribution(p.retail)
		if b.Image == "" {
			continue
		}
		path, err := findLibrary(player, "", p.retail, "", home)
		if err != nil {
			warning = errors.Join(warning, err)
		} else if path == "" {
			missing = append(missing, ScenarioCore{Name: p.btsScenario, Build: b})
		}
	}
	if len(missing) == 0 {
		return nil, warning
	}

	rows, err := scan()
	if err != nil {
		return missing, errors.Join(warning, err)
	}
	out := missing[:0]
	for _, b := range missing {
		found := false
		for _, r := range rows {
			if r.Err != nil || r.DLL.Base || r.DLL.SHA256 != b.DLL {
				continue
			}
			path, err := findLibrary(player, r.Directory, b.DLL, r.Native, home)
			if err != nil {
				warning = errors.Join(warning, err)
			} else if path != "" {
				found = true
				break
			}
		}
		if !found {
			out = append(out, b)
		}
	}
	return out, warning
}
