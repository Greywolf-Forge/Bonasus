// SPDX-License-Identifier: MIT

package nap

import (
	"bonasusx5/internal/pc24"
	"errors"
	"math"
)

func globeNormalizeVector(v globeVec) globeVec {
	length := pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(float64(v[0]), float64(v[0])), pc24.Mul(float64(v[1]), float64(v[1]))), pc24.Mul(float64(v[2]), float64(v[2]))))
	if length <= float64(math.Float32frombits(0x358637bd)) {
		return globeVec{}
	}
	reciprocal := pc24.Div(1, length)
	for i := range v {
		v[i] = float32(pc24.Mul(float64(v[i]), reciprocal))
	}
	return v
}
func (c *currentGlobeCap) update(g *CurrentGlobe) error {
	c.updated = true
	b, err := c.readBoundary(g.terrain, g.dimensions, g.inputs.WrapX, g.inputs.WrapY)
	if err != nil {
		return err
	}
	radius := b.radius
	if !b.circleValid {
		radius = 1
	}
	c.radius = radius
	wy, err := g.inputs.WrapY()
	if err != nil {
		return err
	}
	rotation := b.centerBasis
	axis := 1
	if wy {
		axis = 0
	}
	for row := 0; row < 3; row++ {
		rotation[row*3+axis] = 0
		if row == axis {
			rotation[row*3+axis] = 1
		}
	}
	a := globeNormalizeVector(globeSub(b.points[3], b.center))
	z := globeNormalizeVector(globeSub(b.points[2], b.center))
	dot := pc24.Add(pc24.Add(pc24.Mul(float64(z[2]), float64(a[2])), pc24.Mul(float64(z[1]), float64(a[1]))), pc24.Mul(float64(z[0]), float64(a[0])))
	angle := float32(math.Acos(dot))
	scale := float32(pc24.Div(float64(radius), float64(g.fields.capExtent)))
	if !b.circleValid {
		angle = 0
	}
	return c.deform(g, rotation, b.center, scale, angle)
}

