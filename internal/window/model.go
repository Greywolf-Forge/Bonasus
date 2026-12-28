//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"math"
	"strings"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type GroundModel struct {
	KFM             string
	Layer           uint16
	X, Y, Class     int
	XY              [2]float32
	Scale, PlotSize float32
}

func (m GroundModel) poseScale() (float32, error) {
	local := lsystem.DefinitionTransform{Scale: float32(math.Abs(float64(m.Scale)))}
	fields := presentation.NewUnitEntityFields()
	if _, err := fields.ModelScale(&local, 1); err != nil {
		return 0, err
	}
	return local.Scale, nil
}

type GroundModelReport struct {
	Additional        *nap.AssetRef `json:",omitempty"`
	X, Y, Class       int
	Point             [3]float32
	Alpha             float32
	KFM, NIF          nap.AssetRef
	KF                *nap.AssetRef `json:",omitempty"`
	AnimationIssue    string        `json:",omitempty"`
	Shapes, Triangles int
	Textures          []SceneTexture
}

type kfmSource struct {
	manager *nap.KFMManager
	err     error
	read    bool
}
type loadedGround struct {
	actions  *kfmSource
	kfm, nif nap.AssetRef
	path     string
	rig      *nap.Rig
	channels *nap.InlineRig
	clips    map[uint16]clipResult
}
type clipResult struct {
	err    error
	absent bool
	clip   *nap.Clip
	kf     *nap.AssetRef
	issue  string
}

func groundKey(name, model string) string { return name + "\x00" + model }

func (w *Window) groundSource(name, model string) (loadedGround, error) {
	key := groundKey(name, model)
	if v, ok := w.textures.models[key]; ok {
		return v, nil
	}
	var p string
	var k nap.AssetRef
	if name != "" {
		var e error
		p, k, e = nap.KFMModel(w.textures.catalog, name)
		if e != nil {
			return loadedGround{}, e
		}
	} else if model == "" {
		return loadedGround{}, errors.New("a model requires a NIF or KFM resource")
	}
	if model != "" {
		p = model
	}
	rig, nif, e := nap.LoadRig(w.textures.catalog, p)
	if e != nil {
		return loadedGround{}, e
	}
	v := loadedGround{actions: new(kfmSource), kfm: k, nif: nif, path: p, rig: rig, clips: make(map[uint16]clipResult)}
	w.textures.models[key] = v
	return v, nil
}

func (w *Window) groundChannels(part *nap.ModelPart) (*nap.InlineRig, error) {
	path := part.Path
	src, err := w.groundSource("", path)
	if err != nil {
		return nil, err
	}
	if src.channels == nil {
		src.channels, err = part.ModelChannels()
		if err != nil {
			return nil, err
		}
		w.textures.models[groundKey("", path)] = src
	}
	return src.channels, nil
}

func (w *Window) groundActions(name string, source loadedGround) (*nap.KFMManager, error) {
	if !source.actions.read {
		source.actions.manager, source.actions.err = nap.LoadKFM(w.textures.catalog, name)
		source.actions.read = true
	}
	return source.actions.manager, source.actions.err
}
func (w *Window) groundClip(name string, source loadedGround, id uint16) clipResult {
	if c, ok := source.clips[id]; ok {
		return c
	}
	var r clipResult
	manager, e := w.groundActions(name, source)
	if e == nil {
		var entry nap.KFMSequence
		if entry, e = manager.Action(id); e == nil {
			var f *nap.KFFile
			var s *nap.KFSequence
			if f, s, e = nap.LoadKF(w.textures.catalog, name, entry); e == nil {
				r.kf = &f.AssetRef
				r.clip, e = source.rig.BindAt(manager.Master, f, s)
			}
		}
	}
	if e != nil {
		r.err, r.issue = e, e.Error()
		r.absent = errors.Is(e, nap.ErrAbsentAction)
	}
	source.clips[id] = r
	return r
}

type groundActor struct {
	body                    spatialFigure
	root                    nodeRef
	texture                 []SceneTexture
	desired                 *GroundModel
	active                  GroundModel
	placed, admitted, shown bool
	projected               bool
	alpha                   float32
	state                   [1]GroundModelReport
}

func (a *groundActor) close(w *Window, detach bool) {
	if a == nil {
		return
	}
	a.body.release(w, false)
	if detach && a.root != nil {
		w.destroySceneNode(a.root)
	}
	a.root = nil
}

func stepCursorAlpha(current, target, delta float32) float32 {
	if current == target {
		return current
	}
	step := min(delta, math.Float32frombits(0x3e4ccccd)) * 3
	if target > current {
		return min(float32(1), current+step)
	}
	return max(float32(0), current-step)
}

