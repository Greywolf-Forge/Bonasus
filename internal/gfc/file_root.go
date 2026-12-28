package gfc

import (
	"path/filepath"
	"slices"
	"strings"
)

type FolderRoot string

func UserFolderRoot(saves string) FolderRoot {
	return FolderRoot(filepath.Dir(filepath.Dir(filepath.Dir(filepath.Clean(saves)))))
}

func (r FolderRoot) Branch(directory string) []string {
	var branch []string
	for at := filepath.Clean(directory); ; {
		branch = append(branch, at)
		parent := filepath.Dir(at)
		if parent == at {
			return branch
		}
		if rel, ok := r.inside(at); ok && rel == "." {
			return branch
		}
		at = parent
	}
}

func (r FolderRoot) inside(directory string) (string, bool) {
	if r == "" || filepath.Dir(string(r)) == string(r) {
		return "", false
	}
	path, err := filepath.Rel(string(r), directory)
	return path, err == nil && (path == "." || filepath.IsLocal(path))
}

func (r FolderRoot) Shown(directory string) string {
	path, ok := r.inside(directory)
	if !ok {

		if drive := filepath.VolumeName(directory); len(drive) == 2 && directory == drive+string(filepath.Separator) {
			return drive
		}
		return directory
	}
	return strings.ReplaceAll(filepath.Join(filepath.Base(string(r)), path), string(filepath.Separator), `\`)
}

func (r FolderRoot) Typed(text string) string {
	if len(text) == 2 && filepath.VolumeName(text) == text {
		return text + string(filepath.Separator)
	}
	if filepath.IsAbs(text) || r == "" {
		return text
	}
	first, rest, _ := strings.Cut(strings.ReplaceAll(text, `\`, "/"), "/")
	if !strings.EqualFold(first, filepath.Base(string(r))) {
		return text
	}
	return filepath.Join(string(r), rest)
}

func SortFolders(names []string) {
	slices.SortStableFunc(names, func(a, b string) int {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
}
