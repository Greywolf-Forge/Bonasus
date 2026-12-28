// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
)

type CurrentLightState struct {
	Value     NIFLight
	Revision  uint32
	Direction NIFVec3
	Position  NIFVec3
}

type currentLightController struct {
	source  int32
	channel inlineChannel
	state   inlineState
}

func copyCurrentLight(source *CurrentLightState) *CurrentLightState {
	copy := *source
	if source.Value.Spot != nil {
		v := *source.Value.Spot
		copy.Value.Spot = &v
	}
	return &copy
}

func (s *CurrentTree) currentLightForWrite(object int) (*CurrentLightState, error) {
	if s == nil || !s.valid(object) {
		return nil, errors.New("invalid CURRENT light object")
	}
	node := s.nodes[object]
	if node.replaced || node.origin == nil {
		return nil, errors.New("CURRENT object has no imported light")
	}
	value := node.origin.lightValues[int32(node.source)]
	if value == nil {
		return nil, errors.New("CURRENT object is not a bound light")
	}
	return value, nil
}

func (s *CurrentTree) CurrentLight(object int) (CurrentLightState, error) {
	value, err := s.currentLightForWrite(object)
	if err != nil {
		return CurrentLightState{}, err
	}
	return *currentLightAt(value, s.nodes[object].world.Translation), nil
}

func currentLightAt(value *CurrentLightState, at [3]float32) *CurrentLightState {
	state := copyCurrentLight(value)
	state.Position = NIFVec3{X: at[0], Y: at[1], Z: at[2]}
	return state
}

func (s *CurrentTree) SetCurrentLightDiffuse(object int, value NIFVec3) error {
	target, err := s.currentLightForWrite(object)
	if err != nil {
		return err
	}
	target.Value.Diffuse.X = value.X
	target.Value.Diffuse.Y = value.Y
	target.Value.Diffuse.Z = value.Z
	target.Revision++
	return nil
}

func (s *CurrentTree) SetCurrentLightSpecular(object int, value NIFVec3) error {
	target, err := s.currentLightForWrite(object)
	if err != nil {
		return err
	}
	target.Revision++
	target.Value.Specular.X = value.X
	target.Value.Specular.Y = value.Y
	target.Value.Specular.Z = value.Z
	return nil
}

func (s *CurrentTree) SetCurrentLightAmbient(object int, value NIFVec3) error {
	target, err := s.currentLightForWrite(object)
	if err != nil {
		return err
	}
	target.Revision++
	target.Value.Ambient.X = value.X
	target.Value.Ambient.Y = value.Y
	target.Value.Ambient.Z = value.Z
	return nil
}

func (s *CurrentTree) CopyCurrentLightAmbient(dst, src int) error {
	target, err := s.currentLightForWrite(dst)
	if err != nil {
		return err
	}
	source, err := s.currentLightForWrite(src)
	if err != nil {
		return err
	}
	copyCurrentLightColor(&target.Value.Ambient, &source.Value.Ambient, &target.Revision)
	return nil
}

func copyCurrentLightColor(dst, src *NIFVec3, revision *uint32) {
	dst.X = src.X
	dst.Y = src.Y
	z := src.Z
	(*revision)++
	dst.Z = z
}

func validCurrentLight(value *NIFLight) bool {
	if value == nil || !finite32(value.Dimmer) {
		return false
	}
	for _, v := range []NIFVec3{value.Ambient, value.Diffuse, value.Specular} {
		if !finite32(v.X) || !finite32(v.Y) || !finite32(v.Z) {
			return false
		}
	}
	for _, x := range value.Attenuation {
		if !finite32(x) {
			return false
		}
	}
	if value.Spot != nil {
		for _, x := range value.Spot {
			if !finite32(x) {
				return false
			}
		}
	}
	return true
}

func (i *CurrentImport) prepareCurrentLights() error {
	records := i.rig.geometry.Walk.Records
	for _, object := range i.occurrences {
		owner := i.tree.nodes[object].source
		record := &records[owner]
		if record.Light == nil {
			continue
		}
		if !validCurrentLight(record.Light) {
			return fmt.Errorf("invalid CURRENT light #%d values", owner)
		}
		if i.runtime != nil {
			provider, joined := i.runtime.(CurrentControlsProvider)
			_, dispatch := i.runtime.(CurrentControllerRuntime)
			if !joined || !dispatch || i.controls == nil || provider.CurrentControls() != i.controls {
				return unsupportedCurrent("CURRENT light #%d requires its joined typed-runtime controls bank", owner)
			}
		}
		if i.controllerIssues == nil {
			i.controllerIssues = make(map[int32]error)
		}
		if i.lightValues == nil {
			i.lightValues = make(map[int32]*CurrentLightState)
			i.lightControls = make(map[int32]*currentLightController)
		}
		if i.lightValues[int32(owner)] != nil {
			continue
		}

		i.lightValues[int32(owner)] = copyCurrentLight(&CurrentLightState{Value: *record.Light, Revision: 1})
		if record.Type == "NiDirectionalLight" || record.Type == "NiSpotLight" {
			i.lightValues[int32(owner)].Direction = NIFVec3{X: 1}
		}
		ids, err := currentControllerChain(records, owner)
		if err != nil {
			return err
		}
		for _, id := range ids {
			source := &records[id]
			if source.Type != "NiLightDimmerController" && source.Type != "NiLightColorController" {
				continue
			}
			var control *currentLightController
			var err error
			if source.Type == "NiLightColorController" && i.physicalSource {
				control, err = i.bindPhysicalLightColor(int32(owner), id)
			} else if source.Type == "NiLightColorController" {
				control, err = bindCurrentLightColor(records, int32(owner), id, i.rig.geometry.Header.VersionCode)
			} else if i.physicalSource {
				control, err = i.bindPhysicalLightDimmer(int32(owner), id)
			} else {
				control, err = bindCurrentDimmer(records, int32(owner), id)
			}
			if err != nil {
				var pending *UnsupportedCurrent
				if !errors.As(err, &pending) {
					return err
				}
				i.controllerIssues[id] = err
				continue
			}
			if i.controls == nil {
				return unsupportedCurrent("CURRENT light #%d requires a controls bank for controller #%d", owner, id)
			}
			i.lightControls[id] = control
			i.controls.addCurrentPoint3(control.channel.pointInput)
			i.controls.addCurrentFloat(control.channel.floatInput)
			delete(i.controllerIssues, id)
		}
	}
	return nil
}

