// SPDX-License-Identifier: MIT
package gamecore

import (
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
