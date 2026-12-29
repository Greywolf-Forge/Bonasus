//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "surface.h"
#include "scene.h"
*/
import "C"

import (
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
	"bonasusx5/internal/terrain"
	"errors"
	"fmt"
	"image"
	"math"
	"math/bits"
	"unsafe"
)

type CityBarReport struct {
	ParticleDraws           []ParticleDrawReport `json:",omitempty"`
	Rigid                   []CityFXReport       `json:",omitempty"`
	EntityTime              presentation.CityClockObservation
	ParticleBuffers         []presentation.ParticleBufferReport `json:",omitempty"`
	EffectRevision          uint64
	RequestedEffects        []string                   `json:",omitempty"`
	PendingEffects          []string                   `json:",omitempty"`
	EffectModels            []presentation.EffectModel `json:",omitempty"`
	EffectsNeedCRT          bool                       `json:",omitempty"`
	GlowAlpha               float32
	Serial                  uint64
	City, ModelSHA, IconSHA string
	X, Y                    int
	Center                  [2]float32
	Scale                   float32
	Glyphs                  [4]int
	Shapes, Meters          int
	Visible, CenterInView   bool
}
type canvasActor struct {
	node  nodeRef
	draws []*C.x5_canvas_world
}
type cityActor struct {
	images []*cityActor
	order  uint64
	canvasActor
	cameraHidden bool
	hovered      bool
	hitVertices  []terrain.Vertex
	hitIndices   []int32
	glow         *C.x5_canvas_world
	source       presentation.WorldCity
	report       CityBarReport
}

func (l *Land) SetCityEntityTime(t *presentation.CityEntityTimes) {
	if l.units == nil {
		return
	}
	for serial, a := range l.units.cities {
		if v, ok := t.Read(serial); ok {
			a.report.EntityTime = v
		}
	}
}
func (a *canvasActor) releaseDraws() error {
	var f C.x5_win_error
	var e error
	for _, d := range a.draws {
		if C.x5_canvas_end(d, &f) == 0 {
			e = errors.Join(e, errors.New(C.GoString(&f.text[0])))
		}
	}
	a.draws = nil
	return e
}
func (a *canvasActor) release(w *Window) error {
	e := a.releaseDraws()
	if w != nil && a.node != nil {
		C.x5_scene_destroy(w.native, unsafe.Pointer(a.node))
	}
	a.node = nil
	return e
}

func (w *Window) bitmapTexture(key string, levels []*image.NRGBA) (cachedTexture, error) {
	if v, ok := w.textures.byPath[key]; ok {
		return v, nil
	}
	if len(levels) == 0 {
		return cachedTexture{}, errors.New("empty bitmap")
	}
	size := levels[0].Rect.Size()
	if len(levels) > 1 && len(levels) != bits.Len(uint(max(size.X, size.Y))) {
		return cachedTexture{}, errors.New("bitmap requires partial mip binding")
	}
	data := levels[0].Pix
	if len(levels) > 1 {
		data = nil
		for _, m := range levels {
			data = append(data, m.Pix...)
		}
	}
	var f C.x5_win_error
	var mips C.int32_t
	if len(levels) > 1 {
		mips = 1
	}
	ptr := C.x5_texture_dds(w.native, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(data))), C.size_t(len(data)), C.uint32_t(size.X), C.uint32_t(size.Y), 5, mips, &f)
	if ptr == nil {
		return cachedTexture{}, errors.New(C.GoString(&f.text[0]))
	}
	v := cachedTexture{ref: ptr, info: SceneTexture{Path: key, Width: uint32(size.X), Height: uint32(size.Y)}}
	w.textures.byPath[key] = v
	return v, nil
}

