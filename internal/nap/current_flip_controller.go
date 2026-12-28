// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/pc24"
)

type currentFlipController struct {
	sources  []int32
	textures []CurrentTextureSlot
	index    int32
	slot     uint32
}

const currentFlipShaderSlot = 0x400

func (s *currentSourceStream) loadFlipController(r *kfReader, c *currentTimeController) (*KFController, *KFControlFields, error) {
	if c == nil || c.flip == nil || c.life.terminal || c.life.snapshot {
		return nil, nil, unsupportedCurrent("SOURCE Flip Load lacks its physical factory receiver")
	}
	legacy := r.version < 0x0a010068
	load := s.loadTimeController
	if legacy {
		load = s.loadTimeControllerBase
	}
	wire, err := load(r, c)
	if err != nil {
		return nil, nil, err
	}
	fields := &KFControlFields{TextureSlot: r.word()}
	if legacy {
		fields.AccumTime, fields.Delta = r.f(), r.f()
	}
	fields.Sources = r.referenceList("source")
	if r.err != nil {
		return wire, fields, r.err
	}
	c.flip.slot, c.flip.sources = fields.TextureSlot, fields.Sources
	if legacy {
		err = c.buildFlipInput(fields.AccumTime, fields.Delta)
	}
	return wire, fields, err
}

func (c *currentTimeController) buildFlipInput(at, delay float32) error {
	data, err := newCurrentKeyData("NiFloatData")
	if err != nil {
		return err
	}
	count := len(c.flip.sources)
	if count > 0 {
		c.clock.Start = at
		data.track.Mode = 5
		for i := range count {
			data.track.Keys = append(data.track.Keys, KFKey{Time: at, Value: [4]float32{float32(i)}})
			at = float32(pc24.Add(float64(at), float64(delay)))
		}
		data.track.Keys = append(data.track.Keys, KFKey{Time: at, Value: [4]float32{float32(count - 1)}})
		c.clock.Stop = at
		if data.stride, err = currentKeyDataStride(data.life.kind, data.track.Mode); err != nil {
			return err
		}
		data.payloadPresent = true
	}
	data.loaded = true
	*c.state = newInlineState(c.clock)
	input, err := newCurrentScalarInterpolator("NiFloatInterpolator")
	if err != nil {
		return err
	}
	input.record = c.record
	if err := input.data.Set(CurrentKeyDataReference{data}); err != nil {
		return err
	}
	input.loaded = true
	if err := setCurrentScalarInput(&c.scalar, input); err != nil {
		return err
	}
	return collapseCurrentPhysicalFloat(input)
}

func (s *currentSourceStream) linkFlipController(c *currentTimeController) error {
	if c.target == nil && c.propertyTarget == nil {
		return nil
	}
	c.flip.textures = make([]CurrentTextureSlot, len(c.flip.sources))
	for i, record := range c.flip.sources {
		ref, err := s.textureForRecord(record)
		if err != nil {
			return err
		}
		if err := c.flip.textures[i].Set(ref.Texture()); err != nil {
			return err
		}
	}
	return nil
}

func (f *currentFlipController) copyFrom(source *currentFlipController) error {
	f.slot = source.slot
	f.textures = make([]CurrentTextureSlot, len(source.textures))
	for i := range source.textures {
		if err := f.textures[i].Set(source.textures[i].Borrow()); err != nil {
			return err
		}
	}
	return nil
}

func (f *currentFlipController) release() error {
	for i := range f.textures {
		if err := f.textures[i].Release(); err != nil {
			return err
		}
	}
	return nil
}

func (i *CurrentImport) samplePhysicalFlip(id int32, at float32) (bool, error) {
	if i == nil || !i.physicalSource {
		return false, nil
	}
	records := i.rig.geometry.Walk.Records
	if id < 0 || int(id) >= len(records) || records[id].Type != "NiFlipController" {
		return false, nil
	}
	ref, err := i.ControllerReference(int(id))
	if err != nil {
		return true, err
	}
	return true, ref.controller.updatePhysicalFlip(at, i.tree.clock)
}

func (c *currentTimeController) updatePhysicalFlip(at float32, cache *InlineTimeCache) error {
	if c == nil || c.flip == nil || c.life.terminal || c.life.snapshot || !c.loaded || !c.linked || c.state == nil {
		return unsupportedCurrent("physical Flip Update requires its live loaded/linked controller")
	}
	if c.clock.Flags&0x20 != 0 {
		c.state.scaled = currentBlendUnset
	} else if _, changed, err := c.state.checkTime(c.clock, at, cache); err != nil || !changed {
		return err
	}
	if c.singleBlend != nil {
		return unsupportedCurrent("physical Flip requires the Float producer of its managed Blend")
	}
	p := c.scalar
	if p == nil {
		return nil
	}
	if p.life.terminal || p.life.snapshot || p.life.kind != "NiFloatInterpolator" {
		return unsupportedCurrent("physical Flip reached an unqualified Float input")
	}
	if err := p.prepare(); err != nil {
		return err
	}
	value, valid, err := p.floating.sample(c.state.scaled)
	if err != nil || !valid {
		return err
	}
	c.flip.index = currentFlipIndex(value, len(c.flip.textures))
	return c.storeFlipTexture()
}

func currentFlipIndex(value float32, count int) int32 {
	at := pc24.Add(float64(value), float64(math.Float32frombits(0x3c23d70a)))
	index := int32(math.MinInt32)
	if at > math.MinInt32 && at <= math.MaxInt32 {
		index = int32(at)
	}
	if uint32(index) >= uint32(count) {
		index = int32(count) - 1
	}
	return index
}

func (c *currentTimeController) storeFlipTexture() error {
	if c.target == nil && c.propertyTarget == nil {
		return nil
	}
	p := c.propertyTarget
	if p == nil || p.texturing == nil || p.terminal || p.retired || p.normalFreed || p.pendingMap != nil || p.mapReplacement != nil {
		return unsupportedCurrent("physical Flip requires its live TexturingProperty Target")
	}
	f := c.flip
	var descriptor *NIFTextureDescriptorRaw
	if maps := p.texturing.Textures; f.slot < uint32(len(maps)) {
		descriptor = &maps[f.slot]
	} else if maps, slot := p.texturing.ShaderTextures, f.slot-currentFlipShaderSlot; slot < uint32(len(maps)) {
		descriptor = &maps[slot].Texture
	}
	if descriptor == nil || !descriptor.Enabled {
		return nil
	}
	if f.index < 0 {
		return unsupportedCurrent("physical Flip reached a value without any texture")
	}
	return descriptor.SetCurrentTexture(f.textures[f.index].Borrow())
}
