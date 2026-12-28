//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
#include "unit_mesh.h"
*/
import "C"

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"errors"
	"fmt"
	"math"
	"time"
	"unsafe"
)

type screenFlag struct {
	view       actorView
	root       nodeRef
	key        movieKey
	appearance gfc.FlagAppearance
	rect       gfc.Rect
	report     FlagReport
	meshes     spatialFigure
	playback   *nap.Playback
	elapsed    float32
	stamp      time.Time
}

func (w *Window) playerColorTexture(id int32, rgba [4]float32) (cachedTexture, error) {
	key := fmt.Sprintf("\x00player-color/%d", id)
	if tex, ok := w.textures.byPath[key]; ok {
		return tex, nil
	}
	var pixel [4]byte
	for i, v := range rgba {
		n, f := math.Modf(float64(v * 255))
		if math.Abs(f) > .5 {
			n += math.Copysign(1, f)
		}
		if math.IsNaN(n) || n < math.MinInt32 || n > math.MaxInt32 {
			return cachedTexture{}, errors.New("player color exceeds SDK integer representation")
		}
		pixel[i] = byte(int32(n))
	}
	var data [16 * 16 * 4]byte
	for i := 0; i < len(data); i += 4 {
		copy(data[i:], pixel[:])
	}
	var failure C.x5_win_error
	ref := C.x5_texture_dds(w.native, (*C.uint8_t)(unsafe.Pointer(&data[0])), C.size_t(len(data)), 16, 16, 5, 0, &failure)
	if ref == nil {
		return cachedTexture{}, errors.New(C.GoString(&failure.text[0]))
	}
	t := cachedTexture{ref: ref}
	w.textures.byPath[key] = t
	return t, nil
}

func flagShader(sh *nap.RestShape, decal cachedTexture) (string, error) {
	if sh.Texturing == nil || len(sh.Texturing.Textures) == 0 || sh.Material == nil || sh.Alpha == nil {
		return "", errors.New("flag mesh lacks material, alpha or sampler")
	}
	cloth := sh.Shader == "TFlagShader_2TPP"
	if sh.Shader != "" && !cloth {
		return "", fmt.Errorf("unsupported flag shader %q", sh.Shader)
	}
	if cloth && len(sh.Texturing.Textures) < 8 {
		return "", errors.New("flag shader lacks runtime texture slots")
	}
	for i, d := range sh.Texturing.Textures {
		needed := i == 0 || cloth && (i == 2 || i == 6 || i == 7)
		if d.Enabled != needed || needed && (d.UVSet != 0 || d.Filter != 2 || i != 0 && d.HasTransform || len(sh.TextureFiles) <= i || sh.TextureFiles[i] == "") {
			return "", fmt.Errorf("unsupported flag texture descriptor at %d", i)
		}
	}
	if len(sh.Data.UVSets) == 0 {
		return "", errors.New("flag mesh has no UV stream")
	}
	if sh.Texturing.ApplyMode != 2 || len(sh.Texturing.ShaderTextures) != 0 || sh.Material.Alpha != 1 {
		return "", errors.New("unsupported flag material state")
	}
	if !cloth && sh.Material.Emissive != (nap.NIFVec3{X: 1, Y: 1, Z: 1}) {
		return "", errors.New("ordinary flag surface needs non-emissive lighting")
	}
	uv, transform, e := spatialTextureUV(sh.Texturing.Textures[0])
	if e != nil {
		return "", e
	}
	cut := spatialAlphaCut(sh.Alpha)
	mode, blend, e := spatialBlend(sh.Alpha)
	if e != nil {
		return "", e
	}
	if blend == "" {
		blend = "ALPHA=1.;"
	}
	code := "shader_type spatial; render_mode unshaded,cull_front,depth_draw_always," + mode + ";uniform sampler2D albedo_tex:filter_linear_mipmap," + spatialSamplerWrap(sh.Texturing.Textures[0].Clamp) + ";\n"
	code += spatialDisplayRGB + transform
	if mode == "blend_mix" {

		blend += "ALBEDO=display_rgb(ALBEDO);"
	}
	if !cloth {
		return code + "uniform float opacity=1.0; void fragment(){vec4 base=texture(albedo_tex," + uv + ");float alpha=base.a*opacity;" + cut + "ALBEDO=base.rgb;" + blend + "}", nil
	}
	code += "const bool x5_ui_decal=true;uniform sampler2D flag_icon:filter_linear_mipmap,repeat_disable;uniform sampler2D flag_front:filter_linear,repeat_enable;uniform sampler2D flag_back:filter_linear,repeat_disable;\nvoid fragment(){vec4 icon=texture(flag_icon,UV);vec3 front=texture(flag_front,UV).rgb;vec3 back=texture(flag_back,UV).rgb;vec4 base=texture(albedo_tex," + uv + ");float alpha=base.a;" + cut + "ALBEDO=base.rgb*mix(icon.rgb*front,back,icon.a);" + blend + "}"
	return spatialMips(code, decal, 2, "flag_icon", "flag_icon", "repeat_disable"), nil
}