func (w *Window) cityTexture(file string) (cachedTexture, error) {
	key := "city-texture:" + file
	if t, ok := w.textures.byPath[key]; ok {
		return t, nil
	}
	r, e := nap.LoadRaster(w.textures.catalog, file)
	if e != nil {
		return cachedTexture{}, e
	}
	return w.bitmapTexture(key, r.Levels)
}
func (w *Window) cityProduction(b *presentation.CityBillboard) (cachedTexture, error) {
	key := "city-icon:" + b.ProductionIcon + "\x00" + b.IconBevel + "\x00" + b.IconMask
	if t, ok := w.textures.byPath[key]; ok {
		return t, nil
	}
	compose := nap.ComposeCityIcon
	if silvestris.X2() {
		compose = w.textures.cityIcons.Compose
	}
	r, e := compose(w.textures.catalog, b.ProductionIcon, b.IconBevel, b.IconMask)
	if e != nil {
		return cachedTexture{}, e
	}
	v, e := w.bitmapTexture(key, r.Levels)
	if e == nil {
		v.info.SourceSHA256 = r.SHA256
		w.textures.byPath[key] = v
	}
	return v, e
}

func (l *Land) cityBatch(a *cityActor, t cachedTexture, positions []terrain.Vertex, colors [][4]float32, indices []int32, cut float32) error {
	return l.window.canvasBatch(&a.canvasActor, t, positions, colors, indices, cut, false)
}
func (w *Window) canvasBatch(a *canvasActor, t cachedTexture, positions []terrain.Vertex, colors [][4]float32, indices []int32, cut float32, transparentTarget bool) error {
	if len(positions) == 0 || len(positions) != len(colors) || len(indices) == 0 {
		return errors.New("invalid canvas primitive")
	}
	var f C.x5_win_error
	d := C.x5_canvas_begin(w.native, unsafe.Pointer(a.node), &f)
	if d == nil {
		return errors.New(C.GoString(&f.text[0]))
	}
	a.draws = append(a.draws, d)
	if cut >= 0 {
		const start = "shader_type canvas_item;render_mode unshaded;uniform float threshold;void fragment(){if(COLOR.a<=threshold)discard;"
		shader := start + "}"
		if transparentTarget {

			shader = start + "COLOR *= COLOR.a;}"
		}
		if e := w.bindShader(d, shader); e != nil {
			return e
		}
		if e := canvasNumber(d, "threshold", float64(cut)); e != nil {
			return e
		}
	}
	if C.x5_canvas_colored_batch(d, t.ref, (*C.x5_world_vertex)(unsafe.Pointer(unsafe.SliceData(positions))), (*C.float)(unsafe.Pointer(unsafe.SliceData(colors))), C.size_t(len(positions)), (*C.int32_t)(unsafe.Pointer(unsafe.SliceData(indices))), C.size_t(len(indices)), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return nil
}

func (l *Land) meter(a *cityActor, m presentation.CityMeter, food bool) error {
	if !m.Shown {
		return nil
	}
	src, idx := m.Geometry()
	p := presentation.CityMeterPosition(food)
	verts := make([]terrain.Vertex, len(src))
	colors := make([][4]float32, len(src))
	for i, v := range src {
		local := nap.NIFVec3{X: p[0] + v.XYZ[0], Y: p[1] + v.XYZ[1], Z: p[2] + v.XYZ[2]}
		point, err := a.source.Model.MarkerOriginPoint(presentation.CityProgressRoot, local)
		if err != nil {
			return err
		}
		verts[i] = terrain.Vertex{X: point.X, Y: -point.Y, U: v.UV[0], V: v.UV[1]}
		colors[i] = v.RGBA
	}
	a.report.Meters++
	return l.cityBatch(a, cachedTexture{}, verts, colors, idx, 0)
}
func (l *Land) cityText(a *cityActor, font cachedTexture) error {
	b := a.source.Billboard
	for i, run := range b.Text {
		if run.Glyphs == 0 || i == 2 && !b.Production.Shown {
			continue
		}
		var batch glyphBatch
		pos := b.TextPosition[i]
		batch.add(run, pos[0], pos[1], b.TextScale[i])
		if e := l.cityBatch(a, font, batch.vertices, batch.colors, batch.indices, 0); e != nil {
			return e
		}
		a.report.Glyphs[i] = run.Glyphs
	}
	return nil
}
func (l *Land) cityModel(a *cityActor) error {
	b := a.source.Billboard
	w := l.window
	model := a.source.Model
	if model == nil || len(model.MarkerIDs) != presentation.CityMarkerCount {
		return errors.New("incomplete city source graph")
	}
	if model.SHA256 != b.ModelSHA {
		return errors.New("city model changed since SDK publication")
	}
	shapes := make(map[uint32]*nap.RestShape, len(model.Shapes))
	for i := range model.Shapes {
		sh := &model.Shapes[i]
		shapes[sh.Object] = sh
	}
	for _, id := range model.SceneOrder {
		if id == model.MarkerIDs[presentation.CityProgressRoot] {
			if e := l.meter(a, b.Food, true); e != nil {
				return e
			}
			if e := l.meter(a, b.Production, false); e != nil {
				return e
			}
		}
		sh := shapes[id]
		if sh == nil {
			continue
		}
		if sh.Hidden {
			continue
		}
		white := [4]float32{1, 1, 1, 1}
		var t cachedTexture
		var e error
		if sh.Material == nil {
			return fmt.Errorf("city surface %s has no material", sh.Name)
		}
		emissive := sh.Material.Emissive
		color := [4]float32{emissive.X, emissive.Y, emissive.Z, sh.Material.Alpha}
		switch id {
		case model.MarkerIDs[presentation.CityGlowShape]:
			t, e = w.cityTexture(b.Glow)
		case model.MarkerIDs[presentation.CityBackgroundShape]:
			color = b.Background
		case model.MarkerIDs[presentation.CityPopulationShape]:
			t, e = w.cityTexture(b.Texture)
			copy(color[:3], b.Dot[:3])
		case model.MarkerIDs[presentation.CityProductionShape]:
			if !b.Production.Shown || b.ProductionIcon == "" {
				continue
			}
			t, e = w.cityProduction(b)
			a.report.IconSHA = t.info.SourceSHA256
		default:
			if len(sh.TextureFiles) > 0 && sh.TextureFiles[0] != "" {
				t, e = w.loadModelTexture(b.Model, sh.TextureFiles[0])
			}
		}
		if e != nil {
			return e
		}
		uv := []nap.NIFVec2(nil)
		if t.ref != nil {
			if sh.Texturing == nil || len(sh.Texturing.Textures) == 0 || int(sh.Texturing.Textures[0].UVSet) >= len(sh.Data.UVSets) {
				return errors.New("city surface requires its source UV stream")
			}
			uv = sh.Data.UVSets[sh.Texturing.Textures[0].UVSet]
			if len(uv) != len(sh.Positions) {
				return errors.New("incomplete city UV stream")
			}
		}
		var verts []terrain.Vertex
		var colors [][4]float32
		for i, p := range sh.Positions {
			v := terrain.Vertex{X: p.X, Y: -p.Y}
			if uv != nil {
				v.U, v.V = uv[i].X, uv[i].Y
			}
			c := white
			if i < len(sh.Data.VertexColors) {
				q := sh.Data.VertexColors[i]
				c = [4]float32{q.X, q.Y, q.Z, q.W}
			}
			for j := range c {
				c[j] *= color[j]
			}
			verts = append(verts, v)
			colors = append(colors, c)
		}
		idx := make([]int32, len(sh.Data.TriangleIndices))
		for i, n := range sh.Data.TriangleIndices {
			idx[i] = int32(n)
		}
		cut := float32(-1)
		if sh.Alpha != nil {
			if sh.Alpha.Flags&0x0200 != 0 {
				cut = float32(sh.Alpha.Threshold) / 255
			}
		}
		if id == model.MarkerIDs[presentation.CityBackgroundShape] {
			a.hitVertices, a.hitIndices = verts, idx
		}
		if e = l.cityBatch(a, t, verts, colors, idx, cut); e != nil {
			return e
		}
		if sh.Object == model.MarkerIDs[presentation.CityGlowShape] {
			a.glow = a.draws[len(a.draws)-1]
			if e = l.sampleCityGlow(a); e != nil {
				return e
			}
		}
		a.report.Shapes++
	}
	font, e := w.bitmapTexture("city-ffont:"+b.FontSHA, []*image.NRGBA{a.source.Font})
	if e != nil {
		return e
	}
	return l.cityText(a, font)
}

func (l *Land) sampleCityGlow(a *cityActor) error {
	for _, im := range a.images {
		im.hovered = a.hovered
		if err := l.sampleCityGlow(im); err != nil {
			return err
		}
	}
	if a.glow == nil {
		return nil
	}
	alpha := highlightAlpha(l.window.modelSeconds, a.source.Billboard.Selected, a.hovered)
	var f C.x5_win_error
	if C.x5_canvas_tint(a.glow, 1, 1, 1, C.float(alpha), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	a.report.GlowAlpha = alpha
	return nil
}
func (a *cityActor) release(w *Window) error {
	e := a.canvasActor.release(w)
	for _, im := range a.images {
		e = errors.Join(e, im.canvasActor.release(w))
	}
	a.images = nil
	return e
}

func (l *Land) newCityActor(city presentation.WorldCity) (*cityActor, error) {
	b := city.Billboard
	u := l.units
	s := scene{w: l.window}
	a := &cityActor{source: city, report: CityBarReport{Serial: city.Serial, City: b.Name, ModelSHA: b.ModelSHA, X: city.X, Y: city.Y}}
	u.cityOrder++
	a.order = u.cityOrder
	a.node = u.newCityCanvas(&s)
	s.set(a.node, "set_texture_filter", 4)
	if s.err != nil {
		return nil, errors.Join(s.err, a.release(l.window))
	}
	if e := l.cityModel(a); e != nil {
		return nil, errors.Join(e, a.release(l.window))
	}
	return a, nil
}

func (l *Land) placeCity(a *cityActor) error {
	q := a.source
	if q.PlotSize <= 0 || l.scale <= 0 {
		return errors.New("invalid city billboard camera")
	}
	projection := l.DisplayProjection()
	used := 0
	place := func(x, y, scale float32, visible bool) error {
		im := a
		if used > 0 {
			if used > len(a.images) {
				next, err := l.newCityActor(q)
				if err != nil {
					return err
				}
				a.images = append(a.images, next)
			}
			im = a.images[used-1]
			im.source = q
		}
		used++
		return l.placeCityCanvas(im, x, y, scale, visible)
	}
	if frame := projection.Perspective; frame != nil && l.capture == nil {
		origin, front := q.BillboardOrigin, true
		if projection.Globe != nil {
			origin, front = projection.Globe.MapPoint(origin[0], origin[1])
		}
		var x, y, scale float32
		var visible bool
		if front {
			x, y, scale, visible = frame.ProjectCityBar(origin, q.Billboard)
		}
		if projection.Globe == nil {
			for shift := range l.mapped.extraImages(q.X, q.Y) {
				cx, cy, k, ok := frame.ProjectCityBar(shiftedMapPoint(origin, shift, q.PlotSize), q.Billboard)
				if !ok || !a.overlapsCanvas(cx, cy, k, l.units) {
					continue
				}
				if used == 0 && visible && a.overlapsCanvas(x, y, scale, l.units) {
					if err := place(x, y, scale, true); err != nil {
						return err
					}
				}
				if err := place(cx, cy, k, true); err != nil {
					return err
				}
			}
		}
		if used == 0 {
			if err := place(x, y, scale, visible); err != nil {
				return err
			}
		}
	} else {
		x, y, scale := l.orthoCityBar(q, projection)
		if err := place(x, y, scale, true); err != nil {
			return err
		}
	}
	for len(a.images) >= used {
		i := len(a.images) - 1
		old := a.images[i]
		a.images[i] = nil
		a.images = a.images[:i]
		if err := old.release(l.window); err != nil {
			return err
		}
	}
	return nil
}

func (a *cityActor) overlapsCanvas(x, y, k float32, u *unitScene) bool {
	x0, x1, y0, y1 := x, x, y, y
	for _, v := range a.hitVertices {
		px, py := x+v.X*k, y+v.Y*k
		x0, x1 = min(x0, px), max(x1, px)
		y0, y1 = min(y0, py), max(y1, py)
	}
	return x1 >= 0 && y1 >= 0 && x0 < float32(u.width) && y0 < float32(u.height)
}

func (l *Land) placeCityCanvas(a *cityActor, x, y, scale float32, visible bool) error {
	u := l.units
	s := scene{w: l.window}
	if !visible {
		if !a.cameraHidden {
			s.set(a.node, "set_visible", false)
			if s.err != nil {
				return s.err
			}
			a.cameraHidden = true
		}
		a.report.Center, a.report.Scale = [2]float32{}, 0
		a.report.Visible, a.report.CenterInView = false, false
		return nil
	}
	if a.cameraHidden {
		s.set(a.node, "set_visible", true)
		if s.err != nil {
			return s.err
		}
		a.cameraHidden = false
	}
	a.report.Center = [2]float32{x, y}
	a.report.Scale = scale

	s.set(a.node, "set_position", vec2{x + .5, y + .5})
	s.set(a.node, "set_scale", vec2{scale, scale})
	a.report.Visible = s.integer(a.node, "is_visible_in_tree") != 0
	a.report.CenterInView = x >= 0 && x < float32(u.width) && y >= 0 && y < float32(u.height)
	return s.err
}

func (l *Land) orthoCityBar(q presentation.WorldCity, projection presentation.MapProjection) (float32, float32, float32) {
	b := q.Billboard
	render := l.unitCameraEye()
	eye := [3]float64{float64((render.X - float32(l.report.Width)*.5) * q.PlotSize), float64((float32(l.report.Height)*.5 - render.Z) * q.PlotSize), float64(render.Y * q.PlotSize)}
	dx, dy, dz := eye[0]-float64(q.BillboardOrigin[0]), eye[1]-float64(q.BillboardOrigin[1]), eye[2]-float64(q.BillboardOrigin[2])
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	var angle float32
	if length > 1e-6 {
		angle = float32(dz / length)
	}

	pixels := l.scale / q.PlotSize
	divisor := max(float32(.1), min(float32(25), 250*pixels*math.Float32frombits(0x3c03126f)))
	scale := b.RootScale() * pixels * float32(math.Abs(float64(b.DistanceScale.At(float32(math.Abs(eye[2])))*b.AngleScale.At(angle)/divisor)))
	_, _, right := projection.CameraAxes()
	anchor := presentation.CityBarAnchor(q.BillboardOrigin, right)
	x, y := projection.ScreenFromMap(float32(l.report.Width)*.5+anchor[0]/q.PlotSize, float32(l.report.Height)*.5-anchor[1]/q.PlotSize)
	return x, y, scale
}

func (l *Land) DrawWorldCities(src []presentation.WorldCity, width, height int, times *presentation.CityEntityTimes) ([]CityBarReport, error) {
	if len(src) != 0 {
		if e := l.unitViewport(width, height); e != nil {
			return nil, e
		}
	}
	if l.units == nil {
		return nil, nil
	}
	u := l.units
	if u.cities == nil {
		u.cities = make(map[uint64]*cityActor)
	}
	live := make(map[uint64]bool, len(src))
	var reports []CityBarReport
	for _, city := range src {
		if city.Billboard == nil || city.Font == nil || len(city.Billboard.AngleScale) == 0 || len(city.Billboard.DistanceScale) == 0 {
			return nil, errors.New("incomplete city billboard publication")
		}
		live[city.Serial] = true
		a := u.cities[city.Serial]
		if a != nil && a.source.Billboard != city.Billboard {
			if e := a.release(l.window); e != nil {
				return nil, e
			}
			delete(u.cities, city.Serial)
			a = nil
		}
		if a == nil {
			var err error
			a, err = l.newCityActor(city)
			if err != nil {
				return nil, err
			}
			u.cities[city.Serial] = a
		}
		a.source = city
		clock, ok := times.Read(city.Serial)
		if !ok {
			return nil, fmt.Errorf("visible city %d has no Entity clock", city.Serial)
		}
		a.report.EntityTime = clock
		if e := l.placeCity(a); e != nil {
			return nil, e
		}
		reports = append(reports, a.observe(u.fxCities[city.Serial]))
	}
	for id, a := range u.cities {
		if !live[id] {
			if e := a.release(l.window); e != nil {
				return nil, e
			}
			delete(u.cities, id)
		}
	}
	return reports, nil
}

func (a *cityActor) observe(fx *cityFXActor) CityBarReport {
	row := a.report
	d := a.source.Effects
	row.EffectRevision = d.Revision
	row.RequestedEffects = d.Names
	row.EffectModels = d.Models
	row.EffectsNeedCRT = d.NeedsCRT
	if fx != nil {
		row.ParticleBuffers = fx.buffers
		row.ParticleDraws = fx.particleReport
		row.Rigid = fx.report
		for _, b := range fx.buffers {
			if b.Waiting && !b.Stopped {
				row.PendingEffects = append(row.PendingEffects, b.Effect)
			}
		}
	}
	return row
}

func (l *Land) ObserveWorldCities(rows []CityBarReport) error {
	for i := range rows {
		if l.units == nil {
			return errors.New("city billboard viewport retired before observation")
		}
		a := l.units.cities[rows[i].Serial]
		if a == nil {
			return errors.New("city billboard retired before observation")
		}
		if e := l.placeCity(a); e != nil {
			return e
		}
		rows[i] = a.observe(l.units.fxCities[rows[i].Serial])
	}
	return nil
}

type glyphBatch struct {
	vertices []terrain.Vertex
	colors   [][4]float32
	indices  []int32
}

func (batch *glyphBatch) add(run gametext.GlyphRun, x, y, k float32) {
	for _, g := range run.Quads {
		n := int32(len(batch.vertices))
		for _, q := range [4][4]float32{{g.X0, g.Y0, g.U0, g.V0}, {g.X0, g.Y1, g.U0, g.V1}, {g.X1, g.Y1, g.U1, g.V1}, {g.X1, g.Y0, g.U1, g.V0}} {
			batch.vertices = append(batch.vertices, terrain.Vertex{X: x + k*q[0], Y: -(y + k*q[1]), U: q[2], V: q[3]})
			batch.colors = append(batch.colors, g.Color)
		}
		batch.indices = append(batch.indices, n, n+1, n+2, n+2, n+3, n)
	}
}

func (a *cityActor) contains(x, y int) bool {
	r := a.report
	if a.cameraHidden || !r.Visible || !(r.Scale > 0) {
		return false
	}
	px, py := (float32(x)-r.Center[0])/r.Scale, (float32(y)-r.Center[1])/r.Scale
	side := func(u, v terrain.Vertex) float32 { return (v.X-u.X)*(py-u.Y) - (v.Y-u.Y)*(px-u.X) }
	for i := 0; i+2 < len(a.hitIndices); i += 3 {
		u, v, w := a.hitVertices[a.hitIndices[i]], a.hitVertices[a.hitIndices[i+1]], a.hitVertices[a.hitIndices[i+2]]
		if (v.X-u.X)*(w.Y-u.Y) == (v.Y-u.Y)*(w.X-u.X) {
			continue
		}
		ab, bc, ca := side(u, v), side(v, w), side(w, u)
		if ab >= 0 && bc >= 0 && ca >= 0 || ab <= 0 && bc <= 0 && ca <= 0 {
			return true
		}
	}
	return false
}

func (l *Land) CityBarAt(x, y int) uint64 {
	if l.units == nil {
		return 0
	}
	var hit *cityActor
	visit := func(a *cityActor) {
		if a.contains(x, y) && (hit == nil || a.order > hit.order) {
			hit = a
		}
	}
	for _, a := range l.units.cities {
		visit(a)
		for _, im := range a.images {
			visit(im)
		}
	}
	if hit == nil {
		return 0
	}
	return hit.source.Serial
}

func (l *Land) HoverCity(x, y int, active bool) (uint64, error) {
	if l.units == nil {
		return 0, nil
	}
	var serial uint64
	if active {
		serial = l.CityBarAt(x, y)
	}
	hit := l.units.cities[serial]
	for _, a := range l.units.cities {
		if a.hovered != (a == hit) {
			a.hovered = a == hit
			if e := l.sampleCityGlow(a); e != nil {
				return 0, e
			}
		}
	}
	return serial, nil
}
