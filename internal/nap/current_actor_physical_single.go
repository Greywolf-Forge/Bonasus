// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *currentControllerSequence) zeroFilledIdentifiers(read func(*currentSequenceDescriptor, int) (string, bool, error)) (bool, error) {
	first, other := false, false
	for j := range s.descriptors {
		d := &s.descriptors[j]
		if d.palette.value.stringPalette == nil || d.palette.value.stringPalette != s.descriptors[0].palette.value.stringPalette ||
			d.offsets[0] == 0xffff || d.offsets[3] != 0 || d.offsets[4] != 0 {
			return false, nil
		}
		kind, present, err := read(d, 2)
		if err != nil || !present {
			return false, err
		}
		if kind == "NiTransformController" {
			if d.offsets[1] != 0 {
				return false, nil
			}
			first = first || d.offsets[0] == 0
			other = other || d.offsets[0] != 0
		}
	}
	return first && other, nil
}

func zeroIDSingle(head *currentTimeController, kind string, node *plotCurrentAV, ref currentUnitPropertyRef, input currentSequenceReference) *currentTimeController {
	var match *currentTimeController
	for c := head; c != nil; c = c.next {
		if c.life.kind == kind {
			if match != nil {
				return nil
			}
			match = c
		}
	}
	if match == nil || match.kfSingle || match.clock.Flags&0x20 == 0 {
		return nil
	}
	switch kind {
	case "NiTransformController":
		if !ref.present() && match.target == node && input.interpolator != nil {
			return match
		}
	case "NiVisController":
		if !ref.present() && match.target == node && input.scalar != nil && input.scalar.boolean != nil {
			return match
		}
	case "NiAlphaController":
		if p := ref.physicalProperty(); p != nil && p.material != nil && match.propertyTarget == p &&
			input.scalar != nil && (input.scalar.floating != nil || input.scalar.compact != nil) {
			return match
		}
	}
	return nil
}

func (c *currentTimeController) checkRetainedSingleTarget(name, descriptor string, ref currentUnitPropertyRef) (bool, error) {
	p := ref.physicalProperty()
	var valid bool
	switch c.life.kind {
	case "NiVisController", "NiTransformController":
		valid = descriptor == "" && p == nil
	case "NiAlphaController", "NiMaterialColorController":
		valid = descriptor == "NiMaterialProperty" && (p == nil || p.material != nil)
	case "NiTextureTransformController":
		valid = descriptor == "NiTexturingProperty" && c.texture != nil && p != nil && p.texturing != nil
	default:
		return false, nil
	}
	if !valid || c.life.terminal || c.life.snapshot || !c.loaded || !c.linked ||
		p != nil && (p.terminal || p.kind != descriptor) || p == nil && ref != (currentUnitPropertyRef{}) {
		return false, unsupportedCurrent("physical %s candidate lacks its live target %q on %q", c.life.kind, descriptor, name)
	}
	return true, nil
}

func currentPhysicalSingleBlendType(kind string) string {
	switch kind {
	case "NiVisController":
		return "NiBlendBoolInterpolator"
	case "NiAlphaController", "NiTextureTransformController", "NiFloatExtraDataController", "NiLightDimmerController":
		return "NiBlendFloatInterpolator"
	case "NiMaterialColorController", "NiLightColorController":
		return "NiBlendPoint3Interpolator"
	case "NiTransformController":
		return "NiBlendTransformInterpolator"
	default:
		return ""
	}
}

func newCurrentPhysicalSingleBlend(kind string) (*currentBlend, error) {
	name := currentPhysicalSingleBlendType(kind)
	if name == "" {
		return nil, unsupportedCurrent("physical Single %s lacks its typed Blend factory", kind)
	}
	return newCurrentPhysicalTypedBlend(name)
}

func newCurrentPhysicalTypedBlend(name string) (*currentBlend, error) {
	switch name {
	case "NiBlendBoolInterpolator", "NiBlendFloatInterpolator", "NiBlendPoint3Interpolator", "NiBlendTransformInterpolator":
	default:
		return nil, unsupportedCurrent("physical input lacks typed Blend factory %s", name)
	}
	b := newCurrentBlend(2)
	b.life = &currentAnimationLifetime{kind: name}
	return b, nil
}

func (b *currentBlend) retain() error {
	if b == nil {
		return nil
	}
	if b.life == nil {
		return unsupportedCurrent("CURRENT Blend has no physical owning header")
	}
	return b.life.retain()
}
func (b *currentBlend) release() error {
	if b == nil {
		return nil
	}
	if b.life == nil {
		return unsupportedCurrent("CURRENT Blend terminal lacks its physical owning header")
	}
	return b.life.release(func() error {

		if err := b.destroyPhysicalInputs(); err != nil {
			return err
		}
		b.life.retired = true
		return nil
	})
}

