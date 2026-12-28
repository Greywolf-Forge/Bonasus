package assets

import (
	"errors"
	"strings"
)

func (c *Catalog) InitialFullscreen() (bool, error) {
	if c == nil {
		return false, errors.New("fullscreen requires the selected application configuration")
	}
	value := strings.TrimSpace(c.fullscreen)
	if value == "" {
		value = "1"
	}
	if value == "ask" {
		return false, errors.New("CONFIG/FullScreen=ask requires the unimplemented startup fullscreen prompt")
	}
	return iniNonzero(value), nil
}

func (c *Catalog) ApplicationINIPath() string {
	if c == nil {
		return ""
	}
	return c.applicationINI
}

func (c *Catalog) DocumentsDirectory() string {
	if c == nil {
		return ""
	}
	return c.documentsDirectory
}
