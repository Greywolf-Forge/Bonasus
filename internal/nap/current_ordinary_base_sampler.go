// SPDX-License-Identifier: MIT
package nap

type CurrentOrdinaryBaseSamplerInput struct {
	Filter, Clamp      uint32
	Min, Mag, Mip      uint32
	AddressU, AddressV uint32
}

func (r CurrentShaderDrawRole) PrepareOrdinaryBaseTexture(sample func(uint32, uint32) (CurrentOrdinaryBaseSamplerInput, error)) error {
	if c := r.ordinaryCapture(); c == nil || c.family != 0 {
		return nil
	}
	s := r.state
	if !s.walking || s.reached == nil || s.item.View.Import < 0 || s.item.LegacyParticle || s.reached.shader != nil {
		return nil
	}
	family, err := s.tree.ClassifyCurrentRigidDraw(s.item)
	if err != nil {
		return err
	}
	switch family {
	case CurrentRigidDrawParticles:
		active, err := (CurrentAVReference{node: s.reached}).ParticleSystemActiveCount()
		if err != nil || active == 0 {
			return err
		}
	case CurrentRigidDrawSource:
	default:
		return nil
	}
	return r.WithGeometryTextureExecution(s.object, func(e CurrentGeometryTextureExecution) error {
		base, _, err := e.readMap(0)
		if err != nil || base == nil {
			return err
		}
		if err = e.prepareOrdinaryMap(0, base, sample); err != nil {
			return err
		}
		if family != CurrentRigidDrawSource {
			return nil
		}

		now, _, err := e.readMap(0)
		if err != nil {
			return err
		}
		if now != base {
			return unsupportedCurrent("ordinary BASE changed before its GLOW stage")
		}
		texture := now.currentMap.property.texturing
		if texture.ApplyMode != 2 || len(texture.Textures) <= 4 || !texture.Textures[4].Enabled || !texture.Textures[4].HasTransform {
			return nil
		}
		glow, _, err := e.readMap(4)
		if err != nil {
			return err
		}
		if glow == nil {
			return unsupportedCurrent("animated GLOW lost its physical Map4")
		}
		return e.prepareOrdinaryMap(4, glow, sample)
	})
}

func (e CurrentGeometryTextureExecution) prepareOrdinaryMap(slot int, mapping *NIFTextureDescriptorRaw, sample func(uint32, uint32) (CurrentOrdinaryBaseSamplerInput, error)) error {
	if !mapping.HasTransform {
		return nil
	}

	source := mapping.currentSource.Borrow()
	class, err := source.Class()
	if err != nil || class != CurrentTextureSource {
		return err
	}
	if sample == nil {
		return unsupportedCurrent("transformed ordinary Map%d requires its renderer sampler", slot)
	}
	physical := mapping.currentMap
	words, err := sample(mapping.Filter, mapping.Clamp)
	if err != nil {
		return err
	}
	now, _, err := e.readMap(slot)
	if err != nil {
		return err
	}
	if now != mapping || now.currentMap != physical || now.currentSource.Borrow() != source || !now.HasTransform {
		return unsupportedCurrent("ordinary sampler changed its transformed Map%d", slot)
	}
	if err := e.captureOrdinarySampler(slot, words); err != nil {
		return err
	}
	_, present, err := e.GetNormalTextureMatrix(slot)
	if err == nil && !present {
		return unsupportedCurrent("transformed ordinary Map%d lost its matrix", slot)
	}
	return err
}

func (e CurrentGeometryTextureExecution) ordinaryBaseSamplerCapture() (*currentOrdinaryShaderRoleCapture, error) {
	if err := e.check(); err != nil {
		return nil, err
	}
	role := e.state.role
	request := role.parameters
	if request == nil || request.request == nil || request.request.ordinary == nil {
		return nil, nil
	}
	if !request.applied || request.closed || request.tree != role.tree || request.request != role.tree.plotCloneRequest {
		return nil, unsupportedCurrent("ordinary sampler lost its actual open parameter request")
	}
	c := request.request.ordinary
	if c.failure != nil {
		return c, c.failure
	}
	if role.cullCall == nil || role.cullCall != role.tree.ordinaryCull || !role.cullCall.active ||
		!role.cullCall.complete || role.cullCall.projection != c.projection {
		return c, unsupportedCurrent("ordinary sampler lost its completed physical Cull")
	}
	if c.family != 0 {
		return nil, nil
	}
	if !c.walked || c.active || c.full || c.stopped || c.capture == nil {
		return c, unsupportedCurrent("ordinary sampler is outside its reached packet prefix")
	}
	if role.cull != role.item.cull {
		return c, unsupportedCurrent("ordinary sampler changed its current row span")
	}
	if err := c.projection.CheckRow(c.visited, role.item); err != nil {
		return c, err
	}
	if err := role.item.cull.validateItem(role.tree, role.item); err != nil {
		return c, err
	}
	return c, nil
}

