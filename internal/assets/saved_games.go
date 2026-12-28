package assets

import (
	"os"
	"path/filepath"
)

func PersonalSinglePlayerSaves(personal string) (string, error) {
	root, e := os.OpenRoot(personal)
	if e != nil {
		return "", e
	}
	defer root.Close()
	dir, e := folder(root, "Saves/single")
	if e != nil {
		return "", e
	}
	defer dir.Close()
	return filepath.Abs(dir.Name())
}
