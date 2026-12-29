// SPDX-License-Identifier: MIT
package nap

import (
	"maps"
	"slices"
)

func (p *InlinePlayback) CloneState() *InlinePlayback {
	return p.cloneStateWithAnimation(newCurrentAnimationSnapshot())
}

func (p *InlinePlayback) cloneStateWithXYZ(xyz currentXYZSnapshot) *InlinePlayback {
	animation := newCurrentAnimationSnapshot()
	animation.xyz = xyz
	return p.cloneStateWithAnimation(animation)
}

func (p *InlinePlayback) cloneStateWithAnimation(animation *currentAnimationSnapshot) *InlinePlayback {
	if p == nil {
		return nil
	}
	out := p.source.Instance()
	copy(out.states, p.states)
	out.managedStates = make(map[int32]*inlineState, len(p.managedStates))
	for id, state := range p.managedStates {
		copy := *state
		out.managedStates[id] = &copy
	}
	out.cloneCurrentBools(p)
	out.cloneCurrentNamedModifiers(p)
	out.cloneCurrentFloats(p)
	out.cloneCurrentPoints(p)
	out.cloneCurrentLookAts(p, animation)
	out.cloneCurrentTransforms(p, animation.xyz)
	out.pathBank = p.pathBank
	for id, input := range p.paths {
		out.paths[id] = animation.input(input)
	}
	out.cloneCurrentLegacyLookAts(p, animation)
	out.cloneCurrentMorphs(p, animation)
	out.snapshotControllerChannels(p, animation)
	out.nodes = maps.Clone(p.nodes)
	out.propertyErrors = maps.Clone(p.propertyErrors)
	out.materialRevisions = maps.Clone(p.materialRevisions)
	for id, current := range p.Pose.materials {
		value := *current
		if current.current != nil {
			out.materialRevisions[id] = current.current.materialRevision
		}
		value.current = nil
		if target := out.Pose.materials[id]; target != nil {
			*target = value
		} else {
			v := value
			out.Pose.materials[id] = &v
		}
	}
	for id, current := range p.Pose.textures {
		out.Pose.ownTextureSource(id, current)
		v := *current
		v.current = nil
		v.Textures = slices.Clone(current.Textures)
		v.ShaderTextures = slices.Clone(current.ShaderTextures)
		for n := range v.Textures {
			v.Textures[n].forgetReleasedSource()
			v.Textures[n].currentMap = nil
			v.Textures[n].Transform = v.Textures[n].Transform.snapshotCurrentTextureTransform()
		}
		for n := range v.ShaderTextures {
			v.ShaderTextures[n].Texture.forgetReleasedSource()
			v.ShaderTextures[n].Texture.currentMap = nil
			v.ShaderTextures[n].Texture.Transform = v.ShaderTextures[n].Texture.Transform.snapshotCurrentTextureTransform()
		}
		*out.Pose.textures[id] = v
	}
	out.cloneCurrentTextureControllers(p)
	return out
}

func cloneEmissionDemand(d *EmissionDemand) *EmissionDemand {
	if d == nil {
		return nil
	}
	out := *d
	out.Offsets = slices.Clone(d.Offsets)
	if d.DeclinationVariation != nil {
		v := *d.DeclinationVariation
		out.DeclinationVariation = &v
	}
	return &out
}

func (p *EmissionPlayback) CloneState() *EmissionPlayback {
	if p == nil || p.systemTime == nil {
		return nil
	}
	current := *p.systemTime
	return p.cloneStateWithSystemTime(&current)
}

func (p *EmissionPlayback) cloneStateWithSystemTime(current *float32) *EmissionPlayback {
	out := *p
	out.systemTime = current
	out.actions = nil
	out.snapshotImport, out.snapshotOccurrence = nil, -1
	if p.inputs != nil {
		out.inputIssue = unsupportedCurrent("emission snapshot requires its actual physical input owner remap")
	}
	out.ops = slices.Clone(p.ops)
	for i, state := range p.ops {
		if state.physical != nil {
			out.physicalSnapshotPending = true
		}
		out.ops[i].physical = nil
		if state.scratch != nil {
			storage := make([]float32, cap(state.scratch))
			copy(storage, state.scratch[:cap(state.scratch)])
			out.ops[i].scratch = storage[:len(state.scratch)]
		}
	}
	out.directions = maps.Clone(p.directions)
	out.first = cloneEmissionDemand(p.first)

	if p.first != nil && p.source != nil {
		for i, op := range p.source.ops {
			if i >= len(p.ops) || op.record != p.first.Controller {
				continue
			}
			scratch, offsets := p.ops[i].scratch, p.first.Offsets
			if len(scratch) == len(offsets) && cap(scratch) == cap(offsets) &&
				(cap(scratch) == 0 || &scratch[:cap(scratch)][0] == &offsets[:cap(offsets)][0]) {
				out.first.Offsets = out.ops[i].scratch
				break
			}
		}
	}
	if p.emitterFlag != nil {
		v := *p.emitterFlag
		out.emitterFlag = &v
	}
	return &out
}
