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
	Base         corepackage.Build
	CivSlots     int
	Alternatives []MenuOptions
	Current      string
	Authors      []AuthorBuild
	AuthorKey    string
	Unavailable  error
	Bundled      bool
	Local        []corepackage.Version
	Warning      error
}

func (o MenuOptions) Ready() bool {
	return o.AuthorKey != "" || o.Current != "" || o.Base.ID == "" && len(o.Authors) == 0 && o.Unavailable == nil
}

func (o MenuOptions) Has(image string) bool {
	if o.installed(image) {
		return true
	}
	return slices.ContainsFunc(o.Alternatives, func(v MenuOptions) bool { return v.installed(image) })
}

func (o MenuOptions) installed(image string) bool {
	return image != "" && (image == o.Base.Image && o.Bundled ||
		slices.ContainsFunc(o.Local, func(v corepackage.Version) bool { return v.Image == image }))
}

func (o MenuOptions) Contracts() []MenuOptions {
	all := append([]MenuOptions{o}, o.Alternatives...)
	all[0].Alternatives = nil
	slices.SortFunc(all, func(a, b MenuOptions) int { return a.CivSlots - b.CivSlots })
	return all
}

func InspectMenu(row assets.ModRules, stock string, hasExecutable bool) (MenuOptions, error) {
	o, originalErr := inspectOfficial(row, stock, hasExecutable)
	source, ok := authorSource(row.DLL, row.Directory)
	if row.Err != nil || !ok {
		return o, originalErr
	}
	home := os.Getenv("X5_GAMECORE_HOME")
	packages, warning := source.Packages(home)
	seen := map[string]int{}
	for _, p := range packages {
		a, err := authorBuild(p)
		if err != nil {
			warning = errors.Join(warning, fmt.Errorf("%s %s: %w", p.ID, p.Version, err))
			continue
		}
		if i, exists := seen[a.Key()]; exists {
			if a.Approved() {
				o.Authors[i] = a
			}
		} else {
			seen[a.Key()] = len(o.Authors)
			o.Authors = append(o.Authors, a)
		}
	}
	active, err := activeAuthor(source, home)
	if err != nil {
		warning = errors.Join(warning, fmt.Errorf("selected local GameCore: %w", err))
		o.Current = ""
	} else if active != nil {
		o.AuthorKey = active.Key()
		o.Current = ""
		if _, exists := seen[active.Key()]; !exists {
			o.Authors = append(o.Authors, *active)
		}
	}
	o.Warning = errors.Join(o.Warning, warning)
	if originalErr != nil && len(o.Authors) == 0 {
		return o, errors.Join(originalErr, warning)
	}
	return o, nil
}

func inspectOfficial(row assets.ModRules, stock string, hasExecutable bool) (MenuOptions, error) {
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
	exe, err := os.Executable()
	if err != nil {
		return o, err
	}
	home := os.Getenv("X5_GAMECORE_HOME")
	active, preferenceErr := preferredRules(rules, home)
	if preferenceErr != nil {
		active = rules
	}
	original := identifyRules(rules)
	var alternatives []MenuOptions
	for _, p := range ports {
		if p.operations&campaignOperation == 0 || p.retail != rules && !sameFamily(original, p) {
			continue
		}
		option := MenuOptions{Base: distribution(p.retail), CivSlots: p.civSlots}
		dir, path := row.Directory, native
		if p.retail != rules {
			dir, path = "", ""
		}
		if option.Base.Image == "" {

			option.Base.Image = p.image
		}
		if err = checkAdapter(p); err == nil {
			option, err = option.inspect(filepath.Dir(exe), dir, path, home)
		}
		if err != nil {
			option.Unavailable = fmt.Errorf("%s: %w", p.adapter, err)
			option.Warning = option.Unavailable
		}
		if p.retail == active {
			o = option
		} else {
			alternatives = append(alternatives, option)
		}
	}
	if preferenceErr != nil {
		o.Current = ""
		o.Warning = errors.Join(o.Warning, preferenceErr)
	}
	o.Alternatives = alternatives
	for _, other := range alternatives {
		o.Warning = errors.Join(o.Warning, other.Warning)
	}
	if o.Unavailable != nil && !slices.ContainsFunc(alternatives, func(a MenuOptions) bool { return a.Unavailable == nil }) {
		return o, o.Warning
	}
	return o, nil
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
	var target MenuOptions
	for _, v := range o.Contracts() {
		if v.installed(image) {
			if target.Base.ID != "" {
				return o, errors.New("ambiguous GameCore variant")
			}
			target = v
		}
	}
	if target.Base.ID == "" {
		return o, fmt.Errorf("requested GameCore is not installed for %s", row.Name)
	}
	home := os.Getenv("X5_GAMECORE_HOME")
	selection := image
	if image == target.Base.Image && target.Bundled {
		selection = ""
	}
	if err = target.Base.Select(home, selection); err != nil {
		return o, err
	}
	if len(o.Alternatives) != 0 {
		if err = distribution(row.DLL.SHA256).SelectVariant(home, target.Base.DLL); err != nil {
			return o, err
		}
	}
	if source, ok := authorSource(row.DLL, row.Directory); ok {
		if err := source.Clear(home); err != nil {
			return o, err
		}
	}
	return InspectMenu(row, "", false)
}
