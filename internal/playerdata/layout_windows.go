// SPDX-License-Identifier: MIT

package playerdata

import (
	"path/filepath"

	"bonasusx5/internal/platform"
)

const RuntimeDirectory = "BonasusX5.runtime"

type Layout struct {
	Local, Documents, Personal string
}

func Current() (Layout, error) {
	local, docs, err := platform.UserFolders()
	if err != nil {
		return Layout{}, err
	}
	return layout(local, docs), nil
}

func layout(local, docs string) Layout {

	private := filepath.Join(docs, "BonasusX5")
	return Layout{filepath.Join(local, "BonasusX5"), private, filepath.Join(private, "My Games", "Beyond the Sword")}
}

func (l Layout) Logs() string     { return filepath.Join(l.Local, "Logs") }
func (l Layout) Profiles() string { return filepath.Join(l.Local, "Profiles") }
func (l Layout) Ini() string      { return filepath.Join(l.Personal, "CivilizationIV.ini") }
func (l Layout) Saves() string    { return filepath.Join(l.Personal, "Saves", "single") }
func (l Layout) Replays() string  { return filepath.Join(l.Personal, "Replays") }
