//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"errors"
	"fmt"
	"math"
	"path"
	"strings"
	"time"
)

type screenPortrait struct {
	viewport, actor nodeRef
	displayTarget   spatialTargetBorrow

	view     actorView
	root     nodeRef
	name     string
	key      movieKey
	source   gfc.UnitPortrait
	rect     gfc.Rect
	scale    float32
	light    nap.StaticLightRig
	meshes   spatialFigure
	playback *nap.Playback
	slots    []int
	report   PortraitReport
	stamp    time.Time
	elapsed  float64
}

func (s *scene) privateTarget(root nodeRef, rect gfc.Rect) nodeRef {
	vp, _ := s.privateTargetNodes(root, rect)
	return vp
}

func (s *scene) privateTargetNodes(root nodeRef, rect gfc.Rect) (nodeRef, nodeRef) {
	return s.privateTargetProfile(root, rect, sourceDisplayLegacy)
}

func (s *scene) privateTargetProfile(root nodeRef, rect gfc.Rect, profile sourceDisplayTargetProfile) (nodeRef, nodeRef) {
	width := (int64(rect.Width) + 1) &^ 1
	port := s.add(root, "SubViewportContainer")
	s.compositeViewport(port)
	s.set(port, "set_mouse_filter", 2)
	s.set(port, "set_stretch", true)
	s.set(port, "set_size", vec2{float32(width), float32(rect.Height)})
	s.set(port, "set_scale", vec2{float32(rect.Width) / float32(width), 1})
	vp := s.add(port, "SubViewport")
	s.setupPortraitViewport(vp, profile)
	return vp, port
}

func (s *scene) setupPortraitViewport(vp nodeRef, profile sourceDisplayTargetProfile) {
	s.set(vp, "set_use_own_world_3d", true)
	s.set(vp, "set_transparent_background", true)
	s.set(vp, "set_update_mode", 4)
	if s.err == nil {
		_, s.err = s.w.configureSourceDisplayTarget(vp, profile)
	}
}

func portraitCamera(mode int32, width, height int32) (eye, target, up nap.NIFVec3, fov float64) {
	presets := [...][3]float32{{30, 0, 28}, {-30, 30, 28}, {-20, 15, 10}}
	v := presets[mode]
	return privateCamera(v, mode, width, height)
}

func privateCamera(v [3]float32, mode, width, height int32) (eye, target, up nap.NIFVec3, fov float64) {
	aspect := float32((int64(width)+1)&^1) / float32(height)
	half := float32(math.Sin(math.Atan(1/float64(aspect))) * math.Tan(math.Pi/8))
	dist := min(500, max(float32(60), float32(70/(2*float64(half)))))
	if mode == 2 || mode == 3 {
		dist = max(75, dist)
	}
	a, b := float32(float64(v[0])*math.Pi/180), float32(float64(v[1])*math.Pi/180)
	sa, ca := float32(math.Sin(float64(a))), float32(math.Cos(float64(a)))
	sb, cb := float32(math.Sin(float64(b))), float32(math.Cos(float64(b)))
	target.Z = v[2]
	eye = nap.NIFVec3{X: -dist * (sa * cb), Y: -dist * (ca * cb), Z: v[2] + dist*sb}
	up = nap.NIFVec3{X: sa * sb, Y: ca * sb, Z: cb}
	return eye, target, up, 2 * math.Atan(float64(half)) * 180 / math.Pi
}

