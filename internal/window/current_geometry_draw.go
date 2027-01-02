//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (c currentDrawContext) appendCurrentOrdinaryGeometryObject(pass *currentUnitDrawPass, tree *nap.CurrentTree, item nap.CurrentDrawObject, class int32, eye nap.NIFVec3, basis nap.NIFMatrix3Raw) error {
	return c.appendCurrentOrdinaryGeometryObjectSpan(pass, tree, item, nap.CurrentCullProjection{}, class, eye, basis)
}

func (c currentDrawContext) appendCurrentOrdinaryGeometryObjectSpan(pass *currentUnitDrawPass, tree *nap.CurrentTree, item nap.CurrentDrawObject, span nap.CurrentCullProjection, class int32, eye nap.NIFVec3, basis nap.NIFMatrix3Raw) error {
	if pass == nil || pass.figure == nil || pass.figure.current == nil || tree == nil {
		return errors.New("ordinary draw object lacks its retained figure/CURRENT")
	}
	if item.LegacyParticle && item.Particle {
		return &nap.UnsupportedCurrent{Operation: "particle DRAW requires its actual completed physical receiver"}
	}
	if err := c.check(); err != nil {
		return err
	}
	if c.space.kind == currentDrawSourceWorld && item.View.Space != -1 {
		return &nap.UnsupportedCurrent{Operation: "source-world geometry requires its absolute CURRENT view"}
	}
	if item.Particle || item.LegacyParticle {
		return c.appendCurrentSourceParticle(pass, tree, item, span, class, basis)
	}
	started := c.window.assetStart()
	scratch := nap.BorrowShaderDrawScratch()
	defer nap.ReturnShaderDrawScratch(scratch)
	var pose *nap.Pose
	var err error
	if span.IsZero() {
		pose, err = scratch.BindObject(tree, item.View, item.Object)
	} else {
		pose, err = scratch.BindCull(tree, item.View, span)
	}
	c.window.unitDrawWork.ViewConstruct.record(started, 0, err != nil)
	if err != nil {
		return err
	}
	pose.Viewpoint, pose.CameraBasis = &eye, &basis
	started = c.window.assetStart()
	err = pose.ObserveShaderDraw()
	c.window.unitDrawWork.ViewObserve.record(started, 0, err != nil)
	if err != nil {
		return err
	}
	var shape *nap.RestShape
	if span.IsZero() {
		for index := range pose.Shapes {
			if pose.Shapes[index].Object == uint32(item.Object) {
				shape = &pose.Shapes[index]
				break
			}
		}
	} else {
		if len(pose.Shapes) != 1 || pose.Shapes[0].Object != uint32(item.Object) {
			return errors.New("ordinary Cull span lost its exact Geometry receiver")
		}
		if err := pose.BindCullDrawOccurrence(0); err != nil {
			return err
		}
		shape = &pose.Shapes[0]
	}
	if shape == nil {
		return errors.New("ordinary draw traversal lost its exact Geometry projection")
	}
	handle, err := tree.GeometrySkin(item.Object)
	if err != nil {
		return err
	}
	if handle != nil || shape.Bones != 0 {
		return c.appendCurrentOrdinarySkinObject(pass, tree, pose, item, span, shape, handle, class)
	}
	shader, err := tree.GeometryShader(item.Object)
	if err != nil {
		return err
	}
	if shader != nil {
		if selection, ok := shape.CurrentShaderSelection(); ok && selection.Technique != nil {
			pool, err := c.window.SharedGeometryResidency()
			if err != nil {
				return err
			}
			if factory := pool.findUnitFactoryProgram(selection.Technique); factory != nil && factory.fx != nil {
				if shader != shape.CurrentShader() {
					return errors.New("programmable Geometry lost its physical shader")
				}
				return c.appendRigidFX(pass, tree, pose, item, shape, selection, factory, class)
			}
			if isCurrentMechNonShader(selection.Technique) {
				if c.privateModel == nil {
					return c.appendMapRigidMech(pass, tree, pose, item, shape, selection, class)
				}
				return c.appendPrivateRigidMech(pass, tree, pose, item, shape, selection, class)
			}
			if isCurrentFlag(selection.Technique) {
				return c.appendTreeFlag(pass, tree, pose, item, shape, class)
			}
			if selection.Declaration != nil && selection.Palette.Rows == 3 && shader == shape.CurrentShader() {

				return c.appendCurrentOrdinaryNamedSkinObject(pass, tree, pose, item, shape, class)
			}
		}

		return &nap.UnsupportedCurrent{Operation: "ordinary non-NULL BC requires its actual selected shader/material binding"}
	}
	if shape.Shader != "" {
		return &nap.UnsupportedCurrent{Operation: "ordinary named shader requires its actual material/parameter binding"}
	}
	if collapsed, err := pose.CurrentRigidAreaCollapsed(shape.Object); err != nil || collapsed {
		return err
	}

	prepareBase := pass.prepareTexture != nil || c.space.kind == currentDrawSourceWorld
	retainedBase := prepareBase
	if retainedBase {

		view := item.View
		view.Root = item.Object
		environment, err := tree.HasCurrentEnvironmentGeometry(view)
		if err != nil {
			return err
		}

		fold := c.privateModel != nil && c.space.kind == currentDrawSourceWorld && !span.IsZero() &&
			shape.Texturing != nil && shape.Texturing.ApplyMode == 2 && len(shape.Texturing.Textures) > 0 &&
			shape.Texturing.Textures[0].Enabled && currentSingleBaseReader(shape) &&
			currentRigidSpecularQualified(shape) && !spatialWeightedOutput(shape) && !sourceDisplayOrdinaryOneOneCandidate(shape)
		retainedBase = !environment || fold
	}
	return c.window.appendCurrentRigidPart(pass, item, shape, func(value *nap.RestShape, part *spatialPart) (cachedTexture, error) {
		if retainedBase && c.space.kind == currentDrawSourceWorld && !span.IsZero() {
			inputs := currentRigidTreeOperands{tree: tree, pose: pose, object: int(value.Object)}
			return c.bindSourceGeometryBase(inputs, tree, pose, item, value, part, nil, class, pass)
		}
		var prepareTexture func() error
		bind := c
		if prepareBase {
			prepareMap := func(slot int) error {
				if slot < 0 || !value.Texturing.Textures[slot].HasTransform || !value.Texturing.Textures[slot].Enabled {
					return nil
				}
				if pass.prepareTexture != nil {
					if err := pass.prepareTexture(item.View, item.Object, slot); err != nil {
						return err
					}
				} else if c.space.kind == currentDrawSourceWorld && !span.IsZero() {

					err := tree.WithCurrentSourceDrawMaterial(item, func(material nap.CurrentSourceDrawMaterial) error {
						return material.WithGeometryTextureExecution(func(execution nap.CurrentGeometryTextureExecution) error {
							_, present, err := execution.GetNormalTextureMatrix(slot)
							if err == nil && !present {
								return errors.New("ordinary draw lost its selected texture transform")
							}
							return err
						})
					})
					if err != nil {
						return err
					}
				} else {
					return &nap.UnsupportedCurrent{Operation: "ordinary selected texture transform requires its actual owning getter"}
				}

				if err := pose.ObserveShaderDraw(); err != nil {
					return err
				}
				value.Texturing = shape.Texturing
				return nil
			}
			bind.prepareMaps = func() error {
				if value.Texturing == nil {
					return nil
				}
				for slot := range value.Texturing.Textures {
					if err := prepareMap(slot); err != nil {
						return err
					}
				}
				return nil
			}

			if retainedBase && c.legacyMap != nil && currentRigidSpecularQualified(value) && !hasSpatialGlow(value) {
				present, err := currentDefaultDecalPresent(value)
				if err != nil {
					return cachedTexture{}, err
				}

				if present && currentOrdinaryDecalSource(value) == nil {
					for _, slot := range [...]int{0, 6} {
						if err = prepareMap(slot); err != nil {
							return cachedTexture{}, err
						}
					}
				}
			}
			prepareTexture = func() error {

				if retainedBase && c.legacyMap != nil && hasSpatialMap(value, 0) && !hasSpatialGlow(value) && value.Texturing.ApplyMode == 2 {
					for slot := 0; slot <= 2; slot++ {
						if hasSpatialMap(value, slot) {
							if err := prepareMap(slot); err != nil {
								return err
							}
						}
					}
					return nil
				}
				source := currentRetainedRigidBaseSource
				if hasSpatialGlow(value) {
					source = currentOrdinaryGlowSource
				} else if retainedBase && value.Texturing != nil && value.Texturing.ApplyMode == 0 {
					source = currentRetainedReplaceMap
				}
				slot, err := source(value)
				if err != nil {
					return err
				}
				return prepareMap(slot)
			}
		}
		return bind.bindCurrentRigidProfileOperands(currentRigidTreeOperands{tree: tree, pose: pose, object: int(value.Object)}, tree, value, item.Source, part, class, false, false, retainedBase, prepareTexture, pass.canonicalSun)
	})
}

