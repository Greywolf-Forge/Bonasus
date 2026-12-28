package nap

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

func textureRequest(token string) string {
	if strings.HasPrefix(token, "//") || strings.HasPrefix(token, "\\\\") {
		leaf := token[2:]
		if dot := strings.LastIndexByte(leaf, '.'); dot > 0 && dot < len(leaf)-1 && !strings.ContainsAny(leaf, "\\/:\x00") {
			return leaf
		}
	}
	return token
}

func TextureReferences(stream, token string) ([]string, error) {
	stream = strings.ReplaceAll(stream, "\\", "/")
	token = strings.ReplaceAll(textureRequest(token), "\\", "/")
	rooted := false
	if len(token) > 2 && token[1] == ':' && token[2] == '/' && ((token[0] >= 'A' && token[0] <= 'Z') || (token[0] >= 'a' && token[0] <= 'z')) {
		token = token[3:]
		rooted = true
	}
	valid := func(s string) bool {
		if s == "" || strings.ContainsAny(s, ":\x00") {
			return false
		}
		for _, p := range strings.Split(s, "/") {
			if p == "" || p == "." || p == ".." {
				return false
			}
		}
		return true
	}
	if !valid(stream) || !valid(token) {
		return nil, fmt.Errorf("unsupported NIF stream or texture reference %q from %q", token, stream)
	}
	dir, file := path.Dir(stream), path.Base(token)
	var out []string
	add := func(s string) {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if !rooted {
		add(token)
	}
	add(file)
	if !rooted || dir != "." {
		add(path.Join(dir, token))
	}
	add(path.Join(dir, file))
	add(path.Join("Art/Shared", file))
	return out, nil
}
