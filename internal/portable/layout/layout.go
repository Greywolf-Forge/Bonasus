// SPDX-License-Identifier: MIT

package layout

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"bonasusx5/internal/assets"
)

const binding = "launcher.json"

type Layout struct {
	Launcher string
	Mods     map[string]string
}

func (l *Layout) validate() error {
	if !filepath.IsAbs(l.Launcher) || strings.ContainsRune(l.Launcher, 0) || l.Mods == nil {
		return errors.New("invalid player layout")
	}
	seen := make(map[string]bool)
	for dll, folder := range l.Mods {
		key := strings.ToLower(folder)
		folder = strings.TrimSuffix(folder, "/.GameCores/"+dll)
		digest, err := hex.DecodeString(dll)
		if err != nil || len(digest) != sha256.Size || strings.ToLower(dll) != dll ||
			!filepath.IsLocal(folder) || folder == "." || strings.ContainsAny(folder, "/\\:\x00") ||
			strings.TrimRight(folder, " .") != folder || seen[key] {
			return fmt.Errorf("invalid GameCore mapping %q for %q", folder, dll)
		}
		seen[key] = true
	}
	return nil
}

func Bind(runtime, launcher string) (*Layout, error) {
	data, err := os.ReadFile(filepath.Join(runtime, "defaults", "gamecore-mods.json"))
	if err != nil {
		return nil, err
	}
	l := &Layout{Launcher: launcher}
	if err = json.Unmarshal(data, &l.Mods); err != nil {
		return nil, err
	}
	if err = l.validate(); err != nil {
		return nil, err
	}

	f, err := os.OpenFile(filepath.Join(runtime, binding), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	return l, errors.Join(json.NewEncoder(f).Encode(l), f.Close())
}

func Open(runtime string) (*Layout, error) {
	data, err := os.ReadFile(filepath.Join(runtime, binding))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var l Layout
	if err := json.Unmarshal(data, &l); err != nil {
		return nil, err
	}
	if err := l.validate(); err != nil {
		return nil, err
	}
	return &l, nil
}

func (l *Layout) Stock() string {
	return filepath.Join(filepath.Dir(l.Launcher), "Assets", assets.PackagedGameCoreName)
}

func (l *Layout) Mod(retail string) string {
	folder, ok := l.Mods[retail]
	if !ok {
		return ""
	}
	return filepath.Join(filepath.Dir(l.Launcher), "Mods", folder, "Assets", assets.PackagedGameCoreName)
}
