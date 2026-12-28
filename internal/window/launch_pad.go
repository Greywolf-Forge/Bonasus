//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
)

type launchPad struct {
	pose  *nap.SpaceShipPose
	parts []nap.SpaceShipPart
	draws []shipDraw
}

type shipDraw struct {
	shape, slot int
}

func (s *scene) launchPad(parent nodeRef, scr gfc.Screen, report *SceneReport) error {
	ship := scr.Ship
	rect := gfc.Rect{Width: scr.Rect.Width, Height: scr.Rect.Height}
	if rect.Width <= 0 || rect.Height <= 0 {
		return errors.New("empty spaceship screen")
	}
	root := s.add(parent, "Control")
	s.set(root, "set_mouse_filter", 2)
	s.place(root, rect)
	key := movieKey{screen: scr.Handle(), activation: scr.Activation()}
	if old := s.previous; old != nil && s.tree.frame.SameOwner(old.frame) {
		for _, prev := range old.models {
			if prev.key != key || prev.launch == nil || prev.rect != rect || prev.art != ship.File || prev.view.container == nil {
				continue
			}
			m := *prev
			m.root, m.figures = root, spatialFigure{}
			s.tree.models = append(s.tree.models, &m)
			s.transferActor(prev.view, prev.root, root, &prev.figures, &m.figures, report)
			return s.err
		}
	}
	src, err := s.w.groundSource(ship.File, "")
	if err != nil {
		return err
	}
	if ship.Pose.Source != src.nif.SHA256 {
		return errors.New("spaceship actor and viewport disagree on model origin")
	}
	parts, err := src.rig.SpaceShipParts(ship.Pose)
	if err != nil {
		return err
	}
	m := &privateModel{key: key, root: root, art: ship.File, rect: rect, launch: &launchPad{parts: parts}}
	s.tree.models = append(s.tree.models, m)
	textures, pending := len(report.Textures), len(report.PendingGraphics)
	defer func() { m.view.remember(report, textures, pending) }()
	m.viewport, m.view.container = s.privateTargetNodes(root, rect)
	if s.err != nil {
		return s.err
	}
	m.displayTarget, err = s.w.borrowSpatialTarget(m.viewport)
	if err != nil {
		return err
	}
	m.camera = s.add(m.viewport, "Camera3D")
	s.set(m.camera, "make_current")
	m.actor = s.add(m.viewport, "Node3D")
	info := &SpaceShipReport{Project: ship.Project, Part: ship.Part, Root: -1, Camera: -1, Target: -1, UpAxis: 2}
	m.report = ModelReport{Widget: scr.Name, NIF: src.path, SpaceShip: info, Sources: []string{
		src.kfm.Source.Layer + "/" + src.kfm.Source.Path + " " + src.kfm.SHA256,
		src.nif.Source.Layer + "/" + src.nif.Source.Path + " " + src.nif.SHA256}}
	if s.err != nil {
		return s.err
	}
	m.figures.parts = make([]spatialPart, 0, 2*len(parts))
	for j, part := range parts {
		if err := s.bindLaunchPart(m, src, j, report); err != nil {
			return fmt.Errorf("spaceship %s record %d: %w", src.path, part.Shape.Object, err)
		}
		info.Geometry = append(info.Geometry, part.Shape.Object)
		m.report.Shapes++
		m.report.Triangles += len(part.Shape.Data.TriangleIndices) / 3
	}
	return m.paintLaunch(s, ship.Pose)
}

func (s *scene) bindLaunchPart(m *privateModel, src loadedGround, j int, report *SceneReport) error {
	part := m.launch.parts[j]
	sh := &part.Shape
	if sh.Material == nil || sh.Shader != "" || sh.SkinIssue != "" {
		return errors.New("unsupported ship surface declaration")
	}
	info := m.report.SpaceShip
	if sh.Texturing != nil && len(sh.TextureFiles) > 3 && sh.TextureFiles[0] == "" && sh.TextureFiles[2] != "" && sh.TextureFiles[3] != "" {
		if part.Environment == "" || sh.Alpha == nil || sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) < 4 || sh.Texturing.Textures[2].HasTransform || sh.Texturing.Textures[3].HasTransform {
			return errors.New("unsupported reflective ship surface")
		}
		if err := s.shipReflection(m, src, part, report); err != nil {
			return err
		}
		m.launch.draws = append(m.launch.draws, shipDraw{j, 2}, shipDraw{j, 3})
		return nil
	}
	code, slot, err := shipBaseShader(part)
	if err != nil {
		return err
	}
	var tex cachedTexture
	if slot >= 0 {
		tex, err = s.w.loadModelTexture(src.path, sh.TextureFiles[slot])
		if err != nil {
			return err
		}
		report.Textures = append(report.Textures, tex.info)
	}
	m.figures.parts = append(m.figures.parts, spatialPart{points: make([][3]float32, len(sh.Positions)), normalSource: nifStream(sh.Normals)})
	mesh := &m.figures.parts[len(m.figures.parts)-1]
	if sh.Raster.Vertex.Vertex == 2 {
		mesh.colors = make([][4]byte, len(sh.Data.VertexColors))
		for i, c := range sh.Data.VertexColors {
			mesh.colors[i] = packedCityColor(c)
		}
	}
	flagPositions(mesh, sh)
	if err = s.w.createSpatialPartUnderTarget(m.actor, m.displayTarget, sh, mesh, tex, code, slot); err != nil {
		return err
	}
	s.set(mesh.node, "set_sorting_use_aabb_center", false)
	s.set(mesh.node, "set_sorting_offset", float64(info.Passes))
	info.Passes++
	m.launch.draws = append(m.launch.draws, shipDraw{j, slot})
	return s.err
}

