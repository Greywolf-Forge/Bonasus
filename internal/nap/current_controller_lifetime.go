// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
)

type currentAnimationLifetime struct {
	kind                        string
	references                  uint32
	terminal, retired, snapshot bool
	phase                       uint8
}

func (l *currentAnimationLifetime) retain() error {
	if l == nil || l.snapshot || l.terminal {
		return unsupportedCurrent("CURRENT animation reference is not a live physical owner")
	}
	if l.references == math.MaxUint32 {
		return errors.New("CURRENT animation reference count overflow")
	}
	l.references++
	return nil
}
func (l *currentAnimationLifetime) release(terminal func() error) error {
	if l == nil || l.snapshot {
		return unsupportedCurrent("CURRENT animation snapshot has no native ownership")
	}
	if l.retired {
		return nil
	}
	if !l.terminal {
		if l.references == 0 {
			return errors.New("CURRENT animation release has no owner")
		}
		l.references--
		if l.references != 0 {
			return nil
		}
		l.terminal = true
	}
	return terminal()
}

type currentTimeController struct {
	life                    currentAnimationLifetime
	record                  int
	recordOwner             CurrentImportIdentity
	clock                   KFController
	state                   *inlineState
	next                    *currentTimeController
	target                  *plotCurrentAV
	manager                 *currentActorManager
	boneLOD                 *currentPhysicalBoneLOD
	multi                   *currentMultiTarget
	morph                   *currentInlineMorph
	input                   *currentTransformInterpolator
	scalar                  *currentScalarInterpolator
	point3                  *currentPoint3Interpolator
	singleBlend             *currentBlend
	visibility              *currentScalarInterpolator
	visibilityBlend         *currentBlend
	visibilityRecord        int32
	propertyTarget          *currentPropertyLifetime
	propertySnapshot        *currentUnitPropertyRef
	colorTarget             uint16
	floatExtra              *currentFloatExtraController
	legacyLookAt            *currentLegacyLookAt
	legacyPath              *currentTransformInterpolator
	uv                      *currentUVController
	flip                    *currentFlipController
	texture                 *currentTextureController
	legacyParticle          *currentLegacyParticleController
	particle                *emissionState
	named                   currentNamedModifier
	nameFreed, scratchFreed bool
	loaded, linked          bool
	kfSingle                bool
	legacyVisLinkStarted    bool
}

type currentTransformInterpolator struct {
	life                                    currentAnimationLifetime
	record                                  int
	value                                   KFInterpolator
	data                                    *currentTransformData
	lookAt                                  *currentPhysicalLookAt
	path                                    *currentPhysicalPath
	compact                                 *KFCompact
	compactData                             *currentCompactData
	compactBasis                            *currentCompactBasis
	compactDataPending, compactBasisPending bool
	last                                    float32
	keys                                    [3]uint32
	loaded                                  bool
	sampled                                 *currentTransformState
}

type currentTransformData struct {
	life     currentAnimationLifetime
	record   int
	value    KFCurve
	loaded   bool
	prepared *currentTransformDataSource
	xyz      *currentXYZKey

	pending        *currentTransformKeyLoad
	present, freed uint8
	xyzFreed       uint8
}
type currentTransformKeyLoad struct {
	component   string
	count, mode uint32
	floating    *currentFloatKeyLoad
}

