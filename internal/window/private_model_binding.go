//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"

	"bonasusx5/internal/nap"
)

const previewSamplingTag = "\nconst bool x5_ui_preview=true;\n"

func (m *privateModel) publishPreviewExtent(s *scene, mesh *spatialPart) {
	if mesh.material == nil {
		return
	}
	width := (int64(m.rect.Width) + 1) &^ 1
	s.set(mesh.material, "set_shader_parameter", "x5_preview_extent", vec2{float32(width), float32(m.rect.Height)})
}

type privatePoseDraw struct {
	node       nodeRef
	source     loadedGround
	pose       *nap.Pose
	override   string
	background bool
	attempted  []bool
}

func (m *privateModel) bindVisiblePose(s *scene, d *privatePoseDraw, report *SceneReport) error {
	node, src, pose, override, background := d.node, d.source, d.pose, d.override, d.background
	if pose == nil || len(d.attempted) != len(pose.Shapes) {
		return fmt.Errorf("private actor lost its pose declaration")
	}
	issue := func(msg string) {
		report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s: %s", m.pendingPrefix, msg))
	}
	target := -1
	if override != "" {
		target = src.rig.FirstGeometry()
	}
	for i := range pose.Shapes {
		sh := &pose.Shapes[i]
		if d.attempted[i] || sh.Hidden || len(sh.Positions) == 0 || len(sh.Data.TriangleIndices) == 0 {
			continue
		}

		baseShape := *sh
		hasDark := len(sh.TextureFiles) > 1 && sh.TextureFiles[1] != ""
		if hasDark {
			baseShape.TextureFiles = append([]string(nil), sh.TextureFiles...)
			baseShape.TextureFiles[1] = ""
		}
		shader, slot, err := privateShader(&baseShape, m.lights, m.source.Primary)
		if err != nil {
			issue(src.path + "/" + sh.Name + ": " + err.Error())
			d.attempted[i] = true
			continue
		}
		var tex cachedTexture
		if slot >= 0 {
			if override != "" && int(sh.Object) == target {
				tex, err = s.w.loadSourceTexture(override)
			} else {
				tex, err = s.w.loadModelTexture(src.path, sh.TextureFiles[slot])
			}
			if err != nil {
				return err
			}
		}
		p := spatialPart{points: make([][3]float32, len(sh.Positions))}
		if len(sh.Normals) != 0 {
			p.normalSource = nifStream(sh.Normals)
		}
		if slot < 0 && sh.Raster.Vertex.Vertex == 2 {
			p.colors = make([][4]byte, len(sh.Data.VertexColors))
			for j, c := range sh.Data.VertexColors {
				p.colors[j] = packedCityColor(c)
			}
		}
		flagPositions(&p, sh)
		var dark cachedTexture
		if hasDark {
			dark, err = s.w.loadModelTexture(src.path, sh.TextureFiles[1])
			if err != nil {
				return err
			}
			shader, err = privateDarkStage(shader, sh, &p, dark, slot)
			if err != nil {
				issue(src.path + "/" + sh.Name + ": " + err.Error())
				d.attempted[i] = true
				continue
			}
		}
		shader, layers, err := s.w.loadSceneLayers(src.path, sh, &p, shader)
		if err != nil {
			return err
		}
		shader += previewSamplingTag
		part := len(m.figures.parts)
		m.figures.parts = append(m.figures.parts, p)
		if err = s.w.createSpatialPartUnderTarget(node, m.displayTarget, sh, &m.figures.parts[part], tex, shader, slot); err != nil {
			return err
		}
		mesh := &m.figures.parts[part]
		m.publishPreviewExtent(s, mesh)
		if err := layers.bind(s.w, mesh, sh); err != nil {
			return err
		}
		report.Textures = layers.appendTextures(report.Textures)
		if hasDark {
			if err = bindSpatialTexture(mesh, "dark_tex", dark); err != nil {
				return err
			}
			t := sh.Texturing.Textures[1]
			if t.HasTransform {
				x, y, err := uvRows(t.Transform)
				if err != nil {
					return err
				}
				s.set(mesh.material, "set_shader_parameter", "dark_uv_x", x)
				s.set(mesh.material, "set_shader_parameter", "dark_uv_y", y)
			}
		}
		if s.err != nil {
			return s.err
		}

		if s.tree == nil {
			if err := s.w.commitSpatialPartTarget(&m.figures.parts[part]); err != nil {
				return err
			}
		}
		m.bindings = append(m.bindings, privatePartBinding{pose: pose, shape: i, part: part, slot: slot, dark: hasDark, layerUV: layers.addReaders(nil, part),
			material: [3]nap.NIFVec3{sh.Material.Emissive, sh.Material.Ambient, sh.Material.Diffuse}})
		d.attempted[i] = true
		count := len(sh.Data.TriangleIndices) / 3
		if background {
			m.report.EnvironmentTriangles += count
		} else {
			m.report.Shapes++
			m.report.Triangles += count
		}
		if hasDark {
			report.Textures = append(report.Textures, dark.info)
		}
		if slot >= 0 {
			report.Textures = append(report.Textures, tex.info)
		}
	}
	return s.err
}
