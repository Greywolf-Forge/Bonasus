package gfc

import "errors"

var (
	ErrPropertyClassBinding   = errors.New("class query requires canonical identities and complete receiver metadata")
	ErrPropertyClassAmbiguous = errors.New("class query has source offsets outside the admitted unique-result profile")
)

type propertyClassOffset struct {
	class  *propertyTypeDescriptor
	offset uint32
}
type propertyClassMetadata struct {
	bases    []propertyClassOffset
	entries  []propertyClassOffset
	complete bool
}

func (r *PropertyIDs) LookupClass(name string) (PropertyTypeRef, bool) {
	if r == nil || r.types.root == nil {
		return PropertyTypeRef{}, false
	}
	parent := r.types.root
	for pos := 0; ; {
		start := pos
		for pos < len(name) && name[pos] != '.' && name[pos] != ':' {
			pos++
		}
		if start == pos {
			return PropertyTypeRef{}, false
		}
		child := parent.children[name[start:pos]]
		if child == nil {
			return PropertyTypeRef{}, false
		}
		if pos == len(name) {
			if child.bare == nil || child.bare.kind != 24 || child.bare.class != child {
				return PropertyTypeRef{}, false
			}
			return PropertyTypeRef{child.bare}, true
		}
		sep := name[pos]
		pos++
		if sep == ':' && pos < len(name) && name[pos] == ':' {
			pos++
		}
		parent = child
	}
}

func propertyClassOwner(d *propertyTypeDescriptor) *propertyTypeClass {
	if d == nil || d.kind != 24 || d.class == nil || d.class.bare != d {
		return nil
	}
	n := d.class
	for n.parent != nil {
		n = n.parent
	}
	return n
}

func (r PropertyTypeRef) QueryClassOffset(query PropertyTypeRef) (uint32, bool, error) {
	owner := propertyClassOwner(r.bare)
	if owner == nil || propertyClassOwner(query.bare) != owner {
		return 0, false, ErrPropertyClassBinding
	}
	metadata := r.bare.class.interfaces
	if metadata == nil || !metadata.complete {
		return 0, false, ErrPropertyClassBinding
	}
	var offset uint32
	found := false
	for _, entry := range metadata.entries {
		if entry.class != query.bare {
			continue
		}
		if found && offset != entry.offset {
			return 0, false, ErrPropertyClassAmbiguous
		}
		offset, found = entry.offset, true
	}
	return offset, found, nil
}
