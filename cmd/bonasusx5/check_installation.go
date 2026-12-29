//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
)

func checkInstallation(args []string, out io.Writer) (err error) {
	f := flag.NewFlagSet("check-installation", flag.ContinueOnError)
	f.SetOutput(out)
	core := f.String("gamecore", os.Getenv("X5_GAMECORE"), "BTS provider")
	mod := f.String("mod", "", "selected BTS mod")
	personal := f.String("personal-dir", "", "BTS personal directory")
	documents := f.String("documents-dir", "", "Documents directory")
	ini := f.String("ini", "", "CivilizationIV.ini")
	root, err := parseInstallationFlags(f, args)
	if err != nil {
		return err
	}
	if root == "" || f.NArg() != 0 {
		return errors.New("check-installation requires a Civilization IV installation")
	}
	c, err := mountPlayCatalog(root, *mod, *ini, *personal, *documents)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, c.Close()) }()
	src, rules, image, err := gamecore.PlayerFiles(c, os.Stderr)
	if err != nil {
		return err
	}
	if c.ApplicationExecutable() == "" || rules == "" {
		return errors.New("missing Civ4BeyondSword.exe or original CvGameCoreDLL.dll")
	}
	image = gamecore.ApplicationImage(rules, image, *core)
	if err = gamecore.CheckMenuRules(rules, image); err != nil {
		return err
	}
	if (gamecore.IsolatedCampaign(rules) || c.InstalledModSettings()) && checkCampaignHost != nil {
		if err = checkCampaignHost(); err != nil {
			return err
		}
	}
	if err = gamecore.BindProfileAdapter(rules); err != nil {
		return err
	}
	opener := gamecore.RulesDataProvider
	if gamecore.IsolatedCampaign(rules) {
		opener = gamecore.CampaignProvider
	}
	open, err := opener(rules)
	if err != nil {
		return err
	}
	evidence, err := open(image, func(gamecore.Provider) error { return nil })
	if err != nil {
		return err
	}
	if evidence.Terminal != gamecore.TerminalComplete {
		return errors.New("GameCore did not close cleanly")
	}
	kind := "DLL"
	if strings.EqualFold(src.Path, assets.SourceRulesName) {
		kind = "SDK"
	}
	_, err = fmt.Fprintln(out, "BTS", c.ApplicationExecutable(), "\nMod", c.ModName(), "\n"+kind, src.SHA256, "\nGameCore", evidence.SHA256After)
	return err
}
