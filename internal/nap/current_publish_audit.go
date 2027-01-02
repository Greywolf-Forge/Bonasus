// SPDX-License-Identifier: MIT
package nap

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"slices"
)

type CurrentPublishAudit struct {
	tree                       *CurrentTree
	actor                      *CurrentActor
	manager                    *currentActorManager
	body                       CurrentAVSlot
	kfm                        CurrentKFMSlot
	physicalManager, reference CurrentControllerSlot
	before, blendBefore        []byte
	cells                      map[*currentBlend]int
	blends                     map[*currentBlend][]int
	sequences                  []currentPublishSequenceAudit
	owners                     map[*currentAnimationLifetime]currentAnimationLifetime
	avOwners                   map[*currentAVLifetime]currentAVLifetime
	inputs                     map[currentSourceRootReference]currentPublishInputAudit
	banks                      map[*currentBlend]currentPublishBankAudit
	effects                    CurrentActorEffects
	operations                 []CurrentSequenceOperation
}

type currentPublishSequenceAudit struct {
	sequence    *currentActorSequence
	physical    *currentControllerSequence
	source      *CurrentKFSource
	owner       *CurrentControllerSequenceSlot
	ownerSlot   currentSourceRootSlot
	manager     *currentActorManager
	clip        *Clip
	wire        currentSequenceWire
	link        *currentActorSequence
	id          uint16
	blocks      []currentSequenceBlock
	bindings    []currentSequenceBinding
	attachments []currentSequenceAttachment
}

type currentPublishInputAudit struct {
	data                              *currentTransformData
	keyData                           CurrentKeyDataSlot
	boolean                           *currentBoolState
	floating                          *currentFloatState
	point3                            *currentPoint3State
	scalarKnown                       uint8
	pointKnown                        uint16
	loaded, dataPending, basisPending bool
	compactData                       *currentCompactData
	basis                             *currentCompactBasis
	sampled                           *currentTransformState
}

type currentPublishBankAudit struct {
	life      *currentAnimationLifetime
	cached    *currentTransformInterpolator
	scalar    *currentScalarInterpolator
	point3    *currentPoint3Interpolator
	growBy    uint8
	threshold uint32
	slots     []currentPublishSlotAudit
}
type currentPublishSlotAudit struct {
	address *currentBlendSlot
	track   *trackBinding
	input   currentSourceRootSlot
}

func (s *CurrentTree) CapturePublishAudit(actor *CurrentActor) (*CurrentPublishAudit, error) {
	if actor == nil || actor.terminal || actor.autoActivate || actor.physicalRebind != nil ||
		actor.currentActorManager == nil || actor.currentControllerBank == nil || actor.origin == nil || actor.origin.tree != s ||
		actor.currentActorManager.actor != actor || actor.currentActorManager.physical == nil ||
		actor.pendingAdd != nil || actor.pendingRemove != nil {
		return nil, errors.New("Publish audit requires a completed physical Actor without structural work")
	}
	a := &CurrentPublishAudit{tree: s, actor: actor, manager: actor.currentActorManager,
		body: actor.physicalBody, kfm: actor.physicalKFM,
		physicalManager: actor.physicalManager, reference: actor.physicalReference,
		cells: make(map[*currentBlend]int), blends: make(map[*currentBlend][]int), effects: actor.effects}
	state, err := s.captureStateAudit(a.cells)
	if err != nil {
		return nil, err
	}

	a.before, err = json.Marshal(state)
	if err != nil {
		return nil, err
	}
	a.blendBefore, err = json.Marshal(actor.blendStates(a.blends))
	if err != nil {
		return nil, err
	}
	if len(actor.sequences) != len(actor.sequenceOwners) {
		return nil, errors.New("Publish audit lost the physical Sequence owner array")
	}
	ids := make(map[uint16]bool)
	for index, seq := range actor.sequences {
		row := currentPublishSequenceAudit{sequence: seq, owner: actor.sequenceOwners[index]}
		if row.owner != nil {
			row.ownerSlot = row.owner.slot
		}
		if seq != nil {
			if seq.physical == nil || seq.manager != a.manager || seq.detaching ||
				seq.physical.binding != nil && !seq.physical.binding.done || row.owner == nil ||
				row.ownerSlot.pendingRetain || row.ownerSlot.value != (currentSourceRootReference{sequence: seq.physical}) || ids[seq.id] {
				return nil, errors.New("Publish audit has an incomplete or ambiguous physical Sequence")
			}
			ids[seq.id] = true
			row.physical, row.source, row.manager = seq.physical, seq.physicalSource, seq.manager
			row.clip, row.wire, row.link, row.id = seq.clip, seq.wire, seq.link, seq.id
			row.blocks = slices.Clone(seq.physical.blocks)
			row.bindings = slices.Clone(seq.bindings)
			row.attachments = slices.Clone(seq.attachments)
		}
		a.sequences = append(a.sequences, row)
	}
	a.banks = make(map[*currentBlend]currentPublishBankAudit, len(a.cells)+len(a.blends))
	for bank := range a.cells {
		a.banks[bank] = currentPublishBankAudit{}
	}
	for bank := range a.blends {
		a.banks[bank] = currentPublishBankAudit{}
	}
	for bank := range a.banks {
		if bank.life == nil || bank.life.terminal || bank.life.retired || bank.attachment != nil || bank.removal != nil || bank.deletingInputs {
			return nil, errors.New("Publish audit has an incomplete physical Blend continuation")
		}
		row := currentPublishBankAudit{life: bank.life, cached: bank.cached, scalar: bank.cachedScalar, point3: bank.cachedPoint3, growBy: bank.growBy, threshold: math.Float32bits(bank.threshold)}
		for i := range bank.slots {
			slot := &bank.slots[i]
			row.slots = append(row.slots, currentPublishSlotAudit{slot, slot.track, slot.physicalInput.sourceSlot()})
		}
		a.banks[bank] = row
	}
	a.owners, a.avOwners, a.inputs = a.captureOwners()
	return a, nil
}