func newCurrentTimeController(kind string) (*currentTimeController, error) {
	if kind == "NiKeyframeController" {
		kind = "NiTransformController"
	}
	if kind == "NiParticleSystemController" {
		return nil, unsupportedCurrent("old ParticleSystemController constructor requires its actual process profile")
	}
	if !isCurrentPhysicalControllerKind(kind) {
		return nil, unsupportedCurrent("CURRENT %s factory/typed terminal is not qualified", kind)
	}
	c := newCurrentTimeControllerBase(kind)
	if kind == "NiBoneLODController" {
		c.boneLOD = newCurrentPhysicalBoneLOD()
	}
	if kind == "NiControllerManager" {
		c.manager = newCurrentDefaultManager(c)
	}
	if kind == "NiFloatExtraDataController" {
		c.floatExtra = new(currentFloatExtraController)
	}
	if isCurrentPhysicalNamedController(kind) {
		c.named.physical = true
	}
	if kind == "NiLookAtController" {
		c.clock.Flags &^= 0x80
		*c.state = newInlineState(c.clock)
		c.legacyLookAt = &currentLegacyLookAt{physical: c, target: -1}
	}
	if kind == "NiPathController" {
		c.legacyPath = newCurrentLegacyPath()
	}
	if kind == "NiUVController" {
		c.uv = new(currentUVController)
	}
	if kind == "NiFlipController" {
		c.flip = new(currentFlipController)
	}
	if kind == "NiTextureTransformController" {
		c.texture = &currentTextureController{}
	}
	if kind == "NiGeomMorpherController" {
		c.clock.Flags &^= 0x20
		*c.state = newInlineState(c.clock)
		c.morph = &currentInlineMorph{channel: -1, physical: c, clock: c.clock, dataRef: -1}
	}
	if kind == "NiMultiTargetTransformController" {
		c.clock.Flags &^= 0x20
		*c.state = newInlineState(c.clock)
		c.multi = new(currentMultiTarget)
	}
	if kind == "NiPSysEmitterCtlr" || isCurrentPhysicalEmitterFloatController(kind) || kind == "NiPSysUpdateCtlr" || kind == "NiPSysResetOnLoopCtlr" {
		if kind == "NiPSysUpdateCtlr" {
			c.clock.Start, c.clock.Stop = 0, 0
		}
		c.particle = &emissionState{previous: -math.MaxFloat32, clock: newInlineState(c.clock)}
		c.state = &c.particle.clock
	}
	return c, nil
}

func newCurrentTimeControllerBase(kind string) *currentTimeController {
	c := &currentTimeController{life: currentAnimationLifetime{kind: kind}, record: -1,
		clock: KFController{Next: -1, Target: -1, Interpolator: -1, Data: -1, Flags: 0x8c,
			Frequency: 1, Start: math.MaxFloat32, Stop: -math.MaxFloat32}}
	state := newInlineState(c.clock)
	c.state = &state
	c.visibilityRecord = -1
	return c
}

func newCurrentTransformInterpolator() *currentTransformInterpolator {
	p := &currentTransformInterpolator{life: currentAnimationLifetime{kind: "NiTransformInterpolator"}, record: -1, last: -math.MaxFloat32}

	p.value.Data = -1
	p.value.Pose = currentLegacyUnsetTransform()
	return p
}
func newCurrentTransformData() *currentTransformData {
	return &currentTransformData{life: currentAnimationLifetime{kind: "NiTransformData"}, record: -1}
}

