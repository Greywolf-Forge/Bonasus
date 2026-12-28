package gfc

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	ErrPropertyType        = errors.New("GProperty type prefix produced a NULL descriptor")
	ErrPropertyTypeProfile = errors.New("GProperty type operation is outside the admitted unannotated profile")
	ErrPropertyTypeBounds  = errors.New("GProperty type caller requires unavailable bytes beyond its C string")
)

type PropertyTypeRef struct{ bare *propertyTypeDescriptor }

func (r PropertyTypeRef) IsNull() bool { return r.bare == nil }

type PropertyTypeDescription struct {
	Kind        uint8
	ClassName   string
	Element     PropertyTypeRef
	ArrayExtent uint32
}

func (r PropertyTypeRef) Describe() (PropertyTypeDescription, bool) {
	if r.bare == nil {
		return PropertyTypeDescription{}, false
	}
	d := PropertyTypeDescription{Kind: r.bare.kind, Element: PropertyTypeRef{r.bare.element}, ArrayExtent: r.bare.extent}
	if n := r.bare.class; n != nil {
		var parts []string
		for ; n.parent != nil; n = n.parent {
			parts = append(parts, n.name)
		}
		for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
			parts[i], parts[j] = parts[j], parts[i]
		}
		d.ClassName = strings.Join(parts, ".")
	}
	return d, true
}

type propertyTypeDescriptor struct {
	kind    uint8
	element *propertyTypeDescriptor
	extent  uint32
	class   *propertyTypeClass
}
type propertyTypeClass struct {
	parent     *propertyTypeClass
	name       string
	children   map[string]*propertyTypeClass
	bare       *propertyTypeDescriptor
	interfaces *propertyClassMetadata
}
type propertyTypeKey struct {
	kind    uint8
	element *propertyTypeDescriptor
	extent  uint32
}
type propertyTypes struct {
	root      *propertyTypeClass
	primitive [13]*propertyTypeDescriptor
	shapes    map[propertyTypeKey]*propertyTypeDescriptor
	namespace *propertyTypeDescriptor
}

var propertyPrimitiveNames = [13]string{"", "v", "b", "u8", "i8", "u16", "i16", "u32", "i32", "u64", "i64", "f", "d"}

func (r *propertyTypes) init() {
	if r.root != nil {
		return
	}
	r.root = &propertyTypeClass{children: make(map[string]*propertyTypeClass)}
	r.root.bare = &propertyTypeDescriptor{kind: 25, class: r.root}
	r.shapes = make(map[propertyTypeKey]*propertyTypeDescriptor)
	for kind := 1; kind <= 12; kind++ {
		r.primitive[kind] = &propertyTypeDescriptor{kind: uint8(kind)}
	}
	c, _ := r.class("GPropertyNamespace")
	r.namespace = r.shape(13, c, 0)
}
func (r *propertyTypes) shape(kind uint8, element *propertyTypeDescriptor, extent uint32) *propertyTypeDescriptor {
	key := propertyTypeKey{kind, element, extent}
	if old := r.shapes[key]; old != nil {
		return old
	}
	d := &propertyTypeDescriptor{kind: kind, element: element, extent: extent}
	r.shapes[key] = d
	return d
}

func (r *propertyTypes) class(name string) (*propertyTypeDescriptor, error) {
	parent := r.root
	for pos := 0; ; {
		start := pos
		for pos < len(name) && name[pos] != '.' && name[pos] != ':' {
			pos++
		}
		if start == pos {
			return nil, ErrPropertyType
		}
		part := name[start:pos]
		last := pos == len(name)
		child := parent.children[part]
		if child == nil {
			child = &propertyTypeClass{parent: parent, name: strings.Clone(part), children: make(map[string]*propertyTypeClass)}
			kind := uint8(25)
			if last {
				kind = 24
			}
			child.bare = &propertyTypeDescriptor{kind: kind, class: child}
			parent.children[part] = child
		}
		if last {
			child.bare.kind = 24
			return child.bare, nil
		}
		sep := name[pos]
		pos++
		if sep == ':' && pos < len(name) && name[pos] == ':' {
			pos++
		}
		parent = child
	}
}
func propertyTypeDelimiter(b byte) bool {
	switch b {
	case 0, ' ', '(', ')', ',', '<', '>':
		return true
	}
	return false
}
func propertyTypeOutside(why string) error { return fmt.Errorf("%w: %s", ErrPropertyTypeProfile, why) }
func propertyTypeUnavailable() error {
	return errors.Join(ErrPropertyTypeProfile, ErrPropertyTypeBounds)
}