func (a *CurrentPublishAudit) Observe(operation CurrentSequenceOperation) {
	if a != nil {
		a.operations = append(a.operations, operation)
	}
}

func (a *CurrentPublishAudit) captureOwners() (map[*currentAnimationLifetime]currentAnimationLifetime, map[*currentAVLifetime]currentAVLifetime, map[currentSourceRootReference]currentPublishInputAudit) {
	owners := make(map[*currentAnimationLifetime]currentAnimationLifetime)
	avs := make(map[*currentAVLifetime]currentAVLifetime)
	inputs := make(map[currentSourceRootReference]currentPublishInputAudit)
	add := func(life *currentAnimationLifetime) {
		if life != nil {
			owners[life] = *life
		}
	}
	observe := func(ref currentSourceRootReference) {
		var row currentPublishInputAudit
		switch {
		case ref.interpolator != nil:
			input := ref.interpolator
			add(&input.life)
			row.data, row.compactData, row.basis, row.sampled = input.data, input.compactData, input.compactBasis, input.sampled
			row.loaded, row.dataPending, row.basisPending = input.loaded, input.compactDataPending, input.compactBasisPending
		case ref.scalar != nil:
			input := ref.scalar
			add(&input.life)
			row.keyData, row.boolean, row.floating, row.scalarKnown = input.data, input.boolean, input.floating, input.scalarKnown
			row.compactData, row.basis = input.compactData, input.compactBasis
			row.loaded, row.dataPending, row.basisPending = input.loaded, input.compactDataPending, input.compactBasisPending
		case ref.point3 != nil:
			input := ref.point3
			add(&input.life)
			row.keyData, row.point3, row.pointKnown = input.data, input.sampled, input.pointKnown
			row.compactData, row.basis = input.compactData, input.compactBasis
			row.loaded, row.dataPending, row.basisPending = input.loaded, input.compactDataPending, input.compactBasisPending
		default:
			return
		}
		inputs[ref] = row
		if row.data != nil {
			add(&row.data.life)
		}
		if row.keyData.data != nil {
			add(&row.keyData.data.life)
		}
		if row.compactData != nil {
			add(&row.compactData.life)
		}
		if row.basis != nil {
			add(&row.basis.life)
		}
	}

	for _, node := range a.tree.nodes {
		if node != nil && node.lod != nil && node.lod.data != nil {
			add(&node.lod.data.life)
		}
		if node != nil && node.effectLifetime != nil {
			avs[node.effectLifetime] = *node.effectLifetime
		}
	}
	if tool := a.actor.physicalKFM.value; tool != nil {
		add(&tool.life)
	}
	if controller := a.manager.physical; controller != nil {
		add(&controller.life)
	}
	for _, row := range a.sequences {
		if row.sequence == nil {
			continue
		}
		add(&row.sequence.physical.life)
		for _, block := range row.sequence.physical.blocks {
			if controller := block.controller.value.controller; controller != nil {
				add(&controller.life)
			}
			observe(block.input.value.root())
		}
	}
	for bank := range a.banks {
		add(bank.life)
		observe(currentSourceRootReference{interpolator: bank.cached})
		observe(currentSourceRootReference{scalar: bank.cachedScalar})
		observe(currentSourceRootReference{point3: bank.cachedPoint3})
		for _, slot := range bank.slots {
			observe(slot.physicalInput.value.root())
		}
	}
	return owners, avs, inputs
}

