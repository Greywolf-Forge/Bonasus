// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type ffontCompanionStripCall struct {
	tree      *nap.CurrentTree
	rectangle *ffontCompanionRectangle
	texture   nap.CurrentTextureReference
	uvRect    *ffontCompanionRectangle

	positions []nap.NIFVec3
	uv        []nap.NIFVec2
	lengths   []uint16
	indices   []uint16
	widthF32  float32
	heightF32 float32
	object    int
	output    nap.CurrentAVReference

	phase     uint8
	stopped   error
	executing bool
	returned  bool
}

func newFFontCompanionStripCall(tree *nap.CurrentTree, rectangle *ffontCompanionRectangle,
	texture nap.CurrentTextureReference, uv *ffontCompanionRectangle,
) *ffontCompanionStripCall {
	return &ffontCompanionStripCall{tree: tree, rectangle: rectangle, texture: texture, uvRect: uv, object: -1}
}

func ffontTextureDimension(texture nap.CurrentTextureReference, width bool) (uint32, error) {
	class, err := texture.Class()
	if err != nil {
		return 0, err
	}
	var w, h uint32
	switch class {
	case nap.CurrentTextureSource:
		var ref nap.CurrentSourceTextureReference
		ref, err = texture.SourceTexture()
		if err == nil {
			w, h, err = ref.Dimensions()
		}
	case nap.CurrentTextureRendered:
		var ref nap.CurrentRenderedTextureReference
		ref, err = texture.RenderedTexture()
		if err == nil {
			w, h, err = ref.Dimensions()
		}
	case nap.CurrentTextureDirect3D:
		var ref nap.CurrentDirect3DTextureReference
		ref, err = texture.Direct3DTexture()
		if err == nil {
			w, h, err = ref.Dimensions()
		}
	default:
		return 0, errors.New("FFont strip dimension has no physical typed texture")
	}
	if err != nil {
		return 0, err
	}
	if width {
		return w, nil
	}
	return h, nil
}

func (c *ffontCompanionStripCall) fail(err error) (nap.CurrentAVReference, error) {
	c.stopped = fmt.Errorf("font strip phase %d: %w", c.phase, err)
	return c.output, c.stopped
}

func (c *ffontCompanionStripCall) run() (nap.CurrentAVReference, error) {
	if c == nil {
		return nap.CurrentAVReference{}, errors.New("FFont strip has no invocation")
	}
	if c.stopped != nil {
		return c.output, c.stopped
	}
	if c.returned {
		return c.output, nil
	}
	if c.executing {
		return c.output, errors.New("FFont strip invocation is already executing")
	}
	c.executing = true
	defer func() { c.executing = false }()

	c.phase = 1
	c.positions = make([]nap.NIFVec3, 4)
	c.phase = 2
	c.uv = make([]nap.NIFVec2, 4)
	c.widthF32, c.heightF32 = 1, 1
	if !c.texture.IsNull() {
		c.phase = 3
		width, err := ffontTextureDimension(c.texture, true)
		if err != nil {
			return c.fail(err)
		}
		c.widthF32 = float32(ffontUnsignedLoadPC24(width))
		c.phase = 4
		height, err := ffontTextureDimension(c.texture, false)
		if err != nil {
			return c.fail(err)
		}
		c.heightF32 = float32(ffontUnsignedLoadPC24(height))
	}

	c.phase = 5
	if c.rectangle == nil {
		return c.fail(errors.New("FFont companion strip lacks its reached rectangle"))
	}
	r := c.rectangle
	p := c.positions
	p[2] = nap.NIFVec3{X: r[0], Y: 0, Z: ffontLoadStore32(r[2])}
	p[0] = nap.NIFVec3{X: r[0], Y: 0, Z: ffontLoadStore32(r[3])}
	p[1] = nap.NIFVec3{X: r[1], Y: 0, Z: ffontLoadStore32(r[3])}
	p[3] = nap.NIFVec3{X: r[1], Y: 0, Z: ffontLoadStore32(r[2])}

	c.phase = 6
	u := c.uv
	if c.uvRect == nil {
		u[2] = nap.NIFVec2{X: 0, Y: 0}
		u[0] = nap.NIFVec2{X: 0, Y: 1}
		u[1] = nap.NIFVec2{X: 1, Y: 1}
		u[3] = nap.NIFVec2{X: 1, Y: 0}
	} else {
		r := c.uvRect
		inverseWidth := pc24.Div(1, float64(c.widthF32))
		u[2].X = float32(ffontMul(inverseWidth, float64(r[0])))

		inverseHeight := pc24.Div(1, float64(c.heightF32))
		u[2].Y = float32(ffontMul(inverseHeight, float64(r[2])))
		u[0].X = float32(ffontMul(inverseWidth, float64(r[0])))
		u[0].Y = float32(ffontMul(inverseHeight, float64(r[3])))
		u[1].X = float32(ffontMul(inverseWidth, float64(r[1])))
		u[1].Y = float32(ffontMul(inverseHeight, float64(r[3])))
		u[3].X = float32(ffontMul(inverseWidth, float64(r[1])))
		u[3].Y = float32(ffontMul(inverseHeight, float64(r[2])))
	}

	c.phase = 7
	c.lengths = []uint16{4}
	c.indices = []uint16{0, 1, 2, 3}
	raw := nap.NIFTriShapeDataRaw{
		NIFGeometryDataRaw: nap.NIFGeometryDataRaw{
			VertexCount: 4, HasVertices: true, Vertices: c.positions,
			DataFlags: 1, UVSets: [][]nap.NIFVec2{c.uv},
		},
		TriangleCount: 2,
		SourceStrips: &nap.StripTopology{
			TriangleCount: 2, Lengths: c.lengths, Strips: [][]uint16{c.indices},
		},
	}
	c.phase = 8
	if c.tree == nil {
		return c.fail(errors.New("FFont companion strip lacks its reached tree"))
	}
	var err error
	c.object, err = c.tree.NewGeometry(nap.RestShape{Coordinates: nap.ShapeModelLocal, Data: raw})
	if err != nil {
		return c.fail(err)
	}

	c.positions, c.uv, c.lengths, c.indices = nil, nil, nil, nil
	c.phase = 9
	c.output, err = c.tree.AVReference(c.object)
	if err != nil {
		return c.fail(err)
	}
	c.returned = true
	return c.output, nil
}