func (w *Window) appendCurrentRigidPart(pass *currentUnitDrawPass, item nap.CurrentDrawObject, shape *nap.RestShape, bind func(*nap.RestShape, *spatialPart) (cachedTexture, error)) error {
	data := shape.CurrentGeometryData()
	allocation, err := data.SourceAllocation()
	if err != nil {
		return err
	}

	value := *shape
	if err := w.rigidDrawStreams(&value); err != nil {
		return err
	}
	return w.appendCurrentRigidAllocatedPart(pass, item, &value, allocation, bind)
}

func (w *Window) appendCurrentRigidAllocatedPart(pass *currentUnitDrawPass, item nap.CurrentDrawObject, value *nap.RestShape, allocation *nap.CurrentGeometryAllocation, bind func(*nap.RestShape, *spatialPart) (cachedTexture, error)) error {
	if len(value.Positions) != int(value.Data.VertexCount) {
		return &nap.UnsupportedCurrent{Operation: "ordinary rigid draw has no live POSITION or resident SOURCE allocation"}
	}
	primitives, draw := currentRigidPrimitives(value)
	if !draw {
		return nil
	}
	key := currentUnitGeometry{allocation: allocation, view: item.View, source: item.Source, object: uint32(item.Object)}
	parts, geometry, err := pass.rigidStorage()
	if err != nil {
		return err
	}
	if pass.reached == len(*parts) {
		*parts = append(*parts, spatialPart{})
		*geometry = append(*geometry, key)
	} else if (*geometry)[pass.reached] != key {
		w.releaseCurrentPart(&(*parts)[pass.reached])
		(*geometry)[pass.reached] = key
	}
	part := &(*parts)[pass.reached]
	texture, err := bind(value, part)
	if err != nil {
		return err
	}
	if pass.zeroPass(part, item.Source, uint32(item.Object)) {
		return nil
	}
	if err := pass.completePart(part, value.Alpha); err != nil {
		return err
	}
	pass.reached++
	pass.report.Shapes++
	pass.report.Triangles += primitives
	if texture.ref != nil {
		pass.report.Textures = append(pass.report.Textures, texture.info)
	}
	return nil
}

