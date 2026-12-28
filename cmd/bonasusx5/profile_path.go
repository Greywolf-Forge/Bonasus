package main

import (
	"os"
	"path/filepath"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/xmlhost"
)

func playProfileFile(c *assets.Catalog, explicit, local, personal, ini string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if local == "" {
		if personal == "" && ini != "" {
			personal = filepath.Dir(ini)
		}
		if personal != "" {
			personal = filepath.Clean(personal)
			games := filepath.Dir(personal)
			docs := filepath.Dir(games)
			if strings.EqualFold(filepath.Base(games), "My Games") && (strings.EqualFold(filepath.Base(docs), "Documents") || strings.EqualFold(filepath.Base(docs), "My Documents")) {
				local = filepath.Join(filepath.Dir(docs), "AppData", "Local", "My Games", filepath.Base(personal))
			}
		}
	}
	if local == "" {
		base := os.Getenv("XDG_DATA_HOME")
		if !filepath.IsAbs(base) {
			home, e := os.UserHomeDir()
			if e != nil {
				return "", e
			}
			base = filepath.Join(home, ".local", "share")
		}
		local = filepath.Join(base, "BonasusX5")
	}
	name, e := xmlhost.CommonACP.Decode(c.UserProfileName())
	if e != nil {
		return "", e
	}
	return assets.ProfileFile(local, name)
}
