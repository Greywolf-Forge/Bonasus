// SPDX-License-Identifier: MIT
package nap

import "slices"

type CurrentLightBindObservation struct {
	selection CurrentLightSelection
	completed bool
	err       error
	state     CurrentEffectStateIdentity
	stateRead bool
}

func cloneCurrentLightSelection(value CurrentLightSelection) CurrentLightSelection {
	value.Lights = slices.Clone(value.Lights)
	value.Operations = slices.Clone(value.Operations)
	return value
}

func (d *CurrentLightDevice) BindObserved(program CurrentLightProgram, read func() (CurrentEffectStateIdentity, []CurrentBoundLight, error)) CurrentLightBindObservation {
	var out CurrentLightBindObservation
	var observedRead func() (CurrentEffectStateIdentity, []CurrentBoundLight, error)
	if read != nil {
		observedRead = func() (CurrentEffectStateIdentity, []CurrentBoundLight, error) {
			state, lights, err := read()
			if err == nil {
				out.state, out.stateRead = state, true
			}
			return state, lights, err
		}
	}
	selection, err := d.bindWithReader(program, observedRead)
	out.selection, out.err = cloneCurrentLightSelection(selection), err
	out.completed = err == nil
	return out
}

func (o CurrentLightBindObservation) LightSelection() (CurrentLightSelection, bool, error) {
	return cloneCurrentLightSelection(o.selection), o.completed, o.err
}

func (o CurrentLightBindObservation) ObservedEffectState() (CurrentEffectStateIdentity, bool) {
	return o.state, o.stateRead
}
