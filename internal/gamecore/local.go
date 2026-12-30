// SPDX-License-Identifier: MIT

package gamecore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/corepackage"
)

type AuthorBuild struct {
	pkg  corepackage.LocalPackage
	pair rulesPair
	pin  string
}

func (a AuthorBuild) Label() string      { return a.pkg.ID + " " + a.pkg.Version + " / " + a.pkg.Variant }
func (a AuthorBuild) Key() string        { return a.pkg.Key() }
func (a AuthorBuild) Image() string      { return a.pkg.Image }
func (a AuthorBuild) Adapter() string    { return a.pair.adapter }
func (a AuthorBuild) AdapterPin() string { return a.pin }
func (a AuthorBuild) Approved() bool     { return a.pkg.Approved(a.pin) }
func (a AuthorBuild) CivSlots() int      { return a.pair.civSlots }

func authorSource(src assets.RulesFile, directory string) (corepackage.LocalSource, bool) {
	if src.Base || src.SHA256 == "" || !filepath.IsAbs(directory) ||
		!src.PE32 && !strings.EqualFold(src.Path, assets.SourceRulesName) {
		return corepackage.LocalSource{}, false
	}
	return corepackage.LocalSource{Directory: filepath.Dir(directory), Rules: src.SHA256}, true
}

func authorContract(p corepackage.LocalPackage) (rulesPair, error) {
	original := identifyRules(p.Rules)
	for _, pair := range ports {
		if pair.adapter != p.Adapter || pair.operations&campaignOperation == 0 || pair.operations&taggedSetupOperation != 0 {
			continue
		}
		if original.retail != "" && original.retail != pair.retail && !sameFamily(original, pair) {
			continue
		}
		contract := pair.localLinux
		if runtime.GOOS == "windows" {
			contract = pair.localWindows
		}
		if contract == "" {
			continue
		}
		if p.Contract != contract {
			return rulesPair{}, fmt.Errorf("SDK contract mismatch for %s on %s, expected %s, got %s", p.Adapter, runtime.GOOS, contract, p.Contract)
		}
		return pair, nil
	}
	return rulesPair{}, fmt.Errorf("adapter %s does not support a local campaign for these rules", p.Adapter)
}

func authorBuild(p corepackage.LocalPackage) (AuthorBuild, error) {
	pair, err := authorContract(p)
	if err != nil {
		return AuthorBuild{}, err
	}
	pin, err := localAdapterPin(pair)
	return AuthorBuild{pkg: p, pair: pair, pin: pin}, err
}

func activeAuthor(source corepackage.LocalSource, home string) (*AuthorBuild, error) {
	p, err := source.Active(home)
	if err != nil || p.Image == "" {
		return nil, err
	}
	a, err := authorBuild(p)
	if err != nil {
		return nil, err
	}
	if !a.Approved() {
		return nil, errors.New("the local GameCore and installed adapter require approval in Load a Mod")
	}
	return &a, nil
}

func pendingAuthor(source corepackage.LocalSource, home string) error {
	packages, warning := source.Packages(home)
	for _, p := range packages {
		if _, err := authorBuild(p); err == nil {
			return errors.New("select and approve the external GameCore in Load a Mod before launch")
		} else {
			warning = errors.Join(warning, fmt.Errorf("%s %s: %w", p.ID, p.Version, err))
		}
	}
	return warning
}

func (a AuthorBuild) Activate(ctx context.Context, row assets.ModRules) error {
	source, ok := authorSource(row.DLL, row.Directory)
	if !ok || row.Err != nil {
		return errors.New("missing original local mod identity")
	}
	home := os.Getenv("X5_GAMECORE_HOME")
	options, warning := source.Packages(home)
	for _, p := range options {
		if p.Key() != a.Key() {
			continue
		}
		current, err := authorBuild(p)
		if err != nil {
			return err
		}
		if current.pin != a.pin {
			return errors.New("adapter changed during local GameCore selection")
		}
		return p.Activate(ctx, home, current.pin)
	}
	return errors.Join(errors.New("local GameCore changed during selection"), warning)
}

func (s Selection) checkAuthor() error {
	if s.local == nil || s.Native != s.local.pkg.Path() || s.Rules != s.local.pair.retail ||
		s.SaveKey != s.local.pkg.SaveKey() || s.Source.SHA256 != s.local.pkg.Rules {
		return errors.New("inconsistent local GameCore selection")
	}
	a, err := authorBuild(s.local.pkg)
	if err != nil {
		return err
	}
	if !a.Approved() || a.pin != s.local.pin {
		return errors.New("unapproved GameCore and adapter pair")
	}
	return s.local.pkg.CheckActive(os.Getenv("X5_GAMECORE_HOME"))
}
