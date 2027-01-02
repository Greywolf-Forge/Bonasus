//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"time"
)

type PortraitMount struct {
	Images    []SceneTexture     `json:",omitempty"`
	Layers    []PortraitLayer    `json:",omitempty"`
	Materials []PortraitMaterial `json:",omitempty"`
	Clips     []PortraitClip     `json:",omitempty"`
	Issues    []string           `json:",omitempty"`
}

type PortraitClip struct {
	KFM            string
	ID             uint16
	Request, Issue string        `json:",omitempty"`
	Absent         bool          `json:",omitempty"`
	Reference      *nap.AssetRef `json:",omitempty"`
}

type PortraitMaterial struct {
	Model, Shape, Shader string
	Maps                 []SceneTexture `json:",omitempty"`
}

type PortraitLayer struct {
	Model, KFM, SHA256, KFMSHA256 string
	Background, Animated          bool
	AbsentIdle                    bool `json:",omitempty"`
	Parts                         int
}

func (w *Window) DrawObservedPortraits(frame *gfc.Frame, previous *DialogTree, out *PortraitMount) (*DialogTree, error) {
	if err := w.check(); err != nil {
		return previous, err
	}
	if out == nil || w.portraitMount != nil {
		return previous, errors.New("portrait observation requires an exclusive output")
	}
	*out = PortraitMount{}
	w.portraitMount = out
	defer func() { w.portraitMount = nil }()
	return w.Draw(frame, previous)
}

func (s *scene) portraitIssue(format string, args ...any) {
	s.w.reportModelIssue(fmt.Sprintf(format, args...))
}

func (w *Window) reportModelIssue(text string) {
	if out := w.portraitMount; out != nil {
		out.Issues = append(out.Issues, text)
	}
	fmt.Fprintln(os.Stderr, text)
}

func (s *scene) portraitSurface(parent nodeRef, box gfc.Rect) nodeRef {
	image := s.add(parent, "TextureRect")
	s.set(image, "set_mouse_filter", 2)
	s.set(image, "set_expand_mode", 1)
	s.set(image, "set_stretch_mode", 0)
	s.place(image, box)
	return image
}

func (s *scene) portraitModel(parent nodeRef, box gfc.Rect, model, backdrop string) (nodeRef, error) {
	return s.renderPortrait(parent, box, model, backdrop, gfc.PortraitMotion{})
}
func (s *scene) renderPortrait(parent nodeRef, box gfc.Rect, model, backdrop string, motion gfc.PortraitMotion) (nodeRef, error) {

	if strings.EqualFold(path.Ext(model), ".dds") {
		image := s.portraitSurface(parent, gfc.Rect{Width: box.Width, Height: box.Height})
		if s.err != nil {
			return nil, s.err
		}
		attached, err := s.attachTexture(image, model)
		if err != nil {
			return nil, err
		}
		if out := s.w.portraitMount; out != nil {
			out.Images = append(out.Images, attached)
		}
		return image, s.err
	}
	if motion.ForegroundKFM != "" {
		if s.tree == nil {
			return nil, errors.New("projected portrait without a GFC owner")
		}
		root := s.add(parent, "Control")
		s.set(root, "set_mouse_filter", 2)
		s.place(root, gfc.Rect{Width: box.Width, Height: box.Height})
		if s.err == nil {
			s.tree.projections = append(s.tree.projections, projectedPortrait{
				root: root, box: box, model: model, backdrop: backdrop, motion: motion,
			})
		}
		return root, s.err
	}
	return s.portraitLayers(parent, box, model, backdrop, motion)
}

