package assets

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func (c *Catalog) UserProfileName() []byte {
	if c.userProfile == "" {
		return []byte("Default Profile")
	}
	return []byte(c.userProfile)
}

func ProfileFile(local, name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, ":/\\\x00") {
		return "", fmt.Errorf("invalid selected PFL name %q", name)
	}
	return optionalProfilePath(local, path.Join("Profiles", name+".pfl"))
}

func optionalProfilePath(local, logical string) (string, error) {
	root, e := os.OpenRoot(local)
	if isMissing(e) {
		return "", nil
	}
	if e != nil {
		return "", e
	}
	defer root.Close()
	filename, e := storedPath(root, logical)
	if isMissing(e) {
		return "", nil
	}
	if e != nil {
		return "", e
	}
	info, e := root.Lstat(filename)
	if e != nil {
		return "", e
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("selected file %q is not a regular file", filename)
	}
	return filepath.Join(local, filepath.FromSlash(filename)), nil
}

func (c *Catalog) DebugResolution() (int32, int32) { return c.screenWidth, c.screenHeight }