func (r *propertyTypes) parse(input string, pos int) (*propertyTypeDescriptor, int, error) {
	start := pos
	if pos >= len(input) {
		return nil, start, ErrPropertyType
	}
	if input[pos] == '[' || input[pos] == ',' {
		return nil, start, propertyTypeOutside("annotation prefix")
	}
	for pos < len(input) && !propertyTypeDelimiter(input[pos]) {
		pos++
	}
	token := input[start:pos]
	if token == "" {
		return nil, start, ErrPropertyType
	}
	var bare *propertyTypeDescriptor
	for kind := 1; kind <= 12; kind++ {
		if token == propertyPrimitiveNames[kind] {
			bare = r.primitive[kind]
			break
		}
	}
	if bare == nil {
		switch token {
		case "c":
			if pos >= len(input) || input[pos] != ' ' {
				return nil, start, ErrPropertyType
			}
			pos++
			nameStart := pos
			for pos < len(input) && !propertyTypeDelimiter(input[pos]) {
				pos++
			}
			if nameStart == pos {
				return nil, start, ErrPropertyType
			}
			name := input[nameStart:pos]
			if pos < len(input) && input[pos] == '<' {
				return nil, start, propertyTypeOutside("class template form")
			}
			var err error
			bare, err = r.class(name)
			if err != nil {
				return nil, start, err
			}
		case "p", "r", "a":
			if pos >= len(input) || input[pos] != '<' {
				return nil, start, ErrPropertyType
			}
			pos++
			var extent uint32
			if token == "a" {
				var err error
				extent, err = propertyArrayExtent(input[pos:])
				if err != nil {
					return nil, start, err
				}
				comma := strings.IndexByte(input[pos:], ',')
				if comma < 0 {
					return nil, start, propertyTypeUnavailable()
				}
				pos += comma + 1
			}
			children, end, err := r.list(input, pos)
			if err != nil {
				return nil, start, err
			}
			if len(children) == 0 {
				return nil, start, ErrPropertyType
			}
			if end >= len(input) {
				return nil, start, propertyTypeUnavailable()
			}

			pos = end + 1
			kind := uint8(13)
			if token == "r" {
				kind = 14
			}
			if token == "a" {
				kind = 15
			}
			bare = r.shape(kind, children[0], extent)
		default:
			return nil, start, ErrPropertyType
		}
	}
	if pos < len(input) && input[pos] == '(' {
		return nil, start, propertyTypeOutside("callable form")
	}
	return bare, pos, nil
}
func (r *propertyTypes) list(input string, pos int) ([]*propertyTypeDescriptor, int, error) {
	var out []*propertyTypeDescriptor
	for {
		for pos < len(input) && input[pos] == ' ' {
			pos++
		}
		if pos >= len(input) || input[pos] == '>' || input[pos] == ')' {
			return out, pos, nil
		}
		item, next, err := r.parse(input, pos)
		if err != nil {
			return out, pos, err
		}
		if item == nil || next <= pos {
			return out, pos, ErrPropertyType
		}
		out = append(out, item)
		pos = next

		if pos < len(input) && input[pos] == ',' {
			pos++
		}
	}
}
func propertyArrayExtent(input string) (uint32, error) {
	pos := 0
	for pos < len(input) && strings.ContainsRune(" \t\r\n\v\f", rune(input[pos])) {
		pos++
	}
	start := pos
	if pos < len(input) && (input[pos] == '+' || input[pos] == '-') {
		pos++
	}
	digits := pos
	for pos < len(input) && input[pos] >= '0' && input[pos] <= '9' {
		pos++
	}
	if pos == digits {
		return 0, nil
	}
	value, err := strconv.ParseInt(input[start:pos], 10, 32)
	if err != nil {
		return 0, propertyTypeOutside("MSVCR71 atoi overflow has no qualified result")
	}
	return uint32(int32(value)), nil
}
func (r *propertyTypes) parseSignature(signature string) (PropertyTypeRef, error) {
	if end := strings.IndexByte(signature, 0); end >= 0 {
		signature = signature[:end]
	}
	bare, _, err := r.parse(signature, 0)
	return PropertyTypeRef{bare}, err
}