func (c *currentTimeController) retain() error {
	if c == nil {
		return nil
	}
	return c.life.retain()
}
func (c *currentTimeController) release() error {
	if c == nil {
		return nil
	}
	if c.legacyParticle != nil && (c.legacyParticle.memberRetainPending != 0 || c.legacyParticle.nextRetainPending) {
		return unsupportedCurrent("old ParticleSystemController release cannot unwind an unfinished owning store")
	}
	return c.life.release(func() error {

		if c.life.phase == 0 {
			if c.legacyParticle != nil {
				if err := c.legacyParticle.destroyPhysicalMembers(); err != nil {
					return err
				}
			}
			if c.boneLOD != nil {
				if err := c.boneLOD.destroy(); err != nil {
					return err
				}
			}
			if c.uv != nil {
				if c.uv.dataPendingRetain {
					return unsupportedCurrent("UV terminal reached an unfinished Data store/retain")
				}

				if err := c.uv.data.release(); err != nil {
					return err
				}
				c.uv.data = nil
			}
			if c.legacyPath != nil {
				if err := c.legacyPath.destroyPath(); err != nil {
					return err
				}
				c.legacyPath.life.terminal = true
			}
			if c.manager != nil {
				if err := c.manager.destroyPhysicalMembers(); err != nil {
					return err
				}
			}
			if c.morph != nil {
				if err := c.morph.destroyPhysicalMembers(); err != nil {
					return err
				}
			}
			if c.multi != nil {
				if err := c.multi.destroy(); err != nil {
					return err
				}
			}
			if c.life.kind == "NiPSysEmitterCtlr" {
				c.scratchFreed = true
			}
			c.life.phase = 1
		}
		if c.life.phase == 1 {
			if err := c.visibility.release(); err != nil {
				return err
			}
			if err := c.visibilityBlend.release(); err != nil {
				return err
			}
			c.life.phase = 2
		}
		if c.life.phase == 2 {
			if c.flip != nil {

				if err := c.flip.release(); err != nil {
					return err
				}
			}
			if c.texture != nil {

				c.texture.nameBuffer = nil
				c.texture.nameInitialized = false
			}
			if c.floatExtra != nil {
				if _, _, err := c.floatExtra.nameOwner.physicalValue(c.floatExtra.namePresent); err != nil {
					return err
				}
				if err := c.floatExtra.nameOwner.release(); err != nil {
					return err
				}
			}
			if isCurrentPhysicalNamedController(c.life.kind) {

				if err := c.named.rawName.release(); err != nil {
					return err
				}
				if c.named.rawName != nil {
					c.nameFreed = true
				}
			}
			if c.floatExtra != nil && c.floatExtra.namePresent {
				c.nameFreed = true
			}
			c.life.phase = 3
		}
		if c.life.phase == 3 {
			if c.floatExtra != nil && !c.floatExtra.released {
				if err := c.floatExtra.extra.releaseMember(); err != nil {
					return err
				}
				c.floatExtra.released = true
			}
			if err := c.input.release(); err != nil {
				return err
			}
			if err := c.scalar.release(); err != nil {
				return err
			}
			if err := c.point3.release(); err != nil {
				return err
			}
			if err := c.singleBlend.release(); err != nil {
				return err
			}
			c.life.phase = 4
		}
		if c.life.phase == 4 {
			if err := c.next.release(); err != nil {
				return err
			}
			c.next = nil
			c.life.phase = 5
		}
		c.life.retired = true
		return nil
	})

}
func (p *currentTransformInterpolator) retain() error {
	if p == nil {
		return nil
	}
	return p.life.retain()
}
func (p *currentTransformInterpolator) release() error {
	if p == nil {
		return nil
	}
	return p.life.release(func() error {
		if p.lookAt != nil {
			return p.destroyLookAt()
		}
		if p.path != nil {
			return p.destroyPath()
		}
		if p.compact != nil {
			return p.destroyCompact()
		}
		if p.life.phase == 0 {

			if err := p.data.release(); err != nil {
				return err
			}
			p.life.phase = 1
		}
		p.life.retired = true
		return nil
	})
}
func (d *currentTransformData) retain() error {
	if d == nil {
		return nil
	}
	return d.life.retain()
}
func (d *currentTransformData) release() error {
	if d == nil {
		return nil
	}
	return d.life.release(func() error {

		for d.life.phase < 3 {
			slot := d.life.phase
			if d.present&(1<<slot) != 0 {
				if slot == 0 && d.value.Rotation.Mode == 4 {
					for axis := 0; axis < 3; axis++ {
						if d.xyzFreed&(1<<axis) != 0 {
							continue
						}
						if err := qualifyCurrentKeyDelete(d.value.Euler[axis].Mode, len(d.value.Euler[axis].Keys) != 0, false); err != nil {
							return err
						}
						d.value.Euler[axis] = KFTrack{}
						d.xyzFreed |= 1 << axis
					}
				}
				track := &d.value.Rotation
				if slot == 1 {
					track = &d.value.Translation
				}
				if slot == 2 {
					track = &d.value.Scale
				}
				if err := qualifyCurrentKeyDelete(track.Mode, true, slot == 0); err != nil {
					return err
				}
				d.freed |= 1 << slot
			}
			d.life.phase++
		}
		d.life.retired = true
		return nil
	})
}
func qualifyCurrentKeyDelete(mode uint32, present, rotation bool) error {
	if !present {
		return nil
	}
	switch mode {
	case 1, 2, 3, 5:
		return nil
	case 4:
		if rotation {
			return nil
		}
	}
	return unsupportedCurrent("CURRENT transform key delete mode %d is not qualified", mode)
}

