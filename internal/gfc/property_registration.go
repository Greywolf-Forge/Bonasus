package gfc

import (
	"encoding/binary"
	"errors"
	"slices"
	"sort"
	"strings"
)

const PropertyNamespaceSignature = "p<c GPropertyNamespace>"

type PropertyDeclaration struct{ Name, Signature, Namespaces string }
type PropertyDescription struct {
	ID, Parent          uint16
	Name                string
	Type                PropertyTypeRef
	Namespace, Complete bool
	Namespaces, Members []uint16
}
type propertyNamespaceMetadata struct{ words []uint16 }

func (r *PropertyIDs) Describe(id uint16) (PropertyDescription, bool) {
	if r == nil || id == 0 || int(id) >= len(r.nodes) {
		return PropertyDescription{}, false
	}
	n := &r.nodes[id]
	d := PropertyDescription{ID: id, Parent: n.parent, Name: r.name(id), Type: n.dataType, Namespace: n.namespace, Complete: n.complete, Members: slices.Clone(n.members)}
	if n.metadata != nil {
		d.Namespaces = slices.Clone(n.metadata.words)
	}
	return d, true
}
func (r *PropertyIDs) name(id uint16) string {
	var parts []string
	for id > 1 {
		n := r.nodes[id]
		parts = append(parts, n.segment)
		id = n.parent
	}
	slices.Reverse(parts)
	return strings.Join(parts, "_")
}
func propertyAssociationNames(value string) []string {
	return strings.FieldsFunc(value, func(c rune) bool { return c == ',' || c == ' ' || c == '\t' })
}

func (r *PropertyIDs) preflight(names []string) error {
	planned := make(map[string]struct{})
	next := len(r.nodes)
	if next == 0 {
		next = 2
	}
	for _, name := range names {
		parts, ok := propertyIDSegments(name)
		if !ok {
			return ErrPropertyIDProfile
		}
		for i := range parts {
			prefix := strings.Join(parts[:i+1], "_")
			var id uint16
			if r.Lookup(prefix, &id) {
				if r.nodes[id].pending != nil {
					return r.nodes[id].pending
				}
				continue
			}
			planned[prefix] = struct{}{}
		}
	}
	if uint64(next)+uint64(len(planned)) > 1<<16 {
		return ErrPropertyIDCapacity
	}
	return nil
}
func (r *PropertyIDs) initialize() {
	if len(r.nodes) != 0 {
		return
	}
	r.types.init()
	r.metadata = make(map[string]*propertyNamespaceMetadata)
	r.nodes = make([]propertyIDNode, 2)
	r.nodes[1] = propertyIDNode{namespace: true, dataType: PropertyTypeRef{r.types.namespace}, complete: true}
	r.finalize(1, nil)
}
func (r *PropertyIDs) allocate(parent uint16, segment string) uint16 {
	id := uint16(len(r.nodes))
	r.nodes = append(r.nodes, propertyIDNode{parent: parent, segment: strings.Clone(segment)})
	if r.nodes[parent].children == nil {
		r.nodes[parent].children = make(map[string]uint16)
	}
	r.nodes[parent].children[segment] = id
	return id
}

func (r *PropertyIDs) associate(member, namespace uint16, incoming *[]uint16) bool {
	if namespace == 0 || !r.nodes[namespace].namespace {
		return false
	}
	n := &r.nodes[namespace]
	at, present := slices.BinarySearch(n.members, member)
	if present {
		return false
	}
	n.members = slices.Insert(n.members, at, member)
	*incoming = append(*incoming, namespace)
	if n.metadata != nil {
		*incoming = append(*incoming, n.metadata.words...)
	}
	return true
}
func (r *PropertyIDs) finalize(id uint16, incoming []uint16) {
	var words []uint16
	if old := r.nodes[id].metadata; old != nil {
		words = append(words, old.words...)
	}
	words = append(words, incoming...)
	sort.Slice(words, func(i, j int) bool { return words[i] < words[j] })
	raw := make([]byte, len(words)*2)
	for i, v := range words {
		binary.LittleEndian.PutUint16(raw[2*i:], v)
	}
	key := string(raw)
	record := r.metadata[key]
	if record == nil {
		record = &propertyNamespaceMetadata{words: words}
		r.metadata[key] = record
	}
	r.nodes[id].metadata = record
}

func (r *PropertyIDs) Register(declaration PropertyDeclaration) (uint16, error) {
	if r == nil {
		return 0, ErrPropertyIDOwner
	}
	parts, valid := propertyIDSegments(declaration.Name)
	if !valid {
		return 0, ErrPropertyIDProfile
	}
	var existing uint16
	if r.Lookup(declaration.Name, &existing) {
		return existing, r.nodes[existing].pending
	}
	extras := propertyAssociationNames(declaration.Namespaces)
	if err := r.preflight(append([]string{declaration.Name}, extras...)); err != nil {
		return 0, err
	}
	r.initialize()
	parent := uint16(1)
	for i, part := range parts {
		if child, found := r.nodes[parent].children[part]; found {
			parent = child
			continue
		}
		id := r.allocate(parent, part)
		if i+1 < len(parts) {
			r.nodes[id].dataType = PropertyTypeRef{r.types.namespace}
			var inherited []uint16
			r.associate(id, parent, &inherited)
			r.finalize(id, inherited)
			r.nodes[id].namespace = true
			r.nodes[id].complete = true
			parent = id
			continue
		}
		typ, typeErr := r.types.parseSignature(declaration.Signature)
		if errors.Is(typeErr, ErrPropertyTypeProfile) {
			r.nodes[id].pending = typeErr
			return id, typeErr
		}
		r.nodes[id].dataType = typ
		r.nodes[id].namespace = typ.bare == r.types.namespace
		var inherited []uint16
		r.associate(id, parent, &inherited)
		for _, name := range extras {
			namespace, err := r.Register(PropertyDeclaration{Name: name, Signature: PropertyNamespaceSignature})
			if err != nil {
				r.nodes[id].pending = err
				return id, err
			}
			r.associate(id, namespace, &inherited)
		}
		r.finalize(id, inherited)
		r.nodes[id].complete = true
		return id, typeErr
	}
	return parent, nil
}
