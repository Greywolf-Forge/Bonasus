// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"bonasusx5/internal/assets"
)

func parseInstallationFlags(f *flag.FlagSet, args []string) (string, error) {
	root := f.String("civ4", os.Getenv("X5_CIV4_ROOT"), "Civilization IV installation directory")
	fallback := f.String("civ4-fallback", "", "launcher default if no installation is selected or found beside the host")
	if err := f.Parse(args); err != nil {
		return "", err
	}
	selected := *root
	if selected == "" && !flagSetExplicitly(f, "civ4") {
		host, err := os.Executable()
		if err != nil {
			return "", err
		}
		selected, err = assets.InstallationForHost(host)
		if err != nil {
			return "", err
		}
		if selected == "" {
			selected = *fallback
		}
	}
	if selected == "" {
		return "", nil
	}

	absolute, err := filepath.Abs(selected)
	if err != nil {
		return "", err
	}
	return absolute, f.Set("civ4", absolute)
}

func printInstallation(args []string, out io.Writer) error {
	f := flag.NewFlagSet("civ4-root", flag.ContinueOnError)
	f.SetOutput(out)
	root, err := parseInstallationFlags(f, args)
	if err != nil {
		return err
	}
	if f.NArg() != 0 || root == "" {
		return errors.New("civ4-root requires --civ4, X5_CIV4_ROOT or an installation beside the host")
	}
	_, err = fmt.Fprintln(out, root)
	return err
}

func flagSetExplicitly(flags *flag.FlagSet, name string) bool {
	var selected bool
	flags.Visit(func(f *flag.Flag) {
		if f.Name == name {
			selected = true
		}
	})
	return selected
}