func (a *CurrentPublishAudit) sameStructure() bool {
	x := a.actor
	if x.terminal || x.autoActivate || x.physicalRebind != nil || x.currentActorManager != a.manager ||
		x.physicalBody != a.body || x.physicalKFM != a.kfm || x.physicalManager != a.physicalManager ||
		x.physicalReference != a.reference || x.pendingAdd != nil || x.pendingRemove != nil ||
		len(x.sequences) != len(a.sequences) || len(x.sequenceOwners) != len(a.sequences) {
		return false
	}
	for index, row := range a.sequences {
		seq := x.sequences[index]
		if seq != row.sequence || x.sequenceOwners[index] != row.owner || row.owner != nil && row.owner.slot != row.ownerSlot {
			return false
		}
		if seq == nil {
			continue
		}
		if seq.physical != row.physical || seq.physicalSource != row.source || seq.manager != row.manager ||
			seq.clip != row.clip || seq.wire != row.wire || seq.link != row.link || seq.id != row.id || seq.detaching ||
			seq.physical.binding != nil && !seq.physical.binding.done ||
			!slices.Equal(seq.physical.blocks, row.blocks) || !slices.Equal(seq.bindings, row.bindings) || !slices.Equal(seq.attachments, row.attachments) {
			return false
		}
	}
	for bank, row := range a.banks {
		if bank.life != row.life || bank.cached != row.cached || bank.cachedScalar != row.scalar || bank.cachedPoint3 != row.point3 ||
			bank.growBy != row.growBy || math.Float32bits(bank.threshold) != row.threshold ||
			bank.attachment != nil || bank.removal != nil || bank.deletingInputs || len(bank.slots) != len(row.slots) {
			return false
		}
		for index, old := range row.slots {
			slot := &bank.slots[index]
			if slot != old.address || slot.track != old.track || slot.physicalInput.sourceSlot() != old.input {
				return false
			}
		}
	}
	return true
}

func expectBlendPublication(b *CurrentBlendState, slot uint8, op CurrentSequenceOperation) {
	if b.Count == 1 {
		b.SingleTime = op.Time
		return
	}
	s := &b.Inputs[slot]
	s.Time = op.Time
	if s.Weight == op.Weight && s.Ease == op.Ease {
		return
	}

	if s.Weight != op.Weight {
		s.Weight = op.Weight
	}
	if s.Ease != op.Ease {
		s.Ease = op.Ease
	}
	b.Flags |= 4
	b.HighSum, b.NextSum, b.HighEase = currentBlendUnset, currentBlendUnset, currentBlendUnset
}

func expectPublishedCell(cell *CurrentMultiTargetCellState, b *CurrentBlendState) {
	if b.Count == 1 {
		cell.SingleTime = math.Float32bits(b.SingleTime)
		return
	}
	cell.Flags = b.Flags
	cell.HighSum, cell.NextSum, cell.HighEase = math.Float32bits(b.HighSum), math.Float32bits(b.NextSum), math.Float32bits(b.HighEase)
	for i, input := range b.Inputs {
		s := &cell.Slots[i]
		s.Weight, s.Ease, s.Time = math.Float32bits(input.Weight), math.Float32bits(input.Ease), math.Float32bits(input.Time)
	}
}

