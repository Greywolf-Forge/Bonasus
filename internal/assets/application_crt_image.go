package assets

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func (c *Catalog) ApplicationCRTImage() (image string, err error) {
	executable := c.ApplicationExecutable()
	if executable == "" || !filepath.IsAbs(executable) {
		return "", errors.New("original CRT requires a mounted BTS application executable")
	}
	root, err := os.OpenRoot(filepath.Dir(executable))
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	name, err := storedPath(root, "msvcr71.dll")
	if err != nil {
		return "", fmt.Errorf("BTS original CRT image: %w", err)
	}
	info, err := root.Stat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("BTS original CRT image is not a regular file")
	}
	return filepath.Join(root.Name(), filepath.FromSlash(name)), nil
}