func (s *scene) portraitLayers(parent nodeRef, box gfc.Rect, model, backdrop string, motion gfc.PortraitMotion) (nodeRef, error) {
	outer := motion
	projected := motion.ForegroundKFM != ""
	outerModel := model
	if projected {
		outerModel = motion.ForegroundNIF
		outer.PortraitRig = gfc.PortraitRig{KFM: motion.ForegroundKFM}
	}
	src, err := s.w.groundSource(outer.KFM, outerModel)
	if err != nil && outer.KFM != "" && !projected {
		s.portraitIssue("Portrait KFM %s: %v", outer.KFM, err)
		outer = gfc.PortraitMotion{}
		src, err = s.w.groundSource("", model)
	}
	if err != nil {
		if projected {
			return nil, err
		}
		s.portraitIssue("Portrait %s: %v", model, err)
		return nil, nil
	}
	pose, camera, err := portraitPose(src, box, backdrop != "")
	if err != nil {
		if projected {
			return nil, err
		}
		s.portraitIssue("Portrait %s: %v", model, err)
		return nil, nil
	}
	var decal nodeRef
	profile := sourceDisplayLegacy
	if projected {

		decal, err = s.leaderTarget(parent, model, motion)
		if err != nil {
			return nil, fmt.Errorf("nested portrait %s: %w", model, err)
		}

		profile = sourceDisplayMIXProfile
	}
	vp, port := s.privateTargetProfile(parent, box, profile)
	if s.err != nil {
		return nil, s.err
	}
	target, err := s.w.borrowSpatialTarget(vp)
	if err != nil {
		return nil, err
	}

	shown, err := s.portraitActor(vp, target, src, pose, camera, outer, false, decal)
	if err != nil {
		return nil, err
	}
	if !shown {
		return nil, s.w.destroySceneNode(port)
	}
	if backdrop != "" {
		if err = s.portraitBackground(vp, target, backdrop, camera, motion); err != nil {
			return nil, err
		}
	}
	return port, s.err
}

type speakerCamera struct {
	lens *nap.PortraitCamera
	node nodeRef
	last nap.MovieView
}

func portraitPose(src loadedGround, box gfc.Rect, backdrop bool) (*nap.Pose, *speakerCamera, error) {
	lens, err := src.rig.PortraitCamera(box.Width, box.Height, backdrop)
	if err != nil {
		return nil, nil, err
	}
	pose := src.rig.Instance()
	if err := lens.Apply(pose, false); err != nil {
		return nil, nil, err
	}
	return pose, &speakerCamera{lens: lens}, nil
}

func (c *speakerCamera) mount(s *scene, vp nodeRef) error {
	c.node = s.add(vp, "Camera3D")
	if err := c.sync(s); err != nil {
		return err
	}
	view := c.lens.View()
	s.set(c.node, "set_perspective", float64(view.VerticalFOV), float64(view.Near), float64(view.Far))
	s.set(c.node, "make_current")
	return s.err
}

func (c *speakerCamera) sync(s *scene) error {
	view := c.lens.View()
	if view != c.last {
		eye, forward := movieVector(view.Origin), movieVector(view.Forward)
		aim := vec3{eye.X + forward.X, eye.Y + forward.Y, eye.Z + forward.Z}
		s.set(c.node, "look_at_from_position", eye, aim, movieVector(view.Up))
		if s.err == nil {
			c.last = view
		}
	}
	return s.err
}

func (s *scene) portraitBackground(vp nodeRef, target spatialTargetBorrow, path string, camera *speakerCamera, motion gfc.PortraitMotion) error {
	bg, err := s.w.groundSource(path, "")
	if err == nil {
		pose := bg.rig.Instance()
		err = camera.lens.Apply(pose, true)
		if err == nil {

			back := gfc.PortraitMotion{Action: -1, Screen: motion.Screen, Allocation: motion.Allocation}
			if motion.KFM != "" || motion.ForegroundKFM != "" {
				back.KFM = path
			}
			_, err = s.portraitActor(vp, target, bg, pose, camera, back, true, nil)
			return err
		}
	}
	s.portraitIssue("Portrait background %s: %v", path, err)
	return nil
}

