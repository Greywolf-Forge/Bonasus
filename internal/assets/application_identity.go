package assets

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func (c *Catalog) InstallationDirectory() string { return c.installationDirectory }

func (c *Catalog) ApplicationExecutable() string {
	if c == nil {
		return ""
	}
	return c.applicationExecutable
}

func InstallationForHost(host string) (string, error) {
	dir := filepath.Dir(host)
	if filepath.Base(dir) == "bin" {
		dir = filepath.Dir(dir)
	}
	if asciiFold(filepath.Base(dir)) != "beyond the sword" {
		return "", nil
	}
	root := filepath.Dir(dir)
	installation, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer installation.Close()
	exe, err := resolveApplicationExecutable(installation, filepath.Base(dir))
	if err != nil || exe == "" {
		return "", err
	}
	return root, nil
}

func resolveApplicationExecutable(installation *os.Root, btsDirectory string) (string, error) {
	name, err := storedPath(installation, path.Join(btsDirectory, "Civ4BeyondSword.exe"))
	if isMissing(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("BTS application executable: %w", err)
	}
	info, err := installation.Stat(name)
	if err != nil {
		return "", fmt.Errorf("BTS application executable: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("BTS application executable %q is not a regular file", name)
	}
	executable, err := filepath.Abs(filepath.Join(installation.Name(), filepath.FromSlash(name)))
	if err != nil {
		return "", fmt.Errorf("BTS application executable: %w", err)
	}
	if strings.IndexByte(executable, 0) >= 0 || !utf8.ValidString(executable) {
		return "", fmt.Errorf("BTS application executable path must be UTF-8 without NUL")
	}
	return executable, nil
}
