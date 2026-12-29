//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"errors"
	"image"
)

const cultureBase = `shader_type spatial;
render_mode unshaded, blend_mix, depth_draw_never, cull_disabled;
uniform sampler2D albedo_tex : filter_linear, repeat_disable;
` + mapFogProjectionDeclaration + `
uniform vec3 rgb_a;
uniform vec3 rgb_b;
uniform float alpha_a;
uniform float alpha_b;
uniform vec3 ua;
uniform vec3 va;
uniform vec3 ub;
uniform vec3 vb;
varying vec2 atlas_a;
varying vec2 atlas_b;
varying vec2 fog_uv;
void vertex(){
 vec3 coord=vec3(UV,1.);
 atlas_a=vec2(dot(ua,coord),dot(va,coord));
 atlas_b=vec2(dot(ub,coord),dot(vb,coord));
 fog_uv=projected_map_fog(VERTEX);
}
` + spatialDisplayRGB

const cultureShader = cultureBase + `
void fragment(){
 vec4 a=texture(albedo_tex,atlas_a)*vec4(rgb_a,alpha_a);
 vec4 b=texture(albedo_tex,atlas_b)*vec4(rgb_b,alpha_b);
 vec4 chosen=b.a>a.a?b:a;
 if(chosen.a<=0.)discard;
 ALBEDO=display_rgb(chosen.rgb*(` + mapFogProjectedRGB + `));
 ALPHA=chosen.a;
}`

type CultureReport struct {
	Corners, Passes, Triangles int
	Visible                    bool
}
type cultureNode struct {
	source    terrain.CulturePiece
	figure    spatialFigure
	triangles int
}
type cultureDraws struct {
	settings presentation.CultureBorderSettings
	pattern  *presentation.CulturePattern
	fields   terrain.CultureDotFields
	fogState *currentMapFogState
	nodes    map[image.Point]*cultureNode
	plane    *nap.RestShape
	source   *terrain.CultureBorders
	relief   *terrain.Relief
	enabled  bool
	report   CultureReport
}

func cultureRows(cell, q int) (vec3, vec3, error) {
	if cell < 0 {
		return vec3{X: 1}, vec3{Y: 1}, nil
	}
	angles := [4]float32{0, 0x1.921fb6p+0, 0x1.921fb6p+1, 0x1.2d97c8p+2}
	if q < 0 || q >= len(angles) {
		return vec3{}, vec3{}, errors.New("culture corner has invalid quarter rotation")
	}
	off := nap.NIFVec2{X: float32(cell%4)*.25 + 1./1024, Y: float32(cell/4)*.25 + 1./1024}
	t := nap.NIFTextureTransformRaw{Offset: off, Scale: nap.NIFVec2{X: 127. / 512, Y: 127. / 512}, Origin: nap.NIFVec2{X: off.X + 127./1024, Y: off.Y + 127./1024}, Rotation: -angles[q]}
	return uvRows(t)
}

func (l *Land) cultureGeometry(v terrain.CulturePiece, sh *nap.RestShape, relief *terrain.Relief) (plotGeometry, error) {
	n := len(sh.Positions)
	if len(sh.Data.UVSets) == 0 || len(sh.Data.UVSets[0]) != n || n == 0 || len(sh.Data.TriangleIndices) == 0 ||
		sh.Data.HasVertexColors && len(sh.Data.VertexColors) != n {
		return plotGeometry{}, errors.New("CultureBorder plane lacks geometry/UV0")
	}
	size := relief.PlotSize()
	grid := l.source.Fog().Size()
	halfX, halfY := float32(grid.X)*size*.5, float32(grid.Y)*size*.5
	x, y := float32(v.X)*size-halfX, float32(v.Y)*size-halfY
	rootZ, err := relief.HeightAt([3]float32{x, y, 0}, true)
	if err != nil {
		return plotGeometry{}, err
	}
	g := plotGeometry{point: make([][3]float32, n), uv: make([][2]float32, n), indices: make([]int32, len(sh.Data.TriangleIndices))}
	for i, p := range sh.Positions {
		wx, wy, wz := x+p.X, y+p.Y, rootZ+p.Z
		marked := false
		if sh.Data.HasVertexColors {
			c := sh.Data.VertexColors[i]
			marked = c.X == 1 && c.Y == 0 && c.Z == 0
		}
		if !marked {
			wx = min(halfX, max(-halfX, wx))
			wy = min(halfY, max(-halfY, wy))
			z, e := relief.HeightAt([3]float32{wx, wy, wz}, true)
			if e != nil {
				return plotGeometry{}, e
			}
			wz = float32(z+1) + p.Z
		}
		g.point[i] = [3]float32{float32(grid.X)*.5 + wx/size, wz / size, float32(grid.Y)*.5 - wy/size}
		tex := sh.Data.UVSets[0][i]
		g.uv[i] = [2]float32{tex.X, tex.Y}
		l.units.minY = min(l.units.minY, g.point[i][1])
		l.units.maxY = max(l.units.maxY, g.point[i][1])
	}
	for i, k := range sh.Data.TriangleIndices {
		g.indices[i] = int32(k)
	}
	return g, nil
}

