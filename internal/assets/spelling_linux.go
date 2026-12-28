package assets

import (
	"os"
	"path/filepath"
	"strings"
)

func physicalComponent(root *os.Root, dir, part, next string) (string, error) {
	return resolveCase(root, next)
}

func resolveLooseAsset(root *os.Root, name string) (string, error) {
	return resolveCase(root, name)
}

func personalModPath(mounted, short string) string {
	profile := filepath.Dir(filepath.Dir(mounted))
	parts := strings.Split(filepath.ToSlash(profile), "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if parts[i] == "drive_c" {
			drive := strings.Join(parts[:i+1], "/")
			cAlias, e1 := os.Stat(filepath.Join(filepath.Dir(drive), "dosdevices", "c:"))
			physical, e2 := os.Stat(drive)
			if e1 != nil || e2 != nil || !os.SameFile(cAlias, physical) {
				continue
			}
			suffix := strings.Join(parts[i+1:], "\\")
			if suffix != "" {
				suffix += "\\"
			}
			return "C:\\" + suffix + short
		}
	}
	return filepath.ToSlash(mounted) + "/"
}

func looseSourcePath(_ *os.Root, _ *os.File, name string) (string, error) {
	return name, nil
}
