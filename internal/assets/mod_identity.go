package assets

import "errors"

func (c *Catalog) ModPath(full bool) (string, error) {
	if c == nil {
		return "", errors.New("mod getter requires the mounted application catalog")
	}
	if c.modName == "" {
		return "", nil
	}
	short := "Mods\\" + c.modName + "\\"
	if !full || c.personalMod == "" {
		return short, nil
	}
	return personalModPath(c.personalMod, short), nil
}
