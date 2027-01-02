// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
	"slices"
)

type CurrentSourceDrawMaterial struct {
	state *currentSourceDrawMaterialState
}

type currentSourceDrawMaterialState struct {
	tree       *CurrentTree
	cull       *currentCullState
	item       CurrentDrawObject
	importID   CurrentImportIdentity
	node       *plotCurrentAV
	life       *currentAVLifetime
	geometry   *currentGeometryLifetime
	skin       CurrentSkinRendererBorrow
	direct     bool
	closed     bool
	captured   bool
	preparing  bool
	prepared   bool
	failure    error
	surface    RestShape
	surfaceErr error
	seal       currentSourceDrawMaterialSeal
	sealErr    error
}

type currentSourceDrawMaterialSeal struct {
	properties          *currentUnitProperties
	acSlot              *currentPropertyStateSlot
	ac                  *currentPropertyState
	property            *currentPropertyLifetime
	texturing           *NIFTexturingPropertyRaw
	mapping             *NIFTextureDescriptorRaw
	mapOwner            *currentTextureMapLifetime
	transformOwner      *currentTextureMapLifetime
	transformAllocation *NIFTextureTransformRaw
	sourceSlot          *CurrentTextureSlot
	source              CurrentTextureReference
	value               currentSourceDrawMapValue
}

type currentSourceDrawMapValue struct {
	enabled, transform bool
	source             int32
	filter, clamp, uv  uint32
	legacy             uint16
	ps2                [2]uint16
	flags, flagsKnown  uint16

	parameters                  [8]uint32
	matrix                      [9]uint32
	initialized, retired, known bool
	dirty                       uint8
}

func sourceDrawMapValue(m *NIFTextureDescriptorRaw) currentSourceDrawMapValue {
	flags, known := m.mapFlags, m.mapFlagsKnown
	if m.currentMap != nil {
		flags, known = m.currentMap.flags, m.currentMap.flagsKnown
	}
	out := currentSourceDrawMapValue{
		enabled: m.Enabled, transform: m.HasTransform, source: m.SourceTexture,
		filter: m.Filter, clamp: m.Clamp, uv: m.UVSet, legacy: m.LegacyUnknown, ps2: m.LegacyPS2,
		flags: flags, flagsKnown: known,
	}
	if m.HasTransform {
		t := m.Transform.currentTextureValue()
		out.parameters = [8]uint32{math.Float32bits(t.Offset.X), math.Float32bits(t.Offset.Y),
			math.Float32bits(t.Scale.X), math.Float32bits(t.Scale.Y), math.Float32bits(t.Rotation),
			t.Method, math.Float32bits(t.Origin.X), math.Float32bits(t.Origin.Y)}
		out.initialized, out.retired, out.known, out.dirty = t.current.initialized, t.current.retired, t.current.known, t.current.dirty
		for i, value := range t.current.matrix {
			out.matrix[i] = math.Float32bits(value)
		}
	}
	return out
}

func (s *CurrentTree) WithCurrentSourceDrawMaterial(item CurrentDrawObject, consume func(CurrentSourceDrawMaterial) error) error {
	if s == nil || consume == nil || item.View.Space != -1 || item.cull.IsZero() {
		return unsupportedCurrent("SOURCE material requires its completed Cull occurrence and synchronous receiver")
	}
	c := s.ordinaryCull
	if c == nil || !c.active || !c.complete || c.tree != s || c.published ||
		c.ordinaryShaderClaim || c.roleStarted || c.roleEntered || c.snapshotClone != nil ||
		c.projection.descriptor != item.cull.descriptor {
		return unsupportedCurrent("SOURCE material requires its active direct Cull, outside ordinary publication")
	}
	if err := item.cull.validateItem(s, item); err != nil {
		return err
	}
	if c.sourceMaterial != nil {
		err := unsupportedCurrent("SOURCE material already has an active occurrence")
		if c.sourceMaterial.item == item {
			return (CurrentSourceDrawMaterial{state: c.sourceMaterial}).fail(err)
		}
		return err
	}
	node := s.nodes[item.Object]
	if node.geometry != nil && node.geometry.directSourceMaterial != nil {
		return (CurrentSourceDrawMaterial{state: node.geometry.directSourceMaterial}).fail(unsupportedCurrent("SOURCE material already has a direct Geometry call"))
	}
	state := &currentSourceDrawMaterialState{tree: s, cull: c, item: item, node: node, life: node.effectLifetime, geometry: node.geometry}
	execution := CurrentSourceDrawMaterial{state: state}
	c.sourceMaterial = state
	defer func() {
		c.sourceMaterial = nil

		*state = currentSourceDrawMaterialState{closed: true}
	}()
	if err := execution.check(); err != nil {
		return err
	}
	if err := consume(execution); err != nil {
		return err
	}
	return state.failure
}

