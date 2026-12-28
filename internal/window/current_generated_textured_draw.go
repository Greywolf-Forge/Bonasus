//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type currentGeneratedTexturedEffects interface {
	currentSunDrawOperands
	Environment() (*nap.CurrentEffectObservation, error)
	ProjectedEffects() ([]*nap.CurrentEffectObservation, error)
}

type currentGeneratedTexturedTreeEffects struct {
	tree   *nap.CurrentTree
	object int
}

func (e currentGeneratedTexturedTreeEffects) LightScope() (nap.CurrentLightScope, error) {
	return e.tree.LightScope(e.object)
}
func (e currentGeneratedTexturedTreeEffects) LightBindings() ([]nap.CurrentBoundLight, error) {
	return e.tree.CurrentLightBindings(e.object)
}

func (e currentGeneratedTexturedTreeEffects) Environment() (*nap.CurrentEffectObservation, error) {
	return e.tree.CurrentEnvironmentEffectObservation(e.object)
}

func (e currentGeneratedTexturedTreeEffects) ProjectedEffects() ([]*nap.CurrentEffectObservation, error) {
	return e.tree.CurrentProjectedEffectObservations(e.object)
}

func (l *Land) appendCurrentGeneratedTextured(pass *currentUnitDrawPass, view presentation.UnitCurrentView, class int32, camera presentation.WorldFrame, shift vec3, plotSize float32) (err error) {
	if pass == nil || pass.figure == nil || pass.figure.current == nil ||
		view.Generated == nil || view.Generated.Root < 0 || view.Generated.Object < 0 {
		return errors.New("generated draw lacks its actual role tree and figure cursor")
	}
	if pass.target != nil {
		if pass.context.sourceClip == nil || pass.context.window != l.window || pass.sourceCapture == nil || pass.context.waterPlot || view.Generated.Packet == nil && view.Cull.IsZero() {
			return errors.New("Water generated geometry lacks its clipped image projection")
		}
	}
	var draw nap.CurrentGeneratedTexturedDraw
	var effects currentGeneratedTexturedEffects
	if !view.Cull.IsZero() {
		if err := view.Cull.CheckCamera(nap.OrdinaryCurrentCullCamera(camera.CurrentShaderDrawCamera())); err != nil {
			return err
		}
		if view.Generated.Packet != nil {
			return errors.New("generated packet has no qualified ordinary cull publication association")
		}
	}
	if packet := view.Generated.Packet; packet != nil {
		if err = view.ValidateGeneratedProjection(); err != nil {
			return err
		}
		if packet.Camera() != camera {
			return errors.New("generated packet lost its exact immutable retained camera")
		}
		observation := packet.Observation()
		draw, err = observation.Draw()
		if err != nil {
			return err
		}
		if err = observation.GeometryBorrow().Admit(); err != nil {
			return err
		}
		if pass.target != nil {
			if err = draw.Data.Admit(); err != nil {
				return err
			}
		}
		effects = observation
	} else {
		if view.Tree == nil {
			return errors.New("generated draw lacks its actual role tree and figure cursor")
		}
		eye := nap.NIFVec3{X: float32(camera.Eye[0]), Y: float32(camera.Eye[1]), Z: float32(camera.Eye[2])}
		var basis nap.NIFMatrix3Raw
		for column, vector := range [3][3]float64{camera.Forward, camera.Up, camera.Right} {
			for row := range 3 {
				basis[3*row+column] = float32(vector[row])
			}
		}
		draw, err = view.Tree.GeneratedTexturedDraw(view.Generated.Root, view.Generated.Object, eye, basis, view.Cull)
		if err != nil {
			return err
		}
		effects = currentGeneratedTexturedTreeEffects{tree: view.Tree, object: int(draw.Shape.Object)}
	}
	pool, err := l.window.SharedGeometryResidency()
	if err != nil {
		return err
	}
	resident, err := pool.acquireGeneratedData(draw.Data, draw.IsUnitTrail(), draw.Shape.Data.ConsistencyType)
	if err != nil {
		return err
	}
	key := currentUnitGeometry{generated: draw.Data, source: view.Source, object: draw.Shape.Object, shadow: view.Shadow}
	parts, geometry, context, err := pass.rigidPartContext(l, plotSize, shift)
	if err != nil {
		return err
	}
	if pass.reached == len(*parts) {
		*parts = append(*parts, spatialPart{})
		*geometry = append(*geometry, key)
	} else if (*geometry)[pass.reached] != key {
		l.releaseCurrentUnitPart(&(*parts)[pass.reached])
		(*geometry)[pass.reached] = key
	}
	part := &(*parts)[pass.reached]
	defer func() {
		if err != nil {
			part.visible = false
			if part.node != nil {
				hide := scene{w: l.window}
				hide.set(part.node, "set_visible", false)
				err = errors.Join(err, hide.err)
			}
		}
	}()
	if part.currentGenerated == nil {
		part.currentGenerated, err = resident.newSlot()
		if err != nil {
			return err
		}
	} else if part.currentGenerated.owner != resident {
		return errors.New("generated figure part changed its attached Data descriptor")
	}

	pass.reached++

	if err = part.currentGenerated.upload(&draw, part); err != nil {
		return err
	}
	texture, err := l.bindCurrentGeneratedTextured(effects, &draw, part, class, context, view.Generated.CanonicalSun)
	if err != nil {
		return err
	}
	if err = pass.completePart(part, draw.Shape.Alpha); err != nil {
		return err
	}
	pass.report.Shapes++
	if view.Generated.Packet != nil && pass.attempt != nil {
		pass.attempt.UnitPacketShapes++
	}
	pass.report.Triangles += len(draw.Indices) / 3
	if texture.ref != nil {
		pass.report.Textures = append(pass.report.Textures, texture.info)
	}
	return nil
}

