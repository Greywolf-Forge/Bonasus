package lsystem

import (
	"fmt"
	"sort"
)

type Part struct {
	Attributes []AttributePayload
	Art        []ArtRefDefinition
}
type Reference struct{ Node, Ordinal int }

type PlotGrowth struct {
	PriorityJitter float32
	CropAreaOffset int32
}

type Definition struct {
	PlotGrowth         PlotGrowth
	Bindings           DefinitionBindings
	Geometry           RootGeometry
	RootAttributes     []AttributePayload
	Nodes, Productions []Part
	References         map[string][]Reference
}

func Compile(source LSystemSourceDocument, root string, domains AttributeDomains) (*Definition, error) {
	bound, err := BindDefinition(source)
	if err != nil {
		return nil, err
	}
	geom, err := CompileRootGeometry(bound, root, domains.Precision)
	if err != nil {
		return nil, err
	}
	d := &Definition{Bindings: bound, Geometry: geom, References: map[string][]Reference{}}
	d.RootAttributes, err = CompileAttributes(bound.Attributes, domains)
	if err != nil {
		return nil, err
	}
	part := func(attrs, arts []LSystemSourceElement) (Part, error) {
		var p Part
		var err error
		p.Attributes, err = CompileAttributes(attrs, domains)
		if err != nil {
			return Part{}, err
		}
		for i, a := range arts {
			r, err := CompileArtRef(a, domains)
			if err != nil {
				return Part{}, fmt.Errorf("ArtRef %d: %w", i, err)
			}
			p.Art = append(p.Art, r)
		}
		return p, nil
	}
	for _, n := range bound.Nodes {
		p, e := part(n.Attributes, n.ArtRefs)
		if e != nil {
			return nil, fmt.Errorf("node %q: %w", n.Name, e)
		}
		d.Nodes = append(d.Nodes, p)
	}
	for _, n := range bound.Productions {
		p, e := part(n.Attributes, n.ArtRefs)
		if e != nil {
			return nil, fmt.Errorf("production %q: %w", n.Name, e)
		}
		d.Productions = append(d.Productions, p)
	}

	type entry struct {
		node, bucket int
		name         string
	}
	entries := make([]entry, len(bound.Nodes))
	count := max(1, (len(entries)+3)/4)
	mask := 1
	for mask+1 < count {
		mask = 2*mask + 1
	}
	for i, n := range bound.Nodes {
		h := uint32(0xdeadbeef)
		step := (len(n.Name) >> 4) + 1
		for j := 0; j <= len(n.Name)-step; j += step {
			h += uint32(n.Name[j])
		}
		b := int(h) & mask
		if b >= count {
			b -= (mask + 1) / 2
		}
		entries[i] = entry{i, b, n.Name}
	}
	sort.Slice(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.bucket != b.bucket {
			return a.bucket < b.bucket
		}
		return a.name < b.name
	})
	for _, e := range entries {
		for i, a := range d.Nodes[e.node].Art {
			d.References[a.Name] = append(d.References[a.Name], Reference{e.node, i})
		}
	}

	for _, v := range d.References {
		if len(v) > 1 {
			first := v[0]
			copy(v, v[1:])
			v[len(v)-1] = first
		}
	}
	return d, nil
}

func (d *Definition) FirstScalarBool(name, key string) (bool, error) {
	refs := d.References[name]
	if len(refs) == 0 {
		return false, nil
	}
	r := refs[0]
	for _, a := range d.Nodes[r.Node].Art[r.Ordinal].Attributes {
		if a.Class == "Scalar" && a.Key == key {
			n, err := scalarInteger(a.Value)
			return n != 0, err
		}
	}
	return false, nil
}