func currentSourceParticleAxes(basis nap.NIFMatrix3Raw) (right, up [3]float32) {
	return [3]float32{basis[2], basis[5], basis[8]}, [3]float32{basis[1], basis[4], basis[7]}
}

func (c currentDrawContext) appendCurrentSourceParticle(pass *currentUnitDrawPass, tree *nap.CurrentTree, item nap.CurrentDrawObject, span nap.CurrentCullProjection, class int32, basis nap.NIFMatrix3Raw) error {
	if c.space.kind != currentDrawSourceWorld || span.Len() != 1 {
		return &nap.UnsupportedCurrent{Operation: "source particle DRAW requires one reached source-world Cull occurrence"}
	}

	if err := span.CheckRow(0, item); err != nil {
		return err
	}
	axes := func() ([3]float32, [3]float32) { return currentSourceParticleAxes(basis) }
	return tree.WithCurrentSourceDrawMaterial(item, func(material nap.CurrentSourceDrawMaterial) error {
		c.sourceMaterial = material
		if c.privateModel != nil {
			c.particleLightTree = tree
		}
		if item.LegacyParticle {
			row, err := material.CaptureLegacyParticleDraw()
			if err != nil {
				return err
			}
			drawErr, hideErr := c.appendCurrentLegacyParticlePacketRow(pass, row, class, axes)
			return errors.Join(drawErr, hideErr)
		}
		row, err := material.CaptureParticleDraw()
		if err != nil {
			return err
		}
		drawErr, hideErr := c.appendCurrentParticlePacketRow(pass, row, class, axes)
		return errors.Join(drawErr, hideErr)
	})
}

func (c currentDrawContext) bindSourceGeometryBase(inputs currentRigidDrawOperands, tree *nap.CurrentTree, pose *nap.Pose, item nap.CurrentDrawObject, value *nap.RestShape, part *spatialPart, skin *nap.CurrentSkinRendererBorrow, class int32, pass *currentUnitDrawPass) (cachedTexture, error) {
	var texture cachedTexture
	err := tree.WithCurrentSourceDrawMaterial(item, func(material nap.CurrentSourceDrawMaterial) error {
		var frozen nap.RestShape
		var err error
		if skin != nil {
			frozen, err = material.CaptureSkinSurface(pose, 0, *skin)
		} else {
			frozen, err = material.CaptureRigidSurface(pose, 0)
		}
		if err != nil {
			return err
		}

		decal := skin == nil && c.privateModel != nil && frozen.Texturing != nil &&
			len(frozen.Texturing.Textures) > 6 && frozen.Texturing.Textures[6].Enabled
		if decal {
			frozen, err = material.PrepareDecalSurface(c.window.currentOrdinaryBaseSamplerInput)
			if err != nil {
				return err
			}
		}
		frozen.Data, frozen.Positions, frozen.Normals, frozen.Coordinates = value.Data, value.Positions, value.Normals, value.Coordinates
		if err := c.routeSourceStencil(pass, &frozen.Raster); err != nil {
			return err
		}
		c.sourceMaterial = material
		texture, err = c.bindCurrentRigidProfileOperands(inputs, tree, &frozen, item.Source, part, class, false, false, !decal, nil, pass.canonicalSun)
		return err
	})
	return texture, err
}
