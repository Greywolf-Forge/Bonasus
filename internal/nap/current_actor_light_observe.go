// SPDX-License-Identifier: MIT
package nap

type CurrentManagedLightState struct {
	Flags, Selector                  uint16
	Frequency, Phase, Start, Stop    float32
	First, Last, Accumulated, Scaled float32
	Forced                           bool
	Value                            *CurrentLightState `json:",omitempty"`
}

func (a *currentControllerBank) observeManagedLight(id int32) *CurrentManagedLightState {
	control := a.origin.lightControls[id]
	if control == nil {
		return nil
	}
	clock := control.channel.clock
	out := &CurrentManagedLightState{Flags: clock.Flags, Selector: control.channel.colorTarget, Frequency: clock.Frequency, Phase: clock.Phase, Start: clock.Start, Stop: clock.Stop, First: control.state.first, Last: control.state.last, Accumulated: control.state.accumulated, Scaled: control.state.scaled, Forced: control.state.forced}
	if target := a.origin.lightValues[control.source]; target != nil {
		out.Value = copyCurrentLight(target)
	}
	return out
}
