// SPDX-License-Identifier: MIT

package nap

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
	"errors"
	"math"
)

type GlobeLandscapeSource struct {
	GridX, GridY                         uint32
	PlotSize, SpacingX, SpacingY, ZScale float32
	Pixels                               []byte
}

func (s GlobeLandscapeSource) validate() error {
	if s.GridX <= 17 || s.GridY <= 17 || uint64(s.GridX)*uint64(s.GridY) != uint64(len(s.Pixels)) {
		return errors.New("Globe constructor requires its actual Info0 raw raster")
	}
	if !globeFinite(s.PlotSize) || s.PlotSize <= 0 || !globeFinite(s.ZScale) || !globeFinite(s.SpacingX) || !globeFinite(s.SpacingY) || s.SpacingX <= 0 || s.SpacingY <= 0 {
		return errors.New("Globe landscape has invalid source spacing or scale")
	}
	return nil
}
func globeFinite(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }

type globeVec = [3]float32
type globeMatrix = [9]float32

func globeRotateX(a float32) globeMatrix {
	s, c := pc24.SinCos(float64(a))
	return globeMatrix{1, 0, 0, 0, c, s, 0, -s, c}
}
func globeRotateY(a float32) globeMatrix {
	s, c := pc24.SinCos(float64(a))
	return globeMatrix{c, 0, -s, 0, 1, 0, s, 0, c}
}
func globeMatrixVector(m globeMatrix, v globeVec) globeVec {

	return globeVec{
		float32(pc24.Add(pc24.Add(pc24.Mul(float64(m[2]), float64(v[2])), pc24.Mul(float64(m[1]), float64(v[1]))), pc24.Mul(float64(m[0]), float64(v[0])))),
		float32(pc24.Add(pc24.Add(pc24.Mul(float64(m[5]), float64(v[2])), pc24.Mul(float64(m[3]), float64(v[0]))), pc24.Mul(float64(m[4]), float64(v[1])))),
		float32(pc24.Add(pc24.Add(pc24.Mul(float64(m[8]), float64(v[2])), pc24.Mul(float64(m[6]), float64(v[0]))), pc24.Mul(float64(m[7]), float64(v[1])))),
	}
}
func globeAxisAngle(angle float32, a globeVec) globeMatrix {
	s, c := pc24.SinCos(float64(angle))
	omc := pc24.Sub(1, float64(c))
	tx := pc24.Mul(float64(a[0]), omc)
	xy := pc24.Mul(float64(a[1]), tx)
	xz := float32(pc24.Mul(tx, float64(a[2])))
	yz := float32(pc24.Mul(pc24.Mul(omc, float64(a[1])), float64(a[2])))
	sx := float32(pc24.Mul(float64(s), float64(a[0])))
	sy := float32(pc24.Mul(float64(s), float64(a[1])))
	sz := pc24.Mul(float64(s), float64(a[2]))
	return globeMatrix{
		float32(pc24.Add(pc24.Mul(pc24.Mul(float64(a[0]), float64(a[0])), omc), float64(c))), float32(pc24.Add(sz, xy)), float32(pc24.Sub(float64(xz), float64(sy))),
		float32(pc24.Sub(xy, sz)), float32(pc24.Add(pc24.Mul(pc24.Mul(float64(a[1]), float64(a[1])), omc), float64(c))), float32(pc24.Add(float64(sx), float64(yz))),
		float32(pc24.Add(float64(sy), float64(xz))), float32(pc24.Sub(float64(yz), float64(sx))), float32(pc24.Add(pc24.Mul(pc24.Mul(float64(a[2]), float64(a[2])), omc), float64(c))),
	}
}
func globeCross(a, b globeVec) globeVec {
	return globeVec{
		float32(pc24.Sub(pc24.Mul(float64(a[1]), float64(b[2])), pc24.Mul(float64(a[2]), float64(b[1])))),
		float32(pc24.Sub(pc24.Mul(float64(a[2]), float64(b[0])), pc24.Mul(float64(a[0]), float64(b[2])))),
		float32(pc24.Sub(pc24.Mul(float64(a[0]), float64(b[1])), pc24.Mul(float64(a[1]), float64(b[0])))),
	}
}
func globeColumns(x, y, z globeVec) globeMatrix {
	return globeMatrix{x[0], y[0], z[0], x[1], y[1], z[1], x[2], y[2], z[2]}
}
func globeSub(a, b globeVec) (v globeVec) {
	for i := range v {
		v[i] = float32(pc24.Sub(float64(a[i]), float64(b[i])))
	}
	return
}
func globeAdd(a, b globeVec) (v globeVec) {
	for i := range v {
		v[i] = float32(pc24.Add(float64(a[i]), float64(b[i])))
	}
	return
}
func globeVecOf(v NIFVec3) globeVec  { return globeVec{v.X, v.Y, v.Z} }
func globeNIFVec(v globeVec) NIFVec3 { return NIFVec3{v[0], v[1], v[2]} }

