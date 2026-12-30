// SPDX-License-Identifier: MIT

package portable

import (
	"errors"
	"flag"
	"io"
	"path/filepath"
	"strings"
)

func DropArguments(args []string) ([]string, error) {
	return installed(args, filepath.Abs)
}

func InstalledArguments(args []string) ([]string, error) {
	return installed(args, nil)
}

func installed(args []string, resolve func(string) (string, error)) ([]string, error) {
	var o options
	f := flag.NewFlagSet("Bonasus.exe", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	o.bindGame(f)
	f.BoolVar(&o.check, "check", false, "verify installation without starting the game")
	setSave := func(name string) error {
		if o.load != "" {
			return errors.New("expected at most one Beyond the Sword save file")
		}
		if !strings.EqualFold(filepath.Ext(name), ".CivBeyondSwordSave") {
			return errors.New("expected a .CivBeyondSwordSave file")
		}
		o.load = name
		return nil
	}
	f.Func("load", "open a Beyond the Sword save", setSave)
	if err := f.Parse(args); err != nil {
		return nil, err
	}
	for _, name := range f.Args() {
		if err := setSave(name); err != nil {
			return nil, err
		}
	}
	var prefix []string
	if o.offline {
		prefix = []string{"--offline"}
	}
	if o.check {
		if o.renderer != "" || o.load != "" {
			return nil, errors.New("--check accepts only --offline and --mod")
		}
		check := []string{"--check"}
		if o.mod != "" {
			check = append(check, "--mod", o.mod)
		}
		return append(prefix, check...), nil
	}
	if o.renderer == "" {
		o.renderer = defaultRenderer
	}
	play := []string{"--renderer", o.renderer}
	if o.mod != "" {
		play = append(play, "--mod", o.mod)
	}
	if o.load != "" {
		if resolve != nil {
			save, err := resolve(o.load)
			if err != nil {
				return nil, err
			}
			o.load = save
		}
		if !filepath.IsAbs(o.load) {
			return nil, errors.New("expected an absolute Beyond the Sword save filename")
		}
		play = append(play, "--load", o.load)
	}
	return append(prefix, play...), nil
}
