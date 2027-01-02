//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (c currentDrawContext) appendCurrentOrdinarySkinObject(pass *currentUnitDrawPass, tree *nap.CurrentTree, pose *nap.Pose, item nap.CurrentDrawObject, span nap.CurrentCullProjection, shape *nap.RestShape, handle *nap.CurrentSkinInstance, class int32) error {
	if handle != nil && shape != nil && shape.Bones != 0 && shape.SkinIssue == "" {
		shader, err := tree.GeometryShader(item.Object)
		if err != nil {
			return err
		}
		if shader != nil {
			return c.appendCurrentOrdinaryNamedSkinObject(pass, tree, pose, item, shape, class)
		}
	}
	return c.appendCurrentDefaultSkinObject(pass, tree, pose, item, span, shape, handle, class, false, false)
}

func (c currentDrawContext) appendCurrentDefaultSkinObject(pass *currentUnitDrawPass, tree *nap.CurrentTree, pose *nap.Pose, item nap.CurrentDrawObject, span nap.CurrentCullProjection, shape *nap.RestShape, handle *nap.CurrentSkinInstance, class int32, unit, shadow bool) error {
	if handle == nil || shape == nil || shape.Bones == 0 || shape.SkinIssue != "" {
		return &nap.UnsupportedCurrent{Operation: "ordinary CPU Skin lacks its linked physical B8/POSITION/NORMAL receiver"}
	}
	if shape.Shader != "" {
		return &nap.UnsupportedCurrent{Operation: "ordinary named Skin requires its actual selected program receiver"}
	}
	shader, err := tree.GeometryShader(item.Object)
	if err != nil {
		return err
	}
	if shader != nil {
		return &nap.UnsupportedCurrent{Operation: "ordinary CPU Skin requires the reached literal NULL BC branch"}
	}
	skinBorrow, err := tree.SkinRendererBorrow(handle)
	if err != nil {
		return err
	}
	if err = skinBorrow.Admit(); err != nil {
		return err
	}
	data := shape.CurrentGeometryData()
	borrow, err := data.DrawBorrow()
	if err != nil {
		return err
	}
	inputs := currentSkinTreeOperands{
		currentRigidTreeOperands: currentRigidTreeOperands{tree: tree, pose: pose, object: int(shape.Object)},
		streamObject:             item.Object,
	}
	return c.appendCurrentDefaultSkinOperands(pass, inputs, tree, pose, item, span, shape, borrow, skinBorrow, class, unit, shadow)
}

