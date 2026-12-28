//go:build bts319 && (linux || windows) && amd64 && cgo

// SPDX-License-Identifier: MIT

package gamecore

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/corepackage"
)

type MenuOptions struct {
	Base    corepackage.Build
	Current string
	Bundled bool
	Local   []corepackage.Version
	Warning error
}

func (o MenuOptions) Ready() bool {
	return o.Base.ID == "" || o.Current != ""
}

func (o MenuOptions) Has(image string) bool {
	return image != "" && (image == o.Base.Image && o.Bundled ||
		slices.ContainsFunc(o.Local, func(v corepackage.Version) bool { return v.Image == image }))
}

func InspectMenu(row assets.ModRules, stock string, hasExecutable bool) (MenuOptions, error) {
	var o MenuOptions
	if row.Err != nil {
		return o, row.Err
	}
	rules := rulesKey(row.DLL, hasExecutable)
	if rules == "" {
		return o, errors.New("original GameCore DLL is missing")
	}
	native := row.Native
	if row.DLL.Base {
		native = ""
	}
	if !IsolatedCampaign(rules) {
		native = ApplicationImage(rules, native, stock)
		if native == "" && identifyRules(rules).image == StockSHA {
			return o, errors.New("missing BTS GameCore")
		}
		return o, CheckMenuRules(rules, native)
	}
	o.Base = distribution(rules)
	if o.Base.Image == "" {
		return o, fmt.Errorf("no qualified build for %s", rules)
	}
	if err := checkAdapter(identifyRules(rules)); err != nil {
		return o, err
	}
	exe, err := os.Executable()
	if err != nil {
		return o, err
	}
	return o.inspect(filepath.Dir(exe), row.Directory, native, os.Getenv("X5_GAMECORE_HOME"))
}

func (o MenuOptions) inspect(player, directory, native, home string) (MenuOptions, error) {
	b := o.Base
	path, err := findLibrary(player, directory, b.DLL, native, "")
	if err == nil && path != "" {
		err = checkRules(b.DLL, path, campaignOperation, true)
		o.Bundled = err == nil
	}
	if err != nil && !errors.Is(err, errImageMismatch) {
		return o, err
	}
	o.Warning = err
	local, err := b.Installed(home)
	o.Local = local
	v, selErr := b.Selected(home)
	switch {
	case selErr != nil:
		o.Warning = errors.Join(o.Warning, selErr)
	case v.Image != "":
		if !slices.Contains(local, v) {
			o.Warning = errors.Join(o.Warning, errors.New("selected GameCore is missing or damaged"))
		} else {
			o.Current = v.Image
		}
	case o.Bundled || path == "" && o.Has(b.Image):
		o.Current = b.Image
	}
	o.Warning = errors.Join(o.Warning, err)
	return o, nil
}

func ActivateMenu(row assets.ModRules, image string) (MenuOptions, error) {
	o, err := InspectMenu(row, "", false)
	if err != nil {
		return o, err
	}
	if !o.Has(image) {
		return o, fmt.Errorf("requested GameCore is not installed for %s", row.Name)
	}
	home := os.Getenv("X5_GAMECORE_HOME")
	selection := image
	if image == o.Base.Image && o.Bundled {
		selection = ""
	}
	if err = o.Base.Select(home, selection); err != nil {
		return o, err
	}
	o.Current = image
	return o, nil
}