func (l *Land) addCulture(v terrain.CulturePiece, sh *nap.RestShape, relief *terrain.Relief, fog *currentMapFogState, pattern *presentation.CulturePattern) (out *cultureNode, err error) {
	if sh.Hidden {
		return &cultureNode{source: v}, nil
	}
	g, e := l.cultureGeometry(v, sh, relief)
	if e != nil {
		return nil, e
	}
	tex, e := l.window.readEncodedTexture(v.Atlas, v.AtlasPacked, true)
	if e != nil {
		return nil, e
	}
	node := &cultureNode{source: v, triangles: len(g.indices) / 3}
	defer func() {
		if err != nil {
			node.figure.release(l.window, true)
		}
	}()
	s := scene{w: l.window}
	shader := cultureShader
	if pattern != nil {
		shader = culturePatternShader
	}
	for pass := 0; pass < 2; pass++ {
		a, b := v.Layers[2*pass], v.Layers[2*pass+1]
		if a.Color[3] == 0 && b.Color[3] == 0 {
			continue
		}
		node.figure.parts = append(node.figure.parts, spatialPart{})
		part := &node.figure.parts[len(node.figure.parts)-1]
		part.node = s.add(l.units.port, "MeshInstance3D")
		s.set(part.node, "set_layer_mask", ordinarySceneLayer)
		if s.err != nil {
			return nil, s.err
		}
		if e = l.uploadPlotMesh(part, g, tex, shader); e != nil {
			return nil, e
		}
		if pattern != nil {
			if e = l.bindCulturePattern(&s, part, v, pass, pattern); e != nil {
				return nil, e
			}
		}
		if e = l.bindSpatialMapFog(part, fog, fog.frame); e != nil {
			return nil, e
		}

		s.set(part.material, "set_render_priority", waterOverlayPriority())
		s.orderWorldPass(part.node, pass)
		for i, layer := range [...]terrain.CultureLayer{a, b} {
			u, vv, e := cultureRows(layer.Cell, v.Quarter)
			if e != nil {
				return nil, e
			}
			suffix := [2]string{"a", "b"}[i]
			c := layer.Color
			s.set(part.material, "set_shader_parameter", "rgb_"+suffix, vec3{c[0], c[1], c[2]})
			s.set(part.material, "set_shader_parameter", "alpha_"+suffix, float64(c[3]))
			s.set(part.material, "set_shader_parameter", "u"+suffix, u)
			s.set(part.material, "set_shader_parameter", "v"+suffix, vv)
		}
		if s.err != nil {
			return nil, s.err
		}
	}
	return node, nil
}

func (w *Window) releaseCultureDifference(from, keep map[image.Point]*cultureNode) {
	for key, node := range from {
		if node != keep[key] {
			node.figure.release(w, true)
		}
	}
}

