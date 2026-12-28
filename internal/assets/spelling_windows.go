package assets

import (
	"io/fs"
	"os"
	"strings"
	"syscall"

	"bonasusx5/internal/platform"
)

func physicalComponent(root *os.Root, dir, part, next string) (string, error) {
	if dir == "" {
		dir = "."
	}
	return physicalChild(root, dir, part)
}

func resolveLooseAsset(root *os.Root, name string) (string, error) {
	if strings.ContainsAny(name, `*?<>|"`) {
		return "", fs.ErrNotExist
	}
	return resolveCase(root, name)
}

func personalModPath(mounted, _ string) string {
	return mounted + string(os.PathSeparator)
}

func looseSourcePath(root *os.Root, file *os.File, name string) (string, error) {
	final, err := platform.FinalPath(file)
	if err != nil {
		return "", err
	}

	parts := strings.Split(name, "/")
	for i := len(parts) - 1; i >= 0; i-- {
		k := strings.LastIndexByte(final, '\\')
		if k < 0 || !strings.EqualFold(parts[i], final[k+1:]) {

			return storedPath(root, name)
		}
		key, err := syscall.UTF16PtrFromString(final)
		if err != nil {
			return "", err
		}
		var data syscall.Win32finddata
		h, err := syscall.FindFirstFile(key, &data)
		if err != nil {
			return "", err
		}
		if err = syscall.FindClose(h); err != nil {
			return "", err
		}
		parts[i] = syscall.UTF16ToString(data.FileName[:])
		final = final[:k]
	}
	return strings.Join(parts, "/"), nil
}
