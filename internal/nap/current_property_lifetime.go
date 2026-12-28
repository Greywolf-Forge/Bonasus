// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type currentPropertyLifetime struct {
	kind                                      string
	issuer                                    *EffectIssuer
	material                                  *NIFMaterialPropertyRaw
	alpha                                     *NIFAlphaPropertyRaw
	materialIdentity, materialRevision        uint32
	materialCache                             any
	materialCacheKnown                        bool
	texturing                                 *NIFTexturingPropertyRaw
	deferredFiles                             bool
	references                                uint32
	terminal, retired                         bool
	phase                                     string
	normalIndex, shaderIndex                  int
	normalCapacity, normalHighWater           uint16
	normalCount                               uint16
	mapReplacement                            *currentTextureMapReplacement
	shaderCapacity, shaderHighWater           uint16
	shaderCount                               uint16
	shaderAllocated, shaderFreed, normalFreed bool
	flags, flagsKnown                         uint16
	fogDepth                                  float32
	fogColor                                  NIFVec3
	stencilReference, stencilMask             uint32
	name                                      string
	namePresent                               bool
	nameOwner                                 currentNameOwner
	baseLinked                                bool
	extraRefs                                 []int32
	extras                                    currentExtraList
	controllerRef                             int32
	controller                                *currentTimeController
	controllerLinked                          bool

	pendingMap *NIFTextureDescriptorRaw
}

func newCurrentPassiveProperty(kind string) (*currentPropertyLifetime, error) {
	p := &currentPropertyLifetime{kind: kind, phase: "constructed",
		flagsKnown: 0xffff, controllerRef: -1, extras: currentExtraList{physical: true}}
	switch kind {
	case "NiZBufferProperty":
		p.flags = 0xf
	case "NiVertexColorProperty", "NiShadeProperty":
		p.flags = 1
	case "NiSpecularProperty", "NiDitherProperty", "NiWireframeProperty":
		p.flags = 0
	case "NiFogProperty":
		p.fogDepth = 1

		p.fogColor = NIFVec3{}
	case "NiStencilProperty":
		p.flags, p.flagsKnown = 0x0c08, 0x7fff
		p.stencilMask = 0xffffffff
	default:
		return nil, unsupportedCurrent("CURRENT passive property constructor %s is not qualified", kind)
	}
	return p, nil
}

func retainCurrentProperty(state *currentPropertyLifetime) error {
	if state == nil {
		return unsupportedCurrent("CURRENT property has no actual constructor/lifetime")
	}
	if state.retired || state.terminal || state.references == math.MaxUint32 {
		return unsupportedCurrent("CURRENT %s cannot retain at %s", state.kind, state.phase)
	}
	state.references++
	return nil
}

func releaseCurrentProperty(state *currentPropertyLifetime) error {
	if state == nil {
		return unsupportedCurrent("CURRENT property has no actual constructor/lifetime")
	}
	if state.retired {
		return nil
	}
	if !state.terminal {
		if state.references == 0 {
			return errors.New("CURRENT property has no releasable strong reference")
		}
		state.references--
		if state.references != 0 {
			return nil
		}
	}
	return deleteUnownedCurrentProperty(state)
}

