package gfc

import (
	"errors"
)

var (
	ErrPropertyIDProfile  = errors.New("GPropertyId name is outside the admitted ASCII segment profile")
	ErrPropertyIDCapacity = errors.New("GPropertyId registration exceeds the admitted WORD allocation domain")
	ErrPropertyIDOwner    = errors.New("GPropertyId registration has no registry owner")
)

type propertyIDNode struct {
	parent    uint16
	segment   string
	namespace bool
	children  map[string]uint16
	dataType  PropertyTypeRef
	metadata  *propertyNamespaceMetadata
	members   []uint16
	complete  bool
	pending   error
}

type PropertyIDs struct {
	nodes    []propertyIDNode
	types    propertyTypes
	metadata map[string]*propertyNamespaceMetadata
}

func propertyIDSegments(name string) ([]string, bool) {
	if name == "" {
		return nil, false
	}
	start := 0
	var segments []string
	for i := 0; i < len(name); i++ {
		b := name[i]
		if b == '_' {
			if i == start {
				return nil, false
			}
			segments = append(segments, name[start:i])
			start = i + 1
			continue
		}
		if !(b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9') {
			return nil, false
		}
	}
	if start == len(name) {
		return nil, false
	}
	return append(segments, name[start:]), true
}

func (r *PropertyIDs) RegisterVoid(name string) (uint16, error) {
	return r.Register(PropertyDeclaration{Name: name, Signature: "v"})
}

func (r *PropertyIDs) Lookup(name string, out *uint16) bool {
	if r == nil || len(r.nodes) == 0 || out == nil {
		return false
	}
	segments, valid := propertyIDSegments(name)
	if !valid {
		return false
	}
	parent := uint16(1)
	for _, segment := range segments {
		child, found := r.nodes[parent].children[segment]
		if !found {
			return false
		}
		parent = child
	}
	*out = parent
	return true
}