func (c currentDrawContext) appendCurrentDefaultSkinOperands(pass *currentUnitDrawPass, inputs currentSkinCPUDrawOperands, tree *nap.CurrentTree, pose *nap.Pose, item nap.CurrentDrawObject, span nap.CurrentCullProjection, shape *nap.RestShape, borrow nap.CurrentGeometryDataDrawBorrow, skinBorrow nap.CurrentSkinRendererBorrow, class int32, unit, shadow bool) error {
	parts, geometry, err := pass.rigidStorage()
	if err != nil {
		return err
	}
	if pass.target != nil {
		row, _ := inputs.(*nap.CurrentSkinCPUDrawObservation)
		frozen := row != nil && tree == nil && pose == nil
		if unit && tree != nil && pose != nil {

			if err := tree.CheckCullDrawOccurrence(item); err != nil {
				return err
			}
			v, ok := inputs.(currentSkinTreeOperands)
			frozen = ok && v.tree == tree && v.pose == pose && v.object == item.Object && v.streamObject == item.Object
		}
		if unit == pass.context.waterPlot || !frozen || pass.context.window != c.window || pass.context.sourceClip == nil || pass.sourceCapture == nil {
			return errors.New("target Skin requires its frozen Unit or Plot row and clipped material capture")
		}
		c = pass.context
	}
	pool, err := c.window.SharedGeometryResidency()
	if err != nil {
		return err
	}
	hardware, err := inputs.CurrentSkinHardwareWithCapabilities(pool.CurrentSkinCapabilities, nil)
	if err != nil {
		return err
	}
	if hardware {
		return &nap.UnsupportedCurrent{Operation: "ordinary Skin reached its actual hardware partition branch"}
	}
	key := currentUnitGeometry{skinData: borrow, skin: skinBorrow, view: item.View, source: item.Source, object: uint32(item.Object), shadow: shadow}
	if pass.reached == len(*parts) {
		*parts = append(*parts, spatialPart{})
		*geometry = append(*geometry, key)
	} else if (*geometry)[pass.reached] != key {
		c.window.releaseCurrentPart(&(*parts)[pass.reached])
		(*geometry)[pass.reached] = key
	}
	part := &(*parts)[pass.reached]
	held, err := borrow.RendererData()
	if err != nil {
		return err
	}
	renderer := currentSkinCPUStreamRenderer{pool: pool, part: part}
	if err = renderer.selectExisting(held); err != nil {
		return err
	}
	defer renderer.finish()
	resident, err := inputs.PrepareSkinCPUStream(&renderer, pool.skinCPU)
	if err != nil {
		return err
	}
	if part.currentSkin == nil || part.currentSkin.owner != resident || !part.currentSkin.ready.Load() {
		return errors.New("ordinary CPU Skin draw lost its completed physical stream")
	}
	value := *shape
	value.Positions, value.Normals = part.currentSkin.positions, part.currentSkin.normals
	value.Coordinates = nap.ShapeModelLocal
	prepareMap := func(slot int) error {
		if pass.prepareTexture == nil {
			return &nap.UnsupportedCurrent{Operation: "ordinary Skin selected BASE transform requires its actual owning getter"}
		}
		if err := pass.prepareTexture(item.View, item.Object, slot); err != nil {
			return err
		}
		if err := pose.ObserveShaderDraw(); err != nil {
			return err
		}
		value.Texturing = shape.Texturing
		return nil
	}
	prepareTexture := func() error {
		slot, err := currentOrdinarySkinBaseMaterialSource(&value, false)
		if err != nil || slot < 0 || !value.Texturing.Textures[slot].HasTransform {
			return err
		}
		return prepareMap(slot)
	}
	var texture cachedTexture
	if unit {
		if c.legacyMap == nil && pass.target == nil {
			return &nap.UnsupportedCurrent{Operation: "Unit Skin requires its actual WORLD material receiver"}
		}
		texture, err = c.bindCurrentUnitRigidOperands(inputs, tree, &value, item.Source, part, class)
	} else if pass.flag != nil {
		texture, err = c.bindCurrentRigidProfileOperands(inputs, nil, &value, item.Source, part, class, false, true, false, nil, nap.CurrentEffectProvenance{})
	} else if row, _ := inputs.(*nap.CurrentSkinCPUDrawObservation); c.waterPlot || row.IsPlotContour() {

		texture, err = c.bindCurrentRigidProfileOperands(inputs, nil, &value, item.Source, part, class, false, false, true, nil, pass.canonicalSun)
	} else if c.space.kind == currentDrawSourceWorld && !span.IsZero() {
		texture, err = c.bindSourceGeometryBase(inputs, tree, pose, item, &value, part, &skinBorrow, class, pass)
	} else {
		bind := c
		bind.prepareMaps = func() error {
			if value.Texturing == nil || pass.prepareTexture == nil {
				return nil
			}
			for slot, texture := range value.Texturing.Textures {
				if texture.Enabled && texture.HasTransform {
					if err := prepareMap(slot); err != nil {
						return err
					}
				}
			}
			return nil
		}
		texture, err = bind.bindCurrentRigidProfileOperands(inputs, tree, &value, item.Source, part, class, false, false, true, prepareTexture, pass.canonicalSun)
	}
	if err != nil {
		return err
	}
	if pass.zeroPass(part, item.Source, uint32(item.Object)) {
		return nil
	}
	if err := pass.completePart(part, value.Alpha); err != nil {
		return err
	}
	pass.completeBodyMaterial(&value)
	pass.reached++
	pass.report.Shapes++
	pass.report.Triangles += len(value.Data.TriangleIndices) / 3
	if texture.ref != nil {
		if unit {
			pass.recordUnitBase(item.Source, value.Object, texture.info)
		} else {
			pass.report.Textures = append(pass.report.Textures, texture.info)
		}
	}
	return nil
}
