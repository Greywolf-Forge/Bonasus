// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type ffontGenerated struct {
	font           *FFont
	flags          uint32
	initialColor   nap.NIFVec4
	logicalQuads   uint32
	cursor         uint32
	capacity       uint32
	positions      []nap.NIFVec3
	uv             []nap.NIFVec2
	colors         []nap.NIFVec4
	indices        []uint16
	shape          nap.CurrentAVSlot
	data           *nap.CurrentGeometryData
	lineCoord      float32
	trailingSpaces int32

	reserveEntered bool
	returned       bool
	destroyed      bool
}

func newFFontGenerated(font *FFont, flags uint32, color nap.NIFVec4) *ffontGenerated {
	return &ffontGenerated{font: font, flags: flags, initialColor: color}
}

func (g *ffontGenerated) reserveFresh(tree *nap.CurrentTree, requested uint32) error {
	if g == nil || g.reserveEntered || g.data != nil || !g.shape.Borrow().IsNull() {
		return errors.New("FFont reserve requires its fresh generated owner")
	}
	g.reserveEntered = true
	g.logicalQuads = requested
	count := requested
	if count == 0 {
		count = 1
	}

	if uint64(count)*64+4 > math.MaxUint32 {
		return errors.New("FFont geometry allocation leaves the source DWORD extent domain")
	}
	vertices := int(uint64(count) * 4)
	g.positions = make([]nap.NIFVec3, vertices)
	g.uv = make([]nap.NIFVec2, vertices)
	g.colors = make([]nap.NIFVec4, vertices)
	g.indices = make([]uint16, int(uint64(count)*6))
	g.capacity = count
	if requested == 0 {

		g.logicalQuads = 1
		g.cursor++
		for i := range g.positions {
			g.positions[i] = nap.NIFVec3{}
			g.uv[i] = nap.NIFVec2{}
			g.colors[i] = nap.NIFVec4{}
		}
		for i := range g.indices {
			g.indices[i] = 0
		}
	}
	raw := nap.NIFTriShapeDataRaw{
		NIFGeometryDataRaw: nap.NIFGeometryDataRaw{
			VertexCount: uint16(uint64(count) * 4),
			HasVertices: true, Vertices: g.positions,
			HasVertexColors: true, VertexColors: g.colors,
			DataFlags: 1, UVSets: [][]nap.NIFVec2{g.uv},
		},
		TriangleCount: uint16(uint64(count) * 2),
		HasTriangles:  true, TriangleIndices: g.indices,
	}

	data, err := tree.NewDynamicTriShapeData(raw, 0, 0)
	if err != nil {
		return err
	}
	g.data = data
	return data.Retain()
}

func (g *ffontGenerated) emitQuad(top, left, width, height, v, u, du, dv float32, color nap.NIFVec4) error {
	if g == nil || g.data == nil || g.destroyed {
		return errors.New("FFont quad has no live generated Data")
	}
	k := uint64(g.cursor)
	if k >= uint64(g.capacity) {
		return errors.New("FFont emitter reached outside its allocated quad storage")
	}
	return g.data.WriteDynamicGeometryStreams(func(p []nap.NIFVec3, uv []nap.NIFVec2, colors []nap.NIFVec4, indices []uint16) error {
		at, indexAt := int(k*4), int(k*6)
		if at+4 > len(p) || at+4 > len(uv) || at+4 > len(colors) || indexAt+6 > len(indices) {
			return errors.New("FFont Data no longer has the reached physical stream extents")
		}

		bottom := ffontSub(float64(top), float64(height))
		p[at] = nap.NIFVec3{X: left, Y: 0, Z: top}
		uv[at] = nap.NIFVec2{X: u, Y: v}
		colors[at] = color

		p[at+1] = nap.NIFVec3{X: left, Y: 0, Z: float32(bottom)}
		uv[at+1].X = u
		vBottom := ffontAdd(float64(v), float64(dv))
		uv[at+1].Y = float32(vBottom)
		colors[at+1] = color

		right := ffontAdd(float64(left), float64(width))

		storedRight := float32(right)
		p[at+2] = nap.NIFVec3{X: float32(right), Y: 0, Z: float32(bottom)}
		uRight := ffontAdd(float64(u), float64(du))
		storedU := float32(uRight)
		uv[at+2] = nap.NIFVec2{X: float32(uRight), Y: float32(vBottom)}
		colors[at+2] = color

		p[at+3] = nap.NIFVec3{X: storedRight, Y: 0, Z: top}
		uv[at+3] = nap.NIFVec2{X: storedU, Y: v}
		colors[at+3] = color
		base := uint32(g.cursor * 4)
		indices[indexAt] = uint16(base)
		indices[indexAt+1] = uint16(base + 1)
		indices[indexAt+2] = uint16(base + 2)
		indices[indexAt+3] = uint16(base + 2)
		indices[indexAt+4] = uint16(base + 3)
		indices[indexAt+5] = uint16(base)
		g.cursor++
		return nil
	})
}

