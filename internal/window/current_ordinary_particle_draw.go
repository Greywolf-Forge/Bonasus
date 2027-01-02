//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (l *Land) appendCurrentOrdinaryParticle(pass *currentUnitDrawPass, draw *presentation.OrdinaryEffectDraw, item nap.CurrentDrawObject, camera presentation.WorldFrame, shift vec3, plotSize float32) error {
	if pass != nil {
		pass.canonicalSun = draw.CanonicalSun
		pass.deferAlpha = !draw.DrawFlag
	}
	return l.appendCurrentOrdinaryParticleObject(pass, draw.View.Tree, item, draw.RenderClass, camera, shift, plotSize)
}

func (l *Land) appendCurrentOrdinaryParticleObject(pass *currentUnitDrawPass, tree *nap.CurrentTree, item nap.CurrentDrawObject, class int32, camera presentation.WorldFrame, shift vec3, plotSize float32) error {
	view, err := presentation.CurrentParticleDrawObject(tree, item.View, item.Object)
	if err != nil {
		return err
	}
	data := view.Current
	if data == nil {
		return errors.New("ordinary particle draw has no current Data")
	}
	active := int(data.Active)
	if active == 0 {
		return nil
	}
	pool, err := l.window.SharedGeometryResidency()
	if err != nil {
		return err
	}
	borrow := data.DrawBorrow()
	resident, err := pool.acquireParticleData(borrow)
	if err != nil {
		return err
	}
	key := currentUnitGeometry{particle: borrow, view: item.View, source: item.Source, object: uint32(item.Object)}
	part, err := l.currentParticlePart(pass, key, resident)
	if err != nil {
		return err
	}
	if data.Source == nil {
		return errors.New("ordinary particle Data lost its declared capacity")
	}
	capacity := int(data.Source.Geometry.VertexCount)
	if active > capacity || len(data.Positions) != capacity || data.Colors != nil && len(data.Colors) != capacity {
		return errors.New("ordinary particle streams disagree with their physical capacity")
	}
	world, err := view.World()
	if err != nil {
		return err
	}
	right := [3]float32{float32(camera.Right[0]), float32(camera.Right[1]), float32(camera.Right[2])}
	up := [3]float32{float32(camera.Up[0]), float32(camera.Up[1]), float32(camera.Up[2])}
	if err = reserveCurrentParticleVertices(part, capacity); err != nil {
		return err
	}
	if err = queueCurrentParticlePart(part, pool); err != nil {
		return err
	}
	context := l.currentDrawContext(plotSize, shift)
	if pass.target != nil {
		context = pass.context
		if context.sourceClip == nil || pass.sourceCapture == nil || context.waterPlot {
			return errors.New("Water Unit particle lost its clipped target")
		}
	}
	context.deferAlpha = pass.deferAlpha
	if err = data.QuadCorners(world, right, up, part.points); err != nil {
		return err
	}
	if err = context.packParticleQuadVertices(data.Active, data.Colors, world, part); err != nil {
		return err
	}
	if err = completeCurrentParticleVertices(part, active, world, right, up); err != nil {
		return err
	}

	shape, err := tree.SurfaceForParticleDrawObject(item.View, item.Object)
	if err != nil {
		return err
	}
	texture, err := context.bindCurrentOrdinaryParticle(pass, tree, item, &shape, part, class)
	if err != nil {
		return err
	}
	if pass.zeroPass(part, item.Source, uint32(item.Object)) {
		return nil
	}
	if err := pass.completePart(part, shape.Alpha); err != nil {
		return err
	}
	pass.completeBodyMaterial(&shape)
	part.currentParticleReport.Effect = item.Source
	part.currentParticleReport.System = view.Template.System
	part.currentParticleReport.Active, part.currentParticleReport.Capacity = active, capacity
	part.currentParticleReport.Vertices, part.currentParticleReport.Drawn = 4*active, true
	pass.reached++
	pass.report.Shapes++
	pass.report.Triangles += 2 * active
	pass.report.Textures = append(pass.report.Textures, texture.info)
	pass.report.Particles = append(pass.report.Particles, part.currentParticleReport)
	return nil
}

func (l *Land) releaseCurrentParticleBinding(part *spatialPart) {
	l.window.releaseCurrentParticleBinding(part)
}

