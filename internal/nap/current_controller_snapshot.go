// SPDX-License-Identifier: MIT
package nap

import "slices"

type currentAnimationSnapshot struct {
	actorGraphs     map[*CurrentActor]*currentActorGraphCopy
	legacyModifiers map[*currentLegacyParticleModifier]*currentLegacyParticleModifier
	controllers     map[*currentTimeController]*currentTimeController
	blends          map[*currentBlend]*currentBlend
	inputs          map[*currentTransformInterpolator]*currentTransformInterpolator
	point3Inputs    map[*currentPoint3Interpolator]*currentPoint3Interpolator
	data            map[*currentTransformData]*currentTransformData
	uvDatas         map[*currentUVData]*currentUVData
	morphDataCopies map[*currentMorphData]*currentMorphData
	scalars         map[*currentScalarInterpolator]*currentScalarInterpolator
	keyData         CurrentKeyDataSnapshot
	xyz             currentXYZSnapshot
	compacts        *currentCompactCopies

	avs                  map[*plotCurrentAV]*plotCurrentAV
	skins                map[*CurrentSkinInstance]*currentSkinState
	managers             map[*currentActorManager]*currentActorManager
	managerGraphs        map[*currentActorManager]bool
	avPalettes           map[*currentPhysicalAVPalette]*currentPhysicalAVPalette
	paletteEntries       map[*currentPhysicalAVPaletteEntry]*currentPhysicalAVPaletteEntry
	sequences            map[*currentControllerSequence]*currentControllerSequence
	sequenceGraphs       map[*currentControllerSequence]bool
	palettes             map[*currentStringPalette]*currentStringPalette
	paletteBuffers       map[*currentStringPaletteBuffer]*currentStringPaletteBuffer
	sequenceSlots        map[*CurrentControllerSequenceSlot]*CurrentControllerSequenceSlot
	kfSources            map[*CurrentKFSource]*CurrentKFSource
	clips                map[*Clip]*Clip
	tracks               map[*trackBinding]*trackBinding
	extras               map[*CurrentExtraData]*CurrentExtraData
	kfmTools             map[*currentKFMTool]*currentKFMTool
	kfmResourceQueries   map[*currentKFMResourceQuery]*currentKFMResourceQuery
	kfmResourceBuffers   map[*currentKFMResourceBuffer]*currentKFMResourceBuffer
	kfmActions           map[*currentKFMAction]*currentKFMAction
	kfmTransitions       map[*currentKFMTransition]*currentKFMTransition
	kfmTextPairs         map[*currentKFMTextPair]*currentKFMTextPair
	kfmGroups            map[*currentKFMGroup]*currentKFMGroup
	kfmActionEntries     map[*currentKFMMapEntry[currentKFMAction]]*currentKFMMapEntry[currentKFMAction]
	kfmTransitionEntries map[*currentKFMMapEntry[currentKFMTransition]]*currentKFMMapEntry[currentKFMTransition]
	kfmGroupEntries      map[*currentKFMMapEntry[currentKFMGroup]]*currentKFMMapEntry[currentKFMGroup]
	kfmLoadFrames        map[*currentKFMBinaryFrame]*currentKFMBinaryFrame
	kfmMetadata          map[*KFMManager]*KFMManager
	issue                error
}