func (g *ffontGenerated) finalize(tree *nap.CurrentTree, origin nap.NIFVec3) error {
	if g == nil || g.data == nil || g.destroyed {
		return errors.New("FFont finalization has no constructed Data")
	}
	if err := g.data.SetDynamicActiveVertices(uint16(uint64(g.logicalQuads) * 4)); err != nil {
		return err
	}
	if err := g.data.SetDynamicActiveTriangles(uint16(uint64(g.logicalQuads) * 2)); err != nil {
		return err
	}
	ref := g.shape.Borrow()
	if ref.IsNull() {
		id, err := tree.NewGeometryFromData(g.data)
		if err != nil {
			return err
		}
		ref, err = tree.AVReference(id)
		if err != nil {
			return err
		}
		if err := g.shape.Set(ref); err != nil {
			return err
		}
		last := 2
		if g.flags&0x10 != 0 {
			last = 3
		}
		for _, slot := range []int{0, 1, last} {
			if err := tree.AttachPropertyReference(id, g.font.properties[slot].Borrow()); err != nil {
				return err
			}
		}
		if err := tree.PrepareUnitProperties(id); err != nil {
			return err
		}
		if g.font.optional != nil {
			return errors.New("FFont reached an unqualified non-NULL optional +70 provider")
		}
	} else {
		if err := g.data.MaskConsistency(0xffff, 0x0d); err != nil {
			return err
		}
		if err := ref.SetGeometryData(g.data); err != nil {
			return err
		}
	}

	data, err := ref.PhysicalGeometryData()
	if err != nil {
		return err
	}
	if data == nil {
		return errors.New("FFont final bound reached NULL physical Geometry Data")
	}
	boundOrigin := g.font.process.issuer.ConstructionProfile().AVOrigin
	if g.font.metrics == nil || !g.font.metrics.lineHeightKnown {
		return errors.New("FFont final bound reads unwritten font line height")
	}
	radius := float32(pc24.MulWide(float64(g.logicalQuads), float64(g.font.metrics.lineHeight)))
	if err := data.StoreBound(nap.NIFBoundingSphere{
		Center: nap.NIFVec3{X: boundOrigin.X, Y: boundOrigin.Y, Z: boundOrigin.Z},
		Radius: radius,
	}); err != nil {
		return err
	}

	for component, value := range []float32{origin.X, origin.Y, origin.Z} {
		if err := ref.StoreMeshUpdateLocalTranslation(component, value); err != nil {
			return err
		}
	}
	g.returned = true
	return nil
}

func (g *ffontGenerated) destroy() error {
	if g == nil || g.destroyed {
		return nil
	}
	if !g.returned {
		return errors.New("FFont generated builder has no normal return to destroy")
	}
	if g.data != nil {
		if err := g.data.Release(); err != nil {
			return err
		}
		g.data = nil
	}
	if err := g.shape.Clear(); err != nil {
		return err
	}
	g.destroyed = true
	return nil
}