func (w *Window) releaseCurrentParticleBinding(part *spatialPart) {
	slot, points, normals, colors := part.currentParticle, part.points, part.normalSource, part.colors
	uv, indices, report := part.currentParticleUV, part.indices, part.currentParticleReport
	part.currentParticle = nil
	w.releaseCurrentPart(part)
	part.currentParticle, part.points, part.normalSource, part.colors = slot, points, normals, colors
	part.currentParticleUV, part.indices, part.currentParticleReport = uv, indices, report
}

func (c currentDrawContext) bindCurrentOrdinaryParticle(pass *currentUnitDrawPass, tree *nap.CurrentTree, item nap.CurrentDrawObject, shape *nap.RestShape, part *spatialPart, class int32) (texture cachedTexture, err error) {

	defer func() {
		if err != nil {
			part.visible = false
			if part.node != nil {
				hide := scene{w: c.window}
				hide.set(part.node, "set_visible", false)
				err = errors.Join(err, hide.err)
			}
		}
	}()
	return c.bindCurrentOrdinaryParticleOperands(pass, pass.particleOperands(tree, item), shape, part, class)
}

type plotParticleOperands struct {
	currentRigidTreeOperands
	view    nap.CurrentView
	prepare func(nap.CurrentView, int, int) error
}

func (pass *currentUnitDrawPass) particleOperands(tree *nap.CurrentTree, item nap.CurrentDrawObject) currentParticleMaterialOperands {
	source := currentRigidTreeOperands{tree: tree, object: item.Object}
	if pass.prepareTexture == nil {
		return source
	}
	return plotParticleOperands{source, item.View, pass.prepareTexture}
}

func prepareCurrentParticleBase(inputs currentParticleMaterialOperands, shape *nap.RestShape) error {
	plot, ok := inputs.(plotParticleOperands)
	if !ok || !shape.Texturing.Textures[0].HasTransform {
		return nil
	}
	if plot.object != int(shape.Object) {
		return errors.New("Plot particle BASE changed its draw object")
	}

	return plot.prepare(plot.view, plot.object, 0)
}

type currentParticleMaterialOperands interface {
	currentSunDrawOperands
	EffectState() (nap.CurrentEffectStateIdentity, error)
	Environment() (*nap.CurrentEffectObservation, error)
	ProjectedEffects() ([]*nap.CurrentEffectObservation, error)
}

func currentParticleLightBank(v currentSunDrawOperands, expected nap.CurrentEffectProvenance) (nap.CurrentBoundLight, []nap.CurrentBoundLight, error) {
	lights, err := currentOrdinaryLightOperands(v, expected)
	if err != nil {
		return nap.CurrentBoundLight{}, nil, err
	}
	if len(lights) <= 1 || expected.IsNull() {
		light, err := currentOrdinarySingleSun(lights, expected)
		if err != nil {
			return nap.CurrentBoundLight{}, nil, err
		}
		return light, nil, light.Admit()
	}
	for _, light := range lights {
		if light.Kind == nap.DynamicDirectionalLight && light.Provenance() == expected {
			active, err := admitCurrentModelLights(lights)
			if err != nil {
				return nap.CurrentBoundLight{}, nil, err
			}
			return active[0], active[1:], nil
		}
	}
	return nap.CurrentBoundLight{}, nil, &nap.UnsupportedCurrent{Operation: "particle light bank lacks its inherited directional light"}
}

func (c currentDrawContext) particlePlacement(pass *currentUnitDrawPass) (nodeRef, int) {
	if c.legacyMap != nil && pass.target == nil && pass.figure != nil && pass.figure.current != nil && pass.figure.current.generation != 0 {
		return c.unitParent, plotUnitLayer
	}
	return c.parent, ordinarySceneLayer
}

func orderedUnitParticle(layer int, shape *nap.RestShape) bool {
	z := shape.Raster.Depth
	return layer == plotUnitLayer && z != nil && z.Flags&3 == 0 && shape.Alpha != nil && shape.Alpha.Flags&1 != 0
}

func (c currentDrawContext) bindCurrentOrdinaryParticleOperands(pass *currentUnitDrawPass, operands currentParticleMaterialOperands, shape *nap.RestShape, part *spatialPart, class int32) (cachedTexture, error) {
	if part.fixed == nil {
		texture, err := c.bindSpecializedParticle(pass, operands, shape, part, class)
		var unsupported *nap.UnsupportedCurrent
		if err == nil || !errors.As(err, &unsupported) || part.currentParticle == nil || !currentDefaultMaterial(shape) {
			return texture, err
		}
		texture, general := c.bindFixedParticle(pass, operands, shape, part, class)
		if general != nil {
			return texture, errors.Join(err, general)
		}
		return texture, nil
	}
	return c.bindFixedParticle(pass, operands, shape, part, class)
}