func (s *scene) portraitActor(vp nodeRef, target spatialTargetBorrow, src loadedGround, pose *nap.Pose, camera *speakerCamera, motion gfc.PortraitMotion, backdrop bool, decal nodeRef) (bool, error) {
	var actor *speakerPortrait
	var absentIdle bool
	if motion.KFM != "" {
		var err error
		actor, err = s.speakerAnimation(src, motion, camera, backdrop)
		absentIdle = backdrop && errors.Is(err, nap.ErrAbsentAction)
		if err != nil && !absentIdle {
			s.portraitIssue("Portrait animation %s: %v", motion.KFM, err)

			if err := camera.lens.Apply(pose, backdrop); err != nil {
				return false, err
			}
		}
	}
	first := 0
	if backdrop {
		first = -128
	} else if err := camera.mount(s, vp); err != nil {
		return false, err
	}
	var figure spatialFigure
	dst := &figure
	if actor != nil {
		pose = actor.state.pose()
		dst = &actor.meshes
	} else {

		defer figure.release(nil, false)
	}
	if err := s.portraitShapes(dst, vp, target, src, pose, actor, camera.lens.View(), first, decal); err != nil {
		if actor != nil {
			dst.release(nil, false)
		}
		return false, err
	}

	if actor != nil && len(dst.parts) > 0 {
		s.tree.speakers = append(s.tree.speakers, actor)
	}
	if out := s.w.portraitMount; out != nil {
		out.Layers = append(out.Layers, PortraitLayer{Model: src.path, KFM: motion.KFM, SHA256: src.nif.SHA256, KFMSHA256: src.kfm.SHA256,
			Background: backdrop, AbsentIdle: absentIdle, Animated: actor != nil && len(dst.parts) > 0, Parts: len(dst.parts)})
	}
	return len(dst.parts) != 0, s.err
}

func (s *scene) portraitShapes(figure *spatialFigure, vp nodeRef, target spatialTargetBorrow, src loadedGround, pose *nap.Pose, actor *speakerPortrait, view nap.MovieView, first int, decal nodeRef) error {
	draw, err := pose.LeaderPass()
	if err != nil {
		return err
	}
	for ordinal, i := range draw.Shapes {
		sh := &pose.Shapes[i]
		if sh.Hidden || len(sh.Data.TriangleIndices) == 0 {
			continue
		}

		slot, plain := -1, sh.Shader == "" && sh.Texturing == nil && len(sh.TextureFiles) == 0
		var tex cachedTexture
		if !plain {
			if len(sh.TextureFiles) == 0 || sh.Texturing == nil || len(sh.Texturing.Textures) == 0 || len(sh.Data.UVSets) == 0 {
				continue
			}
			if base := sh.Texturing.Textures[0]; !base.Enabled || base.SourceTexture == -1 {
				continue
			}
			var err error
			if tex, err = s.w.loadModelBase(src, sh); err != nil {
				s.portraitIssue("Portrait texture %s: %v", src.path, err)
				continue
			}
			slot = 0
		}
		figure.parts = append(figure.parts, spatialPart{points: make([][3]float32, len(sh.Positions))})
		if actor != nil {
			actor.indices = append(actor.indices, i)
		}
		part := &figure.parts[len(figure.parts)-1]
		flagPositions(part, sh)
		var code string
		var maps []cachedTexture
		if sh.Shader == "TLeaderheadAlphaDecal" {
			code, err = s.leaderDecalPass(sh, draw, ordinal, decal != nil)
			if err != nil {
				return fmt.Errorf("portrait %s %s: %w", src.path, sh.Name, err)
			}
		} else if sh.Shader == "TTorusFur" {
			fx, e := s.w.textures.catalog.EffectLibrary()
			if e != nil {
				return e
			}
			fur, e := draw.Fur(ordinal, s.w.rendererIssuer, fx)
			if e != nil {
				return fmt.Errorf("portrait %s %s: %w", src.path, sh.Name, e)
			}
			part.normalSource = make([][3]float32, len(sh.Positions))
			if e = fur.Directions(part.normalSource); e != nil {
				return e
			}
			code = portraitFurShader(sh, fur)
			if actor != nil {
				if actor.fur == nil {
					actor.fur = make(map[int]*nap.LeaderFur)
				}
				actor.fur[i] = fur
			}
		} else {
			code, maps, err = s.leaderPass(src, sh, part, pose, draw, ordinal, view)
		}
		if err != nil {
			s.portraitIssue("Portrait light %s %s: %v", src.path, sh.Name, err)
		}
		if code == "" {
			if plain {
				figure.parts = figure.parts[:len(figure.parts)-1]
				if actor != nil {
					actor.indices = actor.indices[:len(actor.indices)-1]
				}
				continue
			}
			code = portraitShader(sh)
		}
		if err = s.w.createSpatialPartUnderTarget(vp, target, sh, part, tex, code, slot); err != nil {
			return err
		}
		if err = part.bindRigidMaps(maps); err != nil {
			return err
		}
		if out := s.w.portraitMount; out != nil {
			item := PortraitMaterial{Model: src.path, Shape: sh.Name, Shader: sh.Shader}
			if slot >= 0 {
				info := tex.info
				info.MipCount = tex.mipCount
				item.Maps = append(item.Maps, info)
			}
			for _, m := range maps {
				info := m.info
				info.MipCount = m.mipCount
				item.Maps = append(item.Maps, info)
			}
			out.Materials = append(out.Materials, item)
		}
		if sh.Shader == "TLeaderheadAlphaDecal" {
			if err = s.bindLeaderDecal(part, sh, src.path, decal); err != nil {
				return err
			}
		}
		order := min(ordinal, 126)
		if sh.Alpha != nil && sh.Alpha.Flags&0x2001 == 1 {
			order = 127
		}
		s.set(part.material, "set_render_priority", first+order)
	}
	return s.err
}

