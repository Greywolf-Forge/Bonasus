package assets

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const PersonalPrefix = `X5:Personal\`

func (c *Catalog) GameFile(name string) (*os.File, error) {
	if c == nil {
		return nil, errors.New("game file requires the mounted application catalog")
	}
	if strings.IndexByte(name, 0) >= 0 {
		return nil, errors.New("game file name contains NUL")
	}
	missing := &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	directory := ""
	mod, err := c.ModPath(true)
	if err != nil {
		return nil, err
	}
	if rest, ok := strings.CutPrefix(name, PersonalPrefix); ok {
		directory, name = c.personalDirectory, rest
	} else if rest, ok := strings.CutPrefix(name, mod); ok && c.personalMod != "" {
		directory, name = c.personalMod, rest
	} else if c.installationDirectory != "" {
		directory = filepath.Join(c.installationDirectory, "Beyond the Sword")
	}
	name = path.Clean(strings.ReplaceAll(name, `\`, "/"))
	if directory == "" || !fs.ValidPath(name) || strings.Contains(name, ":") {
		return nil, missing
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	actual, err := resolveCase(root, name)
	if err != nil {
		if isMissing(err) {
			return nil, missing
		}
		return nil, err
	}
	return root.Open(actual)
}

func (c *Catalog) PersonalSettings(name string, create bool) (*os.Root, string, error) {
	rest, personal := strings.CutPrefix(name, PersonalPrefix)
	rest = strings.ReplaceAll(rest, "\\", "/")
	parts := strings.Split(rest, "/")
	if c == nil || c.personalDirectory == "" || !personal || !fs.ValidPath(rest) ||
		strings.ContainsAny(rest, ":\x00") || len(parts) != 3 ||
		asciiFold(parts[1]) != "settings" || asciiFold(path.Ext(parts[2])) != ".ini" {
		return nil, "", errors.New("invalid personal settings path")
	}
	root, err := os.OpenRoot(c.personalDirectory)
	if err != nil {
		return nil, "", err
	}
	for _, part := range parts[:2] {
		actual, err := storedPath(root, part)
		if errors.Is(err, fs.ErrNotExist) && create {
			actual, err = part, root.Mkdir(part, 0700)
		}
		if err == nil {
			var entry fs.FileInfo
			entry, err = root.Lstat(actual)
			if err == nil && !entry.IsDir() {
				err = errors.New("private settings component is not a directory")
			}
		}
		if err != nil {
			root.Close()
			return nil, "", err
		}
		child, err := root.OpenRoot(actual)
		root.Close()
		if err != nil {
			return nil, "", err
		}
		root = child
	}
	base, err := storedPath(root, parts[2])
	if errors.Is(err, fs.ErrNotExist) && create {
		return root, parts[2], nil
	}
	if err != nil {
		root.Close()
		return nil, "", err
	}
	return root, base, nil
}