type fixedParticleOperands struct {
	currentParticleMaterialOperands
}

func (fixedParticleOperands) DrawTransform() ([12]float64, error) {
	return [12]float64{1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0}, nil
}

func (fixedParticleOperands) DrawWorld() (lsystem.DefinitionTransform, error) {
	return lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}, nil
}

func (c currentDrawContext) bindFixedParticle(pass *currentUnitDrawPass, operands currentParticleMaterialOperands, shape *nap.RestShape, part *spatialPart, class int32) (cachedTexture, error) {
	generated := *shape
	generated.Data.UVSets = [][]nap.NIFVec2{part.currentParticleUV}
	_, layer := c.particlePlacement(pass)
	return c.bindFixedMaterial(fixedParticleOperands{operands}, &generated, "", part, class, layer == plotUnitLayer)
}

func (c currentDrawContext) bindSpecializedParticle(pass *currentUnitDrawPass, operands currentParticleMaterialOperands, shape *nap.RestShape, part *spatialPart, class int32) (texture cachedTexture, err error) {
	if part.currentParticle == nil {
		return texture, errors.New("ordinary particle material preceded its physical Data")
	}
	pool := part.currentParticle.owner.pool

	environment, err := operands.Environment()
	if err != nil {
		return texture, err
	}
	if environment != nil {
		return texture, &nap.UnsupportedCurrent{Operation: "ordinary unlit particle reached an ENV program outside its current material receiver"}
	}
	projected, err := operands.ProjectedEffects()
	if err != nil {
		return texture, err
	}
	if len(projected) > 1 {
		return texture, &nap.UnsupportedCurrent{Operation: "ordinary unlit particle reached multiple projected texture passes"}
	}

	lit := shape.Raster.Vertex != nil && shape.Raster.Vertex.Light == 1 &&
		(shape.Raster.Vertex.Vertex == 0 || shape.Raster.Vertex.Vertex == 2)
	var light nap.CurrentBoundLight
	var extra []nap.CurrentBoundLight
	var pointOwner *nap.CurrentTree
	if lit {
		if c.particleLightTree != nil {

			var points bool
			light, extra, points, err = privateModelLights(operands, pass.canonicalSun)
			if points {
				pointOwner = c.particleLightTree
			}
		} else {
			light, extra, err = currentParticleLightBank(operands, pass.canonicalSun)
		}
		if err != nil {
			return texture, err
		}
		primary := currentRigidLight{}
		if _, err = primary.fixedFunctionBoundLight(light); err != nil {
			return texture, err
		}
	}

	if shape.Texturing == nil || len(shape.Texturing.Textures) == 0 || !shape.Texturing.Textures[0].Enabled {
		return texture, &nap.UnsupportedCurrent{Operation: "ordinary particle draw reached an absent BASE"}
	}
	base, known, err := shape.Texturing.Textures[0].ObserveCurrentSourceTexture()
	if err != nil {
		return texture, err
	}
	if !known || base == nil {
		return texture, &nap.UnsupportedCurrent{Operation: "ordinary particle draw requires its non-NULL physical BASE"}
	}
	actual, err := c.window.RendererIdentity()
	if err != nil {
		return texture, err
	}
	target, err := c.particleBaseTarget(actual, shape)
	if err != nil {
		return texture, err
	}
	if part.mesh != nil && part.displayTarget != target {
		return texture, errors.New("retained particle changed its material target")
	}
	texture, err = currentOrdinaryEnvironmentTexture(pool, base)
	if err != nil {
		return texture, err
	}
	if err = prepareCurrentParticleBase(operands, shape); err != nil {
		return texture, err
	}

	var prepared spatialPart
	prepared.currentSampler, err = c.particleSampler(operands, shape)
	if err != nil {
		return texture, err
	}
	sampler := prepared.observedBaseSampler()
	var code string
	var slot int
	if lit {
		code, slot, err = c.window.unitShaderCompiler().litParticleShader(shape, &prepared, c.space.extent.X, c.space.extent.Y, sampler)
	} else {
		code, slot, err = currentUnlitShaderSource(shape, 1, c.space.extent.X, c.space.extent.Y, true, currentUnlitType2Alpha, sampler)
	}
	if err != nil {
		return texture, err
	}
	if pointOwner != nil {
		code, err = c.window.privatePointProgram(code, light, extra)
		if err != nil {
			return texture, err
		}
	} else if len(extra) > 0 {
		code = c.window.unitShaderCompiler().lightBank(code, len(extra))
	}
	if sampler != nil {
		code, err = currentOrdinaryMipShader(code, texture, *sampler)
		if err != nil {
			return texture, err
		}
	}
	var glowTexture cachedTexture
	glow := lit && hasSpatialGlow(shape)
	if glow {

		if err = c.window.admitCurrentLitParticleGlowDevice(); err != nil {
			return texture, err
		}
		glowSource, known, sourceErr := shape.Texturing.Textures[4].ObserveCurrentSourceTexture()
		if sourceErr != nil {
			return texture, sourceErr
		}
		if !known || glowSource == nil {
			return texture, &nap.UnsupportedCurrent{Operation: "ordinary particle GLOW requires its non-NULL physical source"}
		}
		glowTexture, err = currentOrdinaryEnvironmentTexture(pool, glowSource)
		if err != nil {
			return texture, err
		}
		descriptor := shape.Texturing.Textures[4]
		code = spatialMips(code, glowTexture, int(descriptor.Filter), "glow_tex", "glow_tex", spatialSamplerWrap(descriptor.Clamp))
	}
	if c.sourceClip != nil {
		code, err = c.sourceClip.program(code)
		if err != nil {
			return texture, err
		}
	}
	root, layer := c.particlePlacement(pass)
	rebuild := part.currentSampler != prepared.currentSampler || part.currentColorCode != code || part.bodyClass != int(class) || part.renderLayer != layer || part.deferAlpha != c.deferAlpha
	if part.mesh != nil && rebuild || part.mesh == nil && part.node != nil {
		c.window.releaseCurrentParticleBinding(part)
	}
	if part.mesh == nil {
		part.bodyClass, part.renderLayer, part.deferAlpha = int(class), layer, c.deferAlpha
		part.currentLight = prepared.currentLight
		part.currentSampler = prepared.currentSampler
		generated := *shape
		generated.Data.UVSets = [][]nap.NIFVec2{part.currentParticleUV}
		c.window.untrackedLightWrite("ordinary particle material publication is outside the tracked CURRENT light bind")
		if err = c.window.createSpatialPartUnderTarget(root, target, &generated, part, texture, code, slot); err != nil {
			return texture, err
		}
		part.currentColorCode = code
	} else if !part.currentParticle.sameNative(part.mesh) {
		return texture, errors.New("ordinary particle binding replaced its physical native storage")
	} else if lit != (part.currentLight != nil) {
		return texture, errors.New("ordinary particle binding lost its selected primary light owner")
	} else if lit && part.currentLight.vertexDiffuse != prepared.currentLight.vertexDiffuse {

		return texture, &nap.UnsupportedCurrent{Operation: "ordinary particle primary changed its retained COLOR0 material selector"}
	}
	c.window.untrackedLightWrite("ordinary particle material publication is outside the tracked CURRENT light bind")
	if err = bindSpatialTexture(part, "albedo_tex", texture); err != nil {
		return texture, err
	}
	part.currentBaseTexture = texture.ref
	if glow {
		if err = bindSpatialTexture(part, "glow_tex", glowTexture); err != nil {
			return texture, err
		}
	}
	if part.mapping == nil {
		part.mapping = &spatialUV{slot: slot}
	}
	scene := scene{w: c.window}
	if c.sourceClip != nil {
		c.sourceClip.publish(&scene, part)
	}
	if lit {

		identity := lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
		published, lightErr := c.window.publishCurrentRigidLightBank(shape, part, identity, light, extra, pointOwner)
		if lightErr != nil {
			return texture, lightErr
		}
		if !published {
			return texture, &nap.UnsupportedCurrent{Operation: "ordinary lit particle primary publication was refused: " + part.currentLight.issue}
		}
		part.currentParameter(&scene, "opacity", float64(shape.Material.Alpha))
		if scene.err != nil {
			return texture, scene.err
		}
	}
	if err = updateCurrentSpatialReaderUV(&scene, part.material, part.mapping, shape.Texturing.Textures[slot], "source"); err != nil {
		return texture, err
	}
	frame, err := c.space.checkedTextureFrame()
	if err != nil {
		return texture, err
	}
	if len(projected) == 1 {
		err = pool.bindCurrentType1Texture(part, projected[0], frame)
	} else {
		err = c.window.bindCurrentMapTextureMaterial(part, &currentMapTextureMaterial{pool: pool, frame: frame}, frame)
	}
	if err != nil {
		return texture, err
	}

	if c.target.owner == nil && target.owner != nil {
		if err = c.window.commitSpatialPartTarget(part); err != nil {
			return texture, err
		}
	}
	scene.set(part.node, "set_visible", true)
	part.visible = scene.err == nil
	return texture, scene.err
}

