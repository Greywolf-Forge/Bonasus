package nap

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

func TextureReferences(stream, token string) ([]string, error) {
	name := strings.ReplaceAll(token, "\\", "/")
	stream = strings.ReplaceAll(stream, "\\", "/")
	literal := func(s string) bool {
		for _, p := range strings.Split(s, "/") {
			if p == "" || p == "." || p == ".." {
				return false
			}
		}
		return true
	}
	drive := len(name) > 1 && name[1] == ':' && ((name[0] >= 'A' && name[0] <= 'Z') || (name[0] >= 'a' && name[0] <= 'z'))
	if drive {
		name = strings.TrimPrefix(name[2:], "/")
	}
	dir, file := path.Dir(stream), name[strings.LastIndexByte(name, '/')+1:]
	if !literal(stream) || !literal(file) || strings.ContainsAny(stream+name, ":\x00") {
		return nil, fmt.Errorf("unsupported NIF stream or texture reference %q from %q", token, stream)
	}
	var out []string
	add := func(s string) {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	exact := literal(name)
	if asked := strings.TrimPrefix(name, "./"); !drive && literal(asked) {
		add(asked)
	}
	add(file)
	if exact && (!drive || dir != ".") {
		add(path.Join(dir, name))
	}
	add(path.Join(dir, file))
	add(path.Join("Art/Shared", file))
	return out, nil
}