type currentGlobeGrid struct {
	segments        [2]uint32
	extent, spacing [2]float32
	curvature       float32
	height          globeHeight
	wrapRotation    globeMatrix
	edgeX, edgeY    globeVec
	data            *NIFTriShapeDataRaw
	geometry        int
	geometryOwner   CurrentAVSlot
}

func (g *currentGlobeGrid) initialize(tree *CurrentTree, segments [2]uint32, width, height float32) error {
	nx, ny := segments[0], segments[1]
	count := (uint64(nx) + 1) * (uint64(ny) + 1)
	triangles := uint64(nx) * uint64(ny) * 2

	if g == nil || g.geometry >= 0 || tree == nil || nx == 0 || ny == 0 || count > math.MaxUint16 || triangles > math.MaxUint16 || !globeFinite(width) || !globeFinite(height) || width <= 0 || height <= 0 {
		return errors.New("Globe grid exceeds physical uint16 geometry or extent")
	}
	g.segments = segments
	g.extent = [2]float32{width, height}
	g.spacing = [2]float32{float32(pc24.Div(float64(width), float64(nx))), float32(pc24.Div(float64(height), float64(ny)))}
	d := NIFTriShapeDataRaw{NIFGeometryDataRaw: NIFGeometryDataRaw{VertexCount: uint16(count), HasVertices: true, Vertices: make([]NIFVec3, count), HasNormals: true, Normals: make([]NIFVec3, count), DataFlags: 1, UVSets: [][]NIFVec2{make([]NIFVec2, count)}, AdditionalGeometryData: -1}, TriangleCount: uint16(triangles), TrianglePointCount: uint32(triangles * 3), HasTriangles: true, TriangleIndices: make([]uint16, 0, triangles*3)}
	invX, invY := pc24.Div(1, float64(nx)), pc24.Div(1, float64(ny))
	for y := uint32(0); y <= ny; y++ {
		v := float32(pc24.Sub(1, pc24.Mul(float64(y), invY)))
		for x := uint32(0); x <= nx; x++ {
			at := y*(nx+1) + x
			d.Vertices[at] = NIFVec3{float32(pc24.Mul(float64(x), float64(g.spacing[0]))), float32(pc24.Mul(float64(y), float64(g.spacing[1]))), 0}
			d.Normals[at] = NIFVec3{Z: 1}
			d.UVSets[0][at] = NIFVec2{float32(pc24.Mul(float64(x), invX)), v}
		}
	}
	for y := uint32(0); y < ny; y++ {
		for x := uint32(0); x < nx; x++ {
			a := uint16(y*(nx+1) + x)
			b := a + 1
			c := a + uint16(nx) + 2
			d.TriangleIndices = append(d.TriangleIndices, a, b, c, a, c, c-1)
		}
	}
	globeFitBound(&d)
	geometry, err := tree.NewGeometry(RestShape{Coordinates: ShapeModelLocal, Data: d})
	if err != nil {
		return err
	}
	ref, err := tree.AVReference(geometry)
	if err != nil {
		return err
	}

	if err := g.geometryOwner.Set(ref); err != nil {
		return err
	}
	g.geometry = geometry
	owner, err := tree.GeometryData(g.geometry)
	if err != nil {
		return err
	}
	g.data = owner.value

	owner.maskConsistency(0x0fff, 0x8000)
	return nil
}
func globeFitBound(d *NIFTriShapeDataRaw) {
	points := make([][3]float32, len(d.Vertices))
	for i, p := range d.Vertices {
		points[i] = globeVecOf(p)
	}
	b := lsystem.FitSceneVertexBound(points)
	d.Bounds = NIFBoundingSphere{Center: globeNIFVec(b.Center), Radius: b.Radius}
}
func (g *currentGlobeGrid) point(x, y uint32) globeVec {
	return globeVecOf(g.data.Vertices[y*(g.segments[0]+1)+x])
}
func (g *currentGlobeGrid) put(x, y uint32, p globeVec) {
	g.data.Vertices[y*(g.segments[0]+1)+x] = globeNIFVec(p)
}

