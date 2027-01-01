// SPDX-License-Identifier: MIT
package assets

import (
	"fmt"
	"strings"
)

func ConfiguredMod(ini string) (string, error) {
	config, err := readINIGroup(ini, "config")
	if err != nil {
		return "", err
	}
	value := strings.Trim(strings.TrimSpace(config["mod"]), `"`)
	name := strings.Trim(strings.ReplaceAll(value, `\`, "/"), "/ ")
	if len(name) > 5 && asciiFold(name[:5]) == "mods/" {
		name = strings.Trim(name[5:], "/ ")
	}
	switch {
	case name == "" || name == "0":
		return "", nil
	case strings.Contains(name, "/") || name == "." || name == "..":
		return "", fmt.Errorf(`invalid Mod setting %q, expected Mods\Name`, value)
	}
	return name, nil
}