func (e CurrentSourceDrawMaterial) check() error {
	s := e.state
	if s == nil || s.closed || s.tree == nil {
		return unsupportedCurrent("SOURCE material borrow is absent, expired or foreign")
	}
	if s.direct {
		if s.geometry == nil || s.geometry.directSourceMaterial != s {
			return unsupportedCurrent("SOURCE material direct borrow is absent, expired or foreign")
		}
		tree, object, err := (CurrentEffectReference{node: s.node}).retainedOwner()
		if err != nil || tree != s.tree || object != s.item.Object {
			return unsupportedCurrent("SOURCE material direct borrow lost its physical namespace")
		}
		origin, view := s.node.origin, s.item.View
		if tree.observation || origin.Identity() != s.importID || s.importID.IsNull() ||
			view.Import < 0 || view.Import >= len(tree.imports) || tree.imports[view.Import] != origin ||
			view.Root != object || view.Space != -1 || !s.item.cull.IsZero() ||
			s.item.Source != origin.rig.sourcePath || s.item.Particle != s.node.particle() || s.item.LegacyParticle != s.node.legacyParticle() {
			return unsupportedCurrent("SOURCE material direct borrow changed its namespace metadata")
		}
	} else if s.cull == nil || s.tree.ordinaryCull != s.cull || s.cull.sourceMaterial != s ||
		!s.cull.active || !s.cull.complete || s.cull.published ||
		s.cull.ordinaryShaderClaim || s.cull.roleStarted || s.cull.roleEntered || s.cull.snapshotClone != nil {
		return unsupportedCurrent("SOURCE material borrow is absent, expired or foreign")
	}
	if s.failure != nil {
		return s.failure
	}
	if !s.direct {
		if err := s.item.cull.validateItem(s.tree, s.item); err != nil {
			return err
		}
	}
	n := s.tree.nodes[s.item.Object]
	if n != s.node || n.effectSnapshot || n.replaced || n.geometry == nil || n.geometry != s.geometry {
		return unsupportedCurrent("SOURCE material lost its actual physical Geometry")
	}
	life, err := currentAVLifetimeOf(n)
	if err != nil {
		return err
	}
	if life != s.life || life.terminal || life.retired || life.references == 0 {
		return unsupportedCurrent("SOURCE material reached a retired physical AV")
	}
	if s.skin.owner != nil {
		return e.checkSkinOwner()
	}
	return nil
}

func (e CurrentSourceDrawMaterial) fail(err error) error {
	s := e.state

	if err != nil && s != nil && !s.closed &&
		(s.direct && s.geometry != nil && s.geometry.directSourceMaterial == s || !s.direct && s.cull != nil && s.cull.sourceMaterial == s) {
		if s.failure == nil {
			s.failure = err
		}
		return s.failure
	}
	return err
}

func (e CurrentSourceDrawMaterial) beginCapture() error {
	if err := e.check(); err != nil {
		return e.fail(err)
	}
	if e.state.captured || e.state.preparing || e.state.prepared {
		return e.fail(unsupportedCurrent("SOURCE material already captured its one family"))
	}
	e.state.captured = true
	return nil
}