func setCurrentSingleBlend(c *currentTimeController, b *currentBlend) error {
	return setCurrentSingleTypedInput(c, CurrentInterpolatorReference{blend: b})
}

func setCurrentPoint3Input(c *currentTimeController, p *currentPoint3Interpolator) error {
	return setCurrentSingleTypedInput(c, CurrentInterpolatorReference{point3: p})
}

func setCurrentSingleTypedInput(c *currentTimeController, next CurrentInterpolatorReference) error {
	if c == nil || c.life.terminal || c.life.snapshot {
		return unsupportedCurrent("physical Single input store lacks its live controller")
	}
	old := (CurrentControllerReference{controller: c}).Input()
	count := 0
	for _, present := range []bool{old.transform != nil, old.scalar != nil, old.point3 != nil, old.blend != nil} {
		if present {
			count++
		}
	}
	if count > 1 || next.transform != nil || next.scalar != nil || next.blend != nil && next.point3 != nil {
		return errors.New("physical Single has multiple or unqualified objects in its one input slot")
	}
	if old == next {
		return nil
	}
	if b := next.blend; b != nil && (b.life == nil || b.life.terminal || b.life.snapshot) {
		return unsupportedCurrent("physical Single input store lacks its live typed Blend")
	}
	if p := next.point3; p != nil && (p.life.terminal || p.life.snapshot) {
		return unsupportedCurrent("physical Single input store lacks its live typed Point3")
	}
	if err := old.Release(); err != nil {
		return err
	}
	c.input, c.scalar, c.point3, c.singleBlend = nil, nil, next.point3, next.blend
	return next.Retain()
}

func (m *currentActorManager) bindPhysicalSingle(s *currentActorSequence, j int, c *currentTimeController, object int, frame *currentPhysicalSequenceBinding, descriptorString func(*currentSequenceDescriptor, int) (string, bool, error)) error {
	if c == nil {
		return errors.New("physical Single bind has no matched controller")
	}
	if !m.origin.tree.valid(object) {
		return unsupportedCurrent("physical Single has no live target")
	}
	bank := m.currentControllerBank
	if node := m.origin.tree.nodes[object]; node.origin != m.origin {
		if !m.attachedSequenceTarget(node, object) {
			return unsupportedCurrent("physical Single lost its attached body")
		}
		bank = currentControllerBankForImport(node.origin)
	}
	want := currentPhysicalSingleBlendType(c.life.kind)
	index := 0
	if c.life.kind == "NiPSysEmitterCtlr" {

		name, present, err := descriptorString(&s.physical.descriptors[j], 4)
		if err != nil {
			return err
		}
		index, err = currentPhysicalEmitterChannel(name, present)
		if err != nil {
			return err
		}
		if index < 0 {
			s.bindings[j].unbound = true
			s.bindings[j].miss = bindEmitterChannel
			return nil
		}
		want = currentPhysicalEmitterBlendType(index)
	}
	if c.life.terminal || !c.singleReady() || want == "" {
		return unsupportedCurrent("physical Sequence requires the owning typed %s Blend receiver", c.life.kind)
	}
	previousScalar := c.scalar
	previousPoint := c.point3
	blend := c.singleBlend
	if index == 1 {
		blend = c.visibilityBlend
	}
	if blend == nil {
		var err error
		blend, err = newCurrentPhysicalTypedBlend(want)
		if err != nil {
			return err
		}

		frame.pendingSingleBlend = blend
		if index == 0 {
			err = setCurrentSingleBlend(c, blend)
		} else {
			err = setCurrentEmitterActiveInput(c, CurrentInterpolatorReference{blend: blend})
		}
		if err != nil {
			return err
		}
		frame.pendingSingleBlend = nil
	}
	if blend.life == nil || blend.life.terminal || blend.life.snapshot {
		return unsupportedCurrent("physical Single reached an unqualified loaded Blend")
	}
	if blend.life.kind != want {
		return unsupportedCurrent("physical Single typed Update is incompatible with %s", blend.life.kind)
	}
	if bank != m.currentControllerBank {
		bank.actor, bank.origin.managed = m.actor, bank
	}

	c.clock.Flags |= 0x20
	m.actor.recordSelectController(c)
	if c.life.kind == "NiLightColorController" {
		if view := bank.origin.lightControls[int32(c.record)]; view != nil {

			if view.channel.physicalController != c || c.state != &view.state {
				return unsupportedCurrent("physical LightColor bind lost its borrowed clock view")
			}
			view.channel.clock = c.clock
			view.channel.colorTarget = c.colorTarget
			view.channel.pointInput = nil
		}
		if previousPoint != nil && previousPoint.life.retired && bank.origin.controls != nil &&
			bank.origin.controls.points[int32(previousPoint.record)] == previousPoint.sampled {
			delete(bank.origin.controls.points, int32(previousPoint.record))
		}
	}
	if c.life.kind == "NiLightDimmerController" {
		if view := bank.origin.lightControls[int32(c.record)]; view != nil {
			if view.channel.physicalController != c || c.state != &view.state {
				return unsupportedCurrent("physical LightDimmer bind lost its borrowed clock view")
			}
			view.channel.clock = c.clock
			view.channel.floatInput = nil
		}
		if previousScalar != nil && previousScalar.life.retired && bank.origin.controls != nil &&
			bank.origin.controls.floats[int32(previousScalar.record)] == previousScalar.floating {
			delete(bank.origin.controls.floats, int32(previousScalar.record))
		}
	}
	if c.floatExtra != nil && bank.origin.controls != nil {
		for k := range bank.origin.controls.source.channels {
			ch := &bank.origin.controls.source.channels[k]
			if ch.physicalController == c {
				ch.clock, ch.floatInput = c.clock, nil
			}
		}
		if previousScalar != nil && previousScalar.life.retired && bank.origin.controls.floats[int32(previousScalar.record)] == previousScalar.floating {
			delete(bank.origin.controls.floats, int32(previousScalar.record))
		}
	}
	block := &s.physical.blocks[j]
	if err := block.controller.Set(currentSourceRootReference{controller: c}); err != nil {
		return err
	}
	block.blend = blend
	id, err := bank.physicalControllerHandle(c)
	if err != nil {
		return err
	}
	track := s.bindings[j].source
	producer, err := bank.physicalSingleProducer(c, id, object, index, blend, track)
	if err != nil {
		return err
	}
	s.bindings[j] = currentSequenceBinding{controller: id, target: index, producer: producer,
		track: track, source: track, slot: block.blendIndex}
	return nil
}