func (a *CurrentPublishAudit) Compare() error {
	if a == nil || !a.sameStructure() {
		return errors.New("Publish changed physical owner or attachment structure")
	}
	effects := a.actor.effects
	if effects.SequenceAttachCalls != a.effects.SequenceAttachCalls || effects.SequenceDetachCalls != a.effects.SequenceDetachCalls ||
		effects.SequencePublications < a.effects.SequencePublications || effects.SequencePublications-a.effects.SequencePublications != uint64(len(a.operations)) {
		return errors.New("Publish audit requires the complete publication-only operation stream")
	}
	cells := make(map[*currentBlend]int)
	after, err := a.tree.captureStateAudit(cells)
	if err != nil {
		return err
	}
	if !maps.Equal(cells, a.cells) {
		return errors.New("Publish replaced an actual physical Blend bank")
	}
	blends := make(map[*currentBlend][]int)
	blendAfter := a.actor.blendStates(blends)
	if !maps.EqualFunc(blends, a.blends, func(x, y []int) bool { return slices.Equal(x, y) }) {
		return errors.New("Publish replaced an actual attached Blend observation")
	}
	owners, avs, inputs := a.captureOwners()
	if !maps.Equal(owners, a.owners) || !maps.Equal(avs, a.avOwners) || !maps.Equal(inputs, a.inputs) {
		return errors.New("Publish changed physical owner or input identity")
	}
	var expectedBlends []CurrentBlendState
	if err := json.Unmarshal(a.blendBefore, &expectedBlends); err != nil {
		return err
	}
	multiWrites := make(map[int]*CurrentBlendState)
	last := make(map[*currentActorSequence]uint32)
	for _, operation := range a.operations {
		if operation.Kind != CurrentSequencePublishOperation {
			return errors.New("Publish audit reached attach/detach instead of an immutable publication")
		}
		var sequence *currentActorSequence
		for _, row := range a.sequences {
			if row.sequence != nil && row.id == operation.Sequence {
				sequence = row.sequence
				break
			}
		}
		if sequence == nil {
			return errors.New("Publish operation has no captured physical Sequence")
		}
		word := math.Float32bits(operation.Time)
		last[sequence] = word
		for index, block := range sequence.physical.blocks {
			if block.blend == nil {
				continue
			}
			if index >= len(sequence.bindings) {
				return errors.New("Publish lost its binding order")
			}
			binding, bank, slot := sequence.bindings[index], block.blend, block.blendIndex
			ordinals := a.blends[bank]
			controller, target := block.controller.value.controller, binding.target

			if binding.producer == nil || !a.manager.ownsSequenceBank(binding.producer.bank) {
				return errors.New("Publish block lost its controller bank")
			}
			owner := binding.producer.bank
			handle, err := owner.physicalControllerHandle(controller)
			if err != nil {
				return err
			}
			if handle != binding.controller {
				return errors.New("Publish block controller has a different physical handle")
			}
			if len(ordinals) == 0 || bank.count == 0 || int(slot) >= len(bank.slots) ||
				bank.count == 1 && bank.single != slot || bank.count > 1 && bank.single != currentBlendNoSlot ||
				owner.controllers[binding.controller] != binding.producer ||
				binding.producer.physical != nil && binding.producer.physical != controller ||
				controller == nil || target < 0 || target >= len(binding.producer.targets) || binding.producer.targets[target].blend != bank ||
				bank.slots[slot].track != binding.track || bank.slots[slot].physicalInput.sourceSlot() != block.input.sourceSlot() ||
				binding.track == nil || binding.track.physicalInput.root() != block.input.value.root() {
				return errors.New("Publish requires the exact attached physical bank and input")
			}
			if controller.multi != nil {
				if !binding.producer.multi || target >= len(controller.multi.blends) || controller.multi.blends[target] != bank {
					return errors.New("Publish lost its actual Multi cell")
				}
			} else if !binding.producer.multi && binding.producer.physical == controller &&
				(target == 0 && controller.singleBlend == bank || target == 1 && controller.visibilityBlend == bank) {

			} else {
				return errors.New("Publish bank has no qualified physical owning controller slot")
			}
			attached := false
			for _, attachment := range sequence.attachments {
				if attachment.producer == binding.producer && attachment.controller == binding.controller && attachment.target == binding.target &&
					attachment.slot == slot && attachment.track == binding.track && attachment.source == binding.source {
					attached = true
					break
				}
			}
			if !attached {
				return errors.New("Publish exception has no actual Sequence attachment")
			}
			for _, ordinal := range ordinals {
				expectBlendPublication(&expectedBlends[ordinal], slot, operation)
			}
			if identity, ok := a.cells[bank]; ok {
				multiWrites[identity] = &expectedBlends[ordinals[0]]
			}
		}
	}
	for sequence, word := range last {
		if !sequence.active || math.Float32bits(sequence.input) != word || math.Float32bits(sequence.time.mapped) != word {
			return errors.New("Publish operation disagrees with the actual retained mapped time")
		}
	}
	var expected currentStateAuditSnapshot
	if err := json.Unmarshal(a.before, &expected); err != nil {
		return err
	}
	for ci := range expected.MultiTargets.Controllers {
		for bi := range expected.MultiTargets.Controllers[ci].Cells {
			cell := &expected.MultiTargets.Controllers[ci].Cells[bi]
			if bank := multiWrites[cell.Identity]; bank != nil {
				expectPublishedCell(cell, bank)
			}
		}
	}
	want, err := json.Marshal(expected)
	if err != nil {
		return err
	}
	got, err := json.Marshal(after)
	if err != nil {
		return err
	}
	if !bytes.Equal(want, got) {
		return errors.New("Publish changed physical retained state outside its observed bank stores")
	}
	want, err = json.Marshal(expectedBlends)
	if err != nil {
		return err
	}
	got, err = json.Marshal(blendAfter)
	if err != nil {
		return err
	}
	if !bytes.Equal(want, got) {
		return errors.New("Publish changed an attached Blend outside its observed bank stores")
	}
	return nil
}