func (s *scene) leaderPass(src loadedGround, sh *nap.RestShape, part *spatialPart, pose *nap.Pose, draw *nap.LeaderPass, ordinal int, view nap.MovieView) (string, []cachedTexture, error) {
	index := draw.Shapes[ordinal]
	if sh.Shader == "" {
		light, err := pose.PlainLighting(index)
		if err != nil {
			return "", nil, err
		}
		var maps []cachedTexture
		var reflection cachedTexture
		if r := light.Reflection; r != nil {
			if reflection, err = s.w.loadModelTexture(src.path, r.File); err != nil {
				return "", nil, err
			}
			maps = []cachedTexture{reflection}
		}
		code, err := plainPass(sh, light, reflection)
		if err != nil {
			return "", nil, err
		}

		if len(light.Lights) > 0 || light.Reflection != nil {
			normal := make([][3]float32, len(sh.Positions))
			if err = pose.LeaderBasis(index, normal, nil, nil); err != nil {
				return "", nil, err
			}
			part.normalSource = normal
		}
		if sh.Raster.Vertex.Vertex != 0 {
			part.colors = make([][4]byte, len(sh.Data.VertexColors))
			for i, c := range sh.Data.VertexColors {
				part.colors[i] = packedCityColor(c)
			}
		}
		return code, maps, nil
	}
	material, err := draw.Material(ordinal)
	if material == nil || err != nil {
		return "", nil, err
	}
	code, maps, err := s.w.rigidMoviePass(src.path, src.nif, sh, material, part, view.Near, view.Far)

	if err == nil {
		err = pose.LeaderBasis(index, part.normalSource, part.tangentSource, part.binormalSource)
	}
	if err != nil {
		part.normalSource, part.tangentSource, part.binormalSource = nil, nil, nil
		return "", nil, err
	}
	return code, maps, draw.Bound()
}

func portraitShader(sh *nap.RestShape) string {
	mode, cut, output := "", "", ""
	if sourceDisplayOrdinaryOneOneCandidate(sh) {

		mode = ",blend_add,depth_draw_never"
		cut = spatialAlphaCut(sh.Alpha)
		output = "ALPHA=1.;"
	} else if sh.Alpha != nil && sh.Alpha.Flags&0x201 != 0 {
		cut = "if(alpha<0.45){discard;}"
	}
	return "shader_type spatial;render_mode unshaded,cull_disabled" + mode + ";uniform sampler2D albedo_tex:filter_linear_mipmap,repeat_enable;" + spatialDisplayRGB + "void fragment(){vec4 v=texture(albedo_tex,UV);float alpha=v.a;" + cut + "ALBEDO=display_rgb(v.rgb);" + output + "}"
}

type speakerPortrait struct {
	mount    *tabMount
	camera   *speakerCamera
	backdrop bool
	motion   gfc.PortraitMotion
	state    *speakerState
	meshes   spatialFigure
	indices  []int
	fur      map[int]*nap.LeaderFur
}

type speakerState struct {
	idle    *nap.Clip
	single  *nap.Playback
	action  *nap.KFMPlayback
	stamp   time.Time
	elapsed float32
}

func (p *speakerState) pose() *nap.Pose {
	if p.action != nil {
		return p.action.Mesh()
	}
	return p.single.Mesh
}