func (e CurrentSourceDrawMaterial) CaptureParticleDraw() (*CurrentParticleDrawObservation, error) {
	if err := e.beginCapture(); err != nil {
		return nil, err
	}
	var row *CurrentParticleDrawObservation
	var err error
	if e.state.direct {
		family, classErr := classifyCurrentPhysicalGeometry(e.state.tree, e.state.node)
		if classErr != nil {
			return nil, e.fail(classErr)
		}
		if family != CurrentRigidDrawParticles {
			return nil, e.fail(unsupportedCurrent("direct capture reached another physical particle family"))
		}
		row, err = e.state.tree.captureCurrentPhysicalParticleDraw(e.state.item, e.state.node,
			func() (RestShape, error) {
				return e.state.tree.surfaceForCurrentPhysicalParticle(e.state.node, e.state.item.Object)
			})
	} else {
		row, err = e.state.tree.CaptureCurrentParticleDraw(e.state.item)
	}
	if err != nil {
		return nil, e.fail(err)
	}
	e.rememberSurface(row.draw.shape, row.surfaceErr, row.streams.Active != 0)
	return row, nil
}

func (e CurrentSourceDrawMaterial) CaptureLegacyParticleDraw() (*CurrentLegacyParticleDrawObservation, error) {
	if err := e.beginCapture(); err != nil {
		return nil, err
	}
	var row *CurrentLegacyParticleDrawObservation
	var err error
	if e.state.direct {
		family, classErr := classifyCurrentPhysicalGeometry(e.state.tree, e.state.node)
		if classErr != nil {
			return nil, e.fail(classErr)
		}
		if family != CurrentRigidDrawLegacyParticles {
			return nil, e.fail(unsupportedCurrent("direct capture reached another physical particle family"))
		}
		row, err = e.state.tree.captureCurrentPhysicalLegacyParticleDraw(e.state.item, e.state.node,
			func() (RestShape, error) {
				return e.state.tree.surfaceForCurrentPhysicalParticle(e.state.node, e.state.item.Object)
			})
	} else {
		row, err = e.state.tree.CaptureCurrentLegacyParticleDraw(e.state.item)
	}
	if err != nil {
		return nil, e.fail(err)
	}
	e.rememberSurface(row.draw.shape, row.surfaceErr, row.streams.Active != 0)
	return row, nil
}

func (e CurrentSourceDrawMaterial) CaptureRigidSurface(pose *Pose, index int) (RestShape, error) {
	if err := e.beginCapture(); err != nil {
		return RestShape{}, err
	}
	s := e.state
	if s.item.Particle || s.item.LegacyParticle || pose == nil || pose.current == nil ||
		pose.current.tree != s.tree || !pose.current.rawShaderDraw || pose.current.cullBound != s.item.cull ||
		pose.current.root != s.item.View.Root || pose.current.space != s.item.View.Space ||
		pose.current.importIndex != s.item.View.Import || index < 0 || index >= len(pose.Shapes) ||
		pose.Shapes[index].Object != uint32(s.item.Object) {
		return RestShape{}, e.fail(unsupportedCurrent("SOURCE rigid material requires its already observed exact Pose occurrence"))
	}
	if err := pose.current.cull.CheckRow(index, s.item); err != nil {
		return RestShape{}, e.fail(err)
	}
	family, err := s.tree.ClassifyCurrentRigidDraw(s.item)
	if err != nil {
		return RestShape{}, e.fail(err)
	}
	if family != CurrentRigidDrawSource {
		return RestShape{}, e.fail(unsupportedCurrent("SOURCE rigid material requires physical NULL B8/BC"))
	}
	memo := &currentPropertyObservationMemo{textures: new(currentSourceTextureMemo)}
	shape, err := captureCurrentDefaultDrawShape(pose.Shapes[index], s.node, memo)
	if err != nil {
		return RestShape{}, e.fail(err)
	}
	e.rememberSurface(shape, nil, true)
	return shape, nil
}

func (e CurrentSourceDrawMaterial) rememberSurface(shape RestShape, err error, active bool) {
	s := e.state
	s.surface, s.surfaceErr = shape, err
	if !active || err != nil {
		return
	}

	s.seal, s.sealErr = e.readSeal()
	if s.sealErr == nil {
		s.sealErr = s.seal.matchesSurface(shape)
	}
}

func (e CurrentSourceDrawMaterial) readSeal() (currentSourceDrawMaterialSeal, error) {
	return e.readMapSeal(0)
}

