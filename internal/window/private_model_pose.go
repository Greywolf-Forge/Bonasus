//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
)

func samePrivateSource(a, b gfc.ModelGraphic) bool {
	if a.Environment != b.Environment || a.Texture != b.Texture || a.Primary != b.Primary || !slices.Equal(a.Attachments, b.Attachments) {
		return false
	}
	if (a.Building == nil) != (b.Building == nil) || a.Building != nil && *a.Building != *b.Building {
		return false
	}
	if (a.Info == nil) != (b.Info == nil) || a.Info != nil && *a.Info != *b.Info {
		return false
	}
	return (a.Ship == nil) == (b.Ship == nil) && (a.Ship == nil || *a.Ship == *b.Ship)
}

func (m *privateModel) bindPoseCamera(p *nap.Pose, environment bool) {
	camera := m.actorCamera
	if environment {
		camera = m.environmentCamera
	}
	p.Viewpoint, p.CameraBasis = &camera.eye, &camera.basis
}

func (m *privateModel) updatePoseCamera(eye, target, up nap.NIFVec3) error {
	basis, err := nap.CameraRotation(eye, target, up)
	if err != nil {
		return err
	}
	m.environmentCamera.eye, m.environmentCamera.basis = eye, basis
	m.actorCamera.eye, m.actorCamera.basis = eye, basis
	return nil
}

func (m *privateModel) updateActorTransform() {
	if m.actorTransform == nil {
		return
	}
	c, s := float32(math.Cos(float64(m.angle))), float32(math.Sin(float64(m.angle)))

	m.actorTransform.Rotation = nap.NIFMatrix3Raw{c, s, 0, -s, c, 0, 0, 0, 1}
}

func (m *privateModel) startPose(pose *nap.Pose, clip *nap.Playback) error {
	motion, err := pose.StartPrivateMotion(clip, &m.clock)
	if err != nil {
		return err
	}
	m.poses = append(m.poses, motion)
	m.animated = m.animated || motion.Animated()
	return nil
}

func (m *privateModel) samplePoses() error {
	m.updateActorTransform()

	for _, motion := range m.poses {
		if err := motion.Sample(m.figures.elapsed, &m.clock); err != nil {
			return err
		}
	}
	return nil
}

func (m *privateModel) publishPoses(s *scene) error {
	for i := range m.draws {
		if err := m.bindVisiblePose(s, &m.draws[i], &m.lateReport); err != nil {
			return err
		}
	}
	for i := range m.bindings {
		b := &m.bindings[i]
		if b.pose == nil || b.shape < 0 || b.shape >= len(b.pose.Shapes) || b.part < 0 || b.part >= len(m.figures.parts) {
			return errors.New("private actor lost its pose/shape/mesh binding")
		}
		sh, p := &b.pose.Shapes[b.shape], &m.figures.parts[b.part]
		if sh.Material == nil || len(sh.Positions) != len(p.points) || len(sh.Normals) != len(p.normalSource) {
			return fmt.Errorf("private actor %s changed its surface declaration", sh.Name)
		}
		if p.visible == sh.Hidden {
			s.set(p.node, "set_visible", !sh.Hidden)
			if s.err != nil {
				return s.err
			}
			p.visible = !sh.Hidden
		}
		if !p.visible {
			continue
		}
		if sh.Material.Alpha != p.alpha {
			s.set(p.material, "set_shader_parameter", "opacity", float64(sh.Material.Alpha))
			if s.err != nil {
				return s.err
			}
			p.alpha = sh.Material.Alpha
		}
		material := [3]nap.NIFVec3{sh.Material.Emissive, sh.Material.Ambient, sh.Material.Diffuse}
		if material != b.material {
			for j, name := range []string{"private_emissive", "private_ambient", "private_diffuse"} {
				v := material[j]
				s.set(p.material, "set_shader_parameter", name, vec3{v.X, v.Y, v.Z})
			}
			if s.err != nil {
				return s.err
			}
			b.material = material
		}
		flagPositions(p, sh)
		for j, n := range sh.Normals {

			p.normalSource[j] = [3]float32{n.X, n.Y, n.Z}
		}
		if b.slot < 0 {
			mode := sh.Raster.Vertex
			if b.slot != -1 || sh.Texturing != nil || len(sh.TextureFiles) != 0 || b.dark ||
				mode == nil || mode.Light != 1 || (mode.Vertex != 0 && mode.Vertex != 2) ||
				(mode.Vertex == 2) != (p.colors != nil) || !currentRigidSpecularQualified(sh) {
				return errors.New("private actor changed its untextured primary declaration")
			}
			if p.colors != nil {
				if len(sh.Data.VertexColors) != len(p.colors) {
					return errors.New("private actor changed its COLOR0 stream")
				}
				for j, c := range sh.Data.VertexColors {
					p.colors[j] = packedCityColor(c)
				}
			}
		} else if sh.Texturing == nil || b.slot >= len(sh.Texturing.Textures) {
			return errors.New("private actor lost its BASE slot")
		}
		if b.slot >= 0 && sh.Texturing.Textures[b.slot].HasTransform {
			if err := updateSpatialUV(s, p, sh, b.slot); err != nil {
				return err
			}
		}
		if err := p.publishSceneUV(sh); err != nil {
			return err
		}
		for i := range b.layerUV {
			if err := b.layerUV[i].update(s, p, sh); err != nil {
				return err
			}
		}
		if b.dark {
			if !hasSpatialMap(sh, 1) {
				return errors.New("private actor lost its DARK descriptor")
			}
			t := sh.Texturing.Textures[1]
			if t.HasTransform {
				if err := updateSpatialReaderUV(s, p.material, &b.darkUV, t, "dark"); err != nil {
					return err
				}
			}
		}
		if err := uploadSpatialDeformed(p, sh, b.slot); err != nil {
			return err
		}
	}
	return s.err
}

func (t *DialogTree) refreshPrivateModels(s *scene) error {
	for _, m := range t.models {
		if !m.layoutDirty {
			continue
		}
		width := (int64(m.rect.Width) + 1) &^ 1
		s.set(m.view.container, "set_size", vec2{float32(width), float32(m.rect.Height)})
		s.set(m.view.container, "set_scale", vec2{float32(m.rect.Width) / float32(width), 1})
		for i := range m.figures.parts {
			m.publishPreviewExtent(s, &m.figures.parts[i])
		}
		m.updateCamera(s, true)
		if s.err != nil {
			return s.err
		}
		if err := m.samplePoses(); err != nil {
			return err
		}
		if err := m.publishPoses(s); err != nil {
			return err
		}
		m.layoutDirty = false
	}
	return s.err
}
