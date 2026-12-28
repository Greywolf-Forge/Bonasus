// SPDX-License-Identifier: MIT
package nap

import "errors"

func (c *currentTimeController) physicalTextureDescriptor() (string, error) {
	if c == nil || c.life.terminal || c.life.snapshot || c.texture == nil {
		return "", unsupportedCurrent("physical Texture descriptor lacks its live typed controller")
	}
	t := c.texture
	if t.nameBuffer != nil {
		if !t.nameInitialized {
			return "", unsupportedCurrent("physical Texture descriptor retains an unformatted name allocation")
		}
		return sourceCString(string(t.nameBuffer)), nil
	}
	t.nameBuffer = make([]byte, 50)
	name, err := currentTextureControllerDescriptor(t.shader, t.slot, t.operation)
	if err != nil {
		return "", err
	}
	copy(t.nameBuffer, name)
	t.nameBuffer[len(name)] = 0
	t.nameInitialized = true
	return name, nil
}

func (c *currentTimeController) syncPhysicalTextureTarget() {
	if c.texture == nil {
		return
	}
	c.texture.target = nil
	c.texture.targetAV = currentTextureAVTarget{}
	if c.propertyTarget != nil {
		c.texture.target = c.propertyTarget.texturing
	} else if c.target != nil {
		c.texture.targetAV = currentTextureAVTarget{origin: c.target.origin, occurrence: c.target.occurrence}
	}
}

func (c *currentTimeController) updatePhysicalTexture(caller float32, cache *InlineTimeCache, blendSample currentBlendFloatSample) error {
	if c == nil || c.life.kind != "NiTextureTransformController" || c.life.terminal || c.life.snapshot ||
		c.texture == nil || c.state == nil {
		return unsupportedCurrent("physical Texture Update lacks its live controller/suffix")
	}
	return c.updateTextureState(caller, cache, blendSample, nil)
}

func (c *currentTimeController) updateTextureState(caller float32, cache *InlineTimeCache, blendSample currentBlendFloatSample, snapshot *InlinePlayback) error {
	var sample func(float32) (float32, bool, error)
	if c.input != nil || c.scalar != nil || c.singleBlend != nil {
		sample = func(at float32) (float32, bool, error) {

			if c.input != nil || c.scalar != nil && c.singleBlend != nil {
				return 0, false, unsupportedCurrent("physical Texture +34 lacks its qualified Float receiver")
			}
			var value float32
			var valid bool
			var err error
			if c.singleBlend != nil {
				b := c.singleBlend
				if b.life == nil || b.life.terminal || b.life.snapshot != (snapshot != nil) || b.life.kind != "NiBlendFloatInterpolator" {
					return 0, false, unsupportedCurrent("physical Texture +34 is not a live Float Blend")
				}
				if snapshot != nil && (b.life.references != 0 || b.attachment != nil || b.removal != nil) {
					return 0, false, unsupportedCurrent("snapshot Texture Blend retains an unresolved owner operation")
				}
				if blendSample == nil {
					blendSample = func(*trackBinding, float32) (float32, bool, error) {
						return 0, false, unsupportedCurrent("physical Texture populated Blend requires its existing Actor Float bank")
					}
				}
				value, valid, err = b.sampleFloat(at, blendSample)
			} else {
				p := c.scalar
				if p == nil || p.life.terminal || p.life.snapshot != (snapshot != nil) || !p.loaded ||
					p.life.kind != "NiFloatInterpolator" || p.floating == nil {
					return 0, false, unsupportedCurrent("physical Texture +34 lost its live Float state")
				}
				if snapshot != nil {
					if err = requireSnapshotTextureFloat(p); err != nil {
						return 0, false, err
					}
					if snapshot.floats[int32(p.record)] != p.floating {
						return 0, false, unsupportedCurrent("snapshot Texture Float is outside its copied playback bank")
					}
				}
				if _, err = p.data.Borrow().Track(); err != nil {
					return 0, false, err
				}
				value, valid, err = p.floating.sample(at)
			}
			if err != nil || !valid {
				return value, valid, err
			}
			if snapshot == nil && c.texture.cached == nil && (c.target != nil ||
				c.propertyTarget != nil && c.propertyTarget.texturing == nil) {
				return value, valid, unsupportedCurrent("physical Texture reached an unqualified Target descriptor read after Float/blend")
			}
			if snapshot != nil && c.texture.cached != nil {

				if err = snapshot.requireTextureSnapshotDescriptor(c.texture.cached); err != nil {
					return value, valid, err
				}
			}
			return value, valid, nil
		}
	}
	var lookup currentTextureLookup
	if snapshot != nil {
		lookup = snapshot.lookupTextureSnapshotDescriptor
	}
	return c.texture.update(c.state, c.clock, caller, cache, sample, lookup)
}

func (p *InlinePlayback) storeTextureSnapshot(id int32, value *currentTextureController) {
	if p.source != nil {
		for j := range p.source.channels {
			ch := &p.source.channels[j]
			if ch.controller == id && ch.physicalController != nil && ch.physicalController.texture != nil && value != nil {
				*ch.physicalController.texture = *value
				value = ch.physicalController.texture
				break
			}
		}
	}
	p.textureControllers[id] = value
}

func (a *currentControllerBank) samplePhysicalManagedTexture(producer *currentManagedController, caller float32) error {
	c := producer.physical
	if c == nil || c.texture == nil || c.clock.Flags&0x20 == 0 {
		return errors.New("managed physical Texture lost its controller")
	}
	if len(producer.targets) != 1 || producer.targets[0].blend != c.singleBlend || c.singleBlend == nil {
		return errors.New("managed physical Texture lost its borrowed Blend alias")
	}
	return c.updatePhysicalTexture(caller, nil, a.sampleSequenceFloat)
}