func (l *Land) currentParticlePart(pass *currentUnitDrawPass, key currentUnitGeometry, resident *residentParticleData) (*spatialPart, error) {
	return l.window.currentParticlePart(pass, key, resident)
}

func (w *Window) currentParticlePart(pass *currentUnitDrawPass, key currentUnitGeometry, resident *residentParticleData) (*spatialPart, error) {
	if pass == nil || pass.figure == nil || pass.figure.current == nil || resident == nil {
		return nil, errors.New("particle draw lacks its retained physical figure/descriptor")
	}
	parts, geometry, err := pass.rigidStorage()
	if err != nil {
		return nil, err
	}
	if pass.reached == len(*parts) {
		*parts = append(*parts, spatialPart{})
		*geometry = append(*geometry, key)
	} else if (*geometry)[pass.reached] != key {
		w.releaseCurrentPart(&(*parts)[pass.reached])
		(*geometry)[pass.reached] = key
	}
	part := &(*parts)[pass.reached]
	if part.currentParticle == nil {
		slot, err := resident.newSlot()
		if err != nil {
			return nil, err
		}
		part.currentParticle = slot
	} else if part.currentParticle.owner != resident {
		return nil, errors.New("ordinary particle part changed its physical Data descriptor")
	}
	return part, nil
}