func (e CurrentGeometryTextureExecution) OrdinaryPacketPrefixActive() (bool, error) {
	c, err := e.ordinaryBaseSamplerCapture()
	return c != nil && err == nil, err
}

func (e CurrentGeometryTextureExecution) CaptureOrdinaryBaseSampler(input CurrentOrdinaryBaseSamplerInput) error {
	return e.captureOrdinarySampler(0, input)
}

func (e CurrentGeometryTextureExecution) captureOrdinarySampler(slot int, input CurrentOrdinaryBaseSamplerInput) error {
	c, err := e.ordinaryBaseSamplerCapture()
	if err != nil {
		if c != nil {
			return c.fail(err)
		}
		return err
	}
	if c == nil {
		return unsupportedCurrent("ordinary sampler requires an active packet prefix")
	}
	if slot != 0 && slot != 4 {
		return c.fail(unsupportedCurrent("unsupported ordinary sampler slot %d", slot))
	}
	if (slot == 0 && c.pendingBaseSet) || (slot == 4 && c.pendingGlowSampler != nil) {
		return c.fail(unsupportedCurrent("ordinary sampler already has an input for this occurrence"))
	}
	item := e.state.role.item
	if (c.pendingBaseSet || c.pendingGlowSampler != nil) && c.pendingBaseItem != item {
		return c.fail(unsupportedCurrent("ordinary sampler changed its occurrence"))
	}
	mapping, _, err := e.readMap(slot)
	if err != nil {
		return c.fail(err)
	}
	if mapping == nil {
		return c.fail(unsupportedCurrent("ordinary sampler requires its actual non-NULL Map%d", slot))
	}
	if mapping.Filter != input.Filter || mapping.Clamp != input.Clamp {
		return c.fail(unsupportedCurrent("ordinary sampler input differs from actual Map%d Filter/Clamp", slot))
	}
	c.pendingBaseItem = item
	if slot == 0 {
		c.pendingBaseSampler, c.pendingBaseSet = input, true
	} else {
		c.pendingGlowSampler = &input
	}
	return nil
}

func (c *currentOrdinaryShaderRoleCapture) clearPendingBaseSampler() {
	c.pendingBaseSampler = CurrentOrdinaryBaseSamplerInput{}
	c.pendingBaseItem = CurrentDrawObject{}
	c.pendingBaseSet = false
	c.pendingGlowSampler = nil
}

func (c *currentOrdinaryShaderRoleCapture) captureBaseSampler(base *currentDrawObservation) error {
	if !c.pendingBaseSet && c.pendingGlowSampler == nil {
		return nil
	}
	if c.pendingBaseItem != c.item {
		return unsupportedCurrent("ordinary sampler pending input belongs to another occurrence")
	}
	texture := base.shape.Texturing
	matches := func(slot int, input CurrentOrdinaryBaseSamplerInput) bool {
		return texture != nil && len(texture.Textures) > slot && texture.Textures[slot].Enabled &&
			texture.Textures[slot].Filter == input.Filter && texture.Textures[slot].Clamp == input.Clamp
	}
	if c.pendingBaseSet && !matches(0, c.pendingBaseSampler) {
		return unsupportedCurrent("ordinary sampler input differs from its frozen Map0 operands")
	}
	if glow := c.pendingGlowSampler; glow != nil {
		if !matches(4, *glow) || !texture.Textures[4].HasTransform || texture.ApplyMode != 2 {
			return unsupportedCurrent("ordinary sampler input differs from its frozen Map4 operands")
		}
		base.ordinaryGlowSampler = glow
	}
	base.ordinaryBaseSampler, base.ordinaryBaseSamplerSet = c.pendingBaseSampler, c.pendingBaseSet
	c.clearPendingBaseSampler()
	return nil
}

func (o *currentDrawObservation) OrdinaryBaseSampler() (CurrentOrdinaryBaseSamplerInput, bool) {
	if o == nil {
		return CurrentOrdinaryBaseSamplerInput{}, false
	}
	return o.ordinaryBaseSampler, o.ordinaryBaseSamplerSet
}
func (o *CurrentLegacyParticleDrawObservation) OrdinaryBaseSampler() (CurrentOrdinaryBaseSamplerInput, bool) {
	if o == nil {
		return CurrentOrdinaryBaseSamplerInput{}, false
	}
	return o.draw.OrdinaryBaseSampler()
}

func (o *CurrentParticleDrawObservation) OrdinaryBaseSampler() (CurrentOrdinaryBaseSamplerInput, bool) {
	if o == nil {
		return CurrentOrdinaryBaseSamplerInput{}, false
	}
	return o.draw.OrdinaryBaseSampler()
}

func (o *CurrentRigidDrawObservation) OrdinaryGlowSampler() (CurrentOrdinaryBaseSamplerInput, bool) {
	if o == nil || o.ordinaryGlowSampler == nil {
		return CurrentOrdinaryBaseSamplerInput{}, false
	}
	return *o.ordinaryGlowSampler, true
}