func (a *CurrentActor) admitPhysicalSequenceScalar(track *trackBinding, fresh bool) error {
	if a == nil {
		return errors.New("physical Sequence scalar admission has no Actor")
	}
	if track != nil && track.physicalInput.scalar != nil && track.physicalInput.scalar.compact != nil {
		return a.admitPhysicalSequenceCompactFloat(track, fresh)
	}
	if err := preparePhysicalSequenceScalar(track, fresh); err != nil {
		return err
	}
	p := track.physicalInput.scalar
	if p.boolean != nil {
		if a.bools == nil {
			a.bools = make(currentKFBools)
		}
		a.bools[track.sourceInput] = p.boolean
	} else {
		if a.floats == nil {
			a.floats = make(currentKFFloats)
		}
		a.floats[track.sourceInput] = p.floating
	}
	return nil
}

func preparePhysicalSequenceScalar(track *trackBinding, fresh bool) error {
	if track == nil || track.physicalInput.scalar == nil {
		return errors.New("physical Sequence scalar admission lacks its actual input")
	}
	p := track.physicalInput.scalar
	if p.life.terminal || !p.loaded {
		return unsupportedCurrent("physical Sequence scalar input is incomplete or terminal")
	}
	if track.sourceInput.scalar != p {
		return errors.New("physical Sequence scalar identity lost its actual input")
	}
	if p.compact != nil {

		if _, err := physicalSequenceCompactFloatInput(track); err != nil {
			return err
		}
		id := track.sourceInput
		if id.file == nil || id.record < 0 || int(id.record) >= len(id.file.Records) {
			return unsupportedCurrent("physical Sequence compact Float lacks its loaded input identity")
		}
		if err := p.prepare(); err != nil {
			return err
		}
		if fresh {
			track.scalar = &scalarTrack{source: &p.wire}
		}
		return nil
	}
	keys, err := p.data.Borrow().Track()
	if err != nil {
		return err
	}
	if p.boolean != nil {
		if fresh {
			track.boolSource = &currentBoolSource{record: int32(p.record), value: byte(p.wire.Scalar),
				keys: keys, timeline: p.boolean.timeline}
		}
		return nil
	}
	if p.floating != nil {
		if err = p.prepare(); err != nil {
			return err
		}
		if fresh {
			track.scalar = &scalarTrack{source: &p.wire, keys: keys}
		}
		return nil
	}
	return unsupportedCurrent("physical Sequence scalar has no qualified sampler")
}

