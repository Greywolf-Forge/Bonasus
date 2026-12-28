// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type currentLookAtState struct {
	physical *currentTransformInterpolator
	source   *KFLookAtInterpolator
	value    KFTransform
	last     float32
	target   int
	bound    bool
}

func newCurrentLookAtState(source *KFLookAtInterpolator) *currentLookAtState {
	return &currentLookAtState{source: source, value: source.Pose, last: -math.MaxFloat32, target: -1}
}

func invalidateLookAt(pose *KFTransform) {

	pose.Translation[0] = -math.MaxFloat32
	pose.Rotation[1] = -math.MaxFloat32
	pose.Scale = -math.MaxFloat32
}

type currentLookAtInputs struct {
	point  func(int32, float32) ([3]float32, bool, error)
	scalar func(int32, float32) (float32, bool, error)

	roll, scale func(float32) (float32, bool, error)

	target *currentLookAtTargetContext
}

func (v currentLookAtInputs) sampleScalar(id int32, at float32, scale bool) (float32, bool, error) {
	f := v.roll
	if scale {
		f = v.scale
	}
	if f != nil {
		return f(at)
	}
	if v.scalar == nil {
		return 0, false, unsupportedCurrent("CURRENT LookAt requires its physical scalar producer")
	}
	return v.scalar(id, at)
}

func (s *currentLookAtState) sample(at float32, owner NIFVec3, parent *NIFTransformRaw, aim *NIFVec3, out *KFTransform) (bool, error) {
	return s.sampleWithInputs(at, owner, parent, aim, out, currentLookAtInputs{})
}

func (s *currentLookAtState) sampleWithInputs(at float32, owner NIFVec3, parent *NIFTransformRaw, aim *NIFVec3, out *KFTransform, inputs currentLookAtInputs) (bool, error) {
	if s == nil || s.source == nil || out == nil || !finite32(at) {
		return false, errors.New("invalid CURRENT LookAt input/time")
	}
	flags := s.source.Flags
	translation, roll, scale := s.source.Translation >= 0, s.source.Roll >= 0, s.source.Scale >= 0
	if s.physical != nil {
		v := s.physical.lookAt
		if v == nil || &v.state != s {
			return false, errors.New("CURRENT LookAt lost its physical state alias")
		}
		flags = v.flags
		translation, roll, scale = !v.children[0].value.isNull(), !v.children[1].value.isNull(), !v.children[2].value.isNull()
	}
	if aim == nil {
		invalidateLookAt(out)
		invalidateLookAt(&s.value)
		return false, nil
	}
	if inputs.target != nil {
		if err := inputs.target.captureParent(); err != nil {
			return false, err
		}
	}
	if translation {
		if inputs.point == nil {
			return false, unsupportedCurrent("CURRENT LookAt requires its physical translation producer")
		}
		translation, valid, err := inputs.point(s.source.Translation, at)
		if err != nil {
			return false, err
		}
		if !valid {
			invalidateLookAt(&s.value)
			return false, nil
		}
		s.value.Translation = translation
		owner = NIFVec3{translation[0], translation[1], translation[2]}
	} else if inputs.target != nil {
		owner = inputs.target.localTranslation()
	}
	if inputs.target != nil {
		var err error
		parent, err = inputs.target.parentWorld()
		if err != nil {
			return false, err
		}
	}
	basis, near, err := lookAtBasis24(owner, *aim, parent, flags)
	if err != nil {
		return false, err
	}
	if !near && roll {
		roll, valid, err := inputs.sampleScalar(s.source.Roll, at, false)
		if err != nil {
			return false, err
		}
		if !valid {
			invalidateLookAt(&s.value)
			return false, nil
		}
		basis, err = lookAtRoll24(basis, roll)
		if err != nil {
			return false, err
		}
	}
	q, err := lookAtFinish24(basis)
	if err != nil {
		return false, err
	}
	s.value.Rotation = q
	if scale {
		scale, valid, err := inputs.sampleScalar(s.source.Scale, at, true)
		if err != nil {
			return false, err
		}
		if !valid {
			invalidateLookAt(&s.value)
			return false, nil
		}
		s.value.Scale = scale
	}
	if s.value.Translation[0] == -math.MaxFloat32 && s.value.Rotation[1] == -math.MaxFloat32 && s.value.Scale == -math.MaxFloat32 {
		invalidateLookAt(out)
		return false, nil
	}
	*out = s.value
	s.last = at
	return true, nil
}

type currentLookAtSource struct {
	input       *KFLookAtInterpolator
	translation *currentPoint3Source
	roll, scale *currentFloatSource
}