func (e CurrentSourceDrawMaterial) readMapSeal(index int) (currentSourceDrawMaterialSeal, error) {
	s, out := e.state, currentSourceDrawMaterialSeal{}
	if err := e.check(); err != nil {
		return out, err
	}
	out.properties, out.acSlot = s.node.unitProperties, s.node.geometryProperties
	if out.acSlot != nil {
		out.ac = out.acSlot.value
	}
	ac, err := currentPhysicalDrawPropertyState(s.node, out.acSlot, out.ac, "SOURCE BASE")
	if err != nil {
		return out, err
	}
	mapping, present, err := currentPhysicalNormalMap(ac, index)
	if err != nil {
		return out, err
	}
	if mapping == nil {
		if index == 0 && present && out.properties != nil {

			ref, _, err := currentShaderDrawProperty(ac, 8, "NiTexturingProperty")
			if err != nil {
				return out, err
			}
			out.property = ref.physicalProperty()
			if out.property == nil || out.property.texturing == nil || out.property.texturing.current != out.property {
				return out, unsupportedCurrent("SOURCE BASE lost its NULL Map0 Texturing owner")
			}
			if out.properties.reached(unitTexturing).physicalProperty() != out.property {
				return out, unsupportedCurrent("SOURCE BASE surface differs from its actual AC Texturing")
			}
			out.texturing = out.property.texturing
			return out, nil
		}
		return out, unsupportedCurrent("SOURCE BASE requires its reached non-NULL physical Map%d", index)
	}
	out.property, out.texturing = mapping.currentMap.property, mapping.currentMap.property.texturing
	if out.properties.reached(unitTexturing).physicalProperty() != out.property {
		return out, unsupportedCurrent("SOURCE BASE surface differs from its actual AC Texturing")
	}
	if mapping.sourceObserved || mapping.currentSource == nil {
		return out, unsupportedCurrent("SOURCE BASE lacks its actual owning texture slot")
	}
	slot := mapping.currentSource
	if slot.pending != nil || slot.releasing || slot.released {
		return out, unsupportedCurrent("SOURCE BASE texture slot has an unfinished lifetime")
	}
	out.source = slot.Borrow()
	if err := out.source.live(); err != nil {
		return out, err
	}
	if err := mapping.checkCurrentTextureTransformPointer(); err != nil {
		return out, err
	}
	if mapping.HasTransform {
		out.transformOwner = mapping.Transform.currentTextureValue().current.owner
		out.transformAllocation = mapping.Transform.current.allocation
	}
	out.mapping, out.mapOwner, out.sourceSlot = mapping, mapping.currentMap, slot
	out.value = sourceDrawMapValue(mapping)
	return out, nil
}

func (s currentSourceDrawMaterialSeal) matchesSurface(shape RestShape) error {
	return s.matchesMap(shape, 0)
}

func (s currentSourceDrawMaterialSeal) matchesMap(shape RestShape, index int) error {
	if shape.Texturing == nil || len(shape.Texturing.Textures) <= index {
		return unsupportedCurrent("SOURCE BASE has no captured Map%d", index)
	}
	frozen := shape.Texturing.Textures[index]
	if s.mapping == nil && index == 0 {
		if frozen.currentMap != nil || frozen.Enabled || frozen.HasTransform || frozen.currentSource != nil ||
			frozen.sourceObserved || len(shape.TextureFiles) != 0 && shape.TextureFiles[0] != "" {
			return unsupportedCurrent("SOURCE material lost its captured NULL Map0")
		}
		return nil
	}
	if frozen.currentMap != nil || !frozen.mapFlagsObserved || sourceDrawMapValue(&frozen) != s.value {
		return unsupportedCurrent("SOURCE material changed its captured Map%d operands", index)
	}
	if !frozen.sourceObserved || frozen.currentSource != nil {
		return unsupportedCurrent("SOURCE BASE has no frozen texture identity")
	}
	var texture CurrentTextureReference
	if frozen.sourceObservation != nil {
		texture.source = frozen.sourceObservation.identity
	}
	if frozen.knownSourceObservation != nil {
		texture.source = frozen.knownSourceObservation.identity
	}
	if frozen.renderedObservation != nil {
		texture.rendered = frozen.renderedObservation.identity
	}
	if texture != s.source {
		return unsupportedCurrent("SOURCE BASE differs from its captured texture owner")
	}
	return nil
}

