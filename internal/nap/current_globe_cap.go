// SPDX-License-Identifier: MIT

package nap

import (
	"errors"
	"math"
	"slices"
	"sort"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type GlobeProcessFields struct{ capCurvature, capExtent float32 }

var globeProcessFields = NewGlobeProcessFields()

func ProcessGlobeFields() *GlobeProcessFields { return &globeProcessFields }

func NewGlobeProcessFields() GlobeProcessFields {
	return GlobeProcessFields{capCurvature: math.Float32frombits(0x3edc28f6)}
}

type currentGlobeCap struct {
	tree             *CurrentTree
	working, overlay int
	wrapper          int
	first            bool
	updated          bool
	radius           float32
	rows             [10][]uint16
	levels           [10]float32
	equator          []uint32
	baseline         globeCapBoundary
	originalTexture  CurrentSourceTextureSlot

	workingOwner, overlayOwner CurrentAVSlot
	wrapperOwner               CurrentAVSlot
}
type globeCapBoundary struct {
	points            [6]globeVec
	edge, centerBasis globeMatrix
	center            globeVec
	circle            [2]float32
	radius            float32
	circleValid       bool
}
type globeBox struct{ max, min globeVec }

func newGlobeBox() globeBox {
	return globeBox{max: globeVec{-9999999, -9999999, -9999999}, min: globeVec{9999999, 9999999, 9999999}}
}
func (b *globeBox) add(v globeVec) {
	for i := range v {
		if v[i] > b.max[i] {
			b.max[i] = v[i]
		} else if v[i] < b.min[i] {
			b.min[i] = v[i]
		}
	}
}
func globeBatch(t lsystem.DefinitionTransform, v globeVec, normal bool) (out globeVec) {
	for row := range out {
		r := t.Rotation[row*3 : row*3+3]
		x := pc24.Add(pc24.Add(pc24.Mul(float64(r[0]), float64(v[0])), pc24.Mul(float64(v[1]), float64(r[1]))), pc24.Mul(float64(v[2]), float64(r[2])))
		if !normal {
			x = pc24.Add(pc24.Mul(x, float64(t.Scale)), float64(t.Translation[row]))
		}
		out[row] = float32(x)
	}
	return
}

func globeMutableGeometry(d *CurrentGeometryData) error {
	if d == nil || d.value == nil || !d.value.HasVertices || len(d.value.Vertices) != int(d.value.VertexCount) || d.value.VertexCount == 0 {
		return errors.New("Globe cap has no physical retained CPU vertices")
	}
	if d.private {
		return nil
	}
	v := d.Value()
	v.Vertices = slices.Clone(v.Vertices)
	v.Normals = slices.Clone(v.Normals)
	v.Tangents = slices.Clone(v.Tangents)
	v.Bitangents = slices.Clone(v.Bitangents)
	v.VertexColors = slices.Clone(v.VertexColors)
	v.TriangleIndices = slices.Clone(v.TriangleIndices)
	v.UVSets = cloneGeometrySlices(v.UVSets)
	v.MatchGroups = cloneGeometrySlices(v.MatchGroups)

	d.lockRendererData()
	v.ConsistencyType = d.value.ConsistencyType
	d.value = &v
	d.private = true
	d.projection = nil
	d.unlockRendererData()
	return nil
}
func (c *currentGlobeCap) bake(object int) error {
	data, err := c.tree.GeometryData(object)
	if err != nil {
		return err
	}
	if err = globeMutableGeometry(data); err != nil {
		return err
	}
	local, err := c.tree.Local(object)
	if err != nil {
		return err
	}
	d := data.value
	if d.HasNormals && len(d.Normals) != int(d.VertexCount) {
		return errors.New("Globe cap normal count differs from physical vertices")
	}
	for i, p := range d.Vertices {
		v := globeBatch(local, globeVecOf(p), false)
		for _, x := range v {
			if !globeFinite(x) {
				return errors.New("Globe cap batch position is nonfinite")
			}
		}
		d.Vertices[i] = globeNIFVec(v)
		if d.HasNormals {
			d.Normals[i] = globeNIFVec(globeBatch(local, globeVecOf(d.Normals[i]), true))
		}
	}
	local = plotIdentity()
	local.Translation = globeVecOf(c.tree.constructionProfile().AVOrigin)
	if err = c.tree.SetLocal(object, local); err != nil {
		return err
	}

	return c.tree.Update(object, CurrentUpdate{VisitHidden: true})
}
func globeCircle(b *globeCapBoundary, wrapY bool) (bool, error) {
	axis := 0
	if wrapY {
		axis = 1
	}
	p := func(i int) [2]float32 { return [2]float32{b.points[i][axis], b.points[i][2]} }
	a, v, c := p(2), p(5), p(3)
	dx, dy := pc24.Sub(float64(v[0]), float64(a[0])), pc24.Sub(float64(v[1]), float64(a[1]))
	dx2, dy2 := pc24.Sub(float64(c[0]), float64(v[0])), pc24.Sub(float64(c[1]), float64(v[1]))
	const epsilon = 1e-5
	if math.Abs(dx) <= epsilon && math.Abs(dy2) <= epsilon {
		b.circle = [2]float32{float32(pc24.Mul(pc24.Add(float64(v[0]), float64(c[0])), .5)), float32(pc24.Mul(pc24.Add(float64(a[1]), float64(v[1])), .5))}
	} else {
		first, second := pc24.Div(dy, dx), pc24.Div(dy2, dx2)
		if math.IsInf(first, 0) || math.IsNaN(first) || math.IsInf(second, 0) || math.IsNaN(second) {
			return false, errors.New("Globe cap circle slope is nonfinite")
		}
		if math.Abs(pc24.Sub(first, second)) <= epsilon {
			return false, nil
		}
		numerator := pc24.Sub(pc24.Mul(pc24.Add(pc24.Mul(pc24.Sub(float64(a[1]), float64(c[1])), first), pc24.Add(float64(a[0]), float64(v[0]))), second), pc24.Mul(pc24.Add(float64(v[0]), float64(c[0])), first))
		denominator := pc24.Add(pc24.Sub(second, first), pc24.Sub(second, first))
		x := pc24.Div(numerator, denominator)
		b.circle[0] = float32(x)
		b.circle[1] = float32(pc24.Sub(pc24.Mul(pc24.Add(float64(a[1]), float64(v[1])), .5), pc24.Div(pc24.Sub(x, pc24.Mul(pc24.Add(float64(a[0]), float64(v[0])), .5)), first)))
	}
	x := float32(pc24.Sub(float64(b.circle[0]), float64(a[0])))
	y := float32(pc24.Sub(float64(b.circle[1]), float64(a[1])))
	b.radius = float32(pc24.Sqrt(pc24.Add(pc24.Mul(float64(y), float64(y)), pc24.Mul(float64(x), float64(x)))))
	if !globeFinite(b.radius) || !globeFinite(b.circle[0]) || !globeFinite(b.circle[1]) {
		return false, errors.New("Globe cap circle result is nonfinite")
	}
	return true, nil
}

type globeDimensions func() (float32, float32, error)

func globeNormalizedCurrent(p [2]float32, dimensions globeDimensions, wrapX, wrapY func() (bool, error)) ([2]float32, error) {
	width, height, err := dimensions()
	if err != nil {
		return [2]float32{}, err
	}
	centerWidth, centerHeight, err := dimensions()
	if err != nil {
		return [2]float32{}, err
	}

	y, err := wrapY()
	if err != nil {
		return [2]float32{}, err
	}
	x, err := wrapX()
	if err != nil {
		return [2]float32{}, err
	}
	return globeNormalized(p, width, height, centerWidth, centerHeight, x, y)
}
func (c *currentGlobeCap) readBoundary(grid *currentGlobeGrid, dimensions globeDimensions, wrapX, wrapY func() (bool, error)) (globeCapBoundary, error) {
	b := globeCapBoundary{}
	originWidth, originHeight, err := dimensions()
	if err != nil {
		return b, err
	}
	width, height, err := dimensions()
	if err != nil {
		return b, err
	}
	x0, y0 := float32(pc24.Mul(float64(originWidth), -.5)), float32(pc24.Mul(float64(originHeight), -.5))
	x1, y1 := float32(pc24.Add(float64(x0), float64(width))), float32(pc24.Add(float64(y0), float64(height)))
	xm, ym := float32(pc24.Add(float64(x0), pc24.Mul(float64(width), .5))), float32(pc24.Add(float64(y0), pc24.Mul(float64(height), .5)))
	wy, err := wrapY()
	if err != nil {
		return b, err
	}
	var points [6][2]float32
	if !wy {
		a, v := y0, y1
		if !c.first {
			a, v = v, a
		}
		points = [6][2]float32{{x0, a}, {x1, a}, {x0, v}, {x1, v}, {x0, ym}, {xm, v}}
	} else {
		a, v := x0, x1
		if !c.first {
			a, v = v, a
		}
		points = [6][2]float32{{a, y0}, {a, y1}, {v, y0}, {v, y1}, {xm, y0}, {v, ym}}
	}
	for i, p := range points {
		xy, e := globeNormalizedCurrent(p, dimensions, wrapX, wrapY)
		if e != nil {
			return b, e
		}
		v, e := grid.sample(xy)
		if e != nil {
			return b, e
		}

		dw, dh, e := dimensions()
		if e != nil {
			return b, e
		}
		v[0] = float32(pc24.Add(float64(v[0]), pc24.Mul(float64(dw), -.5)))
		v[1] = float32(pc24.Add(float64(v[1]), pc24.Mul(float64(dh), -.5)))
		b.points[i] = v
	}
	xy, err := globeNormalizedCurrent(points[2], dimensions, wrapX, wrapY)
	if err != nil {
		return b, err
	}
	wy, err = wrapY()
	if err != nil {
		return b, err
	}
	b.edge = grid.basis(xy, 0, wy)
	xy, err = globeNormalizedCurrent([2]float32{xm, ym}, dimensions, wrapX, wrapY)
	if err != nil {
		return b, err
	}
	wy, err = wrapY()
	if err != nil {
		return b, err
	}
	b.centerBasis = grid.basis(xy, 0, wy)
	wy, err = wrapY()
	if err != nil {
		return b, err
	}
	b.circleValid, err = globeCircle(&b, wy)
	if err != nil {
		return b, err
	}
	b.center = b.points[2]
	if b.circleValid {
		wy, err = wrapY()
		if err != nil {
			return b, err
		}
		axis := 0
		if wy {
			axis = 1
		}
		b.center[axis] = b.circle[0]
		b.center[2] = b.circle[1]
	}
	return b, nil
}
func (c *currentGlobeCap) rowsAndMask() error {
	d, err := c.tree.GeometryData(c.working)
	if err != nil {
		return err
	}
	v := d.value.Vertices
	count := len(v)
	world, err := c.tree.World(c.working)
	if err != nil {
		return err
	}
	box := newGlobeBox()
	for _, p := range v {
		box.add(globeBatch(world, globeVecOf(p), false))
	}
	c.levels[0] = box.min[1]
	epsilon := float64(math.Float32frombits(0x3dcccccd))
	for row := 1; row < 10; row++ {
		box = newGlobeBox()
		previous := float64(c.levels[row-1])
		lower := float32(pc24.Sub(previous, epsilon))
		for _, p := range v {
			y := float64(p.Y)
			if p.Y > lower && (pc24.Sub(y, epsilon) >= previous || previous >= pc24.Add(y, epsilon)) {
				box.add(globeVecOf(p))
			}
		}
		c.levels[row] = box.min[1]
	}
	for i, p := range v {
		for row := range c.rows {
			y := float64(p.Y)
			if pc24.Sub(y, epsilon) < float64(c.levels[row]) && float64(c.levels[row]) < pc24.Add(y, epsilon) {
				c.rows[row] = append(c.rows[row], uint16(i))
			}
		}
	}

	type pair struct {
		x  float32
		id uint16
	}
	for row, ids := range c.rows {
		values := make([]pair, len(ids))
		for i, id := range ids {
			values[i] = pair{v[id].X, id}
		}
		sort.Slice(values, func(i, j int) bool {
			a, b := values[i], values[j]
			if a.x < b.x {
				return true
			}
			if b.x < a.x {
				return false
			}
			return a.id < b.id
		})
		for i, p := range values {
			c.rows[row][i] = p.id
		}
	}
	c.equator = make([]uint32, (count>>5)+1)
	lengthEpsilon := float64(math.Float32frombits(0x358637bd))
	halfPi := float64(math.Float32frombits(0x3fc90fdb))
	angleEpsilon := float64(math.Float32frombits(0x3da0d97c))
	for i, p := range v {
		length := pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(float64(p.X), float64(p.X)), pc24.Mul(float64(p.Y), float64(p.Y))), pc24.Mul(float64(p.Z), float64(p.Z))))
		var x float64
		var z float32
		if length > lengthEpsilon {
			reciprocal := float32(pc24.Div(1, length))
			x = pc24.Mul(float64(p.X), float64(reciprocal))
			z = float32(pc24.Mul(float64(p.Z), float64(reciprocal)))
		}
		planar := pc24.Sqrt(pc24.Add(pc24.Mul(x, x), pc24.Mul(float64(z), float64(z))))
		direction := globeVec{}
		if planar > lengthEpsilon {
			r := float32(pc24.Div(1, planar))
			direction = globeVec{float32(pc24.Mul(float64(r), x)), float32(pc24.Mul(float64(r), 0)), float32(pc24.Mul(float64(z), float64(r)))}
		}
		dot := pc24.Add(pc24.Add(pc24.Mul(float64(direction[2]), 1), pc24.Mul(float64(direction[0]), 0)), pc24.Mul(0, float64(direction[1])))

		angle := math.Acos(dot)
		if pc24.Sub(angle, angleEpsilon) < halfPi && halfPi < pc24.Add(angle, angleEpsilon) {
			c.equator[i>>5] |= 1 << uint(i&31)
		}
	}
	return nil
}
func (c *currentGlobeCap) initialize(grid *currentGlobeGrid, height globeHeight, dimensions globeDimensions, fields *GlobeProcessFields, wrapX, wrapY func() (bool, error)) error {
	if fields == nil {
		return errors.New("Globe cap lacks actual process fields")
	}
	if err := c.bake(c.working); err != nil {
		return err
	}
	saved := grid.curvature
	if err := grid.rebuild(height, fields.capCurvature, wrapX, wrapY); err != nil {
		return err
	}
	boundary, err := c.readBoundary(grid, dimensions, wrapX, wrapY)
	c.baseline = boundary
	if err != nil {
		return err
	}
	if !boundary.circleValid || boundary.radius <= 0 {
		return errors.New("Globe cap baseline has no finite circle")
	}
	if err = grid.rebuild(height, saved, wrapX, wrapY); err != nil {
		return err
	}
	if err = c.rowsAndMask(); err != nil {
		return err
	}
	fields.capExtent = math.Float32frombits(0xff7fffff)
	data, err := c.tree.GeometryData(c.working)
	if err != nil {
		return err
	}
	for _, id := range c.rows[2] {
		fields.capExtent = max(fields.capExtent, data.value.Vertices[id].X)
	}
	wy, err := wrapY()
	if err != nil {
		return err
	}
	if wy || !c.first {
		angle := math.Float32frombits(0x40490fdb)
		if wy {
			angle = math.Float32frombits(0x3fc90fdb)
			if !c.first {
				angle = -angle
			}
		}
		s, co := pc24.SinCos(float64(angle))
		local, err := c.tree.Local(c.working)
		if err != nil {
			return err
		}
		local.Rotation = globeMatrix{co, s, 0, -s, co, 0, 0, 0, 1}
		if err = c.tree.SetLocal(c.working, local); err != nil {
			return err
		}
		if err = c.tree.Update(c.working, CurrentUpdate{VisitHidden: true}); err != nil {
			return err
		}
		if err = c.bake(c.working); err != nil {
			return err
		}
	}
	return nil
}