func (l *Land) createGroundActor(m *GroundModel) (out *groundActor, err error) {
	resource, e := l.window.groundSource(m.KFM, "")
	if e != nil {
		return nil, e
	}
	s := scene{w: l.window}
	a := &groundActor{}
	a.root = s.add(l.units.port, "Node3D")
	defer func() {
		if err != nil {
			a.close(l.window, true)
		}
	}()
	s.set(a.root, "set_visible", false)
	if s.err != nil {
		return nil, s.err
	}
	b := &a.body
	b.resource = resource
	scale, e := m.poseScale()
	if e != nil {
		return nil, e
	}
	b.src = UnitFigure{KFM: m.KFM, Point: [3]float32{m.XY[0], m.XY[1], 0}, Scale: scale, PlotSize: m.PlotSize}
	r := &a.state[0]
	r.KFM, r.NIF = resource.kfm, resource.nif
	c := l.window.groundClip(m.KFM, resource, 0)
	r.KF, r.AnimationIssue = c.kf, c.issue
	if c.clip != nil {
		b.clip = c.clip.Instance()
		b.mesh = b.clip.Mesh
	} else {
		b.mesh = resource.rig.Instance()
	}

	if e = b.mesh.PlaceAtOrigin(1); e != nil {
		return nil, e
	}
	if e = l.bindFigureCamera(b); e != nil {
		return nil, e
	}
	if b.clip != nil {
		e = b.clip.At(0)
	} else {
		e = b.mesh.Apply(nil)
	}
	if e != nil {
		return nil, e
	}
	b.parts = make([]spatialPart, len(b.mesh.Shapes))
	a.texture = make([]SceneTexture, len(b.parts))
	for i := range b.mesh.Shapes {
		sh := &b.mesh.Shapes[i]
		if len(sh.Positions) == 0 || len(sh.Data.TriangleIndices) == 0 {
			continue
		}
		code, slot, e := unitShader(sh, [3]float32{1, 1, 1})
		if e != nil {
			return nil, e
		}
		tx, e := l.window.loadModelTexture(resource.path, sh.TextureFiles[slot])
		if e != nil {
			return nil, e
		}
		code = strings.Replace(code, "uniform float opacity=1.;", "uniform float opacity=1.;uniform float cursor_alpha=0.;", 1)
		code = strings.Replace(code, "float alpha=", "float alpha=cursor_alpha*", 1)
		part := &b.parts[i]
		part.bodyClass = m.Class
		part.renderLayer = mappedGroundLayer
		part.points = make([][3]float32, len(sh.Positions))
		convertPositions(b.src, sh, part.points, l)
		if e = l.createSpatialPartUnder(a.root, sh, part, tx, code, slot); e != nil {
			return nil, e
		}
		a.texture[i] = tx.info
	}
	return a, nil
}

func (l *Land) SetGroundSelection(m *GroundModel, admitted bool) error {
	l.report.SelectionUnavailable = ""
	if m != nil {
		if relief, _ := l.source.LightingSource(); relief == nil {
			l.report.SelectionUnavailable = l.source.HeightUnavailable()
			if l.report.SelectionUnavailable == "" {
				l.report.SelectionUnavailable = "selected plot has no graphical landscape"
			}
			m = nil
		}
	}
	if m == nil && (l.units == nil || l.units.selection == nil) {
		return nil
	}
	if m != nil {
		if m.PlotSize <= 0 || math.IsNaN(float64(m.Scale)) || math.IsInf(float64(m.Scale), 0) {
			return errors.New("invalid ground cursor transform")
		}
		if e := l.unitViewport(l.viewport[0], l.viewport[1]); e != nil {
			return e
		}
	}
	u := l.units
	a := u.selection
	if m != nil && (a == nil || a.body.src.KFM != m.KFM) {
		next, e := l.createGroundActor(m)
		if e != nil {
			return e
		}
		a.close(l.window, true)
		u.selection = next
		a = next
		l.report.SelectionBuilds++
	} else if m != nil {
		l.report.SelectionReuses++
	}
	a.desired = m
	a.admitted = admitted
	return l.advanceSelection(a, 0, false)
}