func (s *scene) unitPortrait(parent nodeRef, scr gfc.Screen, v gfc.ScreenWidget, report *SceneReport) (nodeRef, error) {
	root := s.add(parent, "Control")
	s.set(root, "set_mouse_filter", 2)
	if v.Portrait == nil || v.Rect.Width <= 0 || v.Rect.Height <= 0 {
		return root, errors.New("unit portrait lacks SDK source or dimensions")
	}
	a := *v.Portrait
	pending := func(reason string) (nodeRef, error) {
		report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s/%s unit %d:%d: %s", scr.Name, v.Name, a.Owner, a.ID, reason))
		return root, s.err
	}
	if file := v.MissingUnitArt(); file != "" {
		label := s.add(root, "Label")
		s.set(label, "set_text", v.Portrait.Invocation.MissingCaption()+"\n"+path.Base(strings.ReplaceAll(file, "\\", "/")))
		s.set(label, "set_mouse_filter", 2)
		s.set(label, "set_clip_text", true)
		s.set(label, "set_vertical_alignment", 1)
		s.set(label, "set_horizontal_alignment", 1)
		s.place(label, gfc.Rect{Width: v.Rect.Width, Height: v.Rect.Height})
		return pending("missing model " + file)
	}
	if v.ModelBackground {
		return pending("interactive background mode")
	}
	if a.Mode < 0 || a.Mode > 2 {
		return pending(fmt.Sprintf("unknown private actor mode %d", a.Mode))
	}
	if s.w.textures.catalog == nil {
		return root, errors.New("unit portrait lacks active VFS")
	}
	scale := float32(math.Abs(float64(a.Scale) * float64(a.InterfaceScale) * float64(v.ModelParams[2])))
	if math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) || scale == 0 {
		return pending("zero or nonfinite actor scale")
	}
	if a.KFM == "" || strings.EqualFold(a.KFM, "None") {
		return pending("static actor without KFM")
	}

	model := a.ShaderNIF
	if model == "" {
		model = a.NIF
	}
	src, e := s.w.groundSource(a.KFM, model)
	if e != nil {
		return pending(e.Error())
	}
	clip := s.w.groundClip(a.KFM, src, 1000)
	if clip.clip == nil {
		return pending(clip.issue)
	}
	var previousTarget *screenPortrait
	key := movieKey{scr.Handle(), scr.Activation(), v.Allocation()}
	if old := s.previous; old != nil && s.tree.frame.SameOwner(old.frame) {
		for _, prev := range old.portraits {
			if prev.key.screen != key.screen || prev.key.activation != key.activation || prev.source != a || prev.rect != v.Rect || prev.scale != scale || prev.view.clip != clip.clip {
				continue
			}
			if prev.key == key {
				f := *prev
				f.root = root
				f.meshes = spatialFigure{}
				s.tree.portraits = append(s.tree.portraits, &f)
				s.transferActor(prev.view, prev.root, root, &prev.meshes, &f.meshes, report)
				return root, s.err
			}
			if v.Name != "" && prev.name == v.Name {
				previousTarget = prev
			}
		}
	}
	textureStart, pendingStart := len(report.Textures), len(report.PendingGraphics)
	var light nap.StaticLightRig
	if previousTarget != nil {
		light = previousTarget.light
	} else {
		light, e = nap.StaticLights(s.w.textures.catalog, a.Light)
		if e != nil {
			return pending(e.Error())
		}
		if !light.Enabled {
			return pending("unit light disabled")
		}
	}
	f := &screenPortrait{root: root, name: v.Name, key: key, source: a, rect: v.Rect, scale: scale, playback: clip.clip.Instance(), light: light, stamp: time.Now(), view: actorView{clip: clip.clip}}
	f.report = PortraitReport{TypeOnly: a.TypeOnly, Owner: a.Owner, ID: a.ID, UnitType: a.UnitType, Mode: a.Mode, NIF: src.path, KFM: a.KFM, KF: clip.kf.Source.Path, Light: light.Source.Path}
	eye, target, up, fov := portraitCamera(a.Mode, v.Rect.Width, v.Rect.Height)
	altitude := float32(.1)
	if a.Mode == 1 {
		altitude = 28
	}
	localEye := nap.NIFVec3{X: eye.X / scale, Y: eye.Y / scale, Z: (eye.Z - altitude) / scale}
	f.playback.Mesh.Viewpoint = &localEye
	if f.playback.Mesh.RequiresCamera() {
		rotation, e := nap.CameraRotation(eye, target, up)
		if e != nil {
			return pending(e.Error())
		}
		f.playback.Mesh.CameraBasis = &rotation
	}
	f.playback.Mesh.EnableRigidNormals(scale)
	if e = f.playback.At(f.elapsed); e != nil {
		return pending(e.Error())
	}
	if old := previousTarget; old != nil {

		f.actor = s.add(root, "Node3D")
		f.viewport, f.view.container = old.viewport, old.view.container
		f.displayTarget = old.displayTarget
		s.tree.transfers = append(s.tree.transfers,
			subtreeTransfer{container: old.actor, from: old.viewport, to: old.root, kind: transferActorNode},
			subtreeTransfer{container: old.view.container, from: old.root, to: root, kind: transferPortraitTarget},
			subtreeTransfer{container: f.actor, from: root, to: f.viewport, kind: transferActorNode})
	} else {
		f.viewport, f.view.container = s.privateTargetNodes(root, v.Rect)
		if s.err != nil {
			return root, s.err
		}
		f.displayTarget, e = s.w.borrowSpatialTarget(f.viewport)
		if e != nil {
			return root, e
		}
		camera := s.add(f.viewport, "Camera3D")
		s.set(camera, "look_at_from_position", movieVector(eye), movieVector(target), movieVector(up))
		s.set(camera, "set_perspective", fov, 5., 5000.)
		s.set(camera, "make_current")
		f.actor = s.add(f.viewport, "Node3D")
	}
	actor := f.actor
	s.set(actor, "set_scale", vec3{scale, scale, scale})
	s.set(actor, "set_position", vec3{0, altitude, 0})
	shapes := f.playback.Mesh.Shapes
	s.tree.portraits = append(s.tree.portraits, f)
	f.meshes.parts = make([]spatialPart, len(shapes))
	f.slots = make([]int, len(shapes))
	for i := range shapes {
		sh := &shapes[i]
		code, slot, e := f.shader(sh)
		if e != nil {
			_, _ = pending(fmt.Sprintf("%s %s: %s", src.path, sh.Name, e))
			continue
		}
		if sh.Shader != "" {
			hash, err := s.w.textures.catalog.EffectLibrarySHA()
			if err != nil {
				return root, err
			}
			if hash != "8a7c8ff42fbb140502b07a7202340f01f18351613566dede60df0efabd0f101e" {
				_, _ = pending("unqualified unit FXO " + hash)
				continue
			}
		}
		tex, e := s.w.loadModelTexture(src.path, sh.TextureFiles[slot])
		if e != nil {
			_, _ = pending(e.Error())
			continue
		}
		p := &f.meshes.parts[i]
		p.points = make([][3]float32, len(sh.Positions))
		p.auxUV = make([][2]float32, len(sh.Positions))
		f.slots[i] = slot
		f.pose(p, sh)
		if e = s.w.createSpatialPartUnderTarget(actor, f.displayTarget, sh, p, tex, code, slot); e != nil {
			return root, e
		}
		f.report.Shapes++
		f.report.Triangles += len(sh.Data.TriangleIndices) / 3
		report.Textures = append(report.Textures, tex.info)
	}
	f.view.remember(report, textureStart, pendingStart)
	return root, s.err
}