func (g *currentGlobeGrid) basis(p [2]float32, flags uint32, wrapY bool) globeMatrix {
	nx, ny := g.segments[0], g.segments[1]
	x := float32(pc24.Div(float64(p[0]), float64(g.spacing[0])))
	y := float32(pc24.Div(float64(p[1]), float64(g.spacing[1])))
	latCount, longCount := ny, nx
	if wrapY {
		latCount, longCount = nx, ny
	}
	latitude := float32(pc24.Mul(pc24.Div(pc24.Mul(float64(math.Float32frombits(0x3f333333)), math.Pi), float64(latCount)), float64(g.curvature)))
	longitude := pc24.Mul(pc24.Div(float64(math.Float32frombits(0x40c90fdb)), float64(longCount)), float64(g.curvature))
	if wrapY {
		coordinate := float64(y)
		if flags == 0x10 {
			coordinate = pc24.Add(float64(ny), coordinate)
		} else if flags == 0x20 {
			coordinate = pc24.Sub(coordinate, float64(ny))
		}
		axis := globeMatrixVector(globeRotateX(float32(pc24.Mul(longitude, coordinate))), globeVec{0, 1, 0})
		middle := float32(pc24.Mul(float64(nx>>1), float64(latitude)))
		angle := float32(pc24.Sub(float64(middle), pc24.Mul(float64(latitude), float64(x))))
		along := globeMatrixVector(globeAxisAngle(angle, axis), globeVec{1, 0, 0})
		return globeColumns(along, axis, globeCross(along, axis))
	}
	coordinate := float64(x)
	if flags == 8 {
		coordinate = pc24.Add(float64(nx), coordinate)
	} else if flags == 4 {
		coordinate = pc24.Sub(coordinate, float64(nx))
	}
	axis := globeMatrixVector(globeRotateY(float32(-pc24.Mul(longitude, coordinate))), globeVec{1, 0, 0})
	middle := float32(-pc24.Mul(float64(ny>>1), float64(latitude)))
	angle := float32(pc24.Add(pc24.Mul(float64(latitude), float64(y)), float64(middle)))
	along := globeMatrixVector(globeAxisAngle(angle, axis), globeVec{0, 1, 0})
	return globeColumns(axis, along, globeCross(axis, along))
}
func globeAspectScale(aspect float32) float64 {
	x0, x1 := float64(1), float64(math.Float32frombits(0x3fcfffff))
	y0, y1 := float64(math.Float32frombits(0x3e567344)), float64(math.Float32frombits(0x3e52e047))
	slope := pc24.Div(pc24.Sub(y1, y0), pc24.Sub(x1, x0))
	v := pc24.Add(pc24.Sub(y0, pc24.Mul(x0, slope)), pc24.Mul(slope, float64(aspect)))
	return min(max(v, float64(float32(.1))), 2)
}

type globeHeight struct {
	landscape      *GlobeLandscapeSource
	bias, constant float32
}

