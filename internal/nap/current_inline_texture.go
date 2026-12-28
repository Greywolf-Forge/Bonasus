// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type currentTextureSelector struct {
	shader    bool
	slot      uint16
	operation uint32
}

func isCurrentTextureController(r *NIFRecordRange) bool {
	return r.Type == "NiTextureTransformController" && r.Animation != nil && r.Animation.Version != 0
}

func loadCurrentTextureClock(clock KFController, version uint32) (KFController, error) {
	loaded, err := currentControllerLoadFlags(version, clock.Flags, 0x8c, clock.Backwards)
	if err != nil {
		return clock, err
	}
	clock.Flags, err = currentInterpControllerLoadFlags(version, loaded.flags, clock.ManagerControlledByte)
	return clock, err
}

func bindCurrentTextureController(records []NIFRecordRange, owner, id int32) (inlineChannel, error) {
	ch := inlineChannel{controller: id, node: -1, property: owner}
	if id < 0 || int(id) >= len(records) || owner < 0 || int(owner) >= len(records) {
		return ch, errors.New("texture controller owner/input outside source")
	}
	r := &records[id]
	motion := r.TextureMotion
	if !isCurrentTextureController(r) || motion == nil || motion.Target < -1 || int(motion.Target) >= len(records) || motion.Interpolator < -1 || int(motion.Interpolator) >= len(records) || motion.Data < -1 || int(motion.Data) >= len(records) {
		return ch, fmt.Errorf("invalid CURRENT texture controller #%d owner/input", id)
	}

	if motion.Target != owner && (motion.Interpolator >= 0 || motion.Data >= 0) {
		return ch, unsupportedCurrent("texture controller #%d drives target #%d from the chain of #%d", id, motion.Target, owner)
	}
	if records[owner].Type != "NiTexturingProperty" {
		return ch, unsupportedCurrent("texture controller #%d requires its %s target operator", id, records[owner].Type)
	}
	if !finite32(motion.Frequency) || !finite32(motion.Phase) || !finite32(motion.Start) || !finite32(motion.Stop) {
		return ch, errors.New("nonfinite CURRENT texture controller clock")
	}
	var err error
	ch.clock, err = loadCurrentTextureClock(motion.KFController, r.Animation.Version)
	if err != nil {
		return ch, err
	}
	ch.textureInput = &currentTextureSelector{shader: motion.ShaderMap, slot: uint16(motion.Slot), operation: motion.Member}
	if r.Animation.Version < 0x0a010068 {
		if motion.Interpolator != -1 {
			return ch, errors.New("legacy texture controller has a serialized interpolator")
		}
		var data *KFRecord
		if motion.Data >= 0 {
			record := &records[motion.Data]
			data = &KFRecord{Type: record.Type, Track: record.FloatData}
		}
		ch.floatInput, err = currentLegacyFloatInput(id, data)
	} else if motion.Interpolator >= 0 {
		ch.floatInput, err = bindCurrentFloat(records, motion.Interpolator)
	}

	return ch, err
}

func (p *InlinePlayback) prepareCurrentTextureControllers() {
	p.textureControllers = make(map[int32]*currentTextureController)
	for _, ch := range p.source.channels {
		if ch.textureInput == nil || p.textureControllers[ch.controller] != nil {
			continue
		}
		v := ch.textureInput
		c := &currentTextureController{shader: v.shader, slot: v.slot, operation: v.operation}
		c.setTarget(p.Pose.textures[ch.property])
		p.textureControllers[ch.controller] = c
	}
}
func (p *InlinePlayback) sampleCurrentTexture(c *inlineChannel, state *inlineState, caller float32, cache *InlineTimeCache) error {
	controller := p.textureControllers[c.controller]
	if controller == nil {
		return fmt.Errorf("missing physical CURRENT texture controller #%d", c.controller)
	}
	var sample func(float32) (float32, bool, error)
	if c.floatInput != nil {
		sample = func(at float32) (float32, bool, error) { return p.sampleCurrentFloat(c.floatInput, at) }
	}
	var err error
	if c.physicalController != nil {
		if c.physicalController.life.snapshot {
			err = p.updateSnapshotTexture(c.physicalController, caller, cache, nil)
		} else {
			err = c.physicalController.updatePhysicalTexture(caller, cache, nil)
		}
	} else {
		err = controller.update(state, c.clock, caller, cache, sample, nil)
	}
	if err != nil && p.recordPropertyError(c, err) {
		return nil
	}
	return err
}

func (p *InlinePlayback) cloneCurrentTextureControllers(source *InlinePlayback) {
	p.textureControllers = make(map[int32]*currentTextureController, len(source.textureControllers))
	rebase := currentTextureSnapshotRebaser(p.Pose, source.Pose)
	for id, old := range source.textureControllers {
		p.storeTextureSnapshot(id, rebase(old))
	}
}

func currentTextureSnapshotRebaser(target, source *Pose, owners ...map[*CurrentImport]*CurrentImport) func(*currentTextureController) *currentTextureController {
	var origins map[*CurrentImport]*CurrentImport
	if len(owners) > 0 {
		origins = owners[0]
	}
	properties := make(map[*NIFTexturingPropertyRaw]*NIFTexturingPropertyRaw)
	descriptors := make(map[*NIFTextureDescriptorRaw]*NIFTextureDescriptorRaw)
	if source != nil && target != nil {
		for id, old := range source.textures {
			value := target.textures[id]
			if old == nil || value == nil {
				continue
			}
			properties[old] = value
			for j := range old.Textures {
				if j < len(value.Textures) {
					descriptors[&old.Textures[j]] = &value.Textures[j]
				}
			}
			for j := range old.ShaderTextures {
				if j < len(value.ShaderTextures) {
					descriptors[&old.ShaderTextures[j].Texture] = &value.ShaderTextures[j].Texture
				}
			}
		}
	}
	return func(old *currentTextureController) *currentTextureController {
		if old == nil {
			return nil
		}
		copy := *old
		copy.nameBuffer = append([]byte(nil), old.nameBuffer...)
		copy.target, copy.cached = properties[old.target], descriptors[old.cached]
		if old.targetAV.origin != nil {
			copy.targetAV = currentTextureAVTarget{}
			if origin := origins[old.targetAV.origin]; origin != nil {
				copy.targetAV = currentTextureAVTarget{origin: origin, occurrence: old.targetAV.occurrence}
			} else {
				copy.issue = unsupportedCurrent("Texture snapshot requires the closure of its physical AV Target")
			}
		}
		if old.target != nil && copy.target == nil || old.cached != nil && copy.cached == nil {
			copy.issue = unsupportedCurrent("texture snapshot cannot rebase a descriptor outside its existing property bank")
		}
		return &copy
	}
}

func (p *InlinePlayback) cloneCurrentTextureAVTargets(source *InlinePlayback, origins map[*CurrentImport]*CurrentImport) {
	if p == nil || source == nil {
		return
	}
	var rebase func(*currentTextureController) *currentTextureController
	for id, old := range source.textureControllers {
		if old == nil || old.targetAV.origin == nil {
			continue
		}
		if rebase == nil {
			rebase = currentTextureSnapshotRebaser(p.Pose, source.Pose, origins)
		}
		if p.textureControllers == nil {
			p.textureControllers = make(map[int32]*currentTextureController)
		}
		p.storeTextureSnapshot(id, rebase(old))
	}
}
