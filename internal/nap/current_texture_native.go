// SPDX-License-Identifier: MIT
package nap

import "fmt"

func (p *InlinePlayback) cloneNativeTextureControllers(source *InlinePlayback) error {
	p.textureControllers = make(map[int32]*currentTextureController)
	properties := make(map[*NIFTexturingPropertyRaw]*NIFTexturingPropertyRaw)
	for id, old := range source.Pose.textures {
		if value := p.Pose.textures[id]; old != nil && value != nil {
			properties[old] = value
		}
	}
	for _, ch := range p.source.channels {
		if ch.textureInput == nil || p.textureControllers[ch.controller] != nil {
			continue
		}
		old := source.textureControllers[ch.controller]
		if old == nil {
			return fmt.Errorf("native texture controller #%d lacks its physical source", ch.controller)
		}
		copy := &currentTextureController{value: old.value, shader: old.shader, slot: old.slot, operation: old.operation}
		target := properties[old.target]
		if old.target != nil && target == nil {
			return fmt.Errorf("native texture controller #%d Target has no cloned physical property", ch.controller)
		}
		copy.setTarget(target)
		p.textureControllers[ch.controller] = copy
	}
	return nil
}