func currentGeneratedBaseSource(shape *nap.RestShape) (*nap.CurrentSourceTextureObservation, error) {
	if shape == nil || shape.Texturing == nil || len(shape.Texturing.Textures) == 0 || !shape.Texturing.Textures[0].Enabled {
		return nil, &nap.UnsupportedCurrent{Operation: "generated material lacks its reached physical BASE Map"}
	}
	source, known, err := shape.Texturing.Textures[0].ObserveCurrentSourceTexture()
	if err != nil {
		return nil, err
	}
	if !known {
		return nil, &nap.UnsupportedCurrent{Operation: "generated BASE source pointer is unknown"}
	}
	return source, nil
}

func (l *Land) bindCurrentGeneratedTextured(effects currentGeneratedTexturedEffects, draw *nap.CurrentGeneratedTexturedDraw, part *spatialPart, class int32, context currentDrawContext, canonicalSun nap.CurrentEffectProvenance) (texture cachedTexture, err error) {
	if effects == nil || draw == nil || part == nil {
		return texture, errors.New("generated material lacks its actual draw")
	}
	slotOwner := part.currentGenerated
	if slotOwner == nil || slotOwner.owner == nil || !slotOwner.owner.borrow.SameOwner(draw.Data) || slotOwner.uploadedRevision != draw.ColorRevision {
		return texture, errors.New("generated material lost its completed physical draw")
	}
	if _, err = slotOwner.nativeData(); err != nil {
		return texture, err
	}
	pool, shape := slotOwner.owner.pool, &draw.Shape

	environment, err := effects.Environment()
	if err != nil {
		return texture, err
	}
	if environment != nil {
		return texture, &nap.UnsupportedCurrent{Operation: "generated unlit draw reached an unqualified ENV material stage"}
	}
	projected, err := effects.ProjectedEffects()
	if err != nil {
		return texture, err
	}
	if len(projected) > 1 {
		return texture, &nap.UnsupportedCurrent{Operation: "generated unlit draw reached multiple projected texture passes"}
	}
	var light nap.CurrentBoundLight
	if draw.IsUnitTrail() {
		if canonicalSun.IsNull() {
			return texture, &nap.UnsupportedCurrent{Operation: "trail material lacks its constructor-selected physical Sun"}
		}
		light, err = currentOrdinarySunOperands(effects, canonicalSun)
		if err != nil {
			return texture, err
		}
	}
	base, err := currentGeneratedBaseSource(shape)
	if err != nil {
		return texture, err
	}
	target, err := context.contourBaseTarget()
	if err != nil {
		return texture, err
	}
	if context.sourceClip != nil && target != context.target {
		return texture, errors.New("Water generated geometry changed its image target")
	}
	if base != nil {
		texture, err = currentOrdinaryEnvironmentTexture(pool, base)
		if err != nil {
			return texture, err
		}
	}
	var code string
	var slot int
	if draw.IsUnitTrail() {
		code, slot, err = currentGeneratedTrailShader(draw, l.report.Width, l.report.Height, base != nil)
	} else {
		code, slot, err = currentUnlitVertexShaderSource(shape, 1, l.report.Width, l.report.Height, base != nil)
	}
	if err != nil {
		return texture, err
	}
	if context.sourceClip != nil {
		code, err = context.sourceClip.program(code)
		if err != nil {
			return texture, err
		}
	}
	if part.mesh != nil && part.displayTarget != target {
		return texture, errors.New("generated geometry changed its retained target")
	}
	rebuild := part.currentColorCode != code || part.bodyClass != int(class) || part.renderLayer != plotUnitLayer || part.deferAlpha != context.deferAlpha
	if part.mesh != nil && rebuild || part.mesh == nil && part.node != nil {
		l.releaseCurrentGeneratedBinding(part)
	}
	if draw.IsUnitTrail() && part.currentLight == nil {
		part.currentLight = &currentRigidLight{vertexDiffuse: true}
	}
	if part.mesh == nil {
		part.bodyClass, part.renderLayer, part.deferAlpha = int(class), plotUnitLayer, context.deferAlpha
		if slot >= 0 {
			part.mapping = &spatialUV{slot: slot, retained: true}
		}
		l.window.untrackedLightWrite("generated textured material publication is outside the tracked CURRENT light bind")
		if err = l.window.createSpatialPartUnderTarget(context.unitParent, target, shape, part, texture, code, slot); err != nil {
			return texture, err
		}
		part.currentColorCode = code
	} else if !slotOwner.sameNative(part.mesh) {
		return texture, errors.New("generated material changed its actual native storage")
	}
	l.window.untrackedLightWrite("generated textured material publication is outside the tracked CURRENT light bind")
	if slot >= 0 {
		if err = bindSpatialTexture(part, "albedo_tex", texture); err != nil {
			return texture, err
		}
	}
	part.currentBaseTexture = texture.ref
	if err = context.publishTransform(part, draw.Transform); err != nil {
		return texture, err
	}
	scene := scene{w: l.window}
	if context.sourceClip != nil {
		context.sourceClip.publish(&scene, part)
	}
	if slot >= 0 {
		if part.mapping == nil {
			part.mapping = &spatialUV{slot: slot, retained: true}
		}
		if err = updateCurrentSpatialReaderUV(&scene, part.material, part.mapping, shape.Texturing.Textures[slot], "source"); err != nil {
			return texture, err
		}
	}
	if draw.IsUnitTrail() {
		if err = l.publishCurrentTrailLight(shape, part, light); err != nil {
			return texture, err
		}
	}

	frame, err := context.space.checkedTextureFrame()
	if err != nil {
		return texture, err
	}
	if len(projected) == 1 {
		err = pool.bindCurrentType1Texture(part, projected[0], frame)
	} else {
		err = l.window.bindCurrentMapTextureMaterial(part, &currentMapTextureMaterial{pool: pool, frame: frame}, frame)
	}
	if err != nil {
		return texture, err
	}
	scene.set(part.node, "set_visible", true)
	part.visible = scene.err == nil
	return texture, scene.err
}

