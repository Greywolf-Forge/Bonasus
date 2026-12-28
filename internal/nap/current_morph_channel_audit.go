// SPDX-License-Identifier: MIT
package nap

import "slices"

type CurrentMorphChannelAudit struct {
	Version          string
	PhysicalCapacity int
	UnusedBlocks     []int
	Targets          []CurrentMorphChannelTargetAudit
}

type CurrentMorphChannelTargetAudit struct {
	PhysicalBlock    int
	Names            [5]string
	InputPresent     bool
	SourceRecord     int32
	SourceRecordType string
	Constructed      bool
	MorphTarget      *uint32 `json:",omitempty"`
	ModelBound       bool
	PhysicalBindings []CurrentMorphChannelBindingAudit
	Issue            string
}

type CurrentMorphChannelBindingAudit struct {
	Controller, TargetSlot int
	InputSlot              uint8
	ControllerPresent      bool
	BlendBound             bool
}

func auditCurrentMorphChannel(row *CurrentChannelAudit, authored int, clip *Clip, actor *CurrentActor, file *KFFile, sequence *KFSequence, palette map[string]int, used map[int]bool) {
	morph := &CurrentMorphChannelAudit{Version: "v1-physical-targets", PhysicalCapacity: len(sequence.Blocks)}
	row.Morph = morph
	type physicalBlock struct {
		index int
		value currentLegacyControlledBlock
	}
	var blocks []physicalBlock
	if file.legacyNamedSequence() {

		row.Interpolator, row.InterpolatorType = -1, ""
		physical, _, err := file.legacyControlledBlocks(sequence)
		if err != nil {
			row.Issue = err.Error()
			return
		}
		morph.PhysicalCapacity = len(physical)
		for index, block := range physical {
			if block.head < 0 {
				morph.UnusedBlocks = append(morph.UnusedBlocks, index)
			} else if block.head == authored {
				blocks = append(blocks, physicalBlock{index, block})
			}
		}
	} else {
		block := sequence.Blocks[authored]
		blocks = append(blocks, physicalBlock{authored, currentLegacyControlledBlock{head: authored, names: row.BindingNames,
			input: currentKFInputIdentity{file: file, record: block.Interpolator}, null: block.Interpolator < 0, morph: true}})
	}
	controllerSet := make(map[int]bool)
	for _, physical := range blocks {
		block := physical.value
		item := CurrentMorphChannelTargetAudit{PhysicalBlock: physical.index, Names: block.names, InputPresent: !block.null,
			SourceRecord: block.input.record, Constructed: block.input.constructed, MorphTarget: observeInputMorphTarget(block.input)}
		if block.input.record >= 0 && int(block.input.record) < len(file.Records) {
			item.SourceRecordType = file.Records[block.input.record].Type
		}
		if block.null {
			item.Issue = "NULL physical input; generic binding does not visit the palette"
			morph.Targets = append(morph.Targets, item)
			continue
		}
		if clip == nil {
			item.Issue = "model binding unavailable"
			morph.Targets = append(morph.Targets, item)
			continue
		}
		node, present := palette[block.names[0]]
		if !present {
			item.Issue = "authored target absent from model palette"
			morph.Targets = append(morph.Targets, item)
			continue
		}
		var track *trackBinding
		for index := range clip.bindings {
			candidate := &clip.bindings[index]
			if used[index] || candidate.node != node || candidate.morphName == nil || candidate.sourceController != sequence.Blocks[authored].Controller || candidate.sourceInput != block.input || candidate.controllerKind != block.names[2] || candidate.controllerID != block.names[3] || candidate.propertyKind != block.names[1] || candidate.morphName.value != block.names[4] {
				continue
			}
			used[index], item.ModelBound, track = true, true, candidate
			break
		}
		row.ModelBound = row.ModelBound || item.ModelBound
		if track == nil {
			item.Issue = "physical Morph block omitted by model binding"
		} else if actor != nil {
			var sequences []*currentActorSequence
			if manager := actor.currentActorManager; manager != nil {
				sequences = slices.Clone(manager.sequences)
			}
			if actor.currentActorSequence.clip == clip && !slices.Contains(sequences, &actor.currentActorSequence) {

				sequences = append(sequences, &actor.currentActorSequence)
			}
			for _, current := range sequences {
				if current == nil || current.clip != clip {
					continue
				}
				for _, binding := range current.bindings {
					source := binding.source
					if source == nil {
						source = binding.track
					}
					if source != track {
						continue
					}
					state := CurrentMorphChannelBindingAudit{Controller: binding.controller, TargetSlot: binding.target, InputSlot: binding.slot,
						ControllerPresent: !binding.unbound || binding.controllerRetained, BlendBound: !binding.unbound}
					item.PhysicalBindings = append(item.PhysicalBindings, state)
					if state.ControllerPresent {
						controllerSet[state.Controller] = true
					}
				}
			}
		}
		if item.ModelBound {
			controller, blend := false, false
			for _, binding := range item.PhysicalBindings {
				controller = controller || binding.ControllerPresent
				blend = blend || binding.BlendBound
			}
			if !controller {
				item.Issue = "no physical CURRENT producer"
			} else if !blend {
				item.Issue = "physical Morph controller retained without a bound input blend"
			}
		}
		morph.Targets = append(morph.Targets, item)
	}
	for id := range controllerSet {
		row.PhysicalControllers = append(row.PhysicalControllers, id)
	}
	slices.Sort(row.PhysicalControllers)
	if len(morph.Targets) == 0 {
		row.Issue = "Morph head produced no physical controlled inputs"
	} else {
		for _, item := range morph.Targets {
			if item.Issue != "" {
				row.Issue = "one or more physical Morph blocks have an unavailable input or binding"
				break
			}
		}
	}
}
