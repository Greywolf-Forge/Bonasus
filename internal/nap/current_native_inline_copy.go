// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

type nativeInlineCopy struct {
	process                             *EffectIssuer
	source, target                      *CurrentImport
	policy                              currentNativeClonePolicy
	playback                            *InlinePlayback
	owners                              map[int32]bool
	controllers                         map[int32]bool
	properties                          map[*currentPropertyLifetime]*currentPropertyLifetime
	propertyRecords                     map[*currentPropertyLifetime]int32
	extras                              map[*CurrentExtraData]*CurrentExtraData
	collisionCopies                     map[*currentCollisionData]*currentCollisionData
	controllerCopies                    map[*currentTimeController]*currentTimeController
	legacyModifierCopies                map[*currentLegacyParticleModifier]*currentLegacyParticleModifier
	legacyParticleFrames                map[*currentTimeController]*currentLegacyParticleNativeFrame
	legacyParticleCopying               map[any]bool
	legacyModifierProcessing            map[*currentLegacyParticleModifier]bool
	scalarCopies                        map[*currentScalarInterpolator]*currentScalarInterpolator
	transformCopies                     map[*currentTransformInterpolator]*currentTransformInterpolator
	point3Copies                        map[*currentPoint3Interpolator]*currentPoint3Interpolator
	compactBasisCopies                  map[*currentCompactBasis]*currentCompactBasis
	blendCopies                         map[*currentBlend]*currentBlend
	sequenceCopies                      map[*currentControllerSequence]*currentControllerSequence
	paletteCopies                       map[*currentPhysicalAVPalette]*currentPhysicalAVPalette
	particleModifierCopies              map[*currentParticleModifierLifetime]*currentParticleModifierLifetime
	colliderCopies                      map[*currentParticleColliderLifetime]*currentParticleColliderLifetime
	colliderCopying, colliderProcessing map[*currentParticleColliderLifetime]bool
	processed                           map[any]bool
	processing                          map[*currentTimeController]bool

	skins        *nativeSkinCopy
	directAVCopy func(CurrentAVReference) (CurrentAVReference, error)
	objectCopies map[int]int
}

func newNativeCopyContext(policy currentNativeClonePolicy, process *EffectIssuer) *nativeInlineCopy {
	return &nativeInlineCopy{process: process, policy: policy, owners: make(map[int32]bool),
		controllers: make(map[int32]bool), properties: make(map[*currentPropertyLifetime]*currentPropertyLifetime),
		propertyRecords: make(map[*currentPropertyLifetime]int32), extras: make(map[*CurrentExtraData]*CurrentExtraData),
		controllerCopies:         make(map[*currentTimeController]*currentTimeController),
		legacyModifierCopies:     make(map[*currentLegacyParticleModifier]*currentLegacyParticleModifier),
		legacyParticleFrames:     make(map[*currentTimeController]*currentLegacyParticleNativeFrame),
		legacyParticleCopying:    make(map[any]bool),
		legacyModifierProcessing: make(map[*currentLegacyParticleModifier]bool),
		scalarCopies:             make(map[*currentScalarInterpolator]*currentScalarInterpolator),
		transformCopies:          make(map[*currentTransformInterpolator]*currentTransformInterpolator),
		point3Copies:             make(map[*currentPoint3Interpolator]*currentPoint3Interpolator),
		compactBasisCopies:       make(map[*currentCompactBasis]*currentCompactBasis),
		blendCopies:              make(map[*currentBlend]*currentBlend),
		sequenceCopies:           make(map[*currentControllerSequence]*currentControllerSequence),
		paletteCopies:            make(map[*currentPhysicalAVPalette]*currentPhysicalAVPalette),
		particleModifierCopies:   make(map[*currentParticleModifierLifetime]*currentParticleModifierLifetime),
		colliderCopies:           make(map[*currentParticleColliderLifetime]*currentParticleColliderLifetime),
		colliderCopying:          make(map[*currentParticleColliderLifetime]bool),
		colliderProcessing:       make(map[*currentParticleColliderLifetime]bool),
		processed:                make(map[any]bool), processing: make(map[*currentTimeController]bool)}
}