func (m *privateModel) paintLaunch(s *scene, pose *nap.SpaceShipPose) error {
	pad := m.launch
	if len(pad.parts) != pose.Len() || len(pad.draws) != len(m.figures.parts) || pad.pose != nil && pad.pose.Source != pose.Source {
		return errors.New("spaceship changed its surface declaration")
	}
	info := m.report.SpaceShip
	if pad.pose == nil || pad.pose.Lens != pose.Lens {
		view := nap.SpaceShipView{Lens: pose.Lens}
		fov, near, far, err := view.Projection(m.rect.Width, m.rect.Height)
		if err != nil {
			return err
		}
		s.set(m.camera, "set_perspective", float64(fov), float64(near), float64(far))
		info.VerticalFOV, info.Near, info.Far = fov, near, far
	}
	s.set(m.camera, "look_at_from_position", movieVector(pose.Eye), movieVector(pose.Aim), movieVector(nap.NIFVec3{Z: 1}))
	info.Eye, info.Aim = pose.Eye, pose.Aim
	for i, d := range pad.draws {
		part := &pad.parts[d.shape]
		sh, p := &part.Shape, &m.figures.parts[i]
		tr := pose.Part(d.shape)
		if tr.Record != int(sh.Object) {
			return errors.New("spaceship surface order changed")
		}
		if p.visible == tr.Hidden {
			s.set(p.node, "set_visible", !tr.Hidden)
			p.visible = !tr.Hidden
		}
		if tr.Hidden {
			continue
		}
		var prior nap.SpaceShipTransform
		if pad.pose != nil {
			prior = pad.pose.Part(d.shape)
		}
		if pad.pose != nil && tr != prior {
			if err := tr.Apply(sh); err != nil {
				return err
			}
			flagPositions(p, sh)
			for k, n := range sh.Normals {
				p.normalSource[k] = [3]float32{n.X, n.Y, n.Z}
			}
			if err := uploadSpatialDeformed(p, sh, d.slot); err != nil {
				return err
			}
		}
		if p.alpha != tr.Material.Alpha {
			s.set(p.material, "set_shader_parameter", "opacity", float64(tr.Material.Alpha))
			p.alpha = tr.Material.Alpha
		}
		if d.slot == 0 {
			if tr.Mapped != sh.Texturing.Textures[0].HasTransform {
				return errors.New("ship texture mapping declaration changed")
			}
			if tr.Mapped {
				desc := sh.Texturing.Textures[0]
				desc.Transform = tr.Mapping
				if err := updateSpatialMaterialUV(s, p.material, p.mapping, desc); err != nil {
					return err
				}
			}
		}
		if d.slot != 3 {
			if err := m.lightShip(s, p, part, pose, tr, prior); err != nil {
				return err
			}
		}
		if s.err != nil {
			return s.err
		}
	}
	if s.err == nil {
		pad.pose = pose
	}
	return s.err
}

func (m *privateModel) lightShip(s *scene, p *spatialPart, part *nap.SpaceShipPart, pose *nap.SpaceShipPose, tr, prior nap.SpaceShipTransform) error {
	set := func(name string, v nap.NIFVec3) { s.set(p.material, "set_shader_parameter", name, vec3{v.X, v.Y, v.Z}) }
	first := m.launch.pose == nil || prior.Hidden
	if first || prior.Material != tr.Material {
		set("ship_emissive", tr.Material.Emissive)
		if part.Shape.Raster.Vertex.Vertex == 0 {
			set("ship_ambient", tr.Material.Ambient)
			set("ship_diffuse", tr.Material.Diffuse)
		}
	}
	for k, light := range part.Lights {
		cur, ok := pose.Light(light.Object)
		if !ok {
			return fmt.Errorf("ship actor lost light %d", light.Object)
		}
		if !first {
			old, ok := m.launch.pose.Light(light.Object)
			if ok && old == cur {
				continue
			}
		}
		prefix := fmt.Sprintf("lamp%d_", k)
		set(prefix+"pos", cur.Position)
		set(prefix+"ambient", cur.Ambient)
		set(prefix+"diffuse", cur.Diffuse)
		if light.Source.Spot != nil {
			set(prefix+"dir", cur.Direction)
		}
	}
	return s.err
}
