//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

func (c currentDrawContext) namedSkinPart(pass *currentUnitDrawPass, key currentUnitGeometry, p *currentUnitProgram) (*spatialPart, error) {
	parts, geometry, err := pass.rigidStorage()
	if err != nil {
		return nil, err
	}
	i := pass.reached
	if i == len(*parts) {
		*parts = append(*parts, spatialPart{})
		*geometry = append(*geometry, key)
	}
	part := &(*parts)[i]
	if (*geometry)[i] != key || part.currentProgram != p {
		c.window.releaseCurrentPart(part)
		(*geometry)[i] = key
		part.currentProgram = p
	}
	if p.fx != nil {
		if err = p.prepareSelectedBind(p.fx.selection.Technique); err != nil {
			return nil, err
		}
	}
	return part, nil
}

func (c currentDrawContext) appendSkinFX(pass *currentUnitDrawPass, live currentUnitNamedSkinTreeOperands, item nap.CurrentDrawObject, key currentUnitGeometry, selection nap.CurrentShaderSelection, factory *currentUnitProgram, class int32) error {
	d, err := c.prepareCurrentFX(pass, live.tree, live.pose, item, live.shape, selection, factory)
	if err != nil {
		return err
	}
	row, err := captureNamedSkinRow(live, item, d.camera, &key)
	if err != nil {
		return err
	}
	program, err := d.program(item.Source, live.shape)
	if err != nil {
		return err
	}
	defer func() { program.texture = cachedTexture{} }()
	if err = d.pool.setCurrentUnitVertexProcessing(selection.SoftwareVertexProcessingRequested); err != nil {
		return err
	}
	hw, err := row.CurrentSkinHardwareWithCapabilities(d.pool.currentSkinCapabilities, program)
	if err != nil {
		return err
	}
	if hw {
		return c.drawHardwareFX(pass, live.shape, key, d, program, row, class)
	}
	if selection.Palette.BoneMatrix {
		return &nap.UnsupportedCurrent{Operation: "effect requires software palette semantics"}
	}
	profile, err := d.pool.SkinCPUProjection()
	if err != nil {
		return err
	}
	sh, err := row.SoftwareShape(profile)
	if err != nil {
		return err
	}
	if sh.Object != live.shape.Object {
		return errors.New("effect software Skin changed its Geometry")
	}
	if len(sh.Positions) == 0 || len(sh.Data.TriangleIndices) == 0 {
		return nil
	}
	key.partition = -1
	part, err := c.namedSkinPart(pass, key, program)
	if err != nil {
		return err
	}
	if err = c.bindNamedSoftwareGeometry(row, &sh, part, class, 0, c.parent, ordinarySceneLayer); err != nil {
		return err
	}
	if err = d.publish(part); err != nil {
		return err
	}
	if err = pass.completePart(part, sh.Alpha); err != nil {
		return err
	}
	pass.reached++
	pass.report.Shapes++
	pass.report.Triangles += len(sh.Data.TriangleIndices) / 3
	for _, texture := range d.textures {
		pass.report.Textures = append(pass.report.Textures, texture.info)
	}
	return nil
}

func (d *currentFXDraw) bindBones(palette nap.SkinPaletteView, block nap.NIFSkinPartitionBlockRaw) error {
	t := d.selection.Technique
	effect, _ := t.Compiled()
	hasBones := false
	for _, index := range d.stages.Parameters {
		typ := effect.Types[effect.Parameters[index].TypeID]
		switch typ.Semantic {
		case "SKINWORLDVIEWPROJ", "SKINWORLDVIEW":
			words, err := palette.WorldWords()
			if err != nil {
				return err
			}
			if !d.selection.Palette.BoneMatrix || len(words) != 16 {
				return errors.New("effect requires the active skin World matrix")
			}
			skin := *d
			for i, v := range words {
				skin.world[i] = math.Float32frombits(v)
			}
			name := "WORLDVIEW"
			if typ.Semantic == "SKINWORLDVIEWPROJ" {
				name = "WORLDVIEWPROJECTION"
			}
			matrix, err := skin.matrix(name, nap.CurrentGeometryTextureExecution{})
			if err != nil {
				return err
			}
			if err = t.SetMatrix(index, matrix); err != nil {
				return err
			}
		case "BONEMATRIX3":
			if d.selection.Palette.Rows != 3 || uint32(block.NumBones) > typ.Elements {
				return &nap.UnsupportedCurrent{Operation: "effect palette exceeds its declared three-row capacity"}
			}
			rows, err := nap.SkinPaletteRows35(palette, block)
			if err != nil {
				return err
			}
			matrices, err := nap.SkinRows35Matrices(rows, uint32(block.NumBones))
			if err != nil {
				return err
			}
			if err = t.SetMatrixTransposeArray(index, matrices, uint32(block.NumBones)); err != nil {
				return err
			}
			hasBones = true
		default:
			continue
		}
		if err := d.snapshot(t, index); err != nil {
			return err
		}
	}
	if !hasBones {
		return &nap.UnsupportedCurrent{Operation: "effect selected a hardware partition without its bone descriptor"}
	}
	return nil
}