func (bank currentKFBools) samplePhysical(track *trackBinding, at float32) (byte, bool, error) {
	p := track.physicalInput.scalar
	if p == nil || bank[track.sourceInput] != p.boolean {
		return 0, false, unsupportedCurrent("physical Bool lost its Actor state alias")
	}
	return samplePhysicalSequenceBool(track, at)
}

func samplePhysicalSequenceBool(track *trackBinding, at float32) (byte, bool, error) {
	p := track.physicalInput.scalar
	if p == nil || p.life.terminal || !p.loaded || p.boolean == nil ||
		track.sourceInput.scalar != p {
		return 0, false, unsupportedCurrent("physical Bool lost its live owning input/state alias")
	}
	keys, err := p.data.Borrow().Track()
	if err != nil {
		return 0, false, err
	}
	value, valid, err := p.boolean.sample(keys, at)
	if err != nil || !valid {
		return 0, false, err
	}
	if value {
		return 1, true, nil
	}
	return 0, true, nil
}

func (bank currentKFFloats) samplePhysical(track *trackBinding, at float32) (float32, bool, error) {
	p := track.physicalInput.scalar
	if p == nil || bank[track.sourceInput] != p.floating {
		return 0, false, unsupportedCurrent("physical Float lost its Actor state alias")
	}
	return samplePhysicalSequenceFloat(track, at)
}

func samplePhysicalSequenceFloat(track *trackBinding, at float32) (float32, bool, error) {
	p := track.physicalInput.scalar
	if p == nil || p.life.terminal || !p.loaded || p.floating == nil ||
		track.sourceInput.scalar != p {
		return 0, false, unsupportedCurrent("physical Float lost its live owning input/state alias")
	}
	if _, err := p.data.Borrow().Track(); err != nil {
		return 0, false, err
	}
	return p.floating.sample(at)
}

func (b *currentControllerBank) physicalSingleProducer(c *currentTimeController, id, object, index int,
	blend *currentBlend, track *trackBinding) (*currentManagedController, error) {
	count := 1
	if c.life.kind == "NiPSysEmitterCtlr" {
		count = 2
	}
	if index < 0 || index >= count {
		return nil, errors.New("physical typed input has an invalid target slot")
	}
	producer := b.controllers[id]
	if producer == nil {
		producer = &currentManagedController{source: id, bank: b, physical: c,
			targets: make([]currentManagedTarget, count)}
		for k := range producer.targets {
			producer.targets[k].object = -1
		}
		b.controllers[id] = producer
	} else if producer.physical != c || producer.bank != b || producer.multi || len(producer.targets) != count {
		return nil, errors.New("physical typed input disagrees with its existing canonical producer")
	}
	target := &producer.targets[index]
	if target.blend != nil && target.blend != blend {
		return nil, errors.New("physical typed input disagrees with its actual owning slot")
	}
	if target.blend == nil {

		target.object, target.blend = object, blend
	}
	target.track = track
	return producer, nil
}

func (b *currentBlend) requireSingleFloatInput(track *trackBinding, snapshot bool) error {
	if track == nil {
		return unsupportedCurrent("physical Float Blend reached a NULL input view")
	}
	p := track.physicalInput.scalar
	if p == nil || track.physicalInput != (currentSequenceReference{scalar: p}) ||
		track.sourceInput.scalar != p || p.life.terminal || p.life.snapshot != snapshot ||
		!p.loaded || p.floating == nil {
		return unsupportedCurrent("physical Float Blend input lost its typed owner")
	}
	switch p.life.kind {
	case "NiFloatInterpolator":
	case "NiBSplineCompFloatInterpolator":

		if snapshot || p.life.retired || p.scalarKnown != 0x0f || p.compact == nil ||
			p.compactDataPending || p.compactBasisPending || p.floating.source == nil ||
			p.floating.source.compact != p.compact || p.wire.Spline != p.compact ||
			p.floating.compact == nil || p.floating.compact.data != p.compactData ||
			p.floating.compact.basis != p.compactBasis {
			return unsupportedCurrent("physical Float Blend compact input lost its live owner/sampler aliases")
		}
	default:
		return unsupportedCurrent("physical Float Blend input lost its typed owner")
	}
	if snapshot {
		if err := requireSnapshotPhysicalFloat(p, "SingleFloat"); err != nil {
			return err
		}
	}
	found := false
	for _, slot := range b.slots {
		if slot.track == track {
			if slot.physicalInput.value != track.physicalInput {
				return unsupportedCurrent("physical Float Blend lost its owning slot/input alias")
			}
			found = true
		}
	}
	if !found || b.count == 1 && (b.cachedScalar != p || b.cached != nil || b.cachedPoint3 != nil) {
		return unsupportedCurrent("physical Float Blend lost its borrowed input cache")
	}
	return nil
}