func (e CurrentSourceDrawMaterial) PrepareBaseSampler(sample func(filter, clamp uint32) (CurrentOrdinaryBaseSamplerInput, error)) (RestShape, CurrentOrdinaryBaseSamplerInput, error) {
	return e.prepareSurface(sample, nil)
}

func (e CurrentSourceDrawMaterial) PrepareBaseLayers(sample func(filter, clamp uint32) (CurrentOrdinaryBaseSamplerInput, error)) (RestShape, [3]CurrentOrdinaryBaseSamplerInput, error) {
	var layers [3]CurrentOrdinaryBaseSamplerInput
	shape, _, err := e.prepareSurface(sample, &layers)
	if err != nil {
		return RestShape{}, [3]CurrentOrdinaryBaseSamplerInput{}, err
	}
	return shape, layers, nil
}

func (e CurrentSourceDrawMaterial) prepareSurface(sample func(filter, clamp uint32) (CurrentOrdinaryBaseSamplerInput, error), layers *[3]CurrentOrdinaryBaseSamplerInput) (RestShape, CurrentOrdinaryBaseSamplerInput, error) {
	zero := CurrentOrdinaryBaseSamplerInput{}
	if err := e.check(); err != nil {
		return RestShape{}, zero, e.fail(err)
	}
	s := e.state
	if !s.captured || s.preparing || s.prepared || sample == nil {
		return RestShape{}, zero, e.fail(unsupportedCurrent("SOURCE BASE preparation requires one captured occurrence and one sampler callback"))
	}
	if s.surfaceErr != nil {
		return RestShape{}, zero, e.fail(s.surfaceErr)
	}
	if s.sealErr != nil {
		return RestShape{}, zero, e.fail(s.sealErr)
	}
	if s.seal.mapping == nil {
		return RestShape{}, zero, e.fail(unsupportedCurrent("SOURCE BASE was not reached by this capture"))
	}
	s.preparing = true
	var input CurrentOrdinaryBaseSamplerInput
	var err error
	if layers == nil {
		input, err = e.prepareCapturedBase(sample)
	} else {
		err = e.prepareLayers(sample, layers)
		input = layers[0]
	}
	if err != nil {
		return RestShape{}, zero, e.fail(err)
	}

	shape := s.surface
	texture := *shape.Texturing
	texture.Textures = slices.Clone(texture.Textures)
	for i, t := range texture.Textures {
		if i >= 3 || (i != 0 && layers == nil) {
			break
		}
		if !t.Enabled || !t.HasTransform {
			continue
		}
		physical := s.seal.texturing.Textures[i]
		texture.Textures[i].Transform = physical.Transform.snapshotCurrentTextureTransform()
	}
	shape.Texturing = &texture
	s.preparing, s.prepared = false, true
	return shape, input, nil
}

func (e CurrentSourceDrawMaterial) prepareCapturedBase(sample func(filter, clamp uint32) (CurrentOrdinaryBaseSamplerInput, error)) (CurrentOrdinaryBaseSamplerInput, error) {
	now, err := e.readSeal()
	if err != nil {
		return CurrentOrdinaryBaseSamplerInput{}, err
	}
	if now != e.state.seal {
		return CurrentOrdinaryBaseSamplerInput{}, unsupportedCurrent("SOURCE BASE changed its captured physical owners or operands")
	}
	return e.prepareMap(0, now, sample)
}

