// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
)

type currentTextureMapLifetime struct {
	incomingFor                                      *currentTextureMapReplacement
	property                                         *currentPropertyLifetime
	propertySlot                                     int
	shaderSlot                                       bool
	kind                                             uint8
	terminal, retired                                bool
	transformReleased, sourceReleased, sourceCleared bool
	transformStorePending                            bool
	flags, flagsKnown                                uint16
	bumpPrefix                                       uint8
	bumpLuma                                         NIFVec2
	bumpMatrix                                       NIFVec4
}

func newCurrentTexturingProperty() *NIFTexturingPropertyRaw {
	p := &NIFTexturingPropertyRaw{
		ApplyMode: 2, Textures: make([]NIFTextureDescriptorRaw, 7),
	}
	p.current = &currentPropertyLifetime{
		kind: "NiTexturingProperty", texturing: p,
		phase: "constructed", normalCapacity: 7, normalHighWater: 7,
		flags: 4, flagsKnown: 0x0fff, controllerRef: -1, extras: currentExtraList{physical: true},
	}
	return p
}

func currentTexturingPropertyState(p *NIFTexturingPropertyRaw) (*currentPropertyLifetime, error) {
	if p == nil || p.current == nil {
		return nil, unsupportedCurrent("CURRENT TexturingProperty has no actual constructor/lifetime")
	}
	if p.current.retired {
		return nil, errors.New("CURRENT TexturingProperty is retired")
	}
	return p.current, nil
}

func retainCurrentTexturingProperty(p *NIFTexturingPropertyRaw) error {
	state, err := currentTexturingPropertyState(p)
	if err != nil {
		return err
	}
	return retainCurrentProperty(state)
}

func releaseCurrentTexturingProperty(p *NIFTexturingPropertyRaw) error {
	if p == nil {
		return unsupportedCurrent("CURRENT TexturingProperty has no actual constructor/lifetime")
	}
	return releaseCurrentProperty(p.current)
}

func (d *NIFTextureDescriptorRaw) checkCurrentTextureTransformPointer() error {
	if d != nil && d.currentMap != nil && d.currentMap.transformStorePending {
		return unsupportedCurrent("native Map copy has not reached its Transform pointer store")
	}
	return nil
}

func destroyCurrentTextureMap(d *NIFTextureDescriptorRaw) error {
	if d == nil || d.currentMap == nil {
		return unsupportedCurrent("CURRENT Map terminal release has no physical allocation")
	}
	state := d.currentMap
	if state.retired {
		return nil
	}
	state.terminal = true
	if !state.transformReleased {
		if err := d.checkCurrentTextureTransformPointer(); err != nil {
			return err
		}
		if d.HasTransform {
			body := d.Transform.currentTextureBody()
			body.current.retired = true
			d.Transform = *body
		}
		state.transformReleased = true
	}
	if !state.sourceReleased {
		if d.currentSource != nil {
			if err := d.currentSource.Release(); err != nil {
				return err
			}
		} else if d.currentSource == nil && !state.sourceCleared {
			return unsupportedCurrent("CURRENT Map destructor reached an unknown SourceTexture pointer")
		}
		state.sourceReleased = true
	}
	state.retired = true
	return nil
}