func bindCurrentDimmer(records []NIFRecordRange, owner, id int32) (*currentLightController, error) {
	source := &records[id]
	c := source.Clock
	if c == nil || c.Target != owner || c.Interpolator < -1 || c.Interpolator >= int32(len(records)) {
		return nil, fmt.Errorf("invalid CURRENT light dimmer #%d owner/input", id)
	}
	if recordLink(*source, "controller-data") >= 0 {
		return nil, unsupportedCurrent("CURRENT light dimmer #%d requires its legacy data operator", id)
	}
	if !finite32(c.Frequency) || !finite32(c.Phase) || !finite32(c.Start) || !finite32(c.Stop) {
		return nil, fmt.Errorf("nonfinite CURRENT light dimmer #%d clock", id)
	}
	out := &currentLightController{source: owner, channel: inlineChannel{controller: id, node: int(owner), property: -1, clock: *c}, state: newInlineState(*c)}
	if c.Flags&0x20 != 0 {
		if c.Interpolator < 0 {
			return out, nil
		}
		return nil, unsupportedCurrent("CURRENT light dimmer #%d requires its managed input producer", id)
	}
	if c.Flags&0x80 == 0 {
		return nil, unsupportedCurrent("CURRENT light dimmer #%d requires its unscaled-time gate", id)
	}
	if c.Interpolator < 0 {
		return out, nil
	}
	input, err := bindCurrentFloat(records, c.Interpolator)
	if err != nil {
		return nil, err
	}
	out.channel.floatInput = input
	return out, nil
}

func (i *CurrentImport) sampleCurrentLight(id int32, owner int, caller float32) (bool, error) {
	control := i.lightControls[id]
	if control == nil {
		return false, nil
	}
	if control.source != int32(owner) {
		return true, errors.New("CURRENT light controller visited on a foreign owner")
	}
	clock := control.channel.clock
	if clock.Flags&0x20 != 0 {

		control.state.scaled = -math.MaxFloat32
		return true, nil
	}
	if i.tree.clock == nil && clock.Flags&8 != 0 && (control.state.last != caller || control.state.forced) {
		return true, errors.New("CURRENT light update lacks owner clock cache")
	}
	at, changed, err := control.state.time(clock, caller, i.tree.clock)
	if err != nil || !changed || clock.Interpolator < 0 {
		return true, err
	}
	if control.channel.color {
		value, valid, err := i.controls.sampleCurrentPoint3(control.channel.pointInput, at)
		if err != nil || !valid {
			return true, err
		}
		return true, writeCurrentLightColor(i.lightValues[int32(owner)], control.channel.colorTarget, value)
	}
	value, valid, err := i.controls.sampleCurrentFloat(control.channel.floatInput, at)
	if err != nil || !valid {
		return true, err
	}
	return true, writeCurrentLightDimmer(i.lightValues[int32(owner)], value)
}

func writeCurrentLightDimmer(target *CurrentLightState, value float32) error {
	if target == nil {
		return errors.New("CURRENT light dimmer has no retained target")
	}

	target.Revision++
	target.Value.Dimmer = value
	return nil
}

func (i *CurrentImport) cloneCurrentLights(source *CurrentImport) {
	if source.lightValues != nil {
		i.lightValues = make(map[int32]*CurrentLightState, len(source.lightValues))
		for id, value := range source.lightValues {
			i.lightValues[id] = copyCurrentLight(value)
		}
	}
	if source.lightControls != nil {
		i.lightControls = make(map[int32]*currentLightController, len(source.lightControls))
		for id, control := range source.lightControls {
			copy := *control
			i.lightControls[id] = &copy
		}
	}
}

func (i *CurrentImport) updateCurrentLightWorld(object int) {
	node := i.tree.nodes[object]
	state := i.lightValues[int32(node.source)]
	if state == nil {
		return
	}
	switch node.record.Type {
	case "NiPointLight":

		state.Revision++
	case "NiDirectionalLight":

		state.Direction = NIFVec3{node.world.Rotation[0], node.world.Rotation[3], node.world.Rotation[6]}
		state.Revision++
	case "NiSpotLight":

		state.Revision++
		state.Direction = NIFVec3{node.world.Rotation[0], node.world.Rotation[3], node.world.Rotation[6]}
		state.Revision++
	}
}
