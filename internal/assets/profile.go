package assets

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func needsSettingsProfile(mod *os.Root) (bool, error) {
	settings, err := mod.Lstat("UserSettings")
	if err == nil {
		if !settings.IsDir() {
			return false, errors.New("installed UserSettings is not a directory")
		}
		return true, nil
	}
	if !isMissing(err) {
		return false, err
	}
	config, err := folder(mod, "Assets/Config")
	if isMissing(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, config.Close()
}

type iniFlags struct {
	modular, noCustom, noArt, forceGameOptions         bool
	hideCommonMaps, singlePlayerOnly, noCustomScenario bool
}

func profileFlags(root *os.Root, mod string, values map[string]string) (iniFlags, error) {
	var flags iniFlags
	if mod != "" {
		ini, err := resolveCase(root, mod+".ini")
		if isMissing(err) {
			return flags, nil
		}
		if err != nil {
			return flags, err
		}
		file := filepath.Join(root.Name(), ini)
		values, err = readINIGroup(file, "config")
		if err != nil {
			return flags, err
		}

		flags.hideCommonMaps = iniNumber(values, "allowpublicmaps", 1) == 0
		flags.singlePlayerOnly = iniNonzero(values["singleplayeronly"])
		flags.noCustomScenario = iniNonzero(values["nocustomscenario"])
	}
	for key, value := range values {
		on := iniNonzero(value)
		switch key {
		case "forcegameoptions":
			flags.forceGameOptions = mod != "" && on
		case "modularloading":
			flags.modular = on
		case "nocustomassets":
			flags.noCustom = mod != "" && on
		case "nocustomart":
			flags.noArt = mod != "" && on
		}
	}
	return flags, nil
}

func iniNonzero(value string) bool { return iniInt32(value) != 0 }

func iniInt32(value string) int32 {
	value = strings.TrimLeft(value, " \t\v\f\r")
	negative := strings.HasPrefix(value, "-")
	if negative || strings.HasPrefix(value, "+") {
		value = value[1:]
	}

	var v uint32
	for i := 0; i < len(value) && value[i] >= '0' && value[i] <= '9'; i++ {
		v = v*10 + uint32(value[i]-'0')
	}
	if negative {
		return -int32(v)
	}
	return int32(v)
}

func (c *Catalog) ModularXML() bool { return c.modular }

func readINIGroup(filename, section string) (map[string]string, error) {
	if filename == "" {
		return nil, nil
	}
	f, err := os.Open(filename)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}

	const budget = 1 << 20
	if !info.Mode().IsRegular() || info.Size() > budget {
		return nil, fmt.Errorf("INI is not a regular file within %d bytes: %s", budget, filename)
	}
	b, err := io.ReadAll(io.LimitReader(f, budget+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) != info.Size() {
		return nil, fmt.Errorf("INI changed during read: %s", filename)
	}
	if bytes.IndexByte(b, 0) >= 0 || bytes.HasPrefix(b, []byte{0xff, 0xfe}) || bytes.HasPrefix(b, []byte{0xfe, 0xff}) {
		return nil, fmt.Errorf("unsupported wide INI: %s", filename)
	}
	b = bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	group := make(map[string]string)
	inGroup := false
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.Trim(line, " \t\n\v\f\r")
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			if inGroup {
				return group, nil
			}
			inGroup = asciiFold(strings.Trim(line, "[]")) == section
			continue
		}
		if !inGroup || strings.HasPrefix(line, ";") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = asciiFold(strings.TrimSpace(key))
		if _, seen := group[key]; !ok || value == "" || seen {
			continue
		}
		group[key] = value
	}
	return group, nil
}

func (c *Catalog) AutoSaveSettings() (interval, maximum int32) {
	return c.autoInterval, c.maxAutoSaves
}

func iniNumber(config map[string]string, key string, fallback int32) int32 {
	if value, ok := config[key]; ok {
		return iniInt32(value)
	}
	return fallback
}

func (c *Catalog) MaxTurns() int32 { return c.maxTurns }

func (c *Catalog) AudioEnabled() bool { return !c.audioDisabled }

func (c *Catalog) DynamicUnitPaging() bool { return !c.unitPagingDisabled }

func CleanAssetPath(name string) (string, error) { return cleanPath(name) }
