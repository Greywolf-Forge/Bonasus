// SPDX-License-Identifier: MIT

package gamecore

import (
	"crypto/sha256"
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
	s, err := Resolve(c)
	return s.Source, s.Rules, s.Native, err
}

type Selection struct {
	Source                 assets.RulesFile
	Rules, Native, SaveKey string
	local                  *AuthorBuild
}

func (s Selection) Authored() bool { return s.local != nil }

func Resolve(c *assets.Catalog) (Selection, error) {
	src, native, err := c.GameCorePair()
	s := Selection{Source: src, Native: native, Rules: src.SHA256}
	if err != nil {
		return s, err
	}
	rules := rulesKey(src, c.ApplicationExecutable() != "")
	if src.Base && identifyRules(rules).image == StockSHA {
		s.Rules, s.Native, s.SaveKey = rules, "", rules
		return s, nil
	}
	if rules != "" && c.ModName() != "" {
		directory := c.ModAssetsDirectory()
		home := os.Getenv("X5_GAMECORE_HOME")
		if source, ok := authorSource(src, directory); ok {
			choice, err := activeAuthor(source, home)
			if err != nil {
				return s, fmt.Errorf("selected local GameCore for %s: %w", c.ModName(), err)
			}
			if choice != nil {
				s.local, s.Native, s.Rules, s.SaveKey = choice, choice.pkg.Path(), choice.pair.retail, choice.pkg.SaveKey()
				return s, nil
			}
			if identifyRules(rules).retail == "" {
				if err = pendingAuthor(source, home); err != nil {
					return s, fmt.Errorf("local GameCore for %s: %w", c.ModName(), err)
				}
			}
		}
		if IsolatedCampaign(rules) {
			rules, err = preferredRules(rules, home)
			if err != nil {
				return s, err
			}
			if rules != src.SHA256 {
				directory, native = "", ""
			}
			native, err = modLibrary(directory, rules, native)
		}
	}
	s.Rules, s.Native, s.SaveKey = rules, native, rules
	return s, err
}

func distribution(rules string) corepackage.Build {
	port := identifyRules(rules)
	return corepackage.Build{ID: port.adapter, DLL: port.retail, Image: releasePins[port.image]}
}

func (p Provider) ActiveBuild(home string) (profile, release string, err error) {
	active := p.profile()
	if active.adapter == "" {
		return "", "", errors.New("unknown active GameCore")
	}
	selected, err := distribution(active.retail).Selected(home)
	if err != nil || selected.Image != p.ImageSHA256 {
		return active.adapter, "", err
	}
	return active.adapter, selected.Release, nil
}

func sameFamily(a, b rulesPair) bool {
	return a.family != "" && a.family == b.family &&
		a.operations&campaignOperation != 0 && b.operations&campaignOperation != 0
}

func preferredRules(original, home string) (string, error) {
	p := identifyRules(original)
	if p.family == "" {
		return original, nil
	}
	rules, err := distribution(original).Variant(home)
	if err != nil {
		return "", err
	}
	if !sameFamily(p, identifyRules(rules)) {
		return "", errors.New("selected GameCore variant does not belong to this mod")
	}
	return rules, nil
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

func hashFile(f *os.File) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(f, 0, 1<<63-1)); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func campaignNative(rules, path string) (string, error) {
	if path == "" || !IsolatedCampaign(rules) {
		return path, nil
	}
	var digest string
	for _, p := range ports {
		if p.retail != rules || p.operations&dataOperation == 0 || p.operations&campaignOperation != 0 {
			continue
		}
		if digest == "" {
			f, err := os.Open(path)
			if err != nil {
				return "", err
			}
			defer f.Close()
			digest, err = hashFile(f)
			if err != nil {
				return "", err
			}
		}
		if MatchesImage(p.image, digest) {
			return "", nil
		}
	}
	return path, nil
}

func findLibrary(player, directory, rules, native, home string) (string, error) {
	b := distribution(rules)
	if v, err := b.Selected(home); err != nil {
		return "", fmt.Errorf("selected GameCore %s: %w", b.ID, err)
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
	native, err = campaignNative(rules, native)
	if err != nil {
		return "", err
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
	s, err := PlayerSelection(c, warnings)
	return s.Source, s.Rules, s.Native, err
}

func PlayerSelection(c *assets.Catalog, warnings io.Writer) (Selection, error) {
	s, err := Resolve(c)
	src, rules := s.Source, s.Rules
	if err == nil && s.Authored() {
		fmt.Fprintf(warnings, "Local GameCore %s, adapter %s, SHA-256 %s\n", s.local.Label(), s.local.pair.adapter, s.local.pkg.Image)
	} else if err == nil && src.SHA256 != rules && src.Base {
		fmt.Fprintf(warnings, "WARNING  Unknown Beyond the Sword version (Assets/%s, SHA-256 %s). Trying the stock BTS 3.19 GameCore. Custom DLL changes will not apply.\n", src.Path, src.SHA256)
	} else if err == nil && src.SHA256 != rules {
		fmt.Fprintf(warnings, "GameCore variant %s (%d civilizations)\n", identifyRules(rules).adapter, identifyRules(rules).civSlots)
	}
	return s, err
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