func setCurrentAVController(node *plotCurrentAV, value *currentTimeController) error {
	if node == nil || node.effectSnapshot || node.effectLifetime == nil || node.effectLifetime.terminal {
		return unsupportedCurrent("CURRENT controller head store lacks a live physical AV")
	}
	life := node.effectLifetime
	if !life.controllerLinked && node.controller != nil {

		return unsupportedCurrent("CURRENT controller head inherited an unowned raw pointer")
	}
	if err := setCurrentController(&node.controller, value); err != nil {
		return err
	}
	life.controllerLinked = true
	return nil
}

func setCurrentController(slot **currentTimeController, value *currentTimeController) error {
	if *slot == value {
		return nil
	}
	if value != nil && (value.life.terminal || value.life.snapshot) {
		return unsupportedCurrent("CURRENT controller store requires a live physical input")
	}
	if err := (*slot).release(); err != nil {
		return err
	}
	*slot = value
	return value.retain()
}
func setCurrentControllerInput(c *currentTimeController, value *currentTransformInterpolator) error {
	if c.input == value {
		return nil
	}
	if value != nil && (value.life.terminal || value.life.snapshot) {
		return unsupportedCurrent("CURRENT controller input is terminal or a snapshot")
	}
	if err := c.input.release(); err != nil {
		return err
	}
	c.input = value
	return value.retain()
}
func setCurrentTransformData(p *currentTransformInterpolator, value *currentTransformData) error {
	if p.data == value {
		return nil
	}
	if value != nil && (value.life.terminal || value.life.snapshot) {
		return unsupportedCurrent("CURRENT transform Data is terminal or a snapshot")
	}
	if err := p.data.release(); err != nil {
		return err
	}
	p.data = value
	return value.retain()
}

type CurrentControllerReference struct{ controller *currentTimeController }

func (r CurrentControllerReference) IsNull() bool   { return r.controller == nil }
func (r CurrentControllerReference) Retain() error  { return r.controller.retain() }
func (r CurrentControllerReference) Release() error { return r.controller.release() }
func (r CurrentControllerReference) Kind() string {
	if r.controller == nil {
		return ""
	}
	return r.controller.life.kind
}
func (r CurrentControllerReference) ReferenceCount() (uint32, error) {
	if r.controller == nil {
		return 0, nil
	}
	if r.controller.life.snapshot {
		return 0, unsupportedCurrent("controller snapshot has no native count")
	}
	return r.controller.life.references, nil
}
func (r CurrentControllerReference) Next() CurrentControllerReference {
	if r.controller == nil {
		return CurrentControllerReference{}
	}
	return CurrentControllerReference{r.controller.next}
}
func (r CurrentControllerReference) Target() CurrentAVReference {
	if r.controller == nil {
		return CurrentAVReference{}
	}
	return CurrentAVReference{node: r.controller.target}
}
func (r CurrentControllerReference) Input() CurrentInterpolatorReference {
	if r.controller == nil {
		return CurrentInterpolatorReference{}
	}
	return CurrentInterpolatorReference{transform: r.controller.input, scalar: r.controller.scalar, point3: r.controller.point3, blend: r.controller.singleBlend}
}

type CurrentInterpolatorReference struct {
	blend     *currentBlend
	transform *currentTransformInterpolator
	scalar    *currentScalarInterpolator
	point3    *currentPoint3Interpolator
}