func destroyCurrentTexturingProperty(p *NIFTexturingPropertyRaw, state *currentPropertyLifetime) error {
	if state.mapReplacement != nil {
		return unsupportedCurrent("TexturingProperty has an unfinished Map replacement")
	}
	if state.phase == "normal-maps" {
		for state.normalIndex < int(state.normalHighWater) {
			if state.normalIndex >= len(p.Textures) {
				return errors.New("CURRENT TexturingProperty lost its normal physical array")
			}
			d := &p.Textures[state.normalIndex]
			if d.currentMap != nil {
				if err := destroyCurrentTextureMap(d); err != nil {
					return err
				}
			} else if d.Enabled {
				return unsupportedCurrent("CURRENT enabled normal Map has no physical constructor")
			}
			state.normalIndex++
		}
		state.phase = "shader-maps"
	}
	if state.phase == "shader-maps" {
		for state.shaderIndex < int(state.shaderHighWater) {
			if state.shaderIndex >= len(p.ShaderTextures) {
				return errors.New("CURRENT TexturingProperty lost its shader physical array")
			}
			d := &p.ShaderTextures[state.shaderIndex].Texture
			if d.currentMap != nil {
				if err := destroyCurrentTextureMap(d); err != nil {
					return err
				}
			} else if d.Enabled {
				return unsupportedCurrent("CURRENT enabled Shader Map has no physical constructor")
			}
			state.shaderIndex++
		}
		state.phase = "shader-array"
	}
	if state.phase == "shader-array" {

		state.shaderFreed = state.shaderAllocated
		state.phase = "normal-array"
	}
	if state.phase == "normal-array" {
		state.normalFreed = true
		state.phase = "name"
	}
	return destroyCurrentPropertyBase(state)
}

func newCurrentSourceTextureMap(kind uint8) NIFTextureDescriptorRaw {
	return NIFTextureDescriptorRaw{
		Enabled: true, SourceTexture: -1, Clamp: 3, Filter: 1,
		currentSource: new(CurrentTextureSlot),
		currentMap:    &currentTextureMapLifetime{kind: kind, flags: 0x13, flagsKnown: 0x01ff},
	}
}

func cloneNativeTexturingHeader(value, source *NIFTexturingPropertyRaw) error {
	if source == nil || source.current == nil {
		return nil
	}
	if source.current.terminal {
		return unsupportedCurrent("native TexturingProperty copy reached a terminal source")
	}
	fresh := value.current
	if fresh == nil || fresh == source.current {
		fresh = newCurrentTexturingProperty().current
	}
	fresh.flags = source.current.flags & 0x0fff
	fresh.flagsKnown = source.current.flagsKnown & 0x0fff
	fresh.deferredFiles = source.current.deferredFiles
	if !fresh.baseLinked {
		if len(source.current.extras.slots) != 0 || source.current.controller != nil || source.current.namePresent {
			return unsupportedCurrent("native TexturingProperty ObjectNET requires the operation-local copy receiver")
		}
		fresh.baseLinked = true
		fresh.extraRefs = append([]int32(nil), source.current.extraRefs...)
		fresh.controllerRef = source.current.controllerRef
	}
	high := 7
	for n := range source.Textures {
		if source.Textures[n].Enabled && n >= high {
			high = n + 1
		}
	}
	maps := make([]NIFTextureDescriptorRaw, high)
	for n := range source.Textures {
		if !source.Textures[n].Enabled {
			continue
		}
		maps[n] = value.Textures[n]
		if source.Textures[n].currentMap != nil {
			v := *source.Textures[n].currentMap
			maps[n].currentMap = &v
			v.property, v.propertySlot, v.shaderSlot = fresh, n, false
			fresh.normalCount++
			v.transformStorePending = true
		}
	}
	value.Textures = maps
	fresh.normalCapacity, fresh.normalHighWater = uint16(high), uint16(high)
	high = 0
	for n := range source.ShaderTextures {
		if source.ShaderTextures[n].Texture.Enabled {
			high = n + 1
		}
	}
	shaders := make([]NIFShaderTextureRaw, high)
	fresh.shaderCount = 0
	for n := range source.ShaderTextures {
		if !source.ShaderTextures[n].Texture.Enabled {
			continue
		}
		shaders[n] = value.ShaderTextures[n]
		if source.ShaderTextures[n].Texture.currentMap != nil {
			v := *source.ShaderTextures[n].Texture.currentMap
			shaders[n].Texture.currentMap = &v
			v.property, v.propertySlot, v.shaderSlot = fresh, n, true
			fresh.shaderCount++
			v.transformStorePending = true
		}
	}
	value.ShaderTextures = shaders
	fresh.shaderAllocated = source.current.shaderAllocated
	fresh.shaderCapacity, fresh.shaderHighWater = uint16(high), uint16(high)
	fresh.texturing = value
	value.current = fresh
	return nil
}