func deleteUnownedCurrentProperty(state *currentPropertyLifetime) error {
	if state == nil {
		return unsupportedCurrent("CURRENT raw property delete has no physical receiver")
	}
	if state.references != 0 {
		return unsupportedCurrent("CURRENT raw property delete requires ref0, got %d", state.references)
	}
	if state.retired {
		return nil
	}
	if !state.terminal {
		state.terminal = true
		switch state.kind {
		case "NiTexturingProperty":
			state.phase = "normal-maps"
		case "NiZBufferProperty", "NiVertexColorProperty", "NiAlphaProperty", "NiSpecularProperty", "NiDitherProperty", "NiWireframeProperty", "NiStencilProperty", "NiShadeProperty", "NiFogProperty":
			state.phase = "name"
		case "NiMaterialProperty":
			state.phase = "material-renderer"
		default:
			return unsupportedCurrent("CURRENT property terminal vtable %s is not qualified", state.kind)
		}
	}
	switch state.kind {
	case "NiTexturingProperty":
		if state.texturing == nil || state.texturing.current != state {
			return errors.New("CURRENT TexturingProperty lost its physical payload")
		}
		return destroyCurrentTexturingProperty(state.texturing, state)
	case "NiMaterialProperty":
		return destroyCurrentMaterialProperty(state)
	case "NiZBufferProperty", "NiVertexColorProperty", "NiAlphaProperty", "NiSpecularProperty", "NiWireframeProperty", "NiShadeProperty":

		return destroyCurrentPropertyBase(state)
	case "NiDitherProperty", "NiFogProperty":

		return destroyCurrentPropertyBase(state)
	case "NiStencilProperty":

		return destroyCurrentPropertyBase(state)
	default:
		return unsupportedCurrent("CURRENT property terminal vtable %s is not qualified", state.kind)
	}
}

func destroyCurrentPropertyBase(state *currentPropertyLifetime) error {
	if state.phase == "name" {
		if _, _, err := state.nameOwner.physicalValue(state.namePresent); err != nil {
			return err
		}
		if err := state.nameOwner.manager.replace(&state.nameOwner, currentNameLiteral("", false)); err != nil {
			return err
		}
		state.name, state.namePresent = "", false
		state.phase = "extra-data"
	}
	if state.phase == "extra-data" {
		if err := state.extras.releasePhysical(); err != nil {
			return err
		}
		state.phase = "controller"
	}
	if state.phase == "controller" {
		if err := releaseCurrentPropertyController(state); err != nil {
			return err
		}
		state.phase, state.retired = "retired", true
	}
	return nil
}

func cloneNativePassiveProperty(source *currentPropertyLifetime, copyBase ...func(*currentPropertyLifetime, *currentPropertyLifetime) error) (*currentPropertyLifetime, error) {
	if source == nil || source.terminal || source.retired {
		return nil, unsupportedCurrent("native passive property copy has no live physical source")
	}
	if source.kind != "NiZBufferProperty" && source.kind != "NiVertexColorProperty" && source.kind != "NiStencilProperty" && source.kind != "NiSpecularProperty" && source.kind != "NiDitherProperty" && source.kind != "NiWireframeProperty" && source.kind != "NiShadeProperty" && source.kind != "NiFogProperty" {
		return nil, unsupportedCurrent("native passive property %s needs its typed CopyMembers", source.kind)
	}
	fresh, err := newCurrentPassiveProperty(source.kind)
	if err != nil {
		return nil, err
	}
	if len(copyBase) > 0 && copyBase[0] != nil {
		if err := copyBase[0](source, fresh); err != nil {
			return fresh, err
		}
	} else {

		if source.namePresent {
			return fresh, unsupportedCurrent("native passive property name needs its actual ObjectNET clone policy")
		}
		if source.baseLinked {
			for _, ref := range source.extraRefs {
				if ref != -1 {
					return fresh, unsupportedCurrent("native passive property ExtraData copy is not qualified")
				}
			}
			if source.controllerRef != -1 {
				return fresh, unsupportedCurrent("native passive property controller copy is not qualified")
			}
		}
	}
	fresh.baseLinked = true
	if source.kind == "NiStencilProperty" {

		copyBits := func(mask uint16) {
			fresh.flags = fresh.flags&^mask | source.flags&mask
			fresh.flagsKnown = fresh.flagsKnown&^mask | source.flagsKnown&mask
		}
		copyBits(0x0001)
		copyBits(0x000e)
		fresh.stencilReference = source.stencilReference
		fresh.stencilMask = source.stencilMask
		copyBits(0x0070)
		copyBits(0x0380)
		copyBits(0x1c00)
		copyBits(0x6000)
		return fresh, nil
	}
	fresh.flags, fresh.flagsKnown = source.flags, source.flagsKnown
	if source.kind == "NiFogProperty" {

		fresh.fogDepth, fresh.fogColor = source.fogDepth, source.fogColor
	}
	return fresh, nil
}
