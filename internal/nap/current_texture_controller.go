// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type currentTextureController struct {
	value           float32
	shader          bool
	slot            uint16
	operation       uint32
	target          *NIFTexturingPropertyRaw
	targetAV        currentTextureAVTarget
	cached          *NIFTextureDescriptorRaw
	issue           error
	nameBuffer      []byte
	nameInitialized bool
}

func (c *currentTextureController) setTarget(target *NIFTexturingPropertyRaw) {
	if c.target != target || c.targetAV.origin != nil {
		c.cached = nil
	}
	c.target = target
	c.targetAV = currentTextureAVTarget{}
}

type currentTextureAVTarget struct {
	origin     *CurrentImport
	occurrence int
}

func (c *currentTextureController) setAVTarget(target currentTextureAVTarget) {
	if c.target != nil || c.targetAV != target {
		c.cached = nil
	}
	c.target, c.targetAV = nil, target
}

func currentTextureDescriptor(target *NIFTexturingPropertyRaw, shader bool, slot uint16) (*NIFTextureDescriptorRaw, error) {
	if target == nil {
		return nil, nil
	}
	var descriptor *NIFTextureDescriptorRaw
	if shader {
		if len(target.ShaderTextures) > math.MaxUint16 {
			return nil, unsupportedCurrent("CURRENT shader texture array exceeds its physical WORD size")
		}
		if int(slot) >= len(target.ShaderTextures) {
			return nil, nil
		}
		descriptor = &target.ShaderTextures[slot].Texture
	} else {
		if int(slot) >= len(target.Textures) {
			return nil, unsupportedCurrent("CURRENT texture controller reaches normal descriptor read outside its physical array")
		}
		descriptor = &target.Textures[slot]
	}
	if !descriptor.Enabled {
		return nil, nil
	}
	return descriptor, nil
}

type currentTextureLookup func(*NIFTexturingPropertyRaw, bool, uint16) (*NIFTextureDescriptorRaw, error)

func (c *currentTextureController) update(state *inlineState, clock KFController, caller float32, cache *InlineTimeCache,
	sample func(float32) (float32, bool, error), lookup currentTextureLookup) error {
	if c == nil || state == nil {
		return errors.New("CURRENT texture controller lacks its physical state")
	}
	if c.issue != nil {
		return c.issue
	}
	if clock.Flags&0x20 != 0 {
		state.scaled = -math.MaxFloat32
	} else {
		_, changed, err := state.checkTime(clock, caller, cache)
		if err != nil || !changed {
			return err
		}
	}
	if sample == nil {
		return nil
	}
	value, valid, err := sample(state.scaled)
	if err != nil || !valid {
		return err
	}

	if c.cached == nil && c.targetAV.origin != nil {

		return unsupportedCurrent("managed Texture reached descriptor read on an unqualified physical AV target after Float/blend")
	}
	if c.cached == nil && c.target != nil {
		if lookup == nil {
			lookup = currentTextureDescriptor
		}
		c.cached, err = lookup(c.target, c.shader, c.slot)
		if err != nil {
			return err
		}
	}
	if c.cached == nil {
		return nil
	}
	return setCurrentTextureMember(c.cached, c.operation, value)
}
