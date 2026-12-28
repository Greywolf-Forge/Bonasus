//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

func (w *Window) cinematicSource(path string) (*nap.Cinematic, error) {
	if w.textures.catalog == nil {
		return nil, errors.New("movie widget without its active VFS")
	}
	if v := w.cinematic[path]; v != nil {
		return v, nil
	}
	movie, e := nap.LoadCinematic(w.textures.catalog, path)
	if e != nil {
		return nil, e
	}
	if w.cinematic == nil {
		w.cinematic = make(map[string]*nap.Cinematic)
	}
	w.cinematic[path] = movie
	return movie, nil
}

type movieKey struct{ screen, activation, allocation uint64 }
type animatedPoint struct {
	material nodeRef
	uniform  string
	light    nap.MovieLight
	previous nap.NIFVec3
}
type screenMovie struct {
	key           movieKey
	camera        nodeRef
	source        *nap.Cinematic
	rect          gfc.Rect
	meshes        spatialFigure
	points        []animatedPoint
	elapsed, time float32
	stamp         time.Time
	report        MovieReport
}

func movieVector(v nap.NIFVec3) vec3 { return vec3{v.X, v.Z, -v.Y} }
func lightRGB(v nap.NIFVec3) string {
	return fmt.Sprintf("vec3(%s,%s,%s)", shaderFloat(v.X), shaderFloat(v.Y), shaderFloat(v.Z))
}
func scaleRGB(v nap.NIFVec3, k float32) nap.NIFVec3 {
	return nap.NIFVec3{X: v.X * k, Y: v.Y * k, Z: v.Z * k}
}

func pointLightShader(position nap.NIFVec3, mat *nap.NIFMaterialPropertyRaw, ambient, diffuse string, a [3]float32) string {
	return pointLightShaderTerms(position, lightRGB(mat.Ambient), lightRGB(mat.Diffuse), ambient, diffuse, a)
}

func pointLightShaderTerms(position nap.NIFVec3, materialAmbient, materialDiffuse, ambient, diffuse string, a [3]float32) string {
	return localLightShaderTerms(position, materialAmbient, materialDiffuse, ambient, diffuse, a, "")
}

