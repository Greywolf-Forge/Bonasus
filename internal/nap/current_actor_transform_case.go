// SPDX-License-Identifier: MIT
package nap

import "strings"

func (m *currentActorManager) caseTransform(sequence *currentControllerSequence, index int, multi *currentTimeController, name currentCStringRead, read func(*currentSequenceDescriptor, int) (string, bool, error)) (*plotCurrentAV, int, error) {
	text, err := currentCStringText(name)
	if err != nil || text == "" {
		return nil, -1, err
	}
	records := m.origin.rig.geometry.Walk.Records
	if multi.record >= len(records) || records[multi.record].Type != "NiMultiTargetTransformController" {
		return nil, -1, nil
	}
	var bone *plotCurrentAV
	for _, target := range multi.multi.targets {
		if target == nil || target.origin != m.origin || target.replaced || !target.namePresent || target.record == nil || len(target.record.Name) != len(text) {
			continue
		}
		equal, e := unitASCIIEqual(target.record.Name, text)
		if e != nil || !equal {
			continue
		}
		if target.record.Name == text || bone != nil {
			return nil, -1, nil
		}
		bone = target
	}
	if bone == nil {
		return nil, -1, nil
	}
	linked := false
	for _, ref := range records[multi.record].References {
		if strings.HasPrefix(ref.Role, "extra-target[") && int(ref.Value) == bone.source {
			linked = true
			break
		}
	}
	if !linked || m.palette.scene != m.origin.tree.nodes[m.master] {
		return nil, -1, nil
	}
	found := m.uniqueSequenceObject(bone, text, true)
	if found < 0 {
		return nil, -1, nil
	}
	only, err := sequence.uniqueInput(index, text, "NiTransformController", read)
	if !only || err != nil {
		return nil, -1, err
	}
	return bone, found, nil
}

func (sequence *currentControllerSequence) uniqueInput(index int, text, controller string, read func(*currentSequenceDescriptor, int) (string, bool, error)) (bool, error) {
	for i := range sequence.descriptors {
		if i == index || sequence.blocks[i].input.value.isNull() {
			continue
		}
		d := &sequence.descriptors[i]
		kind, _, err := read(d, 2)
		if err != nil {
			return false, err
		}
		if kind != controller {
			continue
		}
		other, _, err := read(d, 0)
		if err != nil {
			return false, err
		}
		if equal, _ := unitASCIIEqual(other, text); equal {
			return false, nil
		}
	}
	return true, nil
}

func (m *currentActorManager) weightedCaseTransform(p *currentControllerSequence, j int, read func(*currentSequenceDescriptor, int) (string, bool, error)) (int, error) {
	d := &p.descriptors[j]
	if d.offsets[1] != 0xffff || d.offsets[3] != 0xffff || d.offsets[4] != 0xffff {
		return -1, nil
	}
	kind, _, err := read(d, 2)
	if err != nil || kind != "NiTransformController" {
		return -1, err
	}
	text, present, err := read(d, 0)
	if err != nil || !present {
		return -1, err
	}
	id := m.uniqueSequenceName(text, true)
	if id < 0 || id == m.master {
		return -1, nil
	}
	node := m.origin.tree.nodes[id]
	if node.origin != m.origin || node.record.Type != "NiNode" || node.record.Name == text || node.controller != nil ||
		node.effectSnapshot || node.effectLifetime == nil || node.effectLifetime.terminal || !m.hasWeightedBone(node) {
		return -1, nil
	}
	only, err := p.uniqueInput(j, text, "NiTransformController", read)
	if err != nil || !only {
		return -1, err
	}
	return id, nil
}

func (m *currentActorManager) hasWeightedBone(node *plotCurrentAV) bool {
	tree := m.origin.tree
	within := func(id, root int) bool {
		for remaining := len(tree.nodes); remaining > 0 && tree.valid(id); remaining-- {
			n := tree.nodes[id]
			if n.origin != m.origin || n.replaced {
				return false
			}
			if id == root {
				return true
			}
			id = n.parent
		}
		return false
	}
	for id, shape := range tree.nodes {
		if shape == nil || shape.skin == nil || shape.origin != m.origin || !within(id, m.master) {
			continue
		}
		skin, err := tree.currentSkin(shape.skin)
		if err != nil || skin.root.origin != m.origin || skin.bonesFreed || skin.data == nil ||
			skin.data.bonesFreed || skin.data.weightsFreed || skin.data.current == nil || skin.data.current.terminal ||
			shape.geometry == nil || shape.geometry.skin != skin || shape.effectSnapshot {
			continue
		}
		links, ok := skin.dataBoneLinks()
		if !ok {
			continue
		}
		root, err := skin.root.object()
		if err != nil || !within(root, m.master) || !within(node.parent, root) {
			continue
		}
		for index, link := range links {
			if link.origin != m.origin || link.occurrence != node.occurrence {
				continue
			}
			bone, err := link.object()
			if err != nil || tree.nodes[bone] != node {
				continue
			}
			weights, err := currentSkinBoneWeights(skin.data.value.Bones[index])
			if err != nil {
				continue
			}
			for _, weight := range weights {
				if weight.Weight > 0 && finite32(weight.Weight) {
					return true
				}
			}
		}
	}
	return false
}