func (r CurrentInterpolatorReference) IsNull() bool {
	return r.transform == nil && r.scalar == nil && r.point3 == nil && r.blend == nil
}
func (r CurrentInterpolatorReference) Retain() error {
	if r.blend != nil {
		return r.blend.retain()
	}
	if r.scalar != nil {
		return r.scalar.retain()
	}
	if r.point3 != nil {
		return r.point3.retain()
	}
	return r.transform.retain()
}
func (r CurrentInterpolatorReference) Release() error {
	if r.blend != nil {
		return r.blend.release()
	}
	if r.scalar != nil {
		return r.scalar.release()
	}
	if r.point3 != nil {
		return r.point3.release()
	}
	return r.transform.release()
}
func (r CurrentInterpolatorReference) ReferenceCount() (uint32, error) {
	if r.blend != nil {
		if r.blend.life == nil || r.blend.life.snapshot {
			return 0, unsupportedCurrent("Blend input has no physical native count")
		}
		return r.blend.life.references, nil
	}
	if r.scalar != nil {
		if r.scalar.life.snapshot {
			return 0, unsupportedCurrent("interpolator snapshot has no native count")
		}
		return r.scalar.life.references, nil
	}
	if r.point3 != nil {
		if r.point3.life.snapshot {
			return 0, unsupportedCurrent("interpolator snapshot has no native count")
		}
		return r.point3.life.references, nil
	}
	if r.transform == nil {
		return 0, nil
	}
	if r.transform.life.snapshot {
		return 0, unsupportedCurrent("interpolator snapshot has no native count")
	}
	return r.transform.life.references, nil
}

type CurrentControllerSlot struct{ controller *currentTimeController }

func (s *CurrentControllerSlot) Borrow() CurrentControllerReference {
	if s == nil {
		return CurrentControllerReference{}
	}
	return CurrentControllerReference{s.controller}
}
func (s *CurrentControllerSlot) Set(r CurrentControllerReference) error {
	if s == nil {
		return errors.New("nil CURRENT controller owner slot")
	}
	return setCurrentController(&s.controller, r.controller)
}
func (s *CurrentControllerSlot) Clear() error { return s.Set(CurrentControllerReference{}) }

func (v CurrentSourceView) ControllerForRecord(record int) (CurrentControllerReference, error) {
	if v.stream == nil || record < 0 || record >= len(v.stream.records) {
		return CurrentControllerReference{}, errors.New("SOURCE controller record outside active table")
	}
	c := v.stream.records[record].controller
	if c == nil {
		return CurrentControllerReference{}, unsupportedCurrent("SOURCE record %d has no qualified physical controller", record)
	}
	return CurrentControllerReference{c}, nil
}

func (i *CurrentImport) findCurrentController(head *currentTimeController, record int, exact *currentTimeController) *currentTimeController {
	for c := head; c != nil; c = c.next {
		if c.record == record && c.recordOwner == i.identity && (exact == nil || c == exact) {
			return c
		}
	}
	return nil
}

func (i *CurrentImport) attachedController(record int, exact *currentTimeController) (*currentTimeController, int) {
	for _, id := range i.occurrences {
		if !i.tree.valid(id) {
			continue
		}
		node := i.tree.nodes[id]
		if c := i.findCurrentController(node.controller, record, exact); c != nil {
			return c, node.source
		}

		if node.unitProperties != nil {
			for _, ref := range node.unitProperties.local {
				if property := ref.physicalProperty(); property != nil {
					if c := i.findCurrentController(property.controller, record, exact); c != nil {
						return c, int(ref.record)
					}
				}
			}
		}
	}
	return nil, -1
}

func (i *CurrentImport) ControllerReference(record int) (CurrentControllerReference, error) {
	if i == nil || i.tree == nil {
		return CurrentControllerReference{}, errors.New("nil CURRENT controller namespace")
	}
	if c, _ := i.attachedController(record, nil); c != nil {
		return CurrentControllerReference{c}, nil
	}

	for _, id := range i.occurrences {
		if !i.tree.valid(id) {
			continue
		}
		for head := i.tree.nodes[id].controller; head != nil; head = head.next {
			if head.manager == nil {
				continue
			}
			for _, sequence := range head.manager.sequences {
				if sequence == nil || sequence.physical == nil {
					continue
				}
				for k := range sequence.physical.blocks {
					if c := i.findCurrentController(sequence.physical.blocks[k].controller.value.controller, record, nil); c != nil {
						return CurrentControllerReference{c}, nil
					}
				}
			}
		}
	}
	return CurrentControllerReference{}, fmt.Errorf("CURRENT controller record %d has no physical head/Next owner", record)
}
