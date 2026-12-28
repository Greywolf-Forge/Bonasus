// SPDX-License-Identifier: MIT

package gamecore

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/corepackage"
	"bonasusx5/internal/portable/layout"
)

func rulesKey(src assets.RulesFile, hasExecutable bool) string {
	if src.Base && src.PE32 && hasExecutable && identifyRules(src.SHA256).retail == "" {
		return StockRetailSHA
	}
	return src.SHA256
}

func MountedFiles(c *assets.Catalog) (assets.RulesFile, string, string, error) {
	src, native, err := c.GameCorePair()
	if err != nil {
		return src, src.SHA256, native, err
	}
	rules := rulesKey(src, c.ApplicationExecutable() != "")
	if src.Base && identifyRules(rules).image == StockSHA {
		return src, rules, "", nil
	}
	if rules != "" && c.ModName() != "" && IsolatedCampaign(rules) {
		native, err = modLibrary(c.ModAssetsDirectory(), rules, native)
	}
	return src, rules, native, err
}

func distribution(rules string) corepackage.Build {
	port := identifyRules(rules)
	return corepackage.Build{ID: port.adapter, DLL: port.retail, Image: releasePins[port.image]}
}

var errImageMismatch = errors.New("unqualified GameCore SHA-256")

func ApprovedImage(build, path, digest string) bool {
	if MatchesImage(build, digest) {
		return true
	}
	for _, pair := range ports {
		if pair.image == build && pair.operations&campaignOperation != 0 {
			return distribution(pair.retail).AuthorizesFile(os.Getenv("X5_GAMECORE_HOME"), path, digest)
		}
	}
	return false
}

func modLibrary(directory, rules, native string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return findLibrary(filepath.Dir(exe), directory, rules, native, os.Getenv("X5_GAMECORE_HOME"))
}

func findLibrary(player, directory, rules, native, home string) (string, error) {
	b := distribution(rules)
	if v, err := b.Selected(home); err != nil {
		return "", err
	} else if v.Image != "" {
		path, err := v.Library(home)
		if err != nil {
			return "", err
		}
		return libraryFile(path)
	}

	path, err := packagedLibrary(player, rules)
	if path != "" || err != nil && !errors.Is(err, fs.ErrNotExist) {
		return path, err
	}
	if directory != "" {
		path, err = libraryFile(filepath.Join(directory, assets.PackagedGameCoreName))
		if path != "" || err != nil && !errors.Is(err, fs.ErrNotExist) {
			return path, err
		}
	}
	if native != "" || home == "" {
		return native, nil
	}
	if b.Image == "" {
		return "", nil
	}
	path, err = b.Library(home)
	if err != nil {
		return "", err
	}
	path, err = libraryFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return path, err
}

func PlayerFiles(c *assets.Catalog, warnings io.Writer) (assets.RulesFile, string, string, error) {
	src, rules, native, err := MountedFiles(c)
	if err == nil && src.SHA256 != rules {
		fmt.Fprintf(warnings, "WARNING  Unknown Beyond the Sword version (Assets/%s, SHA-256 %s). Trying the stock BTS 3.19 GameCore. Custom DLL changes will not apply.\n", src.Path, src.SHA256)
	}
	return src, rules, native, err
}

func ApplicationImage(rules, native, stock string) string {
	if native == "" && rules != "" && identifyRules(rules).image == StockSHA {
		return stock
	}
	return native
}

func packagedLibrary(player, rules string) (string, error) {
	port := identifyRules(rules)
	if port.operations&campaignOperation == 0 || port.retail == "" || port.image == "" {
		return "", nil
	}
	path := filepath.Join(player, "mod-gamecores", port.retail, assets.PackagedGameCoreName)
	bound, err := layout.Open(player)
	if err != nil {
		return "", err
	}
	if bound != nil {
		path = bound.Mod(port.retail)
		if path == "" {
			return "", nil
		}
	}
	file, err := libraryFile(path)
	if bound == nil && errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return file, err
}

func libraryFile(path string) (string, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("packaged GameCore %q is not a regular file", path)
	}
	return path, nil
}