func (s *scene) playerFlag(parent nodeRef, scr gfc.Screen, v gfc.ScreenWidget, report *SceneReport) (nodeRef, error) {
	if v.Flag == nil || v.Rect.Width <= 0 || v.Rect.Height <= 0 {
		return nil, errors.New("flag widget without a player source and positive dimensions")
	}
	a := *v.Flag
	root := s.add(parent, "Control")
	s.set(root, "set_mouse_filter", 2)
	if s.w.textures.catalog == nil {
		return root, errors.New("flag without active VFS")
	}
	source, e := s.w.groundSource(a.KFM, "")
	if e != nil {
		return root, e
	}
	clip := s.w.groundClip(a.KFM, source, 0)
	if clip.clip == nil {
		return root, fmt.Errorf("flag idle: %s", clip.issue)
	}
	key := movieKey{scr.Handle(), scr.Activation(), v.Allocation()}
	if old := s.previous; old != nil && s.tree.frame.SameOwner(old.frame) {
		for _, prev := range old.flags {
			if prev.key == key && prev.appearance == a && prev.rect == v.Rect && prev.view.clip == clip.clip {
				f := *prev
				f.root = root
				f.meshes = spatialFigure{}
				s.tree.flags = append(s.tree.flags, &f)
				s.transferActor(prev.view, prev.root, root, &prev.meshes, &f.meshes, report)
				return root, s.err
			}
		}
	}
	textureStart, pendingStart := len(report.Textures), len(report.PendingGraphics)
	f := &screenFlag{root: root, key: key, appearance: a, rect: v.Rect, playback: clip.clip.Instance(), stamp: time.Now(), view: actorView{clip: clip.clip}}
	s.tree.flags = append(s.tree.flags, f)
	f.report = FlagReport{Player: a.Player, Era: a.Era, KFM: a.KFM, NIF: source.path, KF: clip.kf.Source.Path, Decal: a.Decal}

	width := (int64(v.Rect.Width) + 1) &^ 1
	aspect := float64(width) / float64(v.Rect.Height)
	half := float32(math.Sin(math.Atan(1/aspect)) * math.Tan(math.Pi/8))
	eye := nap.NIFVec3{Y: -85 / half, Z: 85}
	target, up := nap.NIFVec3{Z: 85}, nap.NIFVec3{Z: 1}
	rotation, e := nap.CameraRotation(eye, target, up)
	if e != nil {
		return root, e
	}
	f.playback.Mesh.Viewpoint, f.playback.Mesh.CameraBasis = &eye, &rotation
	if e = f.playback.At(float64(f.elapsed)); e != nil {
		return root, e
	}
	vp, container := s.privateTargetNodes(root, v.Rect)
	if s.err != nil {
		return root, s.err
	}
	displayTarget, e := s.w.borrowSpatialTarget(vp)
	if e != nil {
		return root, e
	}
	f.view.container = container
	cam := s.add(vp, "Camera3D")
	s.set(cam, "look_at_from_position", movieVector(eye), movieVector(target), movieVector(up))
	s.set(cam, "set_perspective", 2*math.Atan(float64(half))*180/math.Pi, 20., 1000.)
	s.set(cam, "make_current")
	shapes := f.playback.Mesh.Shapes
	f.meshes.parts = make([]spatialPart, len(shapes))
	for i := range shapes {
		sh := &shapes[i]
		if sh.Hidden {
			continue
		}
		textures, e := s.w.flagPart(vp, displayTarget, source.path, a, sh, &f.meshes.parts[i])
		if errors.Is(e, errSpatialBlend) {
			f.report.Unavailable = append(f.report.Unavailable, fmt.Sprintf("%s/%s: %v", source.path, sh.Name, e))
			continue
		}
		if e != nil {
			return root, e
		}
		report.Textures = append(report.Textures, textures...)
		f.report.Shapes++
		f.report.Triangles += len(sh.Data.TriangleIndices) / 3
	}
	if !a.GraphicsKnown {
		report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s/%s: flag animation needs an active graphics profile", scr.Name, v.Name))
	}
	f.view.remember(report, textureStart, pendingStart)
	return root, s.err
}
func flagPositions(part *spatialPart, sh *nap.RestShape) {
	for i, v := range sh.Positions {
		part.points[i] = [3]float32{v.X, v.Z, -v.Y}
	}
}
func (w *Window) advanceFlags(now time.Time) error {
	if w.gui == nil {
		return nil
	}
	for _, f := range w.gui.flags {
		if !f.appearance.GraphicsKnown || f.elapsed > 0 && f.appearance.GraphicsLevel > 0 {
			continue
		}
		delta := float32(now.Sub(f.stamp).Seconds())
		f.stamp = now
		f.elapsed += delta
		if e := f.playback.At(float64(f.elapsed)); e != nil {
			return e
		}
		s := scene{w: w}
		for i, sh := range f.playback.Mesh.Shapes {
			p := &f.meshes.parts[i]
			if p.mesh == nil {
				continue
			}
			if p.mapping != nil {
				if e := updateSpatialUV(&s, p, &sh, p.mapping.slot); e != nil {
					return e
				}
			}
			if sh.Bones == 0 && !f.playback.Mesh.RequiresCamera() {
				continue
			}
			flagPositions(p, &sh)
			if err := uploadPortraitPositions(p); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *Window) flagPart(vp nodeRef, displayTarget spatialTargetBorrow, model string, a gfc.FlagAppearance, sh *nap.RestShape, part *spatialPart) ([]SceneTexture, error) {
	var textures []SceneTexture
	var e error
	var decal cachedTexture
	if sh.Shader == "TFlagShader_2TPP" {
		digest, err := w.textures.catalog.EffectLibrarySHA()
		if err != nil {
			return nil, err
		}
		if digest != "8a7c8ff42fbb140502b07a7202340f01f18351613566dede60df0efabd0f101e" {
			return nil, fmt.Errorf("unqualified flag FXO %s", digest)
		}
		if decal, e = w.loadSourceTexture(a.Decal); e != nil {
			return nil, e
		}
	}
	code, e := flagShader(sh, decal)
	if e != nil {
		return nil, e
	}
	tex, e := w.loadModelTexture(model, sh.TextureFiles[0])
	if e != nil {
		return nil, e
	}
	part.points = make([][3]float32, len(sh.Positions))
	flagPositions(part, sh)
	if e = w.createSpatialPartUnderTarget(vp, displayTarget, sh, part, tex, code, 0); e != nil {
		return nil, e
	}
	if decal.ref != nil {
		front, e := w.playerColorTexture(a.PrimaryColor, a.Primary)
		if e != nil {
			return nil, e
		}
		back, e := w.playerColorTexture(a.SecondaryColor, a.Secondary)
		if e != nil {
			return nil, e
		}
		for _, t := range []struct {
			name string
			tex  cachedTexture
		}{{"flag_icon", decal}, {"flag_front", front}, {"flag_back", back}} {
			if e = bindSpatialTexture(part, t.name, t.tex); e != nil {
				return nil, e
			}
		}
		textures = append(textures, decal.info)
	}
	textures = append(textures, tex.info)
	return textures, nil
}

func uploadPortraitPositions(p *spatialPart) error {
	var fail C.x5_win_error
	if C.x5_unit_mesh_update(p.mesh, (*C.float)(unsafe.Pointer(unsafe.SliceData(p.points))), C.size_t(len(p.points)), &fail) == 0 {
		return errors.New(C.GoString(&fail.text[0]))
	}
	return nil
}