func (h globeHeight) dimensions() (uint32, uint32) {
	if h.landscape == nil {
		return 1, 1
	}
	return h.landscape.GridX - 17, h.landscape.GridY - 17
}
func (h globeHeight) at(x, y uint32) float64 {
	if h.landscape == nil {
		return float64(h.constant)
	}
	s := h.landscape

	value := s.Pixels[uint64(y+8)*uint64(s.GridX)+uint64(x+8)]
	return pc24.Add(pc24.Mul(pc24.Mul(float64(s.ZScale), 1), float64(value)), float64(h.bias))
}
func (g *currentGlobeGrid) sampleHeight(h globeHeight, x, y uint32) (float64, error) {
	nx, ny := g.segments[0], g.segments[1]
	w, hi := h.dimensions()
	if x == nx {
		x = 0
	}
	if y == 0 {
		y = ny
	}
	px := float32(pc24.Mul(pc24.Div(float64(x), float64(nx)), float64(w)))
	py := float32(pc24.Sub(float64(hi), pc24.Mul(pc24.Div(float64(y), float64(ny)), float64(hi))))
	if !globeFinite(px) || !globeFinite(py) || px < 0 || py < 0 || float64(px) > float64(w) || float64(py) > float64(hi) {
		return 0, errors.New("Globe height functor coordinate outside physical raster")
	}
	ix, iy := uint32(math.Floor(float64(px))), uint32(math.Floor(float64(py)))
	fx := float32(pc24.Sub(float64(px), float64(ix)))
	fy := float32(pc24.Sub(float64(py), float64(iy)))
	jx := (ix + 5) % (w + 1)
	jy := min(iy+5, hi)
	a, b, c := float32(h.at(ix, iy)), float32(h.at(jx, iy)), float32(h.at(ix, jy))
	lower := float32(pc24.Add(pc24.Mul(pc24.Sub(float64(b), float64(a)), float64(fx)), float64(a)))
	upper := pc24.Add(pc24.Mul(pc24.Sub(h.at(jx, jy), float64(c)), float64(fx)), float64(c))
	interpolated := pc24.Add(pc24.Mul(pc24.Sub(upper, float64(lower)), float64(fy)), float64(lower))
	return pc24.Mul(interpolated, pc24.Add(pc24.Mul(.5, float64(g.curvature)), 1)), nil
}