func newNativeInlineCopy(source, target *CurrentImport) (*nativeInlineCopy, error) {
	c := newNativeCopyContext(source.tree.effects.nativeClonePolicy(), source.tree.effects)
	c.source, c.target = source, target
	for _, id := range source.occurrences {
		if !source.tree.valid(id) {
			continue
		}
		if props := source.tree.nodes[id].unitProperties; props != nil {
			for _, ref := range props.local {
				if p := ref.physicalProperty(); p != nil {
					c.propertyRecords[p] = ref.record
				}
			}
		}
	}
	old := source.controls
	if old == nil {
		return c, nil
	}
	if old.source == nil || !old.source.stateOnly && old.source.rig != nil {
		return nil, unsupportedCurrent("native CURRENT clone requires the neutral inline state owner")
	}
	rig := *old.source
	rig.channels = nil
	rig.materials = make(map[int32]*InlineMaterial)
	rig.textures = make(map[int32]*InlineTexture)
	c.playback = &InlinePlayback{source: &rig, states: make([]inlineState, 0, len(old.source.channels)), Pose: &Pose{materials: make(map[int32]*NIFMaterialPropertyRaw),
		textures: make(map[int32]*NIFTexturingPropertyRaw)}, nodes: make(map[int]PoseNode),
		materialRevisions: make(map[int32]uint32), propertyErrors: make(map[int32]error),
		bools: make(map[int32]*currentBoolState), floats: make(map[int32]*currentFloatState), points: make(map[int32]*currentPoint3State),
		textureControllers: make(map[int32]*currentTextureController)}
	target.controls = c.playback
	return c, nil
}

func (c *nativeInlineCopy) registerExtra(old, next *CurrentExtraData) error {

	c.extras[old] = next
	return nil
}

func (c *nativeInlineCopy) copyBool(input *currentBoolSource) error {
	if input == nil || c.playback.bools[input.record] != nil {
		return nil
	}
	if input.timeline {
		return unsupportedCurrent("native CURRENT BoolTimeline copy requires its typed history constructor/copy suffix")
	}
	old := c.source.controls.bools[input.record]
	if old == nil {
		return errors.New("native CURRENT clone lacks its physical Bool state")
	}
	value := *old
	value.last = -math.MaxFloat32
	c.playback.bools[input.record] = &value
	return nil
}
func (c *nativeInlineCopy) copyFloat(input *currentFloatSource) error {
	if input == nil || c.playback.floats[input.record] != nil {
		return nil
	}
	old := c.source.controls.floats[input.record]
	if old == nil || old.source == nil {
		return fmt.Errorf("native CURRENT clone lacks Float state #%d", input.record)
	}
	value := *old
	value.last = -math.MaxFloat32
	c.playback.floats[input.record] = &value
	return nil
}
func (c *nativeInlineCopy) copyPoint(input *currentPoint3Source) error {
	if input == nil || c.playback.points[input.record] != nil {
		return nil
	}
	old := c.source.controls.points[input.record]
	if old == nil || old.source == nil {
		return fmt.Errorf("native CURRENT clone lacks Point3 state #%d", input.record)
	}
	value := *old
	value.last = -math.MaxFloat32
	c.playback.points[input.record] = &value
	return nil
}