func (c *currentGlobeCap) deform(g *CurrentGlobe, rotation globeMatrix, center globeVec, scale, angle float32) error {
	halfWide := pc24.Mul(float64(angle), .5)
	half := float32(halfWide)
	working, err := c.tree.GeometryData(c.working)
	if err != nil {
		return err
	}
	factor := float32(pc24.Mul(halfWide, float64(math.Float32frombits(0x3f22f983))))
	overlay, err := c.tree.GeometryData(c.overlay)
	if err != nil {
		return err
	}
	if err = globeMutableGeometry(overlay); err != nil {
		return err
	}
	input, output := working.value, overlay.value
	count := int(input.VertexCount)
	if len(input.Vertices) < count || len(input.Normals) < count || len(output.Vertices) < count || len(output.Normals) < count {
		return errors.New("globe cap: position or normal stream is missing")
	}
	wy, err := g.inputs.WrapY()
	if err != nil {
		return err
	}
	epsilon := float64(math.Float32frombits(0x3dcccccd))
	for i := 0; i < count; i++ {
		p, n := globeVecOf(input.Vertices[i]), globeVecOf(input.Normals[i])
		direction := globeNormalizeVector(p)
		if wy {
			direction[0] = 0
		} else {
			direction[1] = 0
		}
		direction = globeNormalizeVector(direction)
		var dot float64
		if wy {
			dot = pc24.Add(pc24.Add(pc24.Mul(float64(direction[2]), 1), pc24.Mul(float64(direction[1]), 0)), pc24.Mul(float64(direction[0]), 0))
		} else {
			dot = pc24.Add(pc24.Add(pc24.Mul(float64(direction[2]), 1), pc24.Mul(float64(direction[0]), 0)), pc24.Mul(float64(direction[1]), 0))
		}
		original := math.Acos(dot)
		if i>>5 >= len(c.equator) {
			return errors.New("globe cap: equator value is missing")
		}
		marked := c.equator[i>>5]&(1<<uint(i&31)) != 0
		adjusted := original
		if 0 <= pc24.Sub(original, epsilon) || pc24.Add(epsilon, original) <= 0 {
			if marked {
				adjusted = float64(half)
			} else {
				adjusted = pc24.Mul(float64(factor), original)
			}
		}
		delta := pc24.Sub(original, adjusted)
		if wy && p[1] >= 0 || !wy && p[0] < 0 {
			delta = -delta
		}
		radians := float32(delta)
		if !globeFinite(radians) {
			return errors.New("globe cap: angle must be finite")
		}
		var r globeMatrix
		if wy {
			r = globeRotateX(radians)
		} else {
			r = globeRotateY(radians)
		}
		output.Vertices[i] = globeNIFVec(globeMatrixVector(r, p))
		output.Normals[i] = globeNIFVec(globeMatrixVector(r, n))
	}
	local, err := c.tree.Local(c.overlay)
	if err != nil {
		return err
	}
	local.Rotation, local.Translation = rotation, center
	minimum := float64(math.Float32frombits(0x3c23d70a))
	if pc24.Sub(float64(scale), minimum) < 0 && 0 < pc24.Add(float64(scale), minimum) {
		scale = float32(minimum)
	}
	local.Scale = float32(math.Abs(float64(scale)))
	if err = c.tree.SetLocal(c.overlay, local); err != nil {
		return err
	}
	if err = c.tree.Update(c.overlay, CurrentUpdate{VisitHidden: true}); err != nil {
		return err
	}
	if err = c.bake(c.overlay); err != nil {
		return err
	}
	if g.inputs.PlotSize == nil {
		return unsupportedCurrent("globe cap: plot size is unavailable")
	}
	plotSize, err := g.inputs.PlotSize()
	if err != nil {
		return err
	}
	for row := 0; row < 10; row++ {
		index := row - 1
		if row <= 2 {
			index = row - 2
		}
		offset := float32(pc24.Mul(float64(index), float64(plotSize)))
		if err = c.projectRow(g, row, offset); err != nil {
			return err
		}
	}
	ratio := float32(pc24.Div(float64(g.terrain.curvature), float64(g.fields.capCurvature)))
	if g.inputs.DetailFirstKey == nil {
		return unsupportedCurrent("globe cap: GLOBE_CAP_BIAS is unavailable")
	}
	capBias, err := g.inputs.DetailFirstKey("GLOBE_CAP_BIAS")
	if err != nil {
		return err
	}
	bias := float32(pc24.Mul(float64(capBias), float64(ratio)))
	if bias > 0 {
		for i := 0; i < count; i++ {
			p, n := output.Vertices[i], output.Normals[i]
			output.Vertices[i] = NIFVec3{
				X: float32(pc24.Add(pc24.Mul(float64(bias), float64(n.X)), float64(p.X))),
				Y: float32(pc24.Add(pc24.Mul(float64(bias), float64(n.Y)), float64(p.Y))),
				Z: float32(pc24.Add(float64(float32(pc24.Mul(float64(bias), float64(n.Z)))), float64(p.Z))),
			}
		}
	}
	globeFitBound(output)

	if err = c.tree.Update(c.overlay, CurrentUpdate{VisitHidden: true}); err != nil {
		return err
	}
	overlay.orConsistency(3)
	return nil
}

