// SPDX-License-Identifier: MIT
package userprofile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"unicode/utf8"

	"bonasusx5/internal/atomicfile"
)

const bonasusSuffix = ".bonasus.json"

type bonasusSetting struct {
	key      string
	fallback int
	values   []int
}

var FrameLimits = []int{30, 60, 75, 120, 144, 165, 240, 0}

var (
	waterSetting = bonasusSetting{"ColonizationWater", 0, []int{0, 1}}
	fogSetting   = bonasusSetting{"FogOfWarStyle", 0, []int{0, 1}}
	vsyncSetting = bonasusSetting{"VSync", 1, []int{0, 1}}
	limitSetting = bonasusSetting{"FrameLimit", 60, FrameLimits}
)

type Pacing struct {
	VSync bool
	Limit int
}

func DefaultPacing() Pacing {
	return Pacing{VSync: vsyncSetting.fallback == 1, Limit: limitSetting.fallback}
}

func bonasusData(root *os.Root, name string) ([]byte, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("Bonasus profile %q is not a regular file", name)
	}
	return root.ReadFile(name)
}

func SeedIsolated(source, destination string) error {
	root, err := os.OpenRoot(filepath.Dir(source))
	if err != nil {
		return err
	}
	defer root.Close()
	name := filepath.Base(source)
	profile, err := root.ReadFile(name)
	if err != nil {
		return err
	}
	extra, err := bonasusData(root, name+bonasusSuffix)
	if err != nil {
		return err
	}
	write := func(path string, data []byte) error {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = file.Write(data)
		return errors.Join(err, file.Close())
	}
	if err := write(destination, profile); err != nil {
		return err
	}
	if extra != nil {
		return write(destination+bonasusSuffix, extra)
	}
	return nil
}

func parseBonasus(data []byte, setting bonasusSetting) (map[string]json.RawMessage, int, error) {
	fields := make(map[string]json.RawMessage)
	if data != nil {
		if err := json.Unmarshal(data, &fields); err != nil || fields == nil {
			return nil, 0, errors.New("invalid Bonasus profile settings")
		}
	}
	raw, ok := fields[setting.key]
	if !ok {
		return fields, setting.fallback, nil
	}
	for _, value := range setting.values {
		if string(raw) == strconv.Itoa(value) {
			return fields, value, nil
		}
	}
	return nil, 0, fmt.Errorf("%s must be one of %v", setting.key, setting.values)
}

func ColonizationWater(profilePath string) (bool, error) {
	return bonasusSwitch(profilePath, waterSetting)
}

func (s *Selection) CloudFog() (bool, error) {
	if s == nil {
		return false, nil
	}
	return bonasusSwitch(s.path, fogSetting)
}

func (s *Selection) Pacing() (Pacing, error) {
	if s == nil {
		return DefaultPacing(), nil
	}
	values, err := bonasusValues(s.path, vsyncSetting, limitSetting)
	if err != nil {
		return Pacing{}, err
	}
	return Pacing{VSync: values[0] == 1, Limit: values[1]}, nil
}

func bonasusSwitch(profilePath string, setting bonasusSetting) (bool, error) {
	values, err := bonasusValues(profilePath, setting)
	if err != nil {
		return false, err
	}
	return values[0] == 1, nil
}

func bonasusValues(profilePath string, settings ...bonasusSetting) ([]int, error) {
	var data []byte
	if profilePath != "" {
		root, err := os.OpenRoot(filepath.Dir(profilePath))
		if err != nil {
			return nil, err
		}
		defer root.Close()
		data, err = bonasusData(root, filepath.Base(profilePath)+bonasusSuffix)
		if err != nil {
			return nil, err
		}
	}
	values := make([]int, len(settings))
	for i, setting := range settings {
		var err error
		if _, values[i], err = parseBonasus(data, setting); err != nil {
			return nil, err
		}
	}
	return values, nil
}

func (s *Selection) ColonizationWater() (bool, error) {
	if s == nil {
		return false, nil
	}
	return ColonizationWater(s.path)
}

func checkBonasusEdit(data []byte, fields map[string]json.RawMessage) error {
	if data == nil {
		return nil
	}
	if !utf8.Valid(data) {
		return errors.New("cannot rewrite Bonasus settings with invalid UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if _, err := d.Token(); err != nil {
		return err
	}
	count := 0
	var raw json.RawMessage
	for d.More() {
		if _, err := d.Token(); err != nil {
			return err
		}
		if err := d.Decode(&raw); err != nil {
			return err
		}
		count++
	}
	if count != len(fields) {
		return errors.New("cannot rewrite Bonasus settings with duplicate keys")
	}
	return nil
}

func (p *Profile) SetColonizationWater(enabled bool) error {
	return p.setBonasusSwitch(waterSetting, enabled)
}

func (p *Profile) SetCloudFog(enabled bool) error {
	return p.setBonasusSwitch(fogSetting, enabled)
}

func (p *Profile) SetVSync(enabled bool) error {
	return p.setBonasusSwitch(vsyncSetting, enabled)
}

func (p *Profile) SetFrameLimit(limit int) error {
	return p.setBonasus(limitSetting, limit)
}

func (p *Profile) setBonasusSwitch(setting bonasusSetting, enabled bool) error {
	value := 0
	if enabled {
		value = 1
	}
	return p.setBonasus(setting, value)
}

func (p *Profile) setBonasus(setting bonasusSetting, value int) error {
	if !slices.Contains(setting.values, value) {
		return fmt.Errorf("%s must be one of %v", setting.key, setting.values)
	}
	return p.withSelectedFile(func(root *os.Root, current func() error) error {
		name := filepath.Base(p.Selection.path) + bonasusSuffix
		data, err := bonasusData(root, name)
		if err != nil {
			return err
		}
		fields, old, err := parseBonasus(data, setting)
		if err != nil || old == value {
			return err
		}
		if err := checkBonasusEdit(data, fields); err != nil {
			return err
		}
		fields[setting.key] = json.RawMessage(strconv.Itoa(value))
		return atomicfile.Stage(root, name, func(file *os.File) error {
			return json.NewEncoder(file).Encode(fields)
		}, func(stage string) error {
			if err := current(); err != nil {
				return err
			}
			latest, err := bonasusData(root, name)
			if err != nil {
				return err
			}
			if (latest == nil) != (data == nil) || !bytes.Equal(data, latest) {
				return errors.New("Bonasus settings changed while saving")
			}
			return root.Rename(stage, name)
		})
	})
}