func (c *nativeInlineCopy) copyOwner(owner int32, typedSystem bool) error {
	if c.owners[owner] {
		return nil
	}
	c.owners[owner] = true
	records := c.source.rig.geometry.Walk.Records
	if owner < 0 || int(owner) >= len(records) {
		return errors.New("native ObjectNET owner is outside source")
	}
	if c.playback != nil {
		if node, ok := c.source.controls.nodes[int(owner)]; ok {
			c.playback.nodes[int(owner)] = node
		}
		if err := c.source.controls.propertyErrors[owner]; err != nil {
			c.playback.propertyErrors[owner] = err
		}
	}
	if handled, err := c.copyPhysicalOwner(owner); handled || err != nil {
		return err
	}
	visiting := make(map[int32]bool)
	var copyController func(int32) error
	copyController = func(id int32) error {
		if id < 0 {
			return nil
		}
		if int(id) >= len(records) || visiting[id] {
			return errors.New("native controller Next is invalid/cyclic")
		}
		if c.controllers[id] {
			return unsupportedCurrent("native direct controller copy repeats physical controller #%d", id)
		}
		visiting[id] = true
		defer delete(visiting, id)
		c.controllers[id] = true
		var channel *inlineChannel
		index := -1
		if old := c.source.controls; old != nil {
			for n := range old.source.channels {
				if old.source.channels[n].controller == id {
					channel = &old.source.channels[n]
					index = n
					break
				}
			}
		}
		light := c.source.lightControls[id]
		var freshTexture *currentTextureController
		if channel != nil {
			if c.playback == nil || index >= len(c.source.controls.states) {
				return errors.New("native controller lacks its actual clock owner")
			}
			state := c.source.controls.states[index]
			state.scaled = -math.MaxFloat32
			c.playback.source.channels = append(c.playback.source.channels, *channel)
			c.playback.states = append(c.playback.states, state)
			if channel.textureInput != nil {
				old := c.source.controls.textureControllers[id]
				if old == nil {
					return fmt.Errorf("native texture controller #%d lacks physical source", id)
				}
				freshTexture = &currentTextureController{}
				if old.target != nil {
					if p := c.properties[old.target.current]; p != nil {
						freshTexture.setTarget(p.texturing)
					}
				}
				c.playback.textureControllers[id] = freshTexture
			}
		} else if light != nil {
			if c.playback == nil {
				return errors.New("native Light controller lacks its common controls bank")
			}
			if c.target.lightControls == nil {
				c.target.lightControls = make(map[int32]*currentLightController)
			}
			value := *light
			value.state.scaled = -math.MaxFloat32
			c.target.lightControls[id] = &value
		} else if c.source.physicalSource && records[id].Type == "NiMultiTargetTransformController" {
			return unsupportedCurrent("native physical Multi lacks its actual head copy receiver")
		} else if !(typedSystem && len(records[id].Type) >= 6 && records[id].Type[:6] == "NiPSys") && !currentNullController(&records[id]) && !currentManagedBlend(records, currentControllerClock(&records[id])) {
			return unsupportedCurrent("native controller #%d %s lacks its reached typed copy operator", id, records[id].Type)
		}
		if err := copyController(recordLink(records[id], "next")); err != nil {
			return err
		}
		if light != nil {
			if err := c.copyPoint(light.channel.pointInput); err != nil {
				return err
			}
			return c.copyFloat(light.channel.floatInput)
		}
		if channel == nil {
			return nil
		}
		if channel.legacyLookAt != nil || channel.transformInput != nil || channel.morphInput != nil || channel.lookAtInput != nil {
			return unsupportedCurrent("native controller #%d requires its typed input copy/remap", id)
		}
		if err := c.copyBool(channel.boolInput); err != nil {
			return err
		}
		if err := c.copyFloat(channel.floatInput); err != nil {
			return err
		}
		if err := c.copyPoint(channel.pointInput); err != nil {
			return err
		}
		if freshTexture != nil {
			old := c.source.controls.textureControllers[id]
			freshTexture.value, freshTexture.shader, freshTexture.slot, freshTexture.operation = old.value, old.shader, old.slot, old.operation
		}
		return nil
	}
	return copyController(recordLink(records[owner], "controller"))
}

func (c *nativeInlineCopy) copyLightMembers(owner int32) {
	if old := c.source.lightValues[owner]; old != nil {
		if c.target.lightValues == nil {
			c.target.lightValues = make(map[int32]*CurrentLightState)
		}
		c.target.lightValues[owner] = copyCurrentLight(old)
	}
}

