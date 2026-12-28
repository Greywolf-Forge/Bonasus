// SPDX-License-Identifier: MIT
package nap

import "errors"

func (i *CurrentImport) sampleCurrentPhysicalTransform(id int32, owner, object int, caller float32) (bool, error) {
	if i.controls == nil || i.controls.source == nil {
		return false, nil
	}
	for index := range i.controls.source.channels {
		ch := &i.controls.source.channels[index]
		if ch.controller != id {
			continue
		}
		if !ch.physicalTransformTarget {
			return false, nil
		}
		c := ch.physicalController
		if c == nil || c.life.kind != "NiTransformController" || c.life.terminal ||
			c.state != &i.controls.states[index] {
			return true, unsupportedCurrent("ordinary physical Transform lost its physical controller/TIME alias")
		}
		if ch.node != owner || i.tree == nil || !i.tree.valid(object) {
			return true, errors.New("ordinary physical Transform visited on a foreign owner")
		}
		clock := c.state
		if c.clock.Flags&0x20 != 0 {
			clock.scaled = currentBlendUnset
			if c.input == nil {
				return true, nil
			}
			return true, unsupportedCurrent("ordinary physical Transform requires its managed producer")
		}
		at, changed, err := clock.checkTime(c.clock, caller, i.tree.clock)
		if err != nil {
			return true, err
		}
		input := c.input
		if input == nil {
			return true, nil
		}
		path := input.life.kind == "NiPathInterpolator"
		if (input.life.kind != "NiTransformInterpolator" && input.life.kind != "NiBSplineCompTransformInterpolator" &&
			input.life.kind != "NiLookAtInterpolator" && !path) ||
			(!path && !input.loaded) || (path && input.path == nil) ||
			input.life.terminal || input.life.snapshot != c.life.snapshot {
			return true, unsupportedCurrent("ordinary physical Transform reached a different or unavailable typed input")
		}

		lookAt := input.life.kind == "NiLookAtInterpolator"
		if !changed && !lookAt {
			return true, nil
		}
		out := currentLegacyUnsetTransform()
		var valid bool
		if lookAt {

			valid, err = input.samplePhysicalLookAtAtTarget(at, c.target, i.tree, &out)
		} else if path {

			valid, err = i.sampleCurrentPhysicalPath(input, at, &out)
		} else {
			if err := requireOrdinaryPhysicalTransform(input, c.life.snapshot); err != nil {
				return true, err
			}
			valid, err = input.sampled.sample(at, &out)
		}
		if err != nil || !valid {
			return true, err
		}

		node := c.target
		if c.propertyTarget != nil || c.propertySnapshot != nil {
			return true, unsupportedCurrent("ordinary physical Transform reached a property target")
		}
		if err := requireCurrentPhysicalTransformTarget(node, i.tree, c.life.snapshot); err != nil {
			return true, err
		}
		for component := 0; component < 3; component++ {
			value := currentBlendInvalidTransform()
			switch component {
			case 0:
				if out.Translation[0] == currentBlendUnset {
					continue
				}
				value.Translation = out.Translation
			case 1:
				if out.Rotation[1] == currentBlendUnset {
					continue
				}
				value.Rotation = out.Rotation
			case 2:
				if out.Scale == currentBlendUnset {
					continue
				}
				value.Scale = out.Scale
			}

			pose := PoseNode{Local: rawPlotTransform(node.local), Hidden: node.flags&1 != 0}
			if err := applyRawTransform(&pose, value); err != nil {
				return true, err
			}
			node.local = cityTRS(&pose.Local)
			if playback := node.origin.controls; playback != nil {
				playback.nodes[node.source] = pose
			}
		}
		return true, nil
	}
	return false, nil
}

func requireCurrentPhysicalTransformTarget(node *plotCurrentAV, tree *CurrentTree, snapshot bool) error {
	if node == nil || tree == nil || node.origin == nil || node.origin.tree != tree || node.record == nil {
		return unsupportedCurrent("ordinary physical Transform reached a NULL or foreign AV target")
	}
	if snapshot {
		if !node.effectSnapshot || node.effectLifetime != nil {
			return unsupportedCurrent("snapshot physical Transform reached a native AV target")
		}
	} else if node.effectSnapshot || node.effectLifetime == nil ||
		node.effectLifetime.terminal || node.effectLifetime.retired {
		return unsupportedCurrent("ordinary physical Transform reached a detached or retired AV target")
	}
	occurrence := node.occurrence
	if occurrence < 0 || occurrence >= len(node.origin.occurrences) {
		return unsupportedCurrent("ordinary physical Transform target occurrence is outside its CURRENT import")
	}
	targetID := node.origin.occurrences[occurrence]
	if !tree.valid(targetID) || tree.nodes[targetID] != node {
		return unsupportedCurrent("ordinary physical Transform target is outside its CURRENT tree")
	}
	return nil
}

func requireOrdinaryPhysicalTransform(input *currentTransformInterpolator, snapshot bool) error {
	if input.sampled == nil || input.sampled.source == nil || input.sampled.source.constructed ||
		input.sampled.source.record != int32(input.record) || input.lookAt != nil || input.path != nil {
		return unsupportedCurrent("ordinary physical Transform lost its admitted serialized sampler")
	}
	if snapshot && input.life.references != 0 {
		return unsupportedCurrent("snapshot physical Transform exports a native input owner")
	}
	if input.life.kind == "NiTransformInterpolator" {
		var data *KFCurve
		if input.data != nil {
			data = &input.data.value
		}
		if input.compact != nil || input.sampled.source.compact != nil || input.sampled.source.data != data {
			return unsupportedCurrent("ordinary physical Transform lost its actual Data alias")
		}
		if snapshot && input.data != nil && (!input.data.life.snapshot || input.data.life.references != 0 ||
			input.data.life.terminal || !input.data.loaded || input.data.pending != nil) {
			return unsupportedCurrent("snapshot physical Transform retains foreign Data")
		}
		return nil
	}
	if input.compact == nil || input.compactDataPending || input.compactBasisPending {
		return unsupportedCurrent("ordinary Compact lost its admitted owners")
	}
	if err := input.preparePhysicalCompactSampler(); err != nil {
		return err
	}
	if snapshot {
		if d := input.compactData; d != nil && (!d.life.snapshot || d.life.references != 0 || d.life.terminal || !d.loaded) {
			return unsupportedCurrent("snapshot Compact retains foreign Data")
		}
		if b := input.compactBasis; b != nil && (!b.life.snapshot || b.life.references != 0 || b.life.terminal || !b.loaded) {
			return unsupportedCurrent("snapshot Compact retains foreign Basis")
		}
	}
	return nil
}