func bindCurrentLookAt(records []NIFRecordRange, id int32) (*currentLookAtSource, error) {
	if id < 0 || int(id) >= len(records) {
		return nil, errors.New("invalid CURRENT LookAt record")
	}
	input := currentLookAtDescriptor(&records[id])
	if input == nil {
		return nil, unsupportedCurrent("CURRENT LookAt lacks its input operator")
	}
	for _, ref := range []int32{input.Target, input.Translation, input.Roll, input.Scale} {
		if ref < -1 || int(ref) >= len(records) {
			return nil, errors.New("invalid CURRENT LookAt reference")
		}
	}
	out := &currentLookAtSource{input: input}
	var err error
	if input.Translation >= 0 {
		out.translation, err = bindCurrentPoint3(records, input.Translation)
		if err != nil {
			return nil, err
		}
	}
	if input.Roll >= 0 {
		out.roll, err = bindCurrentFloat(records, input.Roll)
		if err != nil {
			return nil, err
		}
	}
	if input.Scale >= 0 {
		out.scale, err = bindCurrentFloat(records, input.Scale)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (p *InlinePlayback) prepareCurrentLookAts() {
	p.lookAts = make(map[int32]*currentLookAtState)
	for _, channel := range p.source.channels {
		if channel.lookAtInput != nil && p.lookAts[channel.clock.Interpolator] == nil {
			p.lookAts[channel.clock.Interpolator] = newCurrentLookAtState(channel.lookAtInput.input)
			p.addCurrentPoint3(channel.lookAtInput.translation)
			p.addCurrentFloat(channel.lookAtInput.roll)
			p.addCurrentFloat(channel.lookAtInput.scale)
		}
	}
}

func (p *InlinePlayback) cloneCurrentLookAts(source *InlinePlayback, m *currentAnimationSnapshot) {
	p.lookAts = make(map[int32]*currentLookAtState, len(source.lookAts))
	for id, state := range source.lookAts {
		if p.clonePhysicalLookAtView(id, state, m) {
			continue
		}
		copy := *state
		p.lookAts[id] = &copy
	}
}

func (i *CurrentImport) bindCurrentLookAts() error {
	if i.controls == nil {
		return nil
	}
	for _, state := range i.controls.lookAts {
		if p := state.physical; p != nil {
			if err := p.requirePhysicalLookAt(); err != nil {
				return err
			}
			p.projectLookAtTarget(i.tree)
			state.bound = true
			continue
		}
		if state.source.Target >= 0 {
			object, err := i.RecordObject(int(state.source.Target))
			if err != nil {
				return unsupportedCurrent("CURRENT LookAt target needs its physical occurrence: %v", err)
			}
			state.target = object
		}
		state.bound = true
	}
	return i.bindCurrentLegacyLookAts()
}

func (i *CurrentImport) sampleCurrentLookAt(id int32, owner, object int, caller float32) (bool, error) {
	if i.controls == nil {
		return false, nil
	}
	for index := range i.controls.source.channels {
		channel := &i.controls.source.channels[index]
		if channel.controller != id || channel.lookAtInput == nil {
			continue
		}
		if channel.node != owner || !i.tree.valid(object) {
			return true, errors.New("CURRENT LookAt controller visited on a foreign owner")
		}
		input := i.controls.lookAts[channel.clock.Interpolator]
		if input == nil || !input.bound {
			return true, errors.New("CURRENT LookAt input lacks physical binding")
		}
		clock := &i.controls.states[index]
		if p := input.physical; p != nil {
			c := channel.physicalController
			if c == nil || c.input != p || c.state != clock || c.life.terminal || c.life.snapshot != p.life.snapshot {
				return true, unsupportedCurrent("inline LookAt lost its actual controller/input/clock alias")
			}
		}
		if i.tree.clock == nil && channel.clock.Flags&8 != 0 && (clock.last != caller || clock.forced) {
			return true, errors.New("CURRENT LookAt update lacks owner clock cache")
		}
		at, _, err := clock.time(channel.clock, caller, i.tree.clock)

		if err != nil {
			return true, err
		}
		node := i.tree.nodes[object]
		local := rawPlotTransform(node.local)
		var parent *NIFTransformRaw
		if node.parent >= 0 {
			if !i.tree.valid(node.parent) {
				return true, errors.New("CURRENT LookAt parent is unavailable")
			}
			world := rawPlotTransform(i.tree.nodes[node.parent].world)
			parent = &world
		}
		var aim *NIFVec3
		if input.physical == nil && input.target >= 0 {
			if !i.tree.valid(input.target) {
				return true, errors.New("CURRENT LookAt retained target is unavailable")
			}
			world := rawPlotTransform(i.tree.nodes[input.target].world)
			aim = &world.Translation
		}
		var output KFTransform
		var valid bool
		if p := input.physical; p != nil {
			valid, err = p.samplePhysicalLookAt(at, local.Translation, parent, &output)
		} else {
			valid, err = input.sampleWithInputs(at, local.Translation, parent, aim, &output, currentLookAtInputs{point: i.controls.sampleLookAtPoint, scalar: i.controls.sampleLookAtScalar})
		}
		if err != nil || !valid {
			return true, err
		}
		current := PoseNode{Local: local, Hidden: node.flags&1 != 0}
		write := trackBinding{pose: &output}
		if err = write.applyTransform(&current, at, directChannel); err != nil {
			return true, err
		}
		node.local = cityTRS(&current.Local)
		i.controls.nodes[owner] = current
		return true, nil
	}
	return false, nil
}

func currentLookAtDescriptor(record *NIFRecordRange) *KFLookAtInterpolator {
	if record.Type == "NiLookAtInterpolator" && record.Animation != nil {
		return record.Animation.LookAt
	}
	return nil
}

func (p *InlinePlayback) sampleLookAtPoint(id int32, at float32) ([3]float32, bool, error) {
	state := p.points[id]
	if state == nil {
		return [3]float32{}, false, errors.New("CURRENT LookAt Point3 child is unavailable")
	}
	return state.sample(at)
}
func (p *InlinePlayback) sampleLookAtScalar(id int32, at float32) (float32, bool, error) {
	state := p.floats[id]
	if state == nil {
		return 0, false, errors.New("CURRENT LookAt Float child is unavailable")
	}
	return state.sample(at)
}