func (g *currentGlobeGrid) rebuild(h globeHeight, curvature float32, wrapX, wrapY func() (bool, error)) error {
	if g == nil || g.data == nil || wrapX == nil || wrapY == nil {
		return errors.New("Globe rebuild has no physical grid/map receiver")
	}
	g.curvature = curvature
	if !globeFinite(curvature) || curvature < 0 || curvature > 1 {
		return errors.New("Globe curvature outside reached constructor/update profile")
	}
	wx, err := wrapX()
	if err != nil {
		return err
	}
	both := false
	if wx {
		both, err = wrapY()
		if err != nil {
			return err
		}
	}
	cylinderY := false
	if !both {
		cylinderY, err = wrapY()
		if err != nil {
			return err
		}
	}
	nx, ny := g.segments[0], g.segments[1]
	sx, sy := g.spacing[0], g.spacing[1]
	width := float32(pc24.Mul(float64(nx), float64(sx)))
	height := float32(pc24.Mul(float64(ny), float64(sy)))
	longCount, latCount := nx, ny
	longSpacing, latSpacing := sx, sy
	if cylinderY {
		longCount, latCount = ny, nx
		longSpacing, latSpacing = sy, sx
	}
	longitude := float32(pc24.Mul(pc24.Div(float64(math.Float32frombits(0x40c90fdb)), float64(longCount)), float64(curvature)))
	latitude := float32(pc24.Mul(pc24.Div(pc24.Mul(float64(math.Float32frombits(0x3f333333)), math.Pi), float64(latCount)), float64(curvature)))
	radius := pc24.GlobeChordRadius(longitude, longSpacing, globeAspectScale(float32(pc24.Div(float64(width), float64(height)))))
	denominator := pc24.Mul(pc24.GlobeSineRowSum(latCount>>1, latitude), float64(latSpacing))
	wideSquash := pc24.Div(float64(radius), denominator)
	squash := float32(wideSquash)
	if wideSquash < float64(float32(.01)) {
		squash = .01
	} else if squash > 1 {
		squash = 1
	}
	if !globeFinite(squash) {
		return errors.New("Globe surface scale is not finite")
	}
	for y := uint32(0); y <= ny; y++ {
		for x := uint32(0); x <= nx; x++ {
			g.put(x, y, globeVec{float32(pc24.Mul(float64(x), float64(sx))), float32(pc24.Mul(float64(y), float64(sy))), 0})
		}
	}

	if !cylinderY {
		for y := uint32(0); y <= ny; y++ {
			for x := uint32(1); x <= nx; x++ {
				p := g.point(x, y)
				delta := globeVec{float32(pc24.Sub(float64(p[0]), pc24.Mul(float64(x-1), float64(sx)))), float32(pc24.Sub(float64(p[1]), pc24.Mul(float64(y), float64(sy)))), p[2]}
				g.put(x, y, globeAdd(globeMatrixVector(globeRotateY(float32(-pc24.Mul(float64(x), float64(longitude)))), delta), g.point(x-1, y)))
			}
		}
		previous := make([]globeVec, nx+1)
		for x := uint32(0); x <= nx; x++ {
			previous[x] = g.point(x, 0)
		}
		middle := float32(-pc24.Mul(float64(ny>>1), float64(latitude)))
		for y := uint32(1); y <= ny; y++ {
			angle := float32(pc24.Add(pc24.Mul(float64(y), float64(latitude)), float64(middle)))
			for x := uint32(0); x <= nx; x++ {
				axis := globeMatrixVector(globeRotateY(float32(-pc24.Mul(float64(x), float64(longitude)))), globeVec{1, 0, 0})
				p := g.point(x, y)
				delta := globeMatrixVector(globeAxisAngle(angle, axis), globeSub(p, previous[x]))
				previous[x] = p
				for i := range delta {
					delta[i] = float32(pc24.Mul(float64(delta[i]), float64(squash)))
				}
				g.put(x, y, globeAdd(g.point(x, y-1), delta))
			}
		}
		g.wrapRotation = globeRotateY(float32(-pc24.Mul(float64(nx), float64(longitude))))
	} else {
		for y := uint32(1); y <= ny; y++ {
			for x := uint32(0); x <= nx; x++ {
				p := g.point(x, y)
				delta := globeVec{float32(pc24.Sub(float64(p[0]), pc24.Mul(float64(x), float64(sx)))), float32(pc24.Sub(float64(p[1]), pc24.Mul(float64(y-1), float64(sy)))), p[2]}
				g.put(x, y, globeAdd(globeMatrixVector(globeRotateX(float32(pc24.Mul(float64(y), float64(longitude)))), delta), g.point(x, y-1)))
			}
		}
		previous := make([]globeVec, ny+1)
		for y := uint32(0); y <= ny; y++ {
			previous[y] = g.point(0, y)
		}
		middle := float32(pc24.Mul(float64(nx>>1), float64(latitude)))
		for x := uint32(1); x <= nx; x++ {
			angle := float32(pc24.Sub(float64(middle), pc24.Mul(float64(x), float64(latitude))))
			for y := uint32(0); y <= ny; y++ {
				axis := globeMatrixVector(globeRotateX(float32(pc24.Mul(float64(y), float64(longitude)))), globeVec{0, 1, 0})
				p := g.point(x, y)
				delta := globeMatrixVector(globeAxisAngle(angle, axis), globeSub(p, previous[y]))
				previous[y] = p
				for i := range delta {
					delta[i] = float32(pc24.Mul(float64(delta[i]), float64(squash)))
				}
				g.put(x, y, globeAdd(g.point(x-1, y), delta))
			}
		}
		g.wrapRotation = globeRotateX(float32(pc24.Mul(float64(ny), float64(longitude))))
	}

	g.edgeX = globeSub(g.point(nx, 0), g.point(0, 0))
	g.edgeY = globeSub(g.point(0, ny), g.point(0, 0))
	for y := uint32(0); y <= ny; y++ {
		for x := uint32(0); x <= nx; x++ {
			wy, e := wrapY()
			if e != nil {
				return e
			}
			frame := g.basis([2]float32{float32(pc24.Mul(float64(x), float64(sx))), float32(pc24.Mul(float64(y), float64(sy)))}, 0, wy)
			n := globeVec{frame[2], frame[5], frame[8]}
			z, e := g.sampleHeight(h, x, y)
			if e != nil {
				return e
			}
			p := g.point(x, y)
			p[0] = float32(pc24.Add(pc24.Mul(float64(n[0]), z), float64(p[0])))
			p[1] = float32(pc24.Add(float64(float32(pc24.Mul(float64(n[1]), z))), float64(p[1])))
			p[2] = float32(pc24.Add(float64(float32(pc24.Mul(float64(n[2]), z))), float64(p[2])))
			for _, v := range p {
				if !globeFinite(v) {
					return errors.New("Globe surface vertex is not finite")
				}
			}
			g.put(x, y, p)
			g.data.Normals[y*(nx+1)+x] = globeNIFVec(n)
		}
	}
	globeFitBound(g.data)
	return nil
}
func globeNormalized(point [2]float32, width, height, centerWidth, centerHeight float32, wrapX, wrapY bool) ([2]float32, error) {
	out := [2]float32{float32(pc24.Sub(float64(point[0]), pc24.Mul(float64(centerWidth), -.5))), float32(-pc24.Add(float64(point[1]), pc24.Mul(float64(centerHeight), -.5)))}
	extent := [2]float32{width, height}
	wrap := [2]bool{wrapX, wrapY}
	for i := range out {
		if wrap[i] {
			ref := float32(pc24.Mul(float64(extent[i]), .5))
			q := pc24.Div(pc24.Sub(float64(out[i]), float64(ref)), float64(extent[i]))
			if math.IsNaN(q) || math.IsInf(q, 0) || math.Abs(q) > 2147483646 {
				return out, errors.New("globe projection: wrap count exceeds signed integer range")
			}
			var shift float64
			if q > 0 {
				shift = math.Ceil(q - .5)
			} else {
				shift = math.Floor(q + .5)
			}
			out[i] = float32(pc24.Sub(float64(out[i]), pc24.Mul(float64(extent[i]), shift)))
		}
		out[i] = min(max(out[i], 0), extent[i])
	}
	out[1] = float32(pc24.Sub(float64(height), float64(out[1])))
	return out, nil
}
func (g *currentGlobeGrid) sample(point [2]float32) (globeVec, error) {

	var cell [2]float32
	for axis, v := range point {
		if !globeFinite(v) || v < 0 || v > g.extent[axis] {
			return globeVec{}, errors.New("Globe sample outside source grid")
		}
		q := float32(pc24.Div(float64(v), float64(g.spacing[axis])))
		if !globeFinite(q) || !(g.spacing[axis] > 0) {
			return globeVec{}, errors.New("Globe sample has invalid grid spacing")
		}
		cell[axis] = min(q, float32(g.segments[axis]))
	}
	x, y := cell[0], cell[1]
	nx, ny := g.segments[0], g.segments[1]
	ix, iy := uint32(math.Floor(float64(x))), uint32(math.Floor(float64(y)))
	jx, jy := min(ix+1, nx), min(iy+1, ny)
	fx := float32(math.Mod(float64(x), 1))
	fy := math.Mod(float64(y), 1)
	a, b, c, d := g.point(ix, iy), g.point(jx, iy), g.point(ix, jy), g.point(jx, jy)
	ox := pc24.Sub(1, float64(fx))
	lx := pc24.Add(pc24.Mul(float64(a[0]), ox), float64(float32(pc24.Mul(float64(b[0]), float64(fx)))))
	ly := float32(pc24.Add(float64(float32(pc24.Mul(float64(a[1]), ox))), float64(float32(pc24.Mul(float64(b[1]), float64(fx))))))
	lz := float32(pc24.Add(float64(float32(pc24.Mul(float64(a[2]), ox))), float64(float32(pc24.Mul(float64(b[2]), float64(fx))))))
	ux := float32(pc24.Add(pc24.Mul(float64(c[0]), ox), pc24.Mul(float64(d[0]), float64(fx))))
	uy := pc24.Add(float64(float32(pc24.Mul(float64(c[1]), ox))), pc24.Mul(float64(d[1]), float64(fx)))
	uz := pc24.Add(float64(float32(pc24.Mul(float64(c[2]), ox))), float64(float32(pc24.Mul(float64(d[2]), float64(fx)))))
	vx, vy, vz := float32(pc24.Mul(float64(ux), fy)), float32(pc24.Mul(uy, fy)), float32(pc24.Mul(uz, fy))
	oy := pc24.Sub(1, fy)
	oy32 := float32(oy)
	return globeVec{float32(pc24.Add(pc24.Mul(lx, oy), float64(vx))), float32(pc24.Add(pc24.Mul(float64(ly), float64(oy32)), float64(vy))), float32(pc24.Add(float64(float32(pc24.Mul(float64(lz), float64(oy32)))), float64(vz)))}, nil
}