func reserveCurrentParticleVertices(part *spatialPart, capacity int) error {
	if len(part.points) == 0 {
		part.points = make([][3]float32, 4*capacity)
		part.normalSource = make([][3]float32, 4*capacity)
		part.colors = make([][4]byte, 4*capacity)
		uv, indices := particleTopology(capacity, false)
		part.currentParticleUV, part.indices = uv, indices
	} else if len(part.points) != 4*capacity {
		return errors.New("ordinary particle capacity changed inside one physical Data")
	}
	return nil
}

func queueCurrentParticlePart(part *spatialPart, pool *GeometryResidency) error {

	if part.currentParticle.native == nil {
		queued, err := part.currentParticle.queue(part.points, part.normalSource, part.currentParticleUV, part.colors, part.indices)
		if err != nil {
			return err
		}
		if queued {
			part.currentParticleReport.Builds++
		}
	}
	if !part.currentParticle.ready.Load() {
		return pool.FlushGeometry()
	}
	return nil
}

func completeCurrentParticleVertices(part *spatialPart, active int, world lsystem.DefinitionTransform, right, up [3]float32) error {
	normal, err := presentation.ParticleQuadNormal(world, right, up)
	if err != nil {
		return err
	}
	mappedNormal := [3]float32{normal[0], normal[2], -normal[1]}
	for index := range part.normalSource {
		part.normalSource[index] = mappedNormal
	}

	for index := 4 * active; index < len(part.points); index++ {
		part.points[index] = part.points[0]
	}

	if err := part.currentParticle.update(part.points, part.normalSource, part.currentParticleUV, part.colors); err != nil {
		return err
	}
	part.currentParticleReport.Uploads++

	return nil
}

func (c currentDrawContext) particleSampler(operands currentParticleMaterialOperands, shape *nap.RestShape) (CurrentOrdinarySampler, error) {
	switch c.space.kind {
	case currentDrawSourceWorld:
		if c.sourceClip == nil {
			return c.prepareSourceBase(shape)
		}

		fallthrough
	case currentDrawMap:
		if row, ok := operands.(currentParticleType2Operands); ok {
			if input, present := row.OrdinaryBaseSampler(); present {
				return currentObservedBaseSampler(input, shape.Texturing.Textures[0])
			}
		}
		return CurrentOrdinarySampler{}, nil
	default:
		return CurrentOrdinarySampler{}, errors.New("particle sampler lacks an actual draw space")
	}
}