func (e CurrentSourceDrawMaterial) prepareLayers(sample func(filter, clamp uint32) (CurrentOrdinaryBaseSamplerInput, error), layers *[3]CurrentOrdinaryBaseSamplerInput) error {
	maps := e.state.surface.Texturing.Textures
	var reached [3]currentSourceDrawMaterialSeal
	for _, i := range [...]int{1, 0, 2} {
		var err error
		if i == 0 {
			layers[i], err = e.prepareCapturedBase(sample)
		} else {
			if i >= len(maps) || !maps[i].Enabled {
				continue
			}
			var before currentSourceDrawMaterialSeal
			before, err = e.readMapSeal(i)
			if err != nil {
				return err
			}
			if err = before.matchesMap(e.state.surface, i); err != nil {
				return err
			}
			layers[i], err = e.prepareMap(i, before, sample)
		}
		if err != nil {
			return err
		}

		for j := range reached {
			if reached[j].mapping == nil {
				continue
			}
			now, err := e.readMapSeal(j)
			if err != nil {
				return err
			}
			if now != reached[j] {
				return unsupportedCurrent("SOURCE Map%d preparation changed Map%d", i, j)
			}
		}
		reached[i], err = e.readMapSeal(i)
		if err != nil {
			return err
		}
	}
	return nil
}

func (e CurrentSourceDrawMaterial) prepareMap(index int, now currentSourceDrawMaterialSeal, sample func(filter, clamp uint32) (CurrentOrdinaryBaseSamplerInput, error)) (CurrentOrdinaryBaseSamplerInput, error) {
	input, err := sample(now.value.filter, now.value.clamp)
	if err != nil {
		return CurrentOrdinaryBaseSamplerInput{}, err
	}
	after, err := e.readMapSeal(index)
	if err != nil {
		return CurrentOrdinaryBaseSamplerInput{}, err
	}
	if after != now {
		return CurrentOrdinaryBaseSamplerInput{}, unsupportedCurrent("SOURCE sampler callback changed its physical owners or operands")
	}
	if input.Filter != now.value.filter || input.Clamp != now.value.clamp {
		return CurrentOrdinaryBaseSamplerInput{}, unsupportedCurrent("SOURCE sampler differs from actual Map%d Filter/Clamp", index)
	}
	if _, _, err = currentNormalTextureMatrix(now.mapping); err != nil {
		return CurrentOrdinaryBaseSamplerInput{}, err
	}
	return input, nil
}

func (e CurrentSourceDrawMaterial) PrepareDecalSurface(sample func(filter, clamp uint32) (CurrentOrdinaryBaseSamplerInput, error)) (RestShape, error) {
	const decal = 6
	if err := e.check(); err != nil {
		return RestShape{}, e.fail(err)
	}
	if !e.state.captured || e.state.preparing || e.state.prepared || sample == nil {
		return RestShape{}, e.fail(unsupportedCurrent("SOURCE DECAL requires a fresh surface and sampler"))
	}
	before, err := e.readMapSeal(decal)
	if err != nil {
		return RestShape{}, e.fail(err)
	}
	if err = before.matchesMap(e.state.surface, decal); err != nil {
		return RestShape{}, e.fail(err)
	}
	s := e.state
	var shape RestShape
	if s.seal.mapping == nil {
		if s.surfaceErr != nil || s.sealErr != nil {
			return RestShape{}, e.fail(errors.Join(s.surfaceErr, s.sealErr))
		}
		base, err := e.readSeal()
		if err != nil {
			return RestShape{}, e.fail(err)
		}
		if base != s.seal || base.property != before.property {
			return RestShape{}, e.fail(unsupportedCurrent("SOURCE DECAL0 changed the NULL Map0 owner"))
		}
		shape = s.surface
		texture := *shape.Texturing
		texture.Textures = slices.Clone(texture.Textures)
		shape.Texturing, s.prepared = &texture, true
	} else {
		shape, _, err = e.PrepareBaseSampler(sample)
		if err != nil {
			return RestShape{}, err
		}
	}
	now, err := e.readMapSeal(decal)
	if err != nil {
		return RestShape{}, e.fail(err)
	}
	if now != before {
		return RestShape{}, e.fail(unsupportedCurrent("SOURCE BASE preparation changed DECAL0"))
	}
	if _, _, err = currentNormalTextureMatrix(now.mapping); err != nil {
		return RestShape{}, e.fail(err)
	}
	if now.mapping.HasTransform {

		shape.Texturing.Textures[decal].Transform = now.mapping.Transform.snapshotCurrentTextureTransform()
	}
	return shape, nil
}
