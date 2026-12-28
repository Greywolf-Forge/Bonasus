//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT

package main

import (
	"strconv"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
)

func (a *menuApplication) about(w *window.Window, page window.ChoicePage, c *assets.Catalog, l menuLabels) error {
	mod, err := c.ModPath(false)
	if err != nil {
		return err
	}
	if mod == "" {
		mod = l.None
	}
	build := currentBuild()
	err = a.call(func(_ *script.Runtime, p gamecore.Provider, t *gametext.Catalog) error {
		civ, save, err := session.ApplicationVersions(p)
		if err != nil {
			return err
		}
		page.Title, err = t.Plain("TXT_KEY_MAIN_MENU_ABOUT_CIV4")
		if err != nil {
			return err
		}
		page.Information = &window.MenuInformation{Logo: "Resource/Temp/civ4_title.tga"}
		for _, row := range [][2]string{
			{"CIV_VERSION", strconv.Itoa(int(civ))},
			{"SAVE_VERSION", strconv.Itoa(int(save))},
			{"BUILD_VERSION", build.displayVersion()},
			{"BUILD_DATE", build.date},
			{"", build.target},
			{"MOD_NAME", mod},
		} {
			label := "Build:"
			if row[0] != "" {
				label, err = t.Plain("TXT_KEY_MAIN_MENU_" + row[0])
				if err != nil {
					return err
				}
			}
			page.Information.Rows = append(page.Information.Rows, [2]string{label, row[1]})
		}
		return nil
	})
	if err != nil {
		return err
	}
	page.Ready, page.PointedRow, page.Mapped = nil, nil, nil
	page.Accept = l.Next
	_, err = w.Choose(page)
	return err
}