func (c *currentGlobeCap) projectRow(g *CurrentGlobe, row int, offset float32) error {
	owner, err := c.tree.GeometryData(c.overlay)
	if err != nil {
		return err
	}
	if err = globeMutableGeometry(owner); err != nil {
		return err
	}
	output := owner.value

	if g.root >= 0 && !g.tree.valid(g.root) {
		return errors.New("globe cap: retained root was lost")
	}
	originWidth, originHeight, err := g.dimensions()
	if err != nil {
		return err
	}
	origin := [2]float32{float32(pc24.Mul(float64(originWidth), -.5)), float32(pc24.Mul(float64(originHeight), -.5))}
	width, height, err := g.dimensions()
	if err != nil {
		return err
	}
	wy, err := g.inputs.WrapY()
	if err != nil {
		return err
	}
	extent, lineExtent := width, height
	if wy {
		extent, lineExtent = height, width
	}
	line := -offset
	if c.first {
		line = float32(pc24.Add(float64(lineExtent), float64(offset)))
	}
	ratio := float32(pc24.Div(float64(g.terrain.curvature), float64(g.fields.capCurvature)))
	step := float32(pc24.Div(pc24.Sub(float64(extent), float64(math.Float32frombits(0x3c23d70a))), globeUnsigned(uint32(len(c.rows[row]))-1)))
	for j := 0; j < len(c.rows[row]); j++ {
		id := c.rows[row][j]
		along := pc24.Mul(globeUnsigned(uint32(j)), float64(step))
		if wy && c.first || !wy && !c.first {
			v := float32(pc24.Sub(pc24.Sub(float64(extent), along), float64(math.Float32frombits(0x3c23d70a))))
			if v <= 0 {
				v = 0
			}
			along = float64(v)
		}
		if int(id) >= len(output.Vertices) {
			return errors.New("globe cap: row index exceeds vertex count")
		}
		if offset <= 0 {
			xy := [2]float32{float32(along), line}
			if wy {
				xy = [2]float32{line, float32(along)}
			}
			p, err := g.terrain.sample(xy)
			if err != nil {
				return err
			}
			p[0] = float32(pc24.Add(float64(p[0]), float64(origin[0])))
			p[1] = float32(pc24.Add(float64(p[1]), float64(origin[1])))
			output.Vertices[id] = globeNIFVec(p)
			continue
		}
		centered := [2]float32{float32(pc24.Add(along, float64(origin[0]))), float32(pc24.Add(float64(origin[1]), float64(line)))}
		if wy {
			centered = [2]float32{float32(pc24.Add(float64(line), float64(origin[0]))), float32(pc24.Add(along, float64(origin[1])))}
		}
		previous := globeVecOf(output.Vertices[id])
		if g.inputs.Current == nil {
			return unsupportedCurrent("globe cap: cannot query the current projection")
		}
		current, err := g.inputs.Current()
		if err != nil {
			return err
		}
		if current == nil {
			return errors.New("globe cap: current projection is null")
		}
		xy, err := globeNormalizedCurrent(centered, current.dimensions, current.inputs.WrapX, current.inputs.WrapY)
		if err != nil {
			return err
		}
		basisWrap, err := g.inputs.WrapY()
		if err != nil {
			return err
		}
		basis := g.terrain.basis(xy, 0, basisWrap)
		sourceAxis := globeVec{0, 1, 0}
		if wy {
			sourceAxis = globeVec{1, 0, 0}
		}
		direction := globeMatrixVector(basis, sourceAxis)
		if !c.first {
			for i := range direction {
				direction[i] = float32(pc24.Mul(float64(direction[i]), -1))
			}
		}

		if j >= len(c.rows[2]) || int(c.rows[2][j]) >= len(output.Vertices) {
			return errors.New("globe cap: second row anchor is missing")
		}
		anchor := globeVecOf(output.Vertices[c.rows[2][j]])
		x := float32(pc24.Add(pc24.Mul(float64(direction[0]), float64(offset)), float64(anchor[0])))
		y := pc24.Add(pc24.Mul(float64(direction[1]), float64(offset)), float64(anchor[1]))
		z := pc24.Add(float64(anchor[2]), float64(float32(pc24.Mul(float64(direction[2]), float64(offset)))))
		square := pc24.Mul(float64(ratio), float64(ratio))
		complement := pc24.Sub(1, square)
		old := globeVec{float32(pc24.Mul(float64(previous[0]), square)), float32(pc24.Mul(float64(previous[1]), square)), float32(pc24.Mul(float64(previous[2]), square))}
		value := globeVec{
			float32(pc24.Add(float64(float32(pc24.Mul(float64(x), complement))), float64(old[0]))),
			float32(pc24.Add(float64(float32(pc24.Mul(y, complement))), float64(old[1]))),
			float32(pc24.Add(pc24.Mul(z, complement), float64(old[2]))),
		}
		for _, v := range value {
			if !globeFinite(v) {
				return errors.New("globe cap: projected vertex is non-finite")
			}
		}
		output.Vertices[id] = globeNIFVec(value)
	}
	return nil
}