func (c *nativeInlineCopy) copyPropertyBase(old, fresh *currentPropertyLifetime) error {
	c.properties[old] = fresh
	fresh.nameOwner = currentNameOwner{manager: c.process.currentNames()}
	record, known := c.propertyRecords[old]
	if known && c.playback != nil {
		if fresh.material != nil {
			c.playback.Pose.borrowPhysicalMaterial(record, fresh.material)
			c.playback.source.materials[record] = c.source.controls.source.materials[record]
		}
		if fresh.texturing != nil {
			c.playback.Pose.borrowPhysicalTexture(record, fresh.texturing)
			c.playback.source.textures[record] = c.source.controls.source.textures[record]
		}
	}
	if known && fresh.alpha != nil {
		if c.target.unitAlphas == nil {
			c.target.unitAlphas = make(map[int32]*NIFAlphaPropertyRaw)
		}
		c.target.unitAlphas[record] = fresh.alpha
	}
	var err error
	fresh.name, fresh.namePresent, err = c.copyName(&fresh.nameOwner, old.nameOwner, old.namePresent)
	if err != nil {
		return err
	}
	fresh.extras, err = old.extras.nativeClone(c.registerExtra)
	if err != nil {
		return err
	}
	if known {
		if err := c.copyOwner(record, false); err != nil {
			return err
		}
	} else if old.controllerRef != -1 {
		return unsupportedCurrent("native property controller lacks its source owner record")
	}
	fresh.controllerRef, fresh.baseLinked = old.controllerRef, true
	return nil
}

func (c *nativeInlineCopy) copyProperty(old *currentPropertyLifetime) (*currentPropertyLifetime, error) {
	if old == nil || old.terminal || old.retired {
		return nil, unsupportedCurrent("native property lacks a live physical source")
	}
	if p := c.properties[old]; p != nil {
		return p, nil
	}
	_, known := c.propertyRecords[old]
	switch old.kind {
	case "NiTexturingProperty":
		if old.texturing == nil || !known || c.playback == nil {
			return nil, errors.New("native Texturing property lacks its existing controls owner")
		}
		value := newCurrentTexturingProperty()
		fresh := value.current
		if err := c.copyPropertyBase(old, fresh); err != nil {
			return fresh, err
		}

		*value = *old.texturing
		value.current = fresh
		if err := cloneNativeTexturingHeader(value, old.texturing); err != nil {
			return nil, err
		}
		if err := cloneNativeCurrentTextureProperty(value); err != nil {
			return nil, err
		}
		return fresh, nil
	case "NiMaterialProperty", "NiAlphaProperty":
		return cloneNativeScalarProperty(old, c.copyPropertyBase)
	case "NiVertexColorProperty", "NiZBufferProperty", "NiStencilProperty", "NiSpecularProperty", "NiDitherProperty", "NiWireframeProperty", "NiShadeProperty", "NiFogProperty":
		return cloneNativePassiveProperty(old, c.copyPropertyBase)
	default:
		return nil, unsupportedCurrent("native property %s requires its physical typed copier", old.kind)
	}
}

func (c *nativeInlineCopy) copyLegacyProperty(record int32) error {
	if c.playback == nil || c.owners[record] {
		return nil
	}
	source := c.source.controls
	if old := source.Pose.materials[record]; old != nil {
		value := *old
		c.playback.Pose.materials[record] = &value
		c.playback.materialRevisions[record] = 1
		c.playback.source.materials[record] = source.source.materials[record]
	}
	if old := source.Pose.textures[record]; old != nil {
		value := *old
		value.Textures = slices.Clone(old.Textures)
		value.ShaderTextures = slices.Clone(old.ShaderTextures)
		if err := cloneNativeTexturingHeader(&value, old); err != nil {
			return err
		}
		if err := cloneNativeCurrentTextureProperty(&value); err != nil {
			return err
		}
		c.playback.Pose.borrowPhysicalTexture(record, &value)
		c.playback.source.textures[record] = source.source.textures[record]
		if old.current != nil {
			c.properties[old.current] = value.current
		}
	}
	return c.copyOwner(record, false)
}