func localLightShaderTerms(position nap.NIFVec3, materialAmbient, materialDiffuse, ambient, diffuse string, a [3]float32, falloff string) string {
	return fmt.Sprintf("{vec3 delta=%s-pos;float d=length(delta);if(d<=1.8446743e19){float incidence=d>0.0?max(dot(n,delta/d),0.0):0.0;lit+=(%s*%s+%s*%s*incidence)%s/(%s+%s*d+%s*d*d);}}\n", lightRGB(position), materialAmbient, ambient, materialDiffuse, diffuse, falloff, shaderFloat(a[0]), shaderFloat(a[1]), shaderFloat(a[2]))
}
func movieShader(sh nap.RestShape, f nap.MovieMaterial) (string, []animatedPoint) {
	var code, lighting strings.Builder

	code.WriteString("shader_type spatial; render_mode unshaded, cull_front, depth_draw_always, blend_mix; uniform sampler2D albedo_tex:filter_linear_mipmap,repeat_enable; uniform float opacity=1.; varying vec3 lit_color;\n" + spatialDisplayRGB)
	mat := sh.Material
	var animated []animatedPoint
	fmt.Fprintf(&lighting, "void vertex(){vec3 pos=vec3(VERTEX.x,-VERTEX.z,VERTEX.y); vec3 n=CUSTOM0.xyz; vec3 lit=%s;\n", lightRGB(mat.Emissive))
	for i, l := range f.Lights {
		a := l.Source.Attenuation
		ambient, diffuse := lightRGB(scaleRGB(l.Source.Ambient, l.Source.Dimmer)), lightRGB(scaleRGB(l.Source.Diffuse, l.Source.Dimmer))
		if l.Color != nil {
			n := fmt.Sprintf("point_color_%d", i)
			initial := scaleRGB(l.DiffuseAt(0), l.Source.Dimmer)
			fmt.Fprintf(&code, "uniform vec3 %s=%s;\n", n, lightRGB(initial))
			ambient, diffuse = "vec3(0.0)", n
			animated = append(animated, animatedPoint{uniform: n, light: l, previous: initial})
		}
		lighting.WriteString(pointLightShader(l.Position, mat, ambient, diffuse, a))
	}
	lighting.WriteString("lit_color=clamp(lit,vec3(0.0),vec3(1.0));}\n")
	code.WriteString(lighting.String())
	fmt.Fprintf(&code, "void fragment(){vec4 v=texture(albedo_tex,UV);float alpha=v.a*opacity;if(alpha<=%s)discard;ALBEDO=display_rgb(v.rgb*lit_color);ALPHA=alpha;}", shaderFloat(float32(sh.Alpha.Threshold)/255))
	return code.String(), animated
}
func (s *scene) movie(parent nodeRef, scr gfc.Screen, v gfc.ScreenWidget, report *SceneReport) (nodeRef, error) {
	source, e := s.w.cinematicSource(v.Art)
	if e != nil {
		return nil, e
	}
	root := s.add(parent, "Control")
	s.set(root, "set_mouse_filter", 2)
	if source.Rig == nil || v.Rect.Width <= 0 || v.Rect.Height <= 0 {
		report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s/%s: camera or extent pending (%s)", scr.Name, v.Name, source.CameraIssue))
		return root, s.err
	}

	black := s.add(root, "ColorRect")
	s.set(black, "set_mouse_filter", 2)
	s.set(black, "set_color", rgba{0, 0, 0, 1})
	s.set(black, "set_anchors_and_offsets_preset", 15)
	port := s.add(root, "SubViewportContainer")
	s.set(port, "set_mouse_filter", 2)
	s.set(port, "set_stretch", true)
	s.set(port, "set_anchors_and_offsets_preset", 15)
	vp := s.add(port, "SubViewport")
	s.set(vp, "set_use_own_world_3d", true)
	s.set(vp, "set_transparent_background", true)
	s.set(vp, "set_update_mode", 4)
	if s.err == nil {
		s.err = s.w.setSourceDisplayTarget(vp, false)
	}
	if s.err != nil {
		return root, s.err
	}
	displayTarget, e := s.w.borrowSpatialTarget(vp)
	if e != nil {
		return root, e
	}
	rig := source.Rig
	m := &screenMovie{key: movieKey{scr.Handle(), scr.Activation(), v.Allocation()}, source: source, rect: v.Rect, stamp: time.Now(), camera: s.add(vp, "Camera3D"), report: MovieReport{Asset: v.Art, SHA256: source.SHA256, Camera: rig.Camera, Rig: rig.Rig}}
	s.tree.movies = append(s.tree.movies, m)
	if old := s.w.gui; old != nil {
		for _, prev := range old.movies {
			if prev.key == m.key && prev.source == source {
				m.elapsed, m.stamp = prev.elapsed, prev.stamp
				break
			}
		}
	}
	s.set(m.camera, "make_current")
	for _, r := range source.Geometry.Walk.Records {
		if r.Type == "NiParticleSystem" {
			m.report.Particles++
		}
	}
	for i, sh := range source.Shapes {
		if sh.Hidden {
			continue
		}
		f := source.Materials[i]
		if f.Pending != "" {
			report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s/%s NIF #%d %s: %s", scr.Name, v.Name, sh.Object, sh.Name, f.Pending))
			continue
		}
		tex, err := s.w.loadModelMap(v.Art, source.AssetRef, f.Base)
		if err != nil {
			return root, err
		}
		m.meshes.parts = append(m.meshes.parts, spatialPart{points: make([][3]float32, len(sh.Positions)), normalSource: f.Normals})
		part := &m.meshes.parts[len(m.meshes.parts)-1]
		for j, p := range sh.Positions {
			part.points[j] = [3]float32{p.X, p.Z, -p.Y}
		}
		var code string
		var animated []animatedPoint
		var maps []cachedTexture
		if f.Named != nil {
			code, maps, err = s.w.rigidMoviePass(v.Art, source.AssetRef, &sh, f.Named, part, rig.Lens.Frustum[4], rig.Lens.Frustum[5])
			if err != nil {
				return root, err
			}
		} else {
			code, animated = movieShader(sh, f)
		}
		if err = s.w.createSpatialPartUnderTarget(vp, displayTarget, &sh, part, tex, code, 0); err != nil {
			return root, err
		}
		if len(maps) > 0 {
			if err = part.bindRigidMaps(maps); err != nil {
				return root, err
			}
			for _, t := range maps {
				report.Textures = append(report.Textures, t.info)
			}
		}
		for _, pt := range animated {
			pt.material = part.material
			m.points = append(m.points, pt)
		}
		m.report.Shapes++
		m.report.Triangles += len(sh.Data.TriangleIndices) / 3
		report.Textures = append(report.Textures, tex.info)
	}
	if m.report.Particles != 0 {
		report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s/%s: %d authored particle systems require simulation", scr.Name, v.Name, m.report.Particles))
	}
	return root, m.sample(s, true)
}
func (m *screenMovie) sample(s *scene, init bool) error {
	rig := m.source.Rig
	t := max(rig.Start, min(m.elapsed, rig.Stop))
	if !init && t == m.time && len(m.points) == 0 {
		return nil
	}
	if init || t != m.time {
		view, e := rig.View(t, m.rect.Width, m.rect.Height)
		if e != nil {
			return e
		}
		p, f, u := movieVector(view.Origin), movieVector(view.Forward), movieVector(view.Up)
		s.set(m.camera, "look_at_from_position", p, vec3{p.X + f.X, p.Y + f.Y, p.Z + f.Z}, u)
		if init {
			s.set(m.camera, "set_perspective", float64(view.VerticalFOV), float64(view.Near), float64(view.Far))
		}
		m.time = t
	}
	for i := range m.points {
		p := &m.points[i]
		next := scaleRGB(p.light.DiffuseAt(m.elapsed), p.light.Source.Dimmer)
		if init || next != p.previous {
			s.set(p.material, "set_shader_parameter", p.uniform, vec3{next.X, next.Y, next.Z})
			p.previous = next
		}
	}
	return s.err
}
func (w *Window) advanceMovies(now time.Time) error {
	if w.gui == nil {
		return nil
	}
	s := scene{w: w}
	for _, m := range w.gui.movies {
		delta := float32(now.Sub(m.stamp).Seconds())
		if delta < 0 || math.IsInf(float64(delta), 0) {
			return errors.New("invalid movie presentation delta")
		}
		m.stamp = now
		m.elapsed += delta
		if e := m.sample(&s, false); e != nil {
			return e
		}
	}
	return nil
}