func newCurrentAnimationSnapshot() *currentAnimationSnapshot {
	return &currentAnimationSnapshot{legacyModifiers: make(map[*currentLegacyParticleModifier]*currentLegacyParticleModifier), controllers: make(map[*currentTimeController]*currentTimeController), blends: make(map[*currentBlend]*currentBlend),
		inputs:          make(map[*currentTransformInterpolator]*currentTransformInterpolator),
		point3Inputs:    make(map[*currentPoint3Interpolator]*currentPoint3Interpolator),
		uvDatas:         make(map[*currentUVData]*currentUVData),
		morphDataCopies: make(map[*currentMorphData]*currentMorphData),
		data:            make(map[*currentTransformData]*currentTransformData), scalars: make(map[*currentScalarInterpolator]*currentScalarInterpolator), xyz: make(currentXYZSnapshot), compacts: newCurrentCompactCopies(),
		avs: make(map[*plotCurrentAV]*plotCurrentAV), managers: make(map[*currentActorManager]*currentActorManager), managerGraphs: make(map[*currentActorManager]bool),
		avPalettes: make(map[*currentPhysicalAVPalette]*currentPhysicalAVPalette), paletteEntries: make(map[*currentPhysicalAVPaletteEntry]*currentPhysicalAVPaletteEntry),
		sequences: make(map[*currentControllerSequence]*currentControllerSequence), sequenceGraphs: make(map[*currentControllerSequence]bool),
		palettes: make(map[*currentStringPalette]*currentStringPalette), paletteBuffers: make(map[*currentStringPaletteBuffer]*currentStringPaletteBuffer),
		sequenceSlots: make(map[*CurrentControllerSequenceSlot]*CurrentControllerSequenceSlot), kfSources: make(map[*CurrentKFSource]*CurrentKFSource),
		clips: make(map[*Clip]*Clip), tracks: make(map[*trackBinding]*trackBinding), extras: make(map[*CurrentExtraData]*CurrentExtraData),
		kfmTools: make(map[*currentKFMTool]*currentKFMTool), kfmActions: make(map[*currentKFMAction]*currentKFMAction),
		kfmResourceQueries: make(map[*currentKFMResourceQuery]*currentKFMResourceQuery),
		kfmResourceBuffers: make(map[*currentKFMResourceBuffer]*currentKFMResourceBuffer),
		kfmTransitions:     make(map[*currentKFMTransition]*currentKFMTransition), kfmTextPairs: make(map[*currentKFMTextPair]*currentKFMTextPair),
		kfmGroups:            make(map[*currentKFMGroup]*currentKFMGroup),
		kfmActionEntries:     make(map[*currentKFMMapEntry[currentKFMAction]]*currentKFMMapEntry[currentKFMAction]),
		kfmTransitionEntries: make(map[*currentKFMMapEntry[currentKFMTransition]]*currentKFMMapEntry[currentKFMTransition]),
		kfmGroupEntries:      make(map[*currentKFMMapEntry[currentKFMGroup]]*currentKFMMapEntry[currentKFMGroup]),
		kfmLoadFrames:        make(map[*currentKFMBinaryFrame]*currentKFMBinaryFrame), kfmMetadata: make(map[*KFMManager]*KFMManager)}
}
func (m *currentAnimationSnapshot) controller(c *currentTimeController) *currentTimeController {
	if c == nil {
		return nil
	}
	if v := m.controllers[c]; v != nil {
		return v
	}
	v := *c
	m.controllers[c] = &v
	v.life.references = 0
	v.life.snapshot = true
	if c.state != nil {
		state := *c.state
		v.state = &state
	}
	v.manager = m.manager(c.manager)
	v.multi = m.multiTarget(c.multi)
	v.boneLOD = m.boneLOD(c.boneLOD)
	v.morph = m.morphController(c.morph, &v)
	v.legacyParticle = c.legacyParticle.snapshot(m)
	if c.legacyPath != nil {
		body := *c.legacyPath
		body.life.references, body.life.snapshot = 0, true
		body.snapshotPath(c.legacyPath, m)
		v.legacyPath = &body
	}
	if c.legacyLookAt != nil {
		body := *c.legacyLookAt
		v.legacyLookAt = &body
		body.physical = &v
		body.aim = nil
		if aim := c.legacyLookAt.aim; aim != nil {
			body.aim = m.avs[aim]
			if body.aim == nil {
				body.snapshotAimMissing = true
				if m.issue == nil {
					m.issue = unsupportedCurrent("legacy LookAt snapshot Aim is outside its copied AV closure")
				}
			}
		}
	}
	v.next = m.controller(c.next)
	v.input = m.input(c.input)
	v.singleBlend = m.blend(c.singleBlend)
	v.scalar = m.scalar(c.scalar)
	v.point3 = m.point3(c.point3)
	v.visibility = m.scalar(c.visibility)
	v.visibilityBlend = m.blend(c.visibilityBlend)
	v.propertyTarget = nil
	v.propertySnapshot = nil
	v.texture = currentTextureSnapshotRebaser(nil, nil)(c.texture)
	if c.floatExtra != nil {
		suffix := *c.floatExtra
		suffix.nameOwner = currentNameOwner{}
		suffix.extra = m.sourceSlot(c.floatExtra.extra)
		v.floatExtra = &suffix
	}
	if c.uv != nil {
		body := *c.uv
		body.data = m.uvData(c.uv.data)
		v.uv = &body
	}
	if c.flip != nil {
		v.flip = &currentFlipController{sources: c.flip.sources, index: c.flip.index, slot: c.flip.slot}
	}
	v.named.rawName = nil
	v.named.cachedController = m.controller(c.named.cachedController)
	if c.named.cached != nil {
		ref := *c.named.cached
		v.named.cached = &ref
	}
	if c.particle != nil {
		body := *c.particle
		body.selectedFloat = m.inputIdentity(c.particle.selectedFloat)
		if c.particle.scratch != nil {
			body.scratch = make([]float32, len(c.particle.scratch), cap(c.particle.scratch))
			copy(body.scratch[:cap(body.scratch)], c.particle.scratch[:cap(c.particle.scratch)])
		}
		body.physical = &v
		v.particle = &body
		v.state = &body.clock
	}
	return &v
}
func (m *currentAnimationSnapshot) input(p *currentTransformInterpolator) *currentTransformInterpolator {
	if p == nil {
		return nil
	}
	if v := m.inputs[p]; v != nil {
		return v
	}
	v := *p
	m.inputs[p] = &v
	v.life.references = 0
	v.life.snapshot = true
	if p.lookAt != nil {
		v.snapshotLookAt(p, m)
		return &v
	}
	if p.path != nil {
		v.snapshotPath(p, m)
		return &v
	}
	v.data = m.transformData(p.data)
	v.compactData, v.compactBasis = m.compacts.cloneData(p.compactData), m.compacts.cloneBasis(p.compactBasis)
	if p.compact != nil {
		metadata := *p.compact
		v.compact = &metadata
	}
	v.snapshotTransformSampler(p, m)
	return &v
}
func (m *currentAnimationSnapshot) transformData(d *currentTransformData) *currentTransformData {
	if d == nil {
		return nil
	}
	if v := m.data[d]; v != nil {
		return v
	}
	v := *d
	m.data[d] = &v
	v.life.references = 0
	v.life.snapshot = true
	v.value.Rotation.Keys = slices.Clone(d.value.Rotation.Keys)
	v.value.Translation.Keys = slices.Clone(d.value.Translation.Keys)
	v.value.Scale.Keys = slices.Clone(d.value.Scale.Keys)
	for j := range v.value.Euler {
		v.value.Euler[j].Keys = slices.Clone(d.value.Euler[j].Keys)
	}
	if d.pending != nil {
		x := *d.pending
		v.pending = &x
	}
	v.prepared = snapshotCurrentPhysicalTransformData(d.prepared, &v)
	v.xyz = m.xyz.clone(d.xyz)
	if v.xyz != nil {
		if v.prepared != nil && v.prepared.physical != nil {
			v.xyz.source = v.prepared.xyz
		} else {
			v.xyz.source = snapshotCurrentPhysicalXYZSource(d.xyz.source, &v)
		}
	}
	return &v
}
func (p *InlinePlayback) snapshotControllerChannels(source *InlinePlayback, m *currentAnimationSnapshot) {
	if p == nil || source == nil || p.source == nil {
		return
	}
	rig := *p.source
	rig.channels = slices.Clone(p.source.channels)
	p.source = &rig
	for j := range rig.channels {
		ch := &rig.channels[j]
		old := source.source.channels[j].physicalController
		ch.physicalController = m.controller(old)
		c := ch.physicalController
		if c == nil {
			continue
		}
		if c.state != nil {
			p.states[j] = *c.state
			c.state = &p.states[j]
		}
		if c.scalar != nil {
			if c.scalar.floating != nil {
				p.floats[int32(c.scalar.record)] = c.scalar.floating
				ch.floatInput = c.scalar.floating.source
			}
			if c.scalar.boolean != nil {
				p.bools[int32(c.scalar.record)] = c.scalar.boolean
				if ch.boolInput != nil {
					source := *ch.boolInput
					source.keys = nil
					if data := c.scalar.data.Borrow().data; data != nil {
						source.keys = &data.track
					}
					ch.boolInput = &source
				}
			}
		}
		if c.point3 != nil && ch.pointInput != nil {
			if p.points == nil {
				p.points = make(map[int32]*currentPoint3State)
			}
			p.points[int32(c.point3.record)] = c.point3.sampled
			ch.pointInput = c.point3.sampled.source
		}
		if c.input != nil {
			c.input.rebindLookAtPlayback(p, ch)
			c.input.rebindTransformPlayback(p, ch)
		}
		if c.texture != nil {
			if p.textureControllers == nil {
				p.textureControllers = make(map[int32]*currentTextureController)
			}

			p.storeTextureSnapshot(ch.controller, currentTextureSnapshotRebaser(p.Pose, source.Pose)(old.texture))
		}
		if ch.transform != nil && c.input != nil {
			binding := *ch.transform
			binding.pose = &c.input.value.Pose

			ch.transform = &binding
		}
	}

	for old, c := range m.controllers {
		if !isCurrentPhysicalNamedController(old.life.kind) || source.namedModifiers[int32(old.record)] != &old.named {
			continue
		}
		if c.scalar != nil && c.scalar.floating != nil {
			if p.floats == nil {
				p.floats = make(map[int32]*currentFloatState)
			}
			p.floats[int32(c.scalar.record)] = c.scalar.floating
		}
		if c.visibility != nil && c.visibility.boolean != nil {
			if p.bools == nil {
				p.bools = make(map[int32]*currentBoolState)
			}
			p.bools[int32(c.visibility.record)] = c.visibility.boolean
		}
		if p.namedModifiers == nil {
			p.namedModifiers = make(map[int32]*currentNamedModifier)
		}
		p.namedModifiers[int32(c.record)] = &c.named
	}
}

func (m *currentAnimationSnapshot) scalar(p *currentScalarInterpolator) *currentScalarInterpolator {
	if p == nil {
		return nil
	}
	if value := m.scalars[p]; value != nil {
		return value
	}
	value := *p
	value.life.references, value.life.snapshot = 0, true
	m.scalars[p] = &value
	data := m.keyData.Reference(p.data.Borrow())
	value.data.data = data.data
	if p.compact != nil {
		raw := *p.compact
		value.compact, value.wire.Spline = &raw, &raw
		value.compactData, value.compactBasis = m.compacts.cloneData(p.compactData), m.compacts.cloneBasis(p.compactBasis)
	}
	if p.floating != nil {
		state := *p.floating
		if state.source != nil {
			source := *state.source
			if data.data != nil {
				source.keys = &data.data.track
				source.derived = data.data.floatTCB
			}
			if p.compact != nil {
				source.compact = value.compact
			}
			state.source = &source
		}
		if p.compact != nil {
			state.compact = p.floating.compact.snapshot(m.compacts)
		}
		value.floating = &state
	}
	if p.boolean != nil {
		state := *p.boolean
		value.boolean = &state
	}
	return &value
}
