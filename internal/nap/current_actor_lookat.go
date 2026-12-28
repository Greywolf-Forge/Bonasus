// SPDX-License-Identifier: MIT
package nap

import "errors"

func (a *CurrentActor) sampleInputTransform(track *trackBinding, at float32, owner int) (KFTransform, bool, error) {
	if track == nil {
		return currentBlendInvalidTransform(), false, errors.New("managed Transform has no source input")
	}
	if boolInput, err := currentBoolTransformReceiver(track); boolInput || err != nil {
		return currentBlendInvalidTransform(), false, err
	}
	if track.lookAt == nil {
		if input := a.transforms[track.sourceInput]; input != nil {
			out := currentBlendInvalidTransform()
			valid, err := input.sample(at, &out)
			return out, valid, err
		}
		if currentOrdinaryTransformRecord(track) != nil {
			return currentBlendInvalidTransform(), false, errors.New("managed ordinary Transform lacks its physical retained state")
		}
		if track.spline != nil || track.compact != nil {
			return currentBlendInvalidTransform(), false, errors.New("managed compact Transform lacks its physical retained state")
		}
		return track.sampleRawTransform(at, channel)
	}
	out := currentBlendInvalidTransform()
	state := a.lookAts[track.sourceInput]
	if state == nil || !state.bound {
		return out, false, errors.New("managed LookAt lacks its physical binding")
	}
	tree := a.origin.tree
	if !tree.valid(owner) || tree.nodes[owner].origin.tree != tree {
		return out, false, errors.New("managed LookAt has a foreign physical owner")
	}
	node := tree.nodes[owner]
	local := rawPlotTransform(node.local)
	var parent *NIFTransformRaw
	if node.parent >= 0 {
		if !tree.valid(node.parent) {
			return out, false, errors.New("managed LookAt parent is unavailable")
		}
		world := rawPlotTransform(tree.nodes[node.parent].world)
		parent = &world
	}
	if p := track.sourceInput.physical; p != nil && p.lookAt != nil {
		if state != &p.lookAt.state || track.physicalInput != (currentSequenceReference{interpolator: p}) {
			return out, false, unsupportedCurrent("managed LookAt lost its actual input/state alias")
		}
		valid, err := p.samplePhysicalLookAt(at, local.Translation, parent, &out)
		return out, valid, err
	}
	var aim *NIFVec3
	if state.target >= 0 {
		if !tree.valid(state.target) {
			return out, false, errors.New("managed LookAt retained target is unavailable")
		}
		world := rawPlotTransform(tree.nodes[state.target].world)
		aim = &world.Translation
	}
	file := track.sourceInput.file
	inputs := currentLookAtInputs{
		point: func(record int32, time float32) ([3]float32, bool, error) {
			child := a.points[currentKFInputIdentity{file: file, record: record}]
			if child == nil {
				return [3]float32{}, false, errors.New("managed LookAt Point3 child is unavailable")
			}
			return child.sample(time)
		},
		scalar: func(record int32, time float32) (float32, bool, error) {
			child := a.floats[currentKFInputIdentity{file: file, record: record}]
			if child == nil {
				return 0, false, errors.New("managed LookAt Float child is unavailable")
			}
			return child.sample(time)
		},
	}
	valid, err := state.sampleWithInputs(at, local.Translation, parent, aim, &out, inputs)
	return out, valid, err
}
