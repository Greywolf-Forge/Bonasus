// SPDX-License-Identifier: MIT

package assets

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

type ModRules struct {
	Name, Directory, Native string
	DLL                     RulesFile
	PrivateSettings         bool
	Err                     error
}

func rulesIn(root *os.Root, dir, name string, installedMod bool) ModRules {
	r := ModRules{Name: name}
	content, err := folder(root, filepath.ToSlash(dir))
	if err != nil {
		r.Err = err
		return r
	}
	defer content.Close()
	if installedMod {
		r.PrivateSettings, r.Err = needsSettingsProfile(content)
		if r.Err != nil {
			return r
		}
	}
	assets, err := folder(content, "Assets")
	if err != nil {
		r.Err = err
		return r
	}
	defer assets.Close()
	r.Directory = filepath.Clean(assets.Name())
	l := layer{name: name, root: assets}
	r.DLL, r.Native, r.Err = l.gameCoreFiles(name != "")
	return r
}

func ListModRules(ctx context.Context, civ4Root, personal string) ([]ModRules, error) {
	m, err := openModFolders(civ4Root, personal)
	if err != nil {
		return nil, err
	}
	defer m.close()
	base := rulesIn(m.machine, "Beyond the Sword", "", false)
	base.DLL.Base = true
	base.DLL.Layer = "BTS"
	out := []ModRules{base}
	for _, name := range m.names() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		f := m.installed[strings.ToLower(name)]
		row := rulesIn(f.root, f.path, name, f.root == m.machine)
		if row.Err == nil && row.DLL.SHA256 == "" {
			row.Directory, row.DLL, row.Native, row.Err = base.Directory, base.DLL, base.Native, base.Err
		}
		out = append(out, row)
	}
	return out, nil
}