func (l *Land) releaseCurrentGeneratedBinding(part *spatialPart) {
	l.window.releaseCurrentGeneratedBinding(part)
}

func (w *Window) releaseCurrentGeneratedBinding(part *spatialPart) {
	var held spatialPart
	carryCurrentGeneratedStorage(&held, part)
	part.currentGenerated = nil
	w.releaseCurrentPart(part)
	carryCurrentGeneratedStorage(part, &held)
}

func carryCurrentGeneratedStorage(to, from *spatialPart) {
	to.currentGenerated, to.points, to.normalSource, to.colors, to.indices =
		from.currentGenerated, from.points, from.normalSource, from.colors, from.indices
}

func (w *Window) prepareGeneratedTexturedSpatial(shape *nap.RestShape, part *spatialPart, baseSlot int) error {
	slot := part.currentGenerated
	if slot == nil || slot.owner == nil || slot.owner.pool == nil || slot.owner.pool.w != w ||
		part.resident != nil || part.currentSkin != nil || part.currentParticle != nil || part.currentProgram != nil || part.retainedProgramMesh ||
		part.auxLighting || part.auxUV != nil || part.tangentSource != nil || part.binormalSource != nil {
		return errors.New("generated binding lost its typed physical renderer")
	}
	if _, err := slot.nativeData(); err != nil {
		return err
	}
	if shape == nil || shape.Shader != "" || shape.Bones != 0 || shape.SkinIssue != "" ||
		len(part.points) != slot.vertices || !slot.staticGeometry && len(part.colors) != slot.vertices ||
		len(part.indices) != slot.indices || baseSlot < -1 || baseSlot > 0 {
		return &nap.UnsupportedCurrent{Operation: "generated binding changed its actual P/N/COLOR0/UV0 declaration"}
	}
	if slot.staticGeometry {
		if slot.owner.trail || (shape.Data.Normals == nil) != (part.normalSource == nil) ||
			(part.normalSource != nil && len(part.normalSource) != slot.vertices) ||
			(shape.Data.VertexColors == nil) != (part.colors == nil) ||
			(part.colors != nil && len(part.colors) != slot.vertices) {
			return &nap.UnsupportedCurrent{Operation: "static generated binding changed its actual optional NORMAL/COLOR declaration"}
		}
	} else if slot.owner.trail {
		if part.normalSource != nil || shape.Data.HasNormals || shape.Data.Normals != nil {
			return &nap.UnsupportedCurrent{Operation: "trail binding invented a normal declaration"}
		}
	} else if len(part.normalSource) != slot.vertices {
		return &nap.UnsupportedCurrent{Operation: "motion binding lost its normal declaration"}
	}
	borrow, err := shape.CurrentGeometryData().DrawBorrow()
	if err != nil {
		return err
	}
	if !borrow.SameOwner(slot.owner.borrow) {
		return errors.New("generated projection belongs to another physical Data")
	}
	if baseSlot >= 0 && (shape.Texturing == nil || len(shape.Texturing.Textures) == 0 || shape.Texturing.Textures[baseSlot].UVSet != 0) {
		return &nap.UnsupportedCurrent{Operation: "generated BASE selected another actual UV stream"}
	}
	return nil
}