func (f *screenPortrait) shader(sh *nap.RestShape) (string, int, error) {
	if sh.SkinIssue != "" {
		return "", 0, errors.New(sh.SkinIssue)
	}
	if sh.Material == nil || sh.Texturing == nil || len(sh.TextureFiles) == 0 || sh.TextureFiles[0] == "" || len(sh.Data.UVSets) == 0 || len(sh.Normals) != len(sh.Positions) {
		return "", 0, errors.New("material, sampler or lit normal stream missing")
	}
	if len(sh.Texturing.ShaderTextures) != 0 {
		return "", 0, errors.New("extra shader sampler")
	}
	if sh.Shader != "" && sh.Shader != "TCiv4Skinning" && sh.Shader != "TCiv4SkinningNoTeamColor" {
		return "", 0, fmt.Errorf("unit effect %q", sh.Shader)
	}
	team := sh.Shader == "TCiv4Skinning"
	slot := 0
	if sh.Shader == "" && strings.EqualFold(path.Base(strings.ReplaceAll(sh.TextureFiles[0], "\\", "/")), "TeamColor.bmp") {
		slot = 6
		team = true
	}
	if len(sh.TextureFiles) <= slot || sh.TextureFiles[slot] == "" {
		return "", 0, errors.New("actor decal absent")
	}
	for i, t := range sh.Texturing.Textures {
		if !t.Enabled {
			continue
		}
		if (i != 0 && i != slot) || t.Filter != 2 || t.Clamp != 3 || t.HasTransform || int(t.UVSet) >= len(sh.Data.UVSets) {
			return "", 0, fmt.Errorf("unsupported actor sampler %d (%+v)", i, t)
		}
	}
	if sh.Alpha == nil {
		return "", 0, errors.New("private actor raster needs default alpha state")
	}
	cut := spatialAlphaCut(sh.Alpha)
	mode, blend, err := spatialBlend(sh.Alpha)
	if err != nil {
		return "", 0, err
	}
	vec := func(v [3]float32, k float32) string {
		return fmt.Sprintf("vec3(%s,%s,%s)", shaderFloat(v[0]*k), shaderFloat(v[1]*k), shaderFloat(v[2]*k))
	}
	rgb, alpha := "v.rgb", "v.a*opacity"
	if team {
		rgb = "mix(" + vec([3]float32(f.source.Primary[:3]), 1) + ",v.rgb,v.a)"
		alpha = "opacity"
	}
	lit := "(UV2.x*" + vec(f.light.Diffuse, f.light.Dimmer) + "+" + vec(f.light.Ambient, f.light.Dimmer) + ")"
	code := "shader_type spatial;render_mode unshaded,cull_front," + mode + ",depth_draw_always;uniform sampler2D albedo_tex:filter_linear_mipmap,repeat_enable;uniform float opacity=1.;" + blendProgram(mode) + "void fragment(){vec4 v=texture(albedo_tex,UV);float alpha=" + alpha + ";" + cut + "ALBEDO=" + rgb + "*" + lit + ";" + blend + "}"
	return code, slot, nil
}