func (p *speakerState) tick(now time.Time) {
	if !p.stamp.IsZero() {
		p.elapsed += presentation.LeaderFrameSeconds(float32(now.Sub(p.stamp).Seconds()))
	}
	p.stamp = now
}

func (s *scene) portraitClip(src loadedGround, name string, id uint16) clipResult {
	c := s.w.groundClip(name, src, id)
	if out := s.w.portraitMount; out != nil {
		item := PortraitClip{KFM: name, ID: id, Issue: c.issue, Absent: c.absent}
		if c.kf != nil {
			ref := *c.kf
			item.Reference = &ref
		}
		if manager := src.actions.manager; manager != nil {
			if seq, err := manager.Action(id); err == nil {
				item.Request = nap.RelativeResource(name, seq.File)
			}
		}
		out.Clips = append(out.Clips, item)
	}
	return c
}

func (s *scene) speakerAnimation(src loadedGround, m gfc.PortraitMotion, camera *speakerCamera, backdrop bool) (*speakerPortrait, error) {
	first := !src.actions.read
	manager, err := s.w.groundActions(m.KFM, src)
	if err != nil {
		return nil, err
	}
	id := m.Idle
	if _, e := manager.Action(1000); e == nil {
		id = m.FamilyIdle
	} else if !errors.Is(e, nap.ErrAbsentAction) {
		return nil, e
	}
	idle := s.portraitClip(src, m.KFM, id)
	if idle.err != nil {
		return nil, idle.err
	}
	p := &speakerPortrait{camera: camera, backdrop: backdrop, motion: m}
	if s.previous != nil {
		for _, prev := range s.previous.speakers {
			if prev.motion == m && prev.backdrop == backdrop && prev.state != nil && prev.state.idle == idle.clip {
				p.state = prev.state
				break
			}
		}
	}
	if p.state == nil {
		p.state = &speakerState{idle: idle.clip}
		if m.Action != -1 && uint16(m.Action) != id {
			if _, e := manager.Action(uint16(m.Action)); e == nil {
				p.state.action, err = manager.PlayAction(uint16(m.Action), id, func(id uint16) (*nap.Clip, error) {
					clip := s.portraitClip(src, m.KFM, id)
					return clip.clip, clip.err
				})
				if err != nil {
					return nil, err
				}
			} else if !errors.Is(e, nap.ErrAbsentAction) {
				return nil, e
			}
		}
		if p.state.action == nil {
			p.state.single = idle.clip.Instance()
		}
	}
	if e := p.sample(); e != nil {
		return nil, e
	}
	if first {
		s.w.textures.warmSpeaker(m.KFM, manager)
	}
	return p, nil
}

func (p *speakerPortrait) sample() error {
	if p.state.action != nil {
		return p.camera.lens.AtKFM(p.state.action, float64(p.state.elapsed), p.backdrop)
	}
	return p.camera.lens.At(p.state.single, float64(p.state.elapsed), p.backdrop)
}

func (p *speakerPortrait) advance(s *scene, now time.Time) error {
	p.state.tick(now)
	if err := p.sample(); err != nil {
		return err
	}
	if !p.backdrop {
		if err := p.camera.sync(s); err != nil {
			return err
		}
	}
	pose := p.state.pose()
	for j, i := range p.indices {
		part := &p.meshes.parts[j]
		shape := &pose.Shapes[i]
		if part.mesh == nil || part.resident != nil || len(part.points) != len(shape.Positions) {
			return errors.New("speaker lost mutable geometry")
		}
		flagPositions(part, shape)
		if part.mapping != nil {
			if err := updateSpatialUV(s, part, shape, part.mapping.slot); err != nil {
				return err
			}
		}
		if part.normalSource != nil {
			if fur := p.fur[i]; fur != nil {
				if err := fur.Directions(part.normalSource); err != nil {
					return err
				}
			} else if err := pose.LeaderBasis(i, part.normalSource, part.tangentSource, part.binormalSource); err != nil {
				return err
			}
			slot := 0
			if shape.Texturing == nil {
				slot = -1
			}
			if err := uploadSpatialDeformed(part, shape, slot); err != nil {
				return err
			}
			continue
		}
		if err := uploadPortraitPositions(part); err != nil {
			return err
		}
	}
	return nil
}
