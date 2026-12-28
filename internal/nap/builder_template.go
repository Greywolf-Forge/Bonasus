// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"strings"
)

func BuilderReference(target string) (string, string, error) {
	path, selector, named := strings.Cut(target, "::")
	if path == "" || (named && selector == "") {
		return "", "", fmt.Errorf("invalid builder reference %q", target)
	}
	return path, selector, nil
}

func (r *Rig) FirstBuilderGeometry() (*RestShape, NIFTransformRaw, error) {
	return r.BuilderGeometry("")
}

func (r *Rig) BuilderGeometry(selector string) (*RestShape, NIFTransformRaw, error) {
	if r == nil || r.geometry == nil || len(r.geometry.Walk.Roots) == 0 {
		return nil, NIFTransformRaw{}, errors.New("missing builder scene root")
	}
	w := r.geometry.Walk
	root := int(w.Roots[0].Value)
	if selector != "" {
		key := avASCIIName(selector)
		root = r.firstObject(func(j int) bool { return avASCIIName(w.Records[j].Name) == key })
		if root < 0 {
			return nil, NIFTransformRaw{}, fmt.Errorf("no builder selector %q", selector)
		}
	}
	i := r.firstIn(root, func(j int) bool {
		switch w.Records[j].Type {
		case "NiTriShape", "NiTriStrips", "NiParticleSystem", "NiMeshParticleSystem":
			return true
		}
		return false
	})
	if i < 0 || r.geometry.Walk.Records[i].Local == nil {
		return nil, NIFTransformRaw{}, errors.New("city builder model has no geometry with a local transform")
	}
	for k := range r.shapes {
		if int(r.shapes[k].Object) == i {
			return &r.shapes[k], *r.geometry.Walk.Records[i].Local, nil
		}
	}
	return nil, NIFTransformRaw{}, errors.New("missing selected city builder geometry")
}