func (l *Land) placeGroundSelection(a *groundActor, m *GroundModel) error {
	h, _ := l.source.LightingSource()
	if h == nil {
		return errors.New("selected plot has no graphical landscape")
	}
	point := [3]float32{m.XY[0], m.XY[1], 0}
	z, e := h.HeightAt(point, true)
	if e != nil {
		return e
	}
	point[2] = z
	b := &a.body
	r := &a.state[0]
	if !a.placed || a.active.Layer != m.Layer {
		clip := l.window.groundClip(m.KFM, b.resource, m.Layer)
		if b.clip != nil {
			if e = b.clip.MixVisibility(clip.clip); e != nil {
				return e
			}
			if e = b.clip.At(b.elapsed); e != nil {
				return e
			}
		}
		r.Additional = clip.kf
		r.AnimationIssue = l.window.groundClip(m.KFM, b.resource, 0).issue
		if clip.issue != "" {
			r.AnimationIssue = clip.issue
		}
	}
	r.Point, r.X, r.Y = point, m.X, m.Y
	scale, e := m.poseScale()
	if e != nil {
		return e
	}
	b.src.Point, b.src.Scale, b.src.PlotSize = point, scale, m.PlotSize

	k := 1 / m.PlotSize
	s := scene{w: l.window}
	s.set(a.root, "set_position", vec3{float32(l.report.Width)*.5 + point[0]*k, z * k, float32(l.report.Height)*.5 - point[1]*k})
	sc := b.src.Scale * k
	s.set(a.root, "set_scale", vec3{sc, sc, sc})
	if s.err != nil {
		return s.err
	}
	if e = l.updateSpatialParts(b); e != nil {
		return e
	}
	a.placed = true
	a.active = *m
	return nil
}

func (l *Land) advanceSelection(a *groundActor, delta float32, tick bool) error {
	target := float32(0)
	m := a.desired
	if m != nil && !l.selectionHidden && l.unitDetail.ShowsGroundSelection() {
		relocate := !a.placed || a.active.X != m.X || a.active.Y != m.Y || a.active.XY != m.XY || a.active.Layer != m.Layer || a.active.Scale != m.Scale || a.active.PlotSize != m.PlotSize
		if relocate && a.alpha == 0 {
			if err := l.placeGroundSelection(a, m); err != nil {
				return err
			}
			relocate = false
		}
		if !relocate {
			target = 1
			a.active.Class = m.Class
		}
	}

	projected := l.fullWater != nil
	if a.placed && (a.state[0].Class != a.active.Class || a.projected != projected) {
		s := scene{w: l.window}
		for i := range a.body.parts {
			part := &a.body.parts[i]
			if part.material == nil {
				continue
			}
			priority := worldBodyPriority(&a.body.mesh.Shapes[i], a.active.Class)
			s.set(part.material, "set_render_priority", groundAnnotationPriority(priority, projected))
		}
		if s.err != nil {
			return s.err
		}
		a.state[0].Class, a.projected = a.active.Class, projected
	}
	alpha := stepCursorAlpha(a.alpha, target, delta)
	if alpha != a.alpha {
		s := scene{w: l.window}
		for i := range a.body.parts {
			part := &a.body.parts[i]
			if part.material != nil {
				s.set(part.material, "set_shader_parameter", "cursor_alpha", float64(alpha))
			}
		}
		if s.err != nil {
			return s.err
		}
		a.alpha = alpha
		a.state[0].Alpha = alpha
	}
	visible := a.placed && a.alpha > 0 && a.admitted && l.unitDetail.DrawsSpatial()
	if visible != a.shown {
		s := scene{w: l.window}
		s.set(a.root, "set_visible", visible)
		if s.err != nil {
			return s.err
		}
		a.shown = visible
	}
	if tick {
		if e := l.bindFigureCamera(&a.body); e != nil {
			return e
		}
		if e := l.advanceSpatialFigure(&a.body, float64(delta)); e != nil {
			return e
		}
		l.report.PoseSamples++
	}
	return nil
}

func (l *Land) AdvanceGroundSelection(delta float32, focused bool) error {
	l.selectionHidden = focused
	if l.units == nil || l.units.selection == nil {
		return nil
	}
	return l.advanceSelection(l.units.selection, delta, true)
}

func (l *Land) GroundSelectionReport() []GroundModelReport {
	if l == nil || l.units == nil || l.units.selection == nil || !l.units.selection.shown {
		return nil
	}
	a := l.units.selection
	r := &a.state[0]
	r.Shapes = 0
	r.Triangles = 0
	r.Textures = r.Textures[:0]
	for i, p := range a.body.parts {
		if p.mesh == nil || !p.visible {
			continue
		}
		r.Shapes++
		r.Triangles += len(a.body.mesh.Shapes[i].Data.TriangleIndices) / 3
		r.Textures = append(r.Textures, a.texture[i])
	}
	return a.state[:]
}

func (l *Land) Animate(seconds float64) error {
	if err := l.window.check(); err != nil {
		return err
	}
	if err := l.plotContinuationError(); err != nil {
		return err
	}
	if err := l.animateRoutes(seconds); err != nil {
		return err
	}
	if err := l.animateWater(seconds); err != nil {
		return err
	}
	if l.units != nil && l.units.indicatorMoving {
		if e := l.projectIndicators(true); e != nil {
			return e
		}
	}
	return l.animateFigures(seconds)
}
