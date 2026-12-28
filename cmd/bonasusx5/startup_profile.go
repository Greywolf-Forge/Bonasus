//go:build bts319 && linux && amd64 && cgo

package main

import (
	"errors"
	"io"
	"os"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/session"
	"bonasusx5/internal/userprofile"
)

func bindProfileAdapter(c *assets.Catalog, warnings io.Writer) error {
	_, rules, _, err := gamecore.PlayerFiles(c, warnings)
	if err != nil {
		return err
	}
	return gamecore.BindProfileAdapter(rules)
}

func setupApplicationProfile(c *assets.Catalog, conf *session.Profile, path string) error {
	if path == "" {
		return nil
	}

	if err := bindProfileAdapter(c, io.Discard); err != nil {
		return err
	}
	p, err := startupProfile(path)
	if err == nil {
		conf.StartupProfile = p
	}
	return err
}

func startupProfile(path string) (*userprofile.Profile, error) {
	if path == "" {
		return nil, nil
	}
	file, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	selection, e := userprofile.SelectedFile(file)
	if e != nil {
		return nil, errors.Join(e, file.Close())
	}
	profile, e := session.ReadStartupProfile(file)
	if e == nil {
		profile.Selection = selection
	}
	return profile, errors.Join(e, file.Close())
}