func (f *screenPortrait) pose(p *spatialPart, sh *nap.RestShape) {
	flagPositions(p, sh)
	d := f.light.Direction
	for i, n := range sh.Normals {
		p.auxUV[i][0] = min(1, max(0, -(n.X*d[0]+n.Y*d[1]+n.Z*d[2])))
	}
}
func (w *Window) advancePortraits(now time.Time) error {
	if w.gui == nil {
		return nil
	}
	s := scene{w: w}
	for _, p := range w.gui.speakers {
		if err := p.advance(&s, now); err != nil {
			return err
		}
	}
	for _, f := range w.gui.portraits {
		f.elapsed += now.Sub(f.stamp).Seconds()
		f.stamp = now
		if e := f.playback.At(f.elapsed); e != nil {
			return e
		}
		for i := range f.meshes.parts {
			p := &f.meshes.parts[i]
			if p.mesh == nil {
				continue
			}
			sh := &f.playback.Mesh.Shapes[i]
			if p.visible == sh.Hidden {
				p.visible = !sh.Hidden
				s.set(p.node, "set_visible", p.visible)
			}
			if !p.visible {
				continue
			}
			if sh.Material.Alpha != p.alpha {
				p.alpha = sh.Material.Alpha
				s.set(p.material, "set_shader_parameter", "opacity", float64(p.alpha))
			}
			f.pose(p, sh)
			if err := uploadSpatialDeformed(p, sh, f.slots[i]); err != nil {
				return err
			}
		}
	}
	return s.err
}
