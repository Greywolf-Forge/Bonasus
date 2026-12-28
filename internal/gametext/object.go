package gametext

import (
	"fmt"
	"strings"
)

func (c *Catalog) objectValue(key string, noSubs bool) (string, error) {
	v, err := c.template(key, noSubs)
	if err != nil {
		return "", err
	}
	if noSubs {
		return v, nil
	}
	for i := 0; i < len(v); i++ {
		if v[i] != '%' {
			continue
		}
		if i+1 < len(v) && v[i+1] == '%' {
			i++
			continue
		}
		if i+1 < len(v) && strings.ContainsRune("dsDfF[", rune(v[i+1])) {
			return "", fmt.Errorf("object %q requires arguments", key)
		}
	}
	return strings.ReplaceAll(v, "%%", "%"), nil
}
func (c *Catalog) Object(key string, form uint32, noSubs bool) (string, error) {
	v, e := c.objectValue(key, noSubs)
	if e != nil {
		return "", e
	}
	return selectForm(v, form), nil
}
func selectForm(v string, form uint32) string {
	first, rest, found := strings.Cut(v, ":")
	if !found || form == 0 {
		return first
	}
	for i := uint32(1); len(rest) > 0; i++ {
		current, more, _ := strings.Cut(rest, ":")
		if i == form {
			return current
		}
		rest = more
	}
	return first
}
func (c *Catalog) Forms(key string) (int, error) {
	v, e := c.objectValue(key, false)
	if e != nil {
		return 0, e
	}
	return 1 + strings.Count(v, ":"), nil
}
