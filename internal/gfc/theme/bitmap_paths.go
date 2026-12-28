package theme

import (
	"maps"
	"slices"
)

func (s Style) BitmapPaths() (namespace string, paths []string) {
	if s.registry == nil {
		return "", nil
	}
	found := make(map[string]struct{})
	var visit func(value)
	visit = func(v value) {
		if v.kind == call && v.name == "GBitmap" && len(v.args) != 0 {
			if file := v.args[0]; file.kind == literal && validBitmapPath(file.name) {
				found[file.name] = struct{}{}
			}
		}
		for _, child := range v.args {
			visit(child)
		}
		for _, child := range v.fields {
			visit(child)
		}
	}
	for _, scope := range s.registry.scopes {
		for _, prop := range scope.props {
			visit(prop)
		}
	}
	return s.registry.namespace, slices.Sorted(maps.Keys(found))
}