func (c currentDrawContext) drawHardwareFX(pass *currentUnitDrawPass, shape *nap.RestShape, key currentUnitGeometry, d *currentFXDraw, program *currentUnitProgram, row *nap.CurrentNamedSkinDrawObservation, class int32) error {
	view, err := row.SkinPartition()
	if err != nil {
		return err
	}
	if view.Count() == 0 {
		return errors.New("effect requires the first hardware partition")
	}
	world, err := row.DrawWorld()
	if err != nil {
		return err
	}
	profile := d.selection.Palette
	for index := 0; index < view.Count(); index++ {
		palette, err := row.PrepareSkinPalette(d.pool, &nap.SkinPaletteRequest{World: &world, Format: profile.Rows, Transpose: true, BoneMatrix: profile.BoneMatrix})
		if err != nil {
			return err
		}
		block, err := view.Block(index)
		if err != nil {
			return err
		}
		resource, err := d.pool.rawSkinPartition(view, index, shape.CurrentGeometryData(), d.selection.Declaration)
		if err != nil {
			return err
		}
		if err = d.pool.currentRawSkinDeclaration(resource, d.selection.Declaration); err != nil {
			return err
		}
		key.partition = index
		part, err := c.namedSkinPart(pass, key, program)
		if err != nil {
			return err
		}
		part.renderLayer, part.bodyClass, part.deferAlpha = ordinarySceneLayer, int(class), c.deferAlpha
		if part.mesh == nil {
			context := currentNamedSkinBindContext{root: c.parent, draw: &c}
			if err = c.window.bindSkinMesh(part, program, resource.native, context, shape); err != nil {
				return err
			}
		}
		if C.x5_unit_mesh_data_same(resource.native, part.mesh) == 0 || !program.same(part) {
			return errors.New("effect partition changed mesh or shader owner")
		}
		if err = d.bindBones(palette, block); err != nil {
			return err
		}
		if err = c.publishTransform(part, [12]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}); err != nil {
			return err
		}
		bound, err := row.Bound()
		if err != nil {
			return err
		}
		scratch := c.window.borrowSceneCall("", 0)
		err = publishSkinBounds(part, bound, false, scratch)
		c.window.releaseSceneCall(scratch)
		if err != nil {
			return err
		}
		if err = d.publish(part); err != nil {
			return err
		}
		if err = pass.completePart(part, shape.Alpha); err != nil {
			return err
		}
		pass.reached++
		pass.report.Triangles += int(block.NumTriangles)
	}
	pass.report.Shapes++
	for _, texture := range d.textures {
		pass.report.Textures = append(pass.report.Textures, texture.info)
	}
	return nil
}

func captureNamedSkinRow(live currentUnitNamedSkinTreeOperands, item nap.CurrentDrawObject, view nap.CurrentShaderDrawCamera, key *currentUnitGeometry) (*nap.CurrentNamedSkinDrawObservation, error) {
	eye := nap.NIFVec3{X: view.Eye[0], Y: view.Eye[1], Z: view.Eye[2]}
	row, err := live.tree.CaptureCurrentNamedSkinDraw(item, eye, nap.NIFMatrix3Raw(view.Basis))
	if err != nil {
		return nil, err
	}
	if err = row.GeometryBorrow().Admit(); err != nil {
		return nil, err
	}
	shader, err := row.GeometryShader()
	if err != nil {
		return nil, err
	}
	if shader == nil || shader != live.shape.CurrentShader() {
		return nil, errors.New("effect lost the selected Skin shader")
	}
	key.skinData, err = row.DataBorrow()
	if err != nil {
		return nil, err
	}
	if err = key.skinData.Admit(); err != nil {
		return nil, err
	}
	key.skin, err = row.SkinRendererBorrow()
	if err != nil {
		return nil, err
	}
	if err = key.skin.Admit(); err != nil {
		return nil, err
	}
	return row, nil
}