func (l *Land) DrawCulture(surface *terrain.Surface, mask presentation.RenderMask) error {
	source := surface.Culture()
	enabled := mask.Shows(presentation.RenderWorld | presentation.RenderCulture)
	visible := enabled && l.unitDetail.DrawsSpatial()
	if l.capture != nil || (l.units == nil && (source == nil || len(source.Pieces) == 0 || !visible)) {
		return nil
	}
	if err := l.unitViewport(l.viewport[0], l.viewport[1]); err != nil {
		return err
	}
	mgr := &l.units.culture
	relief, _ := surface.LightingSource()
	if source == nil && mgr.source == nil {
		return nil
	}
	if source != nil && relief == nil {
		return errors.New("culture border requires bound landscape")
	}
	var pieces []terrain.CulturePiece
	if source != nil {
		pieces = source.Pieces
	}
	fog := l.mapFogState
	if len(pieces) > 0 {
		var err error
		fog, err = l.prepareMapFog(surface)
		if err != nil {
			return err
		}
	}
	settings := l.window.engine.CultureBorders()
	pattern := mgr.pattern
	changed := settings != mgr.settings
	if changed {
		var err error
		pattern, err = settings.Decode()
		if err != nil {
			return err
		}
	}
	reconcile := source != mgr.source || relief != mgr.relief || changed
	if !reconcile && mgr.fogState == fog && visible == mgr.report.Visible {
		mgr.enabled = enabled
		l.report.Culture = mgr.report
		return nil
	}
	s := scene{w: l.window}
	report := CultureReport{Visible: visible}
	if len(pieces) > 0 && mgr.plane == nil {
		rig, _, e := nap.LoadRig(l.window.textures.catalog, "Art/Terrain/PlotTextures/BorderPlane.nif")
		if e != nil {
			return e
		}
		mgr.plane, e = rig.FirstPlacedGeometry()
		if e != nil {
			return e
		}
	}
	next := mgr.nodes
	committed := false
	if reconcile {
		next = make(map[image.Point]*cultureNode, len(pieces))
		minY, maxY := l.units.minY, l.units.maxY
		defer func() {
			if !committed {
				l.window.releaseCultureDifference(next, mgr.nodes)
				l.units.minY, l.units.maxY = minY, maxY
			}
		}()
		for _, piece := range pieces {
			key := image.Pt(piece.X, piece.Y)
			if next[key] != nil {
				return errors.New("repeated culture corner in one publication")
			}
			node := mgr.nodes[key]
			if node == nil || node.source != piece || relief != mgr.relief || changed {
				var e error
				node, e = l.addCulture(piece, mgr.plane, relief, fog, pattern)
				if e != nil {
					return e
				}
			}
			next[key] = node
		}
	}
	report.Corners = len(pieces)
	for _, piece := range pieces {
		key := image.Pt(piece.X, piece.Y)
		node := next[key]
		create := node != mgr.nodes[key]
		for i := range node.figure.parts {
			part := &node.figure.parts[i]
			if !create && mgr.fogState != fog {
				if e := l.bindSpatialMapFog(part, fog, fog.frame); e != nil {

					mgr.fogState = nil
					return e
				}
			}
			if create || visible != mgr.report.Visible || mgr.fogState == nil {
				s.set(part.node, "set_visible", visible)
				part.visible = visible
				if s.err != nil {
					mgr.fogState = nil
					return s.err
				}
			}
		}
		if err := l.projectFigureImages(&node.figure, piece.X, piece.Y); err != nil {
			mgr.fogState = nil
			return err
		}
		report.Passes += len(node.figure.parts)
		report.Triangles += node.triangles * len(node.figure.parts)
	}
	if reconcile {
		l.window.releaseCultureDifference(mgr.nodes, next)
		mgr.nodes = next
		committed = true
	}
	mgr.source, mgr.relief, mgr.enabled, mgr.report = source, relief, enabled, report
	mgr.settings, mgr.pattern = settings, pattern
	mgr.fogState = fog
	l.report.Culture = report
	return l.updateUnitCamera()
}

func (l *Land) updateCultureDetail(detail presentation.MapDetail) error {
	mgr := &l.units.culture
	visible := mgr.enabled && detail.DrawsSpatial()
	if visible == mgr.report.Visible {
		return nil
	}
	s := scene{w: l.window}
	for _, node := range mgr.nodes {
		for i := range node.figure.parts {
			part := &node.figure.parts[i]
			s.set(part.node, "set_visible", visible)
			part.visible = visible
			if s.err != nil {
				mgr.fogState = nil
				return s.err
			}
		}
	}
	if err := l.projectCultureImages(); err != nil {
		return err
	}
	mgr.report.Visible = visible
	l.report.Culture = mgr.report
	return nil
}

func (l *Land) projectCultureImages() error {
	for at, node := range l.units.culture.nodes {
		if err := l.projectFigureImages(&node.figure, at.X, at.Y); err != nil {
			return err
		}
	}
	return nil
}
